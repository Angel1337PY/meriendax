package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
)

// Tamaño máximo de un cuerpo POST: foto de 3 MB más los campos del formulario.
const maxBodyBytes = 4 << 20

const csp = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		h.Set("Referrer-Policy", "same-origin")
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				s.Log.Error("pánico atendiendo la solicitud", "path", r.URL.Path, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				http.Error(w, "Error interno", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withUser carga la cuenta de la sesión si sigue aprobada y su token coincide.
func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := sessionFrom(r)
		if sess == nil || sess.UID == 0 {
			next.ServeHTTP(w, r)
			return
		}
		var u User
		err := s.DB.GetContext(r.Context(), &u, "SELECT id,name,is_admin,COALESCE(auth_token,'') auth_token,must_change_password FROM users WHERE id=? AND approval_status='approved'", sess.UID)
		if err != nil || !equalTokens(u.AuthToken, sess.AuthToken) {
			sess.UID, sess.AuthToken = 0, ""
			sess.Changed()
			next.ServeHTTP(w, r)
			return
		}
		// Con la contraseña inicial, lo único disponible es cambiarla (o salir).
		if u.MustChange && !mustChangeAllowed(r.URL.Path) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				redirect(w, r, "/cuenta/contrasena")
			} else {
				s.fail(w, r, &UserError{Message: "Cambiá tu contraseña para continuar.", Back: "/cuenta/contrasena"})
			}
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyUser, &u)))
	})
}

// csrfCheck limita el cuerpo y exige el token CSRF en toda solicitud que modifica datos.
func (s *Server) csrfCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		// La importación de una copia completa se lee en partes en su manejador, que revisa el token.
		if r.URL.Path == importPath && r.Method == http.MethodPost && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, importMaxBytes+1<<20)
			next.ServeHTTP(w, r)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		var err error
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			err = r.ParseMultipartForm(maxBodyBytes)
		} else {
			err = r.ParseForm()
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			msg := "Dato inválido."
			if errors.As(err, &tooLarge) {
				msg = "La foto debe pesar como máximo 3 MB."
				if r.URL.Path == catalogImportPath {
					msg = "La planilla debe pesar como máximo 4 MB."
				}
			}
			s.fail(w, r, &UserError{Message: msg})
			return
		}
		token := r.PostForm.Get("csrf")
		if token == "" {
			token = r.Header.Get("X-CSRF-Token")
		}
		sess := sessionFrom(r)
		if sess == nil || !equalTokens(sess.CSRF, token) {
			s.fail(w, r, &UserError{Message: "La sesión del formulario venció. Recargá la página."})
			return
		}
		next.ServeHTTP(w, r)
	})
}
