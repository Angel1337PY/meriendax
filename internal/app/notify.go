package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
	"meriendax/internal/push"
)

// Avisos al dispositivo (Web Push). Cada dispositivo suscripto queda asociado a la persona
// que lo usa; los avisos se envían en segundo plano y no frenan la acción que los origina.

const pushKeySetting = "vapid_private"

// setupPush carga (o crea la primera vez) las claves VAPID del servidor.
func (s *Server) setupPush() error {
	var private string
	err := s.DB.Get(&private, "SELECT value FROM app_settings WHERE key=?", pushKeySetting)
	var keys *push.Keys
	switch {
	case err == nil:
		if keys, err = push.ParseKeys(private); err != nil {
			return err
		}
	case db.IsNoRows(err):
		if keys, err = push.NewKeys(); err != nil {
			return err
		}
		if _, err := s.DB.Exec("INSERT INTO app_settings(key,value) VALUES(?,?)", pushKeySetting, keys.Private()); err != nil {
			return err
		}
	default:
		return err
	}
	contact := s.Config.PushContact
	if contact == "" {
		contact = "mailto:meriendax@localhost"
	}
	s.push = &push.Sender{Keys: keys, Subject: contact}
	return nil
}

// PushKey es la clave pública que el navegador usa para suscribirse.
func (s *Server) PushKey() string {
	if s.push == nil {
		return ""
	}
	return s.push.Keys.Public()
}

const noticesForbidden = "Solo los administradores configuran los avisos."

func (s *Server) routesNotify(mux *http.ServeMux) {
	mux.HandleFunc("POST /avisos", s.subscribePush)
	mux.HandleFunc("POST /avisos/quitar", s.unsubscribePush)
	mux.HandleFunc("GET /ajustes/avisos", s.RequireAdmin(noticesForbidden, s.noticeSettingsPage))
	mux.HandleFunc("POST /ajustes/avisos", s.RequireAdmin(noticesForbidden, s.saveNoticeSettings))
	mux.HandleFunc("POST /ajustes/avisos/prueba", s.RequireAdmin(noticesForbidden, s.sendTestNotice))
}

func readSubscription(r *http.Request) (push.Subscription, error) {
	var sub push.Subscription
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&sub); err != nil {
		return sub, err
	}
	return sub, sub.Validate()
}

