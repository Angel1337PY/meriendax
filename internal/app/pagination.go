package app

import (
	"net/http"
	"net/url"
	"strconv"
)

// Pager describe una página de resultados y los enlaces Anterior/Siguiente.
type Pager struct {
	Total   int
	Pages   int
	Number  int
	Size    int
	Key     string
	PrevURL string
	NextURL string
}

// Paginate cuenta los resultados de query, carga la página pedida (parámetro key) en dest y arma los enlaces.
// query no debe tener LIMIT; el orden lo define quien llama.
func (s *Server) Paginate(r *http.Request, dest any, query string, args []any, size int, key string) (Pager, error) {
	if key == "" {
		key = "p"
	}
	var total int
	if err := s.DB.GetContext(r.Context(), &total, "SELECT COUNT(*) FROM ("+query+") counted_rows", args...); err != nil {
		return Pager{}, err
	}
	pages := max(1, (total+size-1)/size)
	number := min(max(1, int(QueryID(r, key, 1))), pages)
	limited := query + " LIMIT " + strconv.Itoa(size) + " OFFSET " + strconv.Itoa((number-1)*size)
	if err := s.DB.SelectContext(r.Context(), dest, limited, args...); err != nil {
		return Pager{}, err
	}
	p := Pager{Total: total, Pages: pages, Number: number, Size: size, Key: key}
	if number > 1 {
		p.PrevURL = PageURL(r, map[string]string{key: strconv.Itoa(number - 1)})
	}
	if number < pages {
		p.NextURL = PageURL(r, map[string]string{key: strconv.Itoa(number + 1)})
	}
	return p, nil
}

// PageURL devuelve la ruta actual con los parámetros GET cambiados. Un valor vacío quita el parámetro.
func PageURL(r *http.Request, changes map[string]string) string {
	q := url.Values{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 && v[0] != "" {
			q.Set(k, v[0])
		}
	}
	for k, v := range changes {
		if v == "" {
			q.Del(k)
		} else {
			q.Set(k, v)
		}
	}
	if len(q) == 0 {
		return r.URL.Path
	}
	return r.URL.Path + "?" + q.Encode()
}

// Search es el buscador de una pantalla (parcial "search").
type Search struct {
	Q        string
	Label    string
	Action   string            // ruta del formulario GET
	Hidden   map[string]string // filtros que se conservan al buscar
	ClearURL string
}

// NewSearch arma el buscador de la pantalla actual conservando los parámetros keep.
func NewSearch(r *http.Request, label string, keep ...string) Search {
	if label == "" {
		label = "Buscar por nombre"
	}
	s := Search{Q: QueryText(r, "q"), Label: label, Action: r.URL.Path, Hidden: map[string]string{}}
	for _, k := range keep {
		if v := QueryText(r, k); v != "" {
			s.Hidden[k] = v
		}
	}
	clear := map[string]string{"q": ""}
	for k := range r.URL.Query() {
		if k == "p" || len(k) > 2 && k[len(k)-2:] == "_p" {
			clear[k] = ""
		}
	}
	s.ClearURL = PageURL(r, clear)
	return s
}
