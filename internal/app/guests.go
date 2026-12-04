package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// routesGuests: pedidos de invitados anteriores (importados de la versión PHP), que un administrador puede corregir o vincular a una persona del equipo.
func (s *Server) routesGuests(mux *http.ServeMux) {
	mux.HandleFunc("GET /recepciones/{id}/invitados/{oid}", s.RequireUser(s.guestEditPage))
	mux.HandleFunc("POST /recepciones/{id}/invitados/{oid}", s.RequireUser(s.guestEditSave))
	mux.HandleFunc("GET /recepciones/{id}/invitados/{oid}/revisar", s.RequireUser(s.guestReviewPage))
	mux.HandleFunc("POST /recepciones/{id}/invitados/{oid}/revisar", s.RequireUser(s.guestReview))
}

const guestsSearchLabel = "Buscar por nombre de artículo"

// guestsAsFail convierte un error de pantalla en un mensaje para la acción (vuelve a back o al origen).
func guestsAsFail(err error, back string) error {
	var he *HTTPError
	if errors.As(err, &he) {
		return FailTo(back, he.Message)
	}
	return err
}

// ---------- Guardado de artículos ----------

// guestsSaveItems guarda las cantidades del formulario en un pedido de invitado existente.
func (s *Server) guestsSaveItems(_ context.Context, tx *sqlx.Tx, r *http.Request, round *Round, existing *Order) error {
	return SaveOrderSelection(r, tx, round, existing, nil)
}

// ---------- Pedido sin sesión, para quien recepciona o un administrador ----------

// guestStaffOrder valida el permiso sobre la ronda y devuelve el pedido sin sesión indicado.
func (s *Server) guestStaffOrder(ctx context.Context, q sqlx.QueryerContext, u *User, roundID, orderID int64) (*Round, *Order, error) {
	round, err := s.RoundByID(ctx, q, roundID)
	if err != nil {
		return nil, nil, err
	}
	if !CanEditTeamOrders(u, round) {
		return nil, nil, forbidden("Solo el organizador o un administrador puede revisar este pedido.")
	}
	if round.Status == "cancelled" {
		return nil, nil, &HTTPError{Status: http.StatusConflict, Message: "La recepción está cancelada."}
	}
	var o Order
	err = sqlx.GetContext(ctx, q, &o, "SELECT * FROM orders WHERE id=? AND round_id=? AND guest_token_hash IS NOT NULL", orderID, roundID)
	if db.IsNoRows(err) {
		return nil, nil, notFound("No se encontró ese pedido sin sesión.")
	}
	if err != nil {
		return nil, nil, err
	}
	return round, &o, nil
}

// guestsPathIDs lee {id} (recepción) y {oid} (pedido) de la ruta.
func guestsPathIDs(r *http.Request) (int64, int64, error) {
	roundID, err := PathID(r, "id")
	if err != nil {
		return 0, 0, err
	}
	orderID, err := PathID(r, "oid")
	return roundID, orderID, err
}

type guestEditData struct {
	*OrderContext
	EditOrder *Order
	EditName  string
	Editor    *EditorData
}

func (s *Server) guestEditPage(w http.ResponseWriter, r *http.Request) error {
	oc, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	orderID, err := PathID(r, "oid")
	if err != nil {
		return err
	}
	round, order, err := s.guestStaffOrder(r.Context(), s.DB, CurrentUser(r), oc.Round.ID, orderID)
	if err != nil {
		return err
	}
	if round.Status != "open" || order.Status != "active" {
		return &HTTPError{Status: http.StatusConflict, Message: "El pedido ya no admite cambios."}
	}
	d := &guestEditData{OrderContext: oc, EditOrder: order, EditName: order.GuestName}
	if d.Editor, err = s.LoadEditorData(r, round, order.ID); err != nil {
		return err
	}
	d.Editor.Search.Label = guestsSearchLabel
	return s.Render(w, r, "guest-edit", "Modificar pedido", "guest-edit", d)
}

func (s *Server) guestEditSave(w http.ResponseWriter, r *http.Request) error {
	roundID, orderID, err := guestsPathIDs(r)
	if err != nil {
		return err
	}
	back := "/recepciones/" + strconv.FormatInt(roundID, 10)
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		round, order, err := s.guestStaffOrder(r.Context(), tx, CurrentUser(r), roundID, orderID)
		if err != nil {
			return err
		}
		if order.Status != "active" {
			return FailTo(back, "El pedido individual está cancelado.")
		}
		if round.Status != "open" {
			return FailTo(back, "La recepción ya no admite cambios.")
		}
		return s.guestsSaveItems(r.Context(), tx, r, round, order)
	})
	if err != nil {
		return guestsAsFail(err, back)
	}
	return s.saved(w, r, back)
}

// ---------- Revisión del vínculo con una cuenta ----------

type guestReviewEntry struct {
	CreatedAt    string `db:"created_at"`
	Reviewer     string `db:"reviewer"`
	AssignedName string `db:"assigned_name"`
}

type guestPerson struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

