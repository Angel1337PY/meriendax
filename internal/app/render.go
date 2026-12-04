package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// Asuncion es la zona horaria del sistema (Paraguay, UTC-3 todo el año).
var Asuncion = func() *time.Location {
	loc, err := time.LoadLocation("America/Asuncion")
	if err != nil {
		return time.FixedZone("UTC-3", -3*3600)
	}
	return loc
}()

// View es el dato raíz de toda página. Las pantallas ponen lo suyo en Data.
type View struct {
	Title              string
	Screen             string // clave de navegación: home, history, collections, maintenance, users, system, login, guest…
	Nav                string // ítem del menú marcado; dentro de una recepción, Inicio o Historial
	User               *User
	CSRF               string
	Flash              string
	Error              string
	CanViewCollections bool
	Version            string
	Assets             string // versión de los archivos estáticos
	PushKey            string // clave pública para suscribirse a avisos
	Placed             int64  // comanda recién guardada o cobrada
	Undo               *PaymentUndo
	Path               string
	Data               any
}

type templates struct {
	pages map[string]*template.Template
}

func loadTemplates(fsys fs.FS) (*templates, error) {
	base, err := template.New("layout").Funcs(templateFuncs).ParseFS(fsys, "templates/layout.html", "templates/partials/*.html")
	if err != nil {
		return nil, err
	}
	files, err := fs.Glob(fsys, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	t := &templates{pages: map[string]*template.Template{}}
	for _, f := range files {
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}
		page, err := clone.ParseFS(fsys, f)
		if err != nil {
			return nil, err
		}
		t.pages[strings.TrimSuffix(path.Base(f), ".html")] = page
	}
	return t, nil
}

// Render muestra una pantalla completa (layout + pages/<page>.html) con estado 200.
func (s *Server) Render(w http.ResponseWriter, r *http.Request, page, title, screen string, data any) error {
	return s.RenderStatus(w, r, http.StatusOK, page, title, screen, data)
}

// RenderStatus muestra una pantalla completa con el estado HTTP indicado.
func (s *Server) RenderStatus(w http.ResponseWriter, r *http.Request, status int, page, title, screen string, data any) error {
	t, ok := s.pages.pages[page]
	if !ok {
		return fmt.Errorf("plantilla inexistente: %s", page)
	}
	v := s.view(r, title, screen, data)
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", v); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

func (s *Server) view(r *http.Request, title, screen string, data any) *View {
	v := &View{Title: title, Screen: screen, Nav: screen, User: CurrentUser(r), Version: s.Config.Version, Assets: s.assets, Path: r.URL.Path, Data: data}
	if n, ok := data.(interface{ NavSection() string }); ok {
		v.Nav = n.NavSection()
	}
	if v.User != nil {
		v.PushKey = s.PushKey()
	}
	if sess := sessionFrom(r); sess != nil {
		v.CSRF = sess.CSRF
		if sess.Placed != 0 {
			v.Placed, sess.Placed = sess.Placed, 0
			sess.Changed()
		}
		if sess.Undo != nil {
			v.Undo, sess.Undo = sess.Undo, nil
			sess.Changed()
		}
		if sess.Flash != "" || sess.FlashError != "" {
			v.Flash, v.Error = sess.Flash, sess.FlashError
			sess.Flash, sess.FlashError = "", ""
			sess.Changed()
		}
	}
	if v.User != nil {
		v.CanViewCollections = true // todo el equipo consulta las cobranzas; cobra quien organiza
	}
	return v
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, e *HTTPError) {
	if sess := sessionFrom(r); sess != nil && e.Message != "" {
		sess.FlashError = e.Message
	}
	if err := s.RenderStatus(w, r, e.Status, "message", "MeriendaX", "", nil); err != nil {
		s.Log.Error("no se pudo mostrar el mensaje de error", "err", err)
		http.Error(w, e.Message, e.Status)
	}
}

// Money da formato de guaraníes: G. 12.500
func Money(v any) string {
	n := toInt64(v)
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "G. -" + b.String()
	}
	return "G. " + b.String()
}

// FormatDateTime convierte "2026-11-27 12:00:00" en "27/11/2026 12:00:00"; vacío o inválido da "—".
func FormatDateTime(v any) string {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case *string:
		if t != nil {
			s = *t
		}
	case sql.NullString:
		s = t.String
	}
	d, err := time.ParseInLocation("2006-01-02 15:04:05", s, Asuncion)
	if err != nil {
		return "—"
	}
	return d.Format("02/01/2006 15:04")
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case int:
		return int64(t)
	case int64:
		return t
	case int32:
		return int64(t)
	case float64:
		return int64(t)
	case *int64:
		if t != nil {
			return *t
		}
	case sql.NullInt64:
		return t.Int64
	}
	return 0
}

var templateFuncs = template.FuncMap{
	"money":    Money,
	"amount":   func(v any) string { return strings.TrimPrefix(Money(v), "G. ") },
	"datetime": FormatDateTime,
	"now":      func() string { return time.Now().In(Asuncion).Format("02/01/2006 15:04") },
	"add":      func(a, b any) int64 { return toInt64(a) + toInt64(b) },
	"sub":      func(a, b any) int64 { return toInt64(a) - toInt64(b) },
	"json": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	},
	"plural": func(n any, one, many string) string {
		if toInt64(n) == 1 {
			return one
		}
		return many
	},
	"abs": func(a any) int64 {
		if n := toInt64(a); n < 0 {
			return -n
		}
		return toInt64(a)
	},
	"mul": func(a, b any) int64 { return toInt64(a) * toInt64(b) },
	"int": toInt64,
	"deref": func(v any) any {
		switch t := v.(type) {
		case *int64:
			if t == nil {
				return int64(0)
			}
			return *t
		case *string:
			if t == nil {
				return ""
			}
			return *t
		}
		return v
	},
	// dict arma un mapa para pasar varios valores a una plantilla parcial.
	"dict": func(kv ...any) (map[string]any, error) {
		if len(kv)%2 != 0 {
			return nil, fmt.Errorf("dict necesita pares clave/valor")
		}
		m := make(map[string]any, len(kv)/2)
		for i := 0; i < len(kv); i += 2 {
			k, ok := kv[i].(string)
			if !ok {
				return nil, fmt.Errorf("clave de dict inválida")
			}
			m[k] = kv[i+1]
		}
		return m, nil
	},
}
