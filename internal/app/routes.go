package app

import "net/http"

// routes registra todas las rutas. Cada dominio declara las suyas en su archivo.
func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.h(s.home))
	// Las fotos son visibles para cualquier visitante, como el catálogo del pedido de invitado.
	mux.HandleFunc("GET /fotos/{id}", s.servePhoto)
	s.routesPWA(mux)
	s.routesAuth(mux)
	s.routesPeople(mux)
	s.routesUsers(mux)
	s.routesSystem(mux)
	s.routesCatalog(mux)
	s.routesRounds(mux)
	s.routesGuests(mux)
	s.routesOperations(mux)
	s.routesNotify(mux)
}

// home: con una persona elegida o un administrador, el inicio; si no, la lista para elegir quién sos.
func (s *Server) home(w http.ResponseWriter, r *http.Request) error {
	if CurrentUser(r) == nil {
		return s.peoplePicker(w, r)
	}
	return s.homeUser(w, r)
}
