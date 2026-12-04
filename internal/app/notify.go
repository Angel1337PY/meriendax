package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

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

func (s *Server) routesNotify(mux *http.ServeMux) {
	mux.HandleFunc("POST /avisos", s.subscribePush)
	mux.HandleFunc("POST /avisos/quitar", s.unsubscribePush)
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
	if err != nil {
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

// notify envía el aviso a todos los dispositivos suscriptos, salvo los de except.
// Corre en segundo plano; las suscripciones vencidas se borran.
func (s *Server) notify(n Notice, except int64) {
	if s.push == nil {
		return
	}
	message, _ := json.Marshal(n)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var rows []pushRow
		if err := s.DB.SelectContext(ctx, &rows, "SELECT id,endpoint,p256dh,auth FROM push_subscriptions WHERE user_id<>?", except); err != nil {
			s.Log.Error("no se pudieron leer las suscripciones", "err", err)
			return
		}
		var wg sync.WaitGroup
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
					s.DB.ExecContext(ctx, "DELETE FROM push_subscriptions WHERE id=?", row.ID)
				case err != nil:
					s.Log.Warn("no se pudo enviar un aviso", "err", err)
				}
			}(row)
		}
		wg.Wait()
		if s.pushDone != nil {
			s.pushDone()
		}
	}()
}

// notifyRoundOpened avisa al equipo que hay una recepción nueva.
func (s *Server) notifyRoundOpened(roundID, openedBy int64) {
	var r struct {
		Venue     string `db:"venue_name"`
		Collector string `db:"collector_name"`
	}
	if err := s.DB.Get(&r, "SELECT r.venue_name,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.id=?", roundID); err != nil {
		s.Log.Error("no se pudo preparar el aviso de recepción", "err", err)
		return
	}
	s.notify(Notice{
		Title: "Recepción abierta · " + r.Venue,
		Body:  "Organiza " + r.Collector + ". Ya podés elegir tu merienda.",
		URL:   "/",
		Tag:   "recepcion-" + strconv.FormatInt(roundID, 10),
	}, openedBy)
}
