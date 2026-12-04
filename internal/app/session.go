package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"
)

const (
	sessionCookie = "meriendax_sid"
	sessionIdle   = 12 * time.Hour
	// sessionIdleLong: las personas del equipo no administran; su sesión dura más.
	sessionIdleLong = 30 * 24 * time.Hour
)

// Session guarda el estado de un visitante. Se persiste en la tabla sessions.
type Session struct {
	UID        int64             `json:"uid,omitempty"`
	AuthToken  string            `json:"auth_token,omitempty"`
	CSRF       string            `json:"csrf"`
	Flash      string            `json:"flash,omitempty"`
	FlashError string            `json:"flash_error,omitempty"`
	Placed     int64             `json:"placed,omitempty"`  // comanda recién guardada o cobrada, para animarla una vez
	Undo       *PaymentUndo      `json:"undo,omitempty"`    // pago recién registrado, para deshacerlo una vez
	Long       bool              `json:"long,omitempty"`    // sesión de una persona (no administradora)
	Passkey    *PasskeyChallenge `json:"passkey,omitempty"` // desafío pendiente de una llave de acceso

	id      string // sha256 del token de la cookie
	token   string // token de la cookie, para renovar su vencimiento
	expires int64
	dirty   bool
}

// idle es cuánto dura la sesión sin uso.
func (s *Session) idle() time.Duration {
	if s.Long {
		return sessionIdleLong
	}
	return sessionIdle
}

// Changed marca la sesión para guardarla al terminar la solicitud.
func (s *Session) Changed() { s.dirty = true }

// SetFlash deja un mensaje de éxito para la próxima pantalla.
func (s *Session) SetFlash(msg string) { s.Flash = msg; s.dirty = true }

// SetPlaced marca la comanda que se acaba de guardar para destacarla en la próxima pantalla.
func (s *Session) SetPlaced(orderID int64) { s.Placed = orderID; s.dirty = true }

// PaymentUndo guarda lo cobrado antes de un pago para ofrecer "Deshacer".
type PaymentUndo struct {
	RoundID int64             `json:"round_id"`
	OrderID int64             `json:"order_id"`
	Paid    int64             `json:"paid"`
	Method  string            `json:"method"`
	Hidden  map[string]string `json:"hidden,omitempty"` // vuelta a cobranzas
}

// SetError deja un mensaje de error para la próxima pantalla.
func (s *Session) SetError(msg string) { s.FlashError = msg; s.dirty = true }

type ctxKey int

const (
	keySession ctxKey = iota
	keyUser
)

func sessionFrom(r *http.Request) *Session {
	s, _ := r.Context().Value(keySession).(*Session)
	return s
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func sha256Hex(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

func equalTokens(a, b string) bool {
	return a != "" && len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// sessions carga la sesión de la cookie (o crea una nueva) y la guarda al final si cambió.
func (s *Server) sessions(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionless(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		sess := s.loadSession(r)
		if sess == nil {
			sess = s.newSession(w, r)
		} else if sess.dirty {
			// Se renueva el vencimiento: también el de la cookie.
			s.setSessionCookie(w, r, sess.token, sess.idle())
		}
		ctx := context.WithValue(r.Context(), keySession, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
		s.saveSession(context.WithoutCancel(r.Context()), sess)
	})
}

func (s *Server) loadSession(r *http.Request) *Session {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) < 20 || len(c.Value) > 100 {
		return nil
	}
	id := sha256Hex(c.Value)
	var row struct {
		Data    string `db:"data"`
		Expires int64  `db:"expires_at"`
	}
	if err := s.DB.GetContext(r.Context(), &row, "SELECT data,expires_at FROM sessions WHERE id=?", id); err != nil {
		return nil
	}
	if row.Expires < time.Now().Unix() {
		return nil
	}
	sess := &Session{}
	if json.Unmarshal([]byte(row.Data), sess) != nil || sess.CSRF == "" {
		return nil
	}
	sess.id, sess.token, sess.expires = id, c.Value, row.Expires
	// Renovar el vencimiento como máximo una vez por hora.
	if row.Expires-time.Now().Unix() < int64((sess.idle() - time.Hour).Seconds()) {
		sess.dirty = true
	}
	return sess
}

func (s *Server) newSession(w http.ResponseWriter, r *http.Request) *Session {
	sess := &Session{CSRF: randomHex(32), dirty: true}
	s.issueCookie(w, r, sess)
	return sess
}

func (s *Server) issueCookie(w http.ResponseWriter, r *http.Request, sess *Session) {
	sess.token = randomToken(32)
	sess.id = sha256Hex(sess.token)
	s.setSessionCookie(w, r, sess.token, sess.idle())
}

// setSessionCookie guarda la cookie con el mismo vencimiento que la sesión, para que
// sobreviva a cerrar el navegador o la app instalada (sobre todo en iPhone).
func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, idle time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: IsHTTPS(r), SameSite: http.SameSiteLaxMode,
		MaxAge: int(idle.Seconds()), Expires: time.Now().Add(idle),
	})
}

// RegenerateSession cambia el identificador de la sesión y su token CSRF (al iniciar sesión).
func (s *Server) RegenerateSession(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	s.DB.ExecContext(r.Context(), "DELETE FROM sessions WHERE id=?", sess.id)
	s.issueCookie(w, r, sess)
	sess.CSRF = randomHex(32)
	sess.dirty = true
}

// DestroySession borra la sesión actual (al cerrar sesión).
func (s *Server) DestroySession(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	s.DB.ExecContext(r.Context(), "DELETE FROM sessions WHERE id=?", sess.id)
	*sess = Session{CSRF: randomHex(32), dirty: true}
	s.issueCookie(w, r, sess)
}

func (s *Server) saveSession(ctx context.Context, sess *Session) {
	if !sess.dirty {
		return
	}
	data, _ := json.Marshal(sess)
	expires := time.Now().Add(sess.idle()).Unix()
	_, err := s.DB.ExecContext(ctx, "INSERT INTO sessions(id,data,expires_at) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data,expires_at=excluded.expires_at", sess.id, string(data), expires)
	if err != nil {
		s.Log.Error("no se pudo guardar la sesión", "err", err)
	}
}
