package app

import (
	"net/http"
	"time"
)

// Muñecos: cada persona del equipo tiene uno que camina al pie de la pantalla y engorda
// según la cantidad de pedidos que hizo en el mes. El conteo vuelve a cero cada mes.

const munecosPath = "/equipo/munecos"

func (s *Server) routesMunecos(mux *http.ServeMux) {
	mux.HandleFunc("GET "+munecosPath, s.RequireUser(s.munecos))
}

// MunecoPerson es una persona del equipo con sus pedidos del mes.
type MunecoPerson struct {
	ID     int64  `json:"id" db:"id"`
	Name   string `json:"name" db:"name"`
	Orders int64  `json:"orders" db:"orders"`
}

type munecosData struct {
	Me     int64          `json:"me"`
	People []MunecoPerson `json:"people"`
}

// MonthOrders cuenta los pedidos vigentes de cada persona en recepciones no canceladas del mes.
func (s *Server) MonthOrders(r *http.Request, now time.Time) ([]MunecoPerson, error) {
	month := now.In(Asuncion).Format("2006-01")
	var people []MunecoPerson
	err := s.DB.SelectContext(r.Context(), &people, `SELECT u.id,u.name,
		(SELECT COUNT(*) FROM orders o JOIN rounds r ON r.id=o.round_id
			WHERE o.user_id=u.id AND o.status='active' AND r.status<>'cancelled' AND substr(r.created_at,1,7)=?) orders
		FROM users u WHERE u.approval_status='approved' ORDER BY sort_key(u.name)`, month)
	return people, err
}

func (s *Server) munecos(w http.ResponseWriter, r *http.Request) error {
	people, err := s.MonthOrders(r, time.Now())
	if err != nil {
		return err
	}
	if people == nil {
		people = []MunecoPerson{}
	}
	return writeJSON(w, munecosData{Me: CurrentUser(r).ID, People: people})
}