// subscribePush guarda la suscripción del dispositivo para la persona actual.
func (s *Server) subscribePush(w http.ResponseWriter, r *http.Request) {
	u := CurrentUser(r)
	if u == nil {
		http.Error(w, "Elegí tu nombre para continuar.", http.StatusForbidden)
		return
	}
	sub, err := readSubscription(r)
	if err != nil || !(s.pushAnyHost || push.KnownService(sub.Endpoint)) {
		http.Error(w, "Suscripción inválida.", http.StatusBadRequest)
		return
	}
	_, err = s.DB.ExecContext(r.Context(), `INSERT INTO push_subscriptions(user_id,endpoint,p256dh,auth) VALUES(?,?,?,?)
		ON CONFLICT(endpoint) DO UPDATE SET user_id=excluded.user_id,p256dh=excluded.p256dh,auth=excluded.auth`,
		u.ID, sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth)
	if err != nil {
		s.Log.Error("no se pudo guardar la suscripción", "err", err)
		http.Error(w, "No se pudo activar los avisos.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unsubscribePush borra la suscripción del dispositivo.
func (s *Server) unsubscribePush(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<10)).Decode(&body); err != nil || body.Endpoint == "" {
		http.Error(w, "Suscripción inválida.", http.StatusBadRequest)
		return
	}
	if _, err := s.DB.ExecContext(r.Context(), "DELETE FROM push_subscriptions WHERE endpoint=?", body.Endpoint); err != nil {
		http.Error(w, "No se pudo desactivar los avisos.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Notice es el aviso que muestra el service worker.
type Notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

type pushRow struct {
	ID       int64  `db:"id"`
	Endpoint string `db:"endpoint"`
	P256dh   string `db:"p256dh"`
	Auth     string `db:"auth"`
}

// Tipos de aviso. Un administrador puede apagar cada uno en Ajustes de avisos.
type NoticeKind struct {
	Key, Label, To string
	On             bool
}

var noticeKinds = []NoticeKind{
	{Key: "round_opened", Label: "Recepción abierta", To: "Todo el equipo"},
	{Key: "round_closed", Label: "Recepción cerrada", To: "Todo el equipo"},
	{Key: "delivery_complete", Label: "Llegó la merienda", To: "Quienes pidieron"},
	{Key: "payment_recorded", Label: "Pago registrado", To: "La persona del pedido"},
	{Key: "round_cancelled", Label: "Recepción cancelada", To: "Todo el equipo"},
}

func noticeSetting(key string) string { return "notice:" + key }

// noticeEnabled: los avisos vienen activados salvo que un administrador los apague.
func (s *Server) noticeEnabled(ctx context.Context, key string) bool {
	var v string
	if err := s.DB.GetContext(ctx, &v, "SELECT value FROM app_settings WHERE key=?", noticeSetting(key)); err != nil {
		return true
	}
	return v != "0"
}

// noticeKindsState devuelve los tipos de aviso con su estado actual.
func (s *Server) noticeKindsState(ctx context.Context) []NoticeKind {
	out := make([]NoticeKind, len(noticeKinds))
	for i, k := range noticeKinds {
		k.On = s.noticeEnabled(ctx, k.Key)
		out[i] = k
	}
	return out
}

func (s *Server) noticeSettingsPage(w http.ResponseWriter, r *http.Request) error {
	return s.Render(w, r, "notices", "Avisos", "notices", s.noticeKindsState(r.Context()))
}

func (s *Server) saveNoticeSettings(w http.ResponseWriter, r *http.Request) error {
	err := db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		for _, k := range noticeKinds {
			v := "0"
			if r.PostForm.Get(k.Key) == "1" {
				v = "1"
			}
			if _, err := tx.ExecContext(r.Context(), "INSERT INTO app_settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", noticeSetting(k.Key), v); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.saved(w, r, "/ajustes/avisos")
}

// sendTestNotice manda un aviso de prueba a los dispositivos de quien lo pide.
func (s *Server) sendTestNotice(w http.ResponseWriter, r *http.Request) error {
	u := CurrentUser(r)
	var devices int
	if err := s.DB.GetContext(r.Context(), &devices, "SELECT COUNT(*) FROM push_subscriptions WHERE user_id=?", u.ID); err != nil {
		return err
	}
	if devices == 0 {
		return Fail("No tenés avisos activados en ningún dispositivo.")
	}
	s.notifyUsers("test", Notice{Title: "Aviso de prueba", Body: "Los avisos de MeriendaX llegan a este dispositivo.", URL: "/ajustes/avisos", Tag: "prueba"}, []int64{u.ID})
	msg := "Aviso de prueba enviado a 1 dispositivo."
	if devices > 1 {
		msg = "Aviso de prueba enviado a " + strconv.Itoa(devices) + " dispositivos."
	}
	return s.done(w, r, msg, "/ajustes/avisos")
}

// notifyAll envía el aviso a todos los dispositivos suscriptos, salvo los de except.
func (s *Server) notifyAll(kind string, n Notice, except int64) {
	s.notify(kind, n, "SELECT id,endpoint,p256dh,auth FROM push_subscriptions WHERE user_id<>?", except)
}

// notifyUsers envía el aviso a los dispositivos de las personas indicadas.
func (s *Server) notifyUsers(kind string, n Notice, users []int64) {
	if len(users) == 0 {
		s.Log.Info("aviso sin destinatarios", "tipo", kind)
		return
	}
	q, args, err := sqlx.In("SELECT id,endpoint,p256dh,auth FROM push_subscriptions WHERE user_id IN (?)", users)
	if err != nil {
		s.Log.Error("no se pudo preparar el aviso", "err", err)
		return
	}
	s.notify(kind, n, q, args...)
}

// notify envía el aviso a las suscripciones que devuelve query, si su tipo está activado.
// Corre en segundo plano; las suscripciones vencidas se borran.
func (s *Server) notify(kind string, n Notice, query string, args ...any) {
	if s.push == nil {
		return
	}
	if !s.noticeEnabled(context.Background(), kind) {
		s.Log.Info("aviso desactivado", "tipo", kind)
		return
	}
	message, _ := json.Marshal(n)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		defer func() {
			if s.pushDone != nil {
				s.pushDone()
			}
		}()
		var rows []pushRow
		if err := s.DB.SelectContext(ctx, &rows, query, args...); err != nil {
			s.Log.Error("no se pudieron leer las suscripciones", "err", err)
			return
		}
		var wg sync.WaitGroup
		var failed, gone atomic.Int64
		limit := make(chan struct{}, 8)
		for _, row := range rows {
			wg.Add(1)
			limit <- struct{}{}
			go func(row pushRow) {
				defer func() { <-limit; wg.Done() }()
				var sub push.Subscription
				sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth = row.Endpoint, row.P256dh, row.Auth
				err := s.push.Send(ctx, sub, message, 12*time.Hour)
				switch {
				case errors.Is(err, push.ErrGone):
					gone.Add(1)
					s.DB.ExecContext(ctx, "DELETE FROM push_subscriptions WHERE id=?", row.ID)
				case err != nil:
					failed.Add(1)
					s.Log.Warn("no se pudo enviar un aviso", "tipo", kind, "err", err)
				}
			}(row)
		}
		wg.Wait()
		s.Log.Info("aviso enviado", "tipo", kind, "dispositivos", len(rows), "fallidos", failed.Load(), "vencidos", gone.Load())
	}()
}

type roundNoticeInfo struct {
	Venue     string `db:"venue_name"`
	Collector string `db:"collector_name"`
}

func (s *Server) roundNoticeInfo(roundID int64) (roundNoticeInfo, bool) {
	var r roundNoticeInfo
	if err := s.DB.Get(&r, "SELECT r.venue_name,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.id=?", roundID); err != nil {
		s.Log.Error("no se pudo preparar el aviso de recepción", "err", err)
		return r, false
	}
	return r, true
}

// roundCustomers: personas con un pedido activo en la recepción, salvo except.
func (s *Server) roundCustomers(roundID, except int64) []int64 {
	var ids []int64
	if err := s.DB.Select(&ids, "SELECT DISTINCT user_id FROM orders WHERE round_id=? AND user_id IS NOT NULL AND user_id<>? AND status='active'", roundID, except); err != nil {
		s.Log.Error("no se pudieron leer los pedidos para el aviso", "err", err)
	}
	return ids
}

func roundTag(kind string, roundID int64) string {
	return kind + "-" + strconv.FormatInt(roundID, 10)
}

// notifyRoundOpened avisa al equipo que hay una recepción nueva.
func (s *Server) notifyRoundOpened(roundID, openedBy int64) {
	r, ok := s.roundNoticeInfo(roundID)
	if !ok {
		return
	}
	s.notifyAll("round_opened", Notice{
		Title: "Recepción abierta · " + r.Venue,
		Body:  "Organiza " + r.Collector + ". Ya podés elegir tu merienda.",
		URL:   "/",
		Tag:   roundTag("recepcion", roundID),
	}, openedBy)
}

// notifyRoundFinished avisa al equipo que la recepción se cerró o se canceló.
func (s *Server) notifyRoundFinished(roundID, by int64, cancelled bool) {
	r, ok := s.roundNoticeInfo(roundID)
	if !ok {
		return
	}
	n := Notice{Title: "Recepción cerrada · " + r.Venue, Body: "Ya no se pueden cambiar los pedidos.", URL: roundPath(roundID), Tag: roundTag("recepcion", roundID)}
	kind := "round_closed"
	if cancelled {
		kind = "round_cancelled"
		n.Title, n.Body = "Recepción cancelada · "+r.Venue, "No se hace el pedido; lo cobrado se devuelve."
	}
	s.notifyAll(kind, n, by)
}

// notifyDeliveryComplete avisa a quienes pidieron que se recibió toda la entrega.
func (s *Server) notifyDeliveryComplete(roundID, by int64) {
	r, ok := s.roundNoticeInfo(roundID)
	if !ok {
		return
	}
	s.notifyUsers("delivery_complete", Notice{
		Title: "Llegó la merienda · " + r.Venue,
		Body:  r.Collector + " ya recibió todo el pedido.",
		URL:   roundPath(roundID),
		Tag:   roundTag("entrega", roundID),
	}, s.roundCustomers(roundID, by))
}

// notifyPayment avisa a la persona del pedido que se registró un cobro o una devolución.
// Con undo, el cobro anterior se deshizo: el aviso corrige (y reemplaza) el que había llegado.
func (s *Server) notifyPayment(roundID, orderID, by, before, after, total int64, undo bool) {
	var userID int64
	if err := s.DB.Get(&userID, "SELECT COALESCE(user_id,0) FROM orders WHERE id=?", orderID); err != nil || userID == 0 || userID == by || before == after {
		return
	}
	r, ok := s.roundNoticeInfo(roundID)
	if !ok {
		return
	}
	n := Notice{Title: "Pago registrado · " + r.Venue, URL: roundPath(roundID), Tag: roundTag("pago", orderID)}
	switch {
	case undo:
		n.Title = "Pago corregido · " + r.Venue
		n.Body = "Se deshizo el último registro. Pagado: " + Money(after) + "."
		if after < total {
			n.Body += " Saldo: " + Money(total-after) + "."
		}
	case after < before:
		n.Title = "Devolución · " + r.Venue
		n.Body = "Te devolvieron " + Money(before-after) + "."
	case after >= total:
		n.Body = "Se registró tu pago de " + Money(after-before) + ". Tu pedido está pagado."
	default:
		n.Body = "Se registró tu pago de " + Money(after-before) + ". Saldo: " + Money(total-after) + "."
	}
	s.notifyUsers("payment_recorded", n, []int64{userID})
}
