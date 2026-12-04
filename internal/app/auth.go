package app

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"meriendax/internal/db"
)

// Hash de relleno para que una cuenta inexistente tarde lo mismo que una contraseña incorrecta.
const dummyHash = "$2y$12$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2uheWG/igi."

func (s *Server) routesAuth(mux *http.ServeMux) {
	mux.HandleFunc("GET /ingresar", s.h(s.loginPage))
	mux.HandleFunc("POST /ingresar", s.h(s.login))
	mux.HandleFunc("POST /salir", s.h(s.logout))
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) error {
	if CurrentUser(r) != nil {
		redirect(w, r, "/")
		return nil
	}
	return s.Render(w, r, "auth", "Ingresar", "login", nil)
}

// HashPassword genera el hash bcrypt de una contraseña.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// PasswordProblem devuelve el motivo por el que una contraseña nueva no sirve, o "":
// al menos 8 caracteres y hasta 72 bytes (límite de bcrypt).
func PasswordProblem(p string) string {
	switch {
	case utf8.RuneCountInString(p) < 8:
		return "La nueva contraseña debe tener al menos 8 caracteres."
	case len(p) > 72:
		return "La nueva contraseña es demasiado larga."
	case !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl):
		return "La nueva contraseña tiene caracteres no válidos."
	}
	return ""
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	name, err := FormText(r, "name", 80, true)
	if err != nil {
		return err
	}
	password := r.PostForm.Get("password")
	buckets := loginBuckets(name, ClientIP(r))
	if err := s.checkLoginLimit(r.Context(), w, buckets); err != nil {
		return err
	}
	var found struct {
		ID             int64   `db:"id"`
		PasswordHash   string  `db:"password_hash"`
		AuthToken      *string `db:"auth_token"`
		ApprovalStatus string  `db:"approval_status"`
		IsAdmin        bool    `db:"is_admin"`
		MustChange     bool    `db:"must_change_password"`
	}
	err = s.DB.GetContext(r.Context(), &found, "SELECT id,password_hash,auth_token,approval_status,is_admin,must_change_password FROM users WHERE name=?", name)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	hash := found.PasswordHash
	if hash == "" {
		hash = dummyHash
	}
	valid := len(password) <= 72 && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	if found.ID == 0 || !valid {
		if err := s.recordFailedLogin(r.Context(), buckets); err != nil {
			return err
		}
		if err := s.checkLoginLimit(r.Context(), w, buckets); err != nil {
			return err
		}
		return Fail("Nombre o contraseña incorrectos.")
	}
	if found.ApprovalStatus != "approved" {
		return Fail("Tu cuenta está pendiente de aprobación por un administrador.")
	}
	// Una cuenta válida no borra el contador compartido de la IP.
	if _, err := s.DB.ExecContext(r.Context(), "DELETE FROM login_attempts WHERE bucket=?", buckets[0].key); err != nil {
		return err
	}
	token := ""
	if found.AuthToken != nil {
		token = *found.AuthToken
	}
	return s.startUserSession(w, r, found.ID, token, found.IsAdmin, found.MustChange)
}

// startUserSession abre la sesión de la cuenta (con contraseña o con huella) y la lleva al
// inicio, o a cambiar la contraseña inicial si todavía no lo hizo.
func (s *Server) startUserSession(w http.ResponseWriter, r *http.Request, id int64, token string, isAdmin, mustChange bool) error {
	if token == "" {
		token = randomHex(32)
		if _, err := s.DB.ExecContext(r.Context(), "UPDATE users SET auth_token=? WHERE id=?", token, id); err != nil {
			return err
		}
	}
	s.RegenerateSession(w, r)
	sess := sessionFrom(r)
	sess.UID, sess.AuthToken = id, token
	// Las personas quedan conectadas más tiempo que los administradores.
	sess.Long = !isAdmin
	s.setSessionCookie(w, r, sess.token, sess.idle())
	if mustChange {
		redirect(w, r, "/cuenta/contrasena")
		return nil
	}
	redirect(w, r, "/")
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	s.DestroySession(w, r)
	redirect(w, r, "/ingresar")
	return nil
}

type loginBucket struct {
	key       string
	threshold int64
}

// loginBuckets: límite por cuenta (5 intentos) y por IP de conexión (20 intentos).
func loginBuckets(name, ip string) []loginBucket {
	if ip == "" {
		ip = "unknown"
	}
	return []loginBucket{
		{"account:" + sha256Hex(strings.ToLower(name)), 5},
		{"ip:" + sha256Hex(ip), 20},
	}
}

func (s *Server) checkLoginLimit(ctx context.Context, w http.ResponseWriter, buckets []loginBucket) error {
	now := time.Now().Unix()
	var wait int64
	for _, b := range buckets {
		var until int64
		err := s.DB.GetContext(ctx, &until, "SELECT blocked_until FROM login_attempts WHERE bucket=?", b.key)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		wait = max(wait, until-now)
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
		return Fail("Demasiados intentos de acceso. Volvé a intentar en " + strconv.FormatInt(wait, 10) + " segundos.")
	}
	return nil
}

func (s *Server) recordFailedLogin(ctx context.Context, buckets []loginBucket) error {
	return db.WithTx(ctx, s.DB, func(tx *sqlx.Tx) error {
		now := time.Now().Unix()
		if _, err := tx.ExecContext(ctx, "DELETE FROM login_attempts WHERE last_attempt<?", now-86400); err != nil {
			return err
		}
		for _, b := range buckets {
			var old struct {
				Failures    int64 `db:"failures"`
				LastAttempt int64 `db:"last_attempt"`
			}
			err := tx.GetContext(ctx, &old, "SELECT failures,last_attempt FROM login_attempts WHERE bucket=?", b.key)
			if err != nil && !db.IsNoRows(err) {
				return err
			}
			count := int64(1)
			if err == nil && old.LastAttempt >= now-3600 {
				count = old.Failures + 1
			}
			var delay int64
			if count >= b.threshold {
				delay = min(900, 15*(int64(1)<<min(6, count-b.threshold)))
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO login_attempts(bucket,failures,last_attempt,blocked_until) VALUES(?,?,?,?)
				ON CONFLICT(bucket) DO UPDATE SET failures=excluded.failures,last_attempt=excluded.last_attempt,blocked_until=excluded.blocked_until`,
				b.key, count, now, now+delay); err != nil {
				return err
			}
		}
		return nil
	})
}
