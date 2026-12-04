package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"meriendax/internal/db"
)

// Las personas del equipo no tienen contraseña: eligen su nombre de la lista y el dispositivo lo recuerda.
// Solo los administradores ingresan con contraseña.

// NoPassword es el hash guardado para las personas del equipo, que no ingresan con contraseña.
const NoPassword = "!"

const (
	personCookie = "meriendax_persona"
	// noPassword marca una cuenta sin contraseña: ningún hash bcrypt coincide con este valor.
	noPassword = NoPassword
)

func (s *Server) routesPeople(mux *http.ServeMux) {
	mux.HandleFunc("POST /yo", s.h(s.choosePerson))
	mux.HandleFunc("POST /yo/salir", s.h(s.forgetPerson))
}

// personFromCookie devuelve la persona recordada en este dispositivo, si sigue en el equipo.
func (s *Server) personFromCookie(r *http.Request) *User {
	c, err := r.Cookie(personCookie)
	if err != nil {
		return nil
	}
	id, err := strconv.ParseInt(c.Value, 10, 64)
	if err != nil || id < 1 {
		return nil
	}
	var u User
	if s.DB.GetContext(r.Context(), &u, "SELECT id,name,is_admin FROM users WHERE id=? AND is_admin=0 AND approval_status='approved'", id) != nil {
		return nil
	}
	u.IsPerson = true
	return &u
}

func setPersonCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: personCookie, Value: value, Path: "/", HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: time.Now().Add(time.Duration(maxAge) * time.Second),
	})
}

// personRow es una persona del equipo en la lista para elegir.
type personRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

// peoplePicker muestra "¿Quién sos?" con la lista del equipo.
func (s *Server) peoplePicker(w http.ResponseWriter, r *http.Request) error {
	data := struct {
		Search Search
		People []personRow
		Pager  Pager
		Active *Round
	}{Search: NewSearch(r, "Buscar tu nombre")}
	q := "SELECT id,name FROM users WHERE is_admin=0 AND approval_status='approved'"
	var args []any
	if data.Search.Q != "" {
		q += " AND search_contains(name,?)=1"
		args = append(args, data.Search.Q)
	}
	var err error
	if data.Pager, err = s.Paginate(r, &data.People, q+" ORDER BY sort_key(name),id", args, 60, "p"); err != nil {
		return err
	}
	if data.Active, err = s.activeRound(r); err != nil {
		return err
	}
	return s.Render(w, r, "people", "¿Quién sos?", "people", data)
}

func (s *Server) choosePerson(w http.ResponseWriter, r *http.Request) error {
	id, err := FormInt(r, "person_id", 1, 1<<53)
	if err != nil {
		return Fail("Elegí tu nombre de la lista.")
	}
	var found int64
	err = s.DB.GetContext(r.Context(), &found, "SELECT id FROM users WHERE id=? AND is_admin=0 AND approval_status='approved'", id)
	if err != nil {
		if db.IsNoRows(err) {
			return Fail("Esa persona ya no está en el equipo.")
		}
		return err
	}
	setPersonCookie(w, r, strconv.FormatInt(found, 10), 400*24*3600)
	redirect(w, r, "/")
	return nil
}

func (s *Server) forgetPerson(w http.ResponseWriter, r *http.Request) error {
	setPersonCookie(w, r, "", -1)
	redirect(w, r, "/")
	return nil
}

// validPersonName revisa un nombre para la lista del equipo.
func validPersonName(name string) bool {
	return name != "" && len(name) <= 80 && utf8.ValidString(name) &&
		!strings.ContainsFunc(name, func(c rune) bool { return c < 0x20 || c == 0x7f })
}
