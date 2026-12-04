package app

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
	"meriendax/internal/webauthn"
)

// Ingreso con huella: llaves de acceso (WebAuthn) guardadas en el dispositivo de cada persona.
// El navegador habla con el servidor en JSON; las respuestas llevan la pantalla a la que seguir
// ({"redirect": "/"}) y los mensajes viajan como en los formularios, en la sesión.

const (
	passkeyTimeout   = 2 * time.Minute
	passkeysPerUser  = 10
	passkeyBodyLimit = 16 << 10
)

// PasskeyChallenge es el desafío pendiente de una ceremonia de registro o de ingreso.
type PasskeyChallenge struct {
	Challenge string `json:"challenge"`
	Kind      string `json:"kind"` // register o login
	UID       int64  `json:"uid,omitempty"`
	Expires   int64  `json:"expires"`
}

// PasskeyRow es una huella registrada, para la pantalla de la cuenta.
type PasskeyRow struct {
	ID         int64   `db:"id"`
	Device     string  `db:"device"`
	CreatedAt  string  `db:"created_at"`
	LastUsedAt *string `db:"last_used_at"`
}

func (s *Server) routesPasskeys(mux *http.ServeMux) {
	mux.HandleFunc("POST /ingresar/huella/opciones", s.passkeyJSON(s.passkeyLoginOptions))
	mux.HandleFunc("POST /ingresar/huella", s.passkeyJSON(s.passkeyLogin))
	mux.HandleFunc("POST /cuenta/huellas/opciones", s.passkeyJSON(s.passkeyRegisterOptions))
	mux.HandleFunc("POST /cuenta/huellas", s.passkeyJSON(s.passkeyRegister))
	mux.HandleFunc("POST /cuenta/huellas/{id}/quitar", s.RequireUser(s.removePasskey))
}

// passkeyJSON adapta un manejador de formulario: la redirección final se responde como JSON
// ({"redirect": ruta}) para que el script cambie de pantalla, y los errores quedan en la sesión.
func (s *Server) passkeyJSON(fn HandlerFunc) http.HandlerFunc {
	h := s.h(fn)
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, passkeyBodyLimit)
		h(&jsonRedirectWriter{ResponseWriter: w}, r)
	}
}

type jsonRedirectWriter struct {
	http.ResponseWriter
	done bool
}