type guestReviewData struct {
	*OrderContext
	GuestOrder    *Order
	SuggestedName string
	LinkedName    string
	Items         []OrderItem
	Total         int64
	ApproveUserID int64
	Search        Search
	People        []guestPerson
	Pager         Pager
	History       []guestReviewEntry
}

func (s *Server) guestReviewPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	oc, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	orderID, err := PathID(r, "oid")
	if err != nil {
		return err
	}
	_, order, err := s.guestStaffOrder(ctx, s.DB, CurrentUser(r), oc.Round.ID, orderID)
	if err != nil {
		return err
	}
	d := &guestReviewData{OrderContext: oc, GuestOrder: order, Search: NewSearch(r, "Buscar persona")}
	userName := func(id *int64) (string, error) {
		if id == nil {
			return "", nil
		}
		var name string
		err := s.DB.GetContext(ctx, &name, "SELECT name FROM users WHERE id=?", *id)
		if db.IsNoRows(err) {
			return "", nil
		}
		return name, err
	}
	if d.SuggestedName, err = userName(order.GuestSuggestedUserID); err != nil {
		return err
	}
	if d.LinkedName, err = userName(order.UserID); err != nil {
		return err
	}
	switch {
	case order.UserID != nil:
		d.ApproveUserID = *order.UserID
	case order.GuestSuggestedUserID != nil:
		d.ApproveUserID = *order.GuestSuggestedUserID
	default:
		// Sin sugerencia por dispositivo: si el nombre escrito coincide con una sola persona, se propone esa.
		var matches []guestPerson
		if order.GuestName != "" {
			if err := s.DB.SelectContext(ctx, &matches, "SELECT id,name FROM users WHERE approval_status='approved' AND (search_contains(name,?)=1 OR search_contains(?,name)=1) LIMIT 2", order.GuestName, order.GuestName); err != nil {
				return err
			}
		}
		if len(matches) == 1 {
			d.ApproveUserID, d.SuggestedName = matches[0].ID, matches[0].Name
		}
	}
	if err := s.DB.SelectContext(ctx, &d.Items, "SELECT * FROM order_items WHERE order_id=? ORDER BY id", order.ID); err != nil {
		return err
	}
	for _, it := range d.Items {
		d.Total += it.Quantity * it.UnitPrice
	}
	q := "SELECT id,name FROM users WHERE approval_status='approved'"
	var args []any
	if d.Search.Q != "" {
		q += " AND search_contains(name,?)=1"
		args = append(args, d.Search.Q)
	}
	if d.Pager, err = s.Paginate(r, &d.People, q+" ORDER BY sort_key(name),id", args, 15, "p"); err != nil {
		return err
	}
	err = s.DB.SelectContext(ctx, &d.History, `SELECT h.created_at,u.name reviewer,COALESCE(n.name,'') assigned_name FROM guest_link_reviews h
		JOIN users u ON u.id=h.reviewed_by LEFT JOIN users n ON n.id=h.new_user_id WHERE h.order_id=? ORDER BY h.id DESC LIMIT 10`, order.ID)
	if err != nil {
		return err
	}
	return s.Render(w, r, "guest-review", "¿De quién es este pedido?", "guest-review", d)
}

func (s *Server) guestReview(w http.ResponseWriter, r *http.Request) error {
	roundID, orderID, err := guestsPathIDs(r)
	if err != nil {
		return err
	}
	back := "/recepciones/" + strconv.FormatInt(roundID, 10)
	u := CurrentUser(r)
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		ctx := r.Context()
		round, order, err := s.guestStaffOrder(ctx, tx, u, roundID, orderID)
		if err != nil {
			return err
		}
		if order.Status != "active" {
			return FailTo(back, "El pedido individual está cancelado.")
		}
		target, err := FormInt(r, "linked_user_id", 0, 1000000000)
		if err != nil {
			return err
		}
		var newUser any
		if target > 0 {
			newUser = target
			var found int64
			err := tx.GetContext(ctx, &found, "SELECT id FROM users WHERE id=? AND approval_status='approved'", target)
			if db.IsNoRows(err) {
				return Fail("Elegí una cuenta aprobada.")
			}
			if err != nil {
				return err
			}
			err = tx.GetContext(ctx, &found, "SELECT id FROM orders WHERE round_id=? AND user_id=? AND status='active' AND id<>?", round.ID, target, order.ID)
			if err == nil {
				return Fail("Esa persona ya tiene un pedido activo en esta recepción. Elegí otra persona o dejá el pedido sin asignar.")
			}
			if !db.IsNoRows(err) {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO guest_link_reviews(order_id,old_user_id,new_user_id,reviewed_by) VALUES(?,?,?,?)", order.ID, order.UserID, newUser, u.ID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE orders SET user_id=?,guest_link_status='approved',guest_reviewed_by=?,guest_reviewed_at=datetime('now','-3 hours') WHERE id=?", newUser, u.ID, order.ID)
		return err
	})
	if err != nil {
		return guestsAsFail(err, back)
	}
	return s.saved(w, r, back)
}
