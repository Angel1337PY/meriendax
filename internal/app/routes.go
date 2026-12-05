package app

import "net/http"

// routes registra todas las rutas. Cada dominio declara las suyas en su archivo.
func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.h(s.home))
	// Las fotos son visibles para cualquier visitante, como el catálogo del pedido de invitado.
	mux.HandleFunc("GET /fotos/{id}", s.servePhoto)
	s.routesPWA(mux)
	s.routesAuth(mux)
	s.routesAccount(mux)
	s.routesPasskeys(mux)
	s.routesData(mux)
	s.routesUsers(mux)
	s.routesSystem(mux)
	s.routesCatalog(mux)
	s.routesCatalogCSV(mux)
	s.routesRounds(mux)
	s.routesGuests(mux)
	s.routesOperations(mux)
	s.routesNotify(mux)
	s.routesMunecos(mux)
}

// home: con la sesión iniciada, el inicio; si no, la pantalla de ingreso.
func (s *Server) home(w http.ResponseWriter, r *http.Request) error {
	if CurrentUser(r) == nil {
		redirect(w, r, "/ingresar")
		return nil
	}
	return s.homeUser(w, r)
}
