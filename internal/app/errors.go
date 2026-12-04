package app

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// HTTPError detiene una pantalla y muestra el mensaje con el código indicado.
type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string { return e.Message }

// UserError es un error de validación o de regla de negocio que se muestra a la persona.
// En un POST se guarda como mensaje y se vuelve a la pantalla anterior (o a Back).
type UserError struct {
	Message string
	Back    string // destino opcional; por defecto, la pantalla de origen
}

func (e *UserError) Error() string { return e.Message }

// Fail crea un UserError con el mensaje indicado.
func Fail(msg string) error { return &UserError{Message: msg} }

// FailTo crea un UserError que vuelve a back.
func FailTo(back, msg string) error { return &UserError{Message: msg, Back: back} }

func notFound(msg string) error  { return &HTTPError{Status: http.StatusNotFound, Message: msg} }
func forbidden(msg string) error { return &HTTPError{Status: http.StatusForbidden, Message: msg} }

// HandlerFunc es un manejador que puede devolver un error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// h adapta un HandlerFunc y resuelve sus errores.
func (s *Server) h(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			s.handleError(w, r, err)
		}
	}
}

func (s *Server) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var ue *UserError
	var he *HTTPError
	switch {
	case errors.As(err, &ue) && r.Method != http.MethodGet:
		s.fail(w, r, ue)
	case errors.As(err, &he):
		s.renderError(w, r, he)
	case errors.As(err, &ue):
		s.renderError(w, r, &HTTPError{Status: http.StatusBadRequest, Message: ue.Message})
	default:
		s.Log.Error("error atendiendo la solicitud", "method", r.Method, "path", r.URL.Path, "err", err)
		msg := "No se pudo abrir la pantalla."
		if r.Method != http.MethodGet {
			msg = "No se pudo completar la operación."
		}
		if r.Method != http.MethodGet {
			s.fail(w, r, &UserError{Message: msg})
			return
		}
		s.renderError(w, r, &HTTPError{Status: http.StatusInternalServerError, Message: msg})
	}
}

// fail guarda el mensaje de error y redirige a la pantalla de origen.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, ue *UserError) {
	if sess := sessionFrom(r); sess != nil {
		sess.SetError(ue.Message)
	}
	back := ue.Back
	if back == "" {
		back = sameOriginReferer(r)
	}
	redirect(w, r, back)
}

// sameOriginReferer devuelve la ruta de la pantalla de origen, o "/" si no es de este sitio.
func sameOriginReferer(r *http.Request) string {
	ref := r.Header.Get("Referer")
	if ref == "" {
		return "/"
	}
	u, err := url.Parse(ref)
	if err != nil || u.Host != r.Host || !strings.HasPrefix(u.Path, "/") {
		return "/"
	}
	if u.RawQuery != "" {
		return u.Path + "?" + u.RawQuery
	}
	return u.Path
}

// redirect envía 303 a una ruta local.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") {
		to = "/"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// Saved deja "Cambios guardados." y redirige.
func (s *Server) saved(w http.ResponseWriter, r *http.Request, to string) error {
	return s.done(w, r, "Cambios guardados.", to)
}

// done deja un mensaje de éxito y redirige.
func (s *Server) done(w http.ResponseWriter, r *http.Request, msg, to string) error {
	sessionFrom(r).SetFlash(msg)
	redirect(w, r, to)
	return nil
}