func (w *jsonRedirectWriter) WriteHeader(code int) {
	if code != http.StatusSeeOther || w.done {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	loc := w.Header().Get("Location")
	w.Header().Del("Location")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(http.StatusOK)
	json.NewEncoder(w.ResponseWriter).Encode(map[string]string{"redirect": loc})
	w.done = true
}

func (w *jsonRedirectWriter) Write(b []byte) (int, error) {
	if w.done {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func writeJSON(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	return json.NewEncoder(w).Encode(v)
}

// passkeySite devuelve el origen y el dominio (RP ID) del sitio tal como lo ve el navegador.
func passkeySite(r *http.Request) (origin, rpID string) {
	scheme := "http"
	if IsHTTPS(r) {
		scheme = "https"
	}
	host := r.Host
	rpID = host
	if h, _, err := net.SplitHostPort(host); err == nil {
		rpID = h
	}
	return scheme + "://" + host, strings.ToLower(strings.Trim(rpID, "[]"))
}

// newChallenge guarda un desafío nuevo en la sesión y lo devuelve en base64url.
func newChallenge(r *http.Request, kind string, uid int64) string {
	b := make([]byte, 32)
	rand.Read(b)
	c := webauthn.B64.EncodeToString(b)
	sess := sessionFrom(r)
	sess.Passkey = &PasskeyChallenge{Challenge: c, Kind: kind, UID: uid, Expires: time.Now().Add(passkeyTimeout).Unix()}
	sess.Changed()
	return c
}

// takeChallenge devuelve la ceremonia pendiente del tipo pedido y la descarta: cada desafío sirve una vez.
func takeChallenge(r *http.Request, kind string, uid int64) (webauthn.Ceremony, bool) {
	sess := sessionFrom(r)
	p := sess.Passkey
	sess.Passkey = nil
	sess.Changed()
	if p == nil || p.Kind != kind || p.UID != uid || p.Expires < time.Now().Unix() {
		return webauthn.Ceremony{}, false
	}
	challenge, err := webauthn.B64.DecodeString(p.Challenge)
	if err != nil {
		return webauthn.Ceremony{}, false
	}
	origin, rpID := passkeySite(r)
	return webauthn.Ceremony{Challenge: challenge, Origin: origin, RPID: rpID}, true
}

// userHandle identifica la cuenta dentro de la llave guardada en el dispositivo.
func userHandle(id int64) []byte { return binary.BigEndian.AppendUint64(nil, uint64(id)) }

// passkeyBody lee los campos base64url del cuerpo JSON.
func passkeyBody(r *http.Request, fields ...string) (map[string][]byte, error) {
	var raw map[string]string
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return nil, Fail(hiddenFieldError)
	}
	out := map[string][]byte{}
	for _, f := range fields {
		b, err := webauthn.B64.DecodeString(raw[f])
		if err != nil {
			return nil, Fail(hiddenFieldError)
		}
		out[f] = b
	}
	return out, nil
}

// ---------- Ingresar con huella ----------

func (s *Server) passkeyLoginOptions(w http.ResponseWriter, r *http.Request) error {
	_, rpID := passkeySite(r)
	return writeJSON(w, map[string]any{"challenge": newChallenge(r, "login", 0), "rpId": rpID, "timeout": passkeyTimeout.Milliseconds()})
}

const passkeyLoginFailed = "No se pudo ingresar con la huella. Ingresá con tu nombre y contraseña."

func (s *Server) passkeyLogin(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	buckets := loginBuckets("", ClientIP(r))[1:] // solo el límite por conexión
	if err := s.checkLoginLimit(ctx, w, buckets); err != nil {
		return FailTo("/ingresar", err.Error())
	}
	ceremony, ok := takeChallenge(r, "login", 0)
	if !ok {
		return FailTo("/ingresar", "La solicitud venció. Volvé a intentar.")
	}
	body, err := passkeyBody(r, "id", "clientDataJSON", "authenticatorData", "signature", "userHandle")
	if err != nil {
		return FailTo("/ingresar", passkeyLoginFailed)
	}
	var found struct {
		ID             int64   `db:"id"`
		UserID         int64   `db:"user_id"`
		PublicKey      []byte  `db:"public_key"`
		SignCount      int64   `db:"sign_count"`
		AuthToken      *string `db:"auth_token"`
		ApprovalStatus string  `db:"approval_status"`
		IsAdmin        bool    `db:"is_admin"`
		MustChange     bool    `db:"must_change_password"`
	}
	err = s.DB.GetContext(ctx, &found, `SELECT p.id,p.user_id,p.public_key,p.sign_count,u.auth_token,u.approval_status,u.is_admin,u.must_change_password
		FROM passkeys p JOIN users u ON u.id=p.user_id WHERE p.credential_id=?`, body["id"])
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	var count uint32
	valid := err == nil && (len(body["userHandle"]) == 0 || string(body["userHandle"]) == string(userHandle(found.UserID)))
	if valid {
		cred := webauthn.Credential{ID: body["id"], PublicKey: found.PublicKey, SignCount: uint32(found.SignCount)}
		count, err = ceremony.VerifyAssertion(cred, body["clientDataJSON"], body["authenticatorData"], body["signature"])
		valid = err == nil
	}
	if valid {
		// Solo avanza si nadie usó la llave mientras tanto: una respuesta repetida no entra.
		res, err := s.DB.ExecContext(ctx, "UPDATE passkeys SET sign_count=?,last_used_at=datetime('now','-3 hours') WHERE id=? AND sign_count=?", count, found.ID, found.SignCount)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		valid = n == 1
	}
	if !valid {
		if err := s.recordFailedLogin(ctx, buckets); err != nil {
			return err
		}
		return FailTo("/ingresar", passkeyLoginFailed)
	}
	if found.ApprovalStatus != "approved" {
		return FailTo("/ingresar", "Tu cuenta está pendiente de aprobación por un administrador.")
	}
	token := ""
	if found.AuthToken != nil {
		token = *found.AuthToken
	}
	return s.startUserSession(w, r, found.UserID, token, found.IsAdmin, found.MustChange)
}

// ---------- Registrar y quitar huellas ----------

const accountPath = "/cuenta/contrasena"

func (s *Server) passkeyRegisterOptions(w http.ResponseWriter, r *http.Request) error {
	u := CurrentUser(r)
	if u == nil {
		return FailTo("/ingresar", "Iniciá sesión para continuar.")
	}
	var ids [][]byte
	if err := s.DB.SelectContext(r.Context(), &ids, "SELECT credential_id FROM passkeys WHERE user_id=?", u.ID); err != nil {
		return err
	}
	if len(ids) >= passkeysPerUser {
		return FailTo(accountPath, "Ya tenés el máximo de huellas. Quitá una para agregar otra.")
	}
	exclude := make([]string, len(ids))
	for i, id := range ids {
		exclude[i] = webauthn.B64.EncodeToString(id)
	}
	_, rpID := passkeySite(r)
	return writeJSON(w, map[string]any{
		"challenge": newChallenge(r, "register", u.ID),
		"rpId":      rpID,
		"timeout":   passkeyTimeout.Milliseconds(),
		"user":      map[string]string{"id": webauthn.B64.EncodeToString(userHandle(u.ID)), "name": u.Name},
		"exclude":   exclude,
	})
}

func (s *Server) passkeyRegister(w http.ResponseWriter, r *http.Request) error {
	u := CurrentUser(r)
	if u == nil {
		return FailTo("/ingresar", "Iniciá sesión para continuar.")
	}
	ceremony, ok := takeChallenge(r, "register", u.ID)
	if !ok {
		return FailTo(accountPath, "La solicitud venció. Volvé a intentar.")
	}
	body, err := passkeyBody(r, "id", "clientDataJSON", "attestationObject")
	if err != nil {
		return FailTo(accountPath, err.Error())
	}
	cred, err := ceremony.VerifyRegistration(body["id"], body["clientDataJSON"], body["attestationObject"])
	if err != nil {
		return FailTo(accountPath, "No se pudo registrar la huella. Volvé a intentar.")
	}
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		var n int
		if err := tx.GetContext(r.Context(), &n, "SELECT COUNT(*) FROM passkeys WHERE user_id=?", u.ID); err != nil {
			return err
		}
		if n >= passkeysPerUser {
			return FailTo(accountPath, "Ya tenés el máximo de huellas. Quitá una para agregar otra.")
		}
		var taken int
		err := tx.GetContext(r.Context(), &taken, "SELECT 1 FROM passkeys WHERE credential_id=?", cred.ID)
		if err == nil {
			return FailTo(accountPath, "Esa huella ya está registrada.")
		} else if !db.IsNoRows(err) {
			return err
		}
		_, err = tx.ExecContext(r.Context(), "INSERT INTO passkeys(user_id,credential_id,public_key,sign_count,device) VALUES(?,?,?,?,?)",
			u.ID, cred.ID, cred.PublicKey, cred.SignCount, deviceName(r.UserAgent()))
		return err
	})
	if err != nil {
		return err
	}
	return s.done(w, r, "Huella agregada.", accountPath)
}

func (s *Server) removePasskey(w http.ResponseWriter, r *http.Request) error {
	id, err := PathID(r, "id")
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(r.Context(), "DELETE FROM passkeys WHERE id=? AND user_id=?", id, CurrentUser(r).ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return FailTo(accountPath, "Esa huella ya no está registrada.")
	}
	return s.done(w, r, "Huella quitada.", accountPath)
}

// loadPasskeys lista las huellas de la cuenta, la más reciente primero.
func (s *Server) loadPasskeys(r *http.Request, uid int64) ([]PasskeyRow, error) {
	var rows []PasskeyRow
	err := s.DB.SelectContext(r.Context(), &rows, "SELECT id,device,created_at,last_used_at FROM passkeys WHERE user_id=? ORDER BY id DESC", uid)
	return rows, err
}

// deviceName resume el navegador del registro en el nombre del dispositivo.
func deviceName(ua string) string {
	for _, d := range []struct{ match, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"},
		{"Macintosh", "Mac"}, {"Windows", "Windows"}, {"CrOS", "Chromebook"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, d.match) {
			return d.name
		}
	}
	return "Dispositivo"
}
