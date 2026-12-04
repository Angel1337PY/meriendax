package app

import (
	"net/http"

	"meriendax/internal/db"
)

// routesRounds: recepciones, pedidos y pagos.
// organizeForbidden: solo los administradores abren recepciones.
const organizeForbidden = "Solo los administradores organizan la recepción de pedidos."

func (s *Server) routesRounds(mux *http.ServeMux) {
	mux.HandleFunc("GET /historial", s.RequireUser(s.historyPage))
	mux.HandleFunc("GET /recepciones/nueva", s.RequireAdmin(organizeForbidden, s.organizePage))
	mux.HandleFunc("POST /recepciones", s.RequireAdmin(organizeForbidden, s.startRound))
	mux.HandleFunc("GET /recepciones/{id}", s.RequireUser(s.orderPage))
	mux.HandleFunc("POST /recepciones/{id}/cerrar", s.RequireUser(s.finishRound("close")))
	mux.HandleFunc("POST /recepciones/{id}/cancelar", s.RequireUser(s.finishRound("cancel")))
	mux.HandleFunc("GET /recepciones/{id}/personas/{uid}", s.RequireUser(s.editPage))
	mux.HandleFunc("POST /recepciones/{id}/personas/{uid}", s.RequireUser(s.saveOrder))
	mux.HandleFunc("GET /recepciones/{id}/agregar", s.RequireUser(s.addPersonPage))
	mux.HandleFunc("POST /recepciones/{id}/pedidos/{oid}/cancelar", s.RequireUser(s.cancelOrder))
	mux.HandleFunc("POST /recepciones/{id}/pedidos/{oid}/pago", s.RequireUser(s.recordPayment))
}

// activeRound devuelve la recepción abierta (con su organizador) o nil.
func (s *Server) activeRound(r *http.Request) (*Round, error) {
	var round Round
	err := s.DB.GetContext(r.Context(), &round, "SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.status='open'")
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &round, nil
}

// roundClosedMessage explica por qué una recepción ya no admite cambios.
func roundClosedMessage(round *Round) string {
	if round.Status == "cancelled" {
		return "El pedido ya no admite cambios: la recepción está cancelada."
	}
	return "El pedido ya no admite cambios: la recepción está cerrada."
}

// ---------- Inicio ----------

func (s *Server) homeUser(w http.ResponseWriter, r *http.Request) error {
	active, err := s.activeRound(r)
	if err != nil {
		return err
	}
	var skip int64
	if active != nil {
		skip = active.ID
	}
	pending, err := s.LoadPending(r, 5, true, skip)
	if err != nil {
		return err
	}
	data := struct {
		Active      *Round
		Pending     *PendingData
		Manages     bool           // administra o recepciona la recepción activa
		Orders      int64          // pedidos vigentes de la recepción activa
		Round       BillingTotals  // importes de la recepción activa
		Collections *BillingTotals // saldos de otras recepciones
		Mine        []OrderItem    // mi pedido en la recepción activa
		MineTotal   int64
		MinePaid    int64
	}{Active: active, Pending: pending}
	u := CurrentUser(r)
	if active != nil {
		var mineID int64
		err := s.DB.QueryRowContext(r.Context(), "SELECT id,paid_amount FROM orders WHERE round_id=? AND user_id=? AND status='active'", active.ID, u.ID).Scan(&mineID, &data.MinePaid)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if mineID != 0 {
			items, err := s.LoadItems(r.Context(), []int64{mineID})
			if err != nil {
				return err
			}
			data.Mine = items[mineID]
			for _, it := range data.Mine {
				data.MineTotal += it.Quantity * it.UnitPrice
			}
		}
	}
	if active != nil && CanEditTeamOrders(u, active) {
		data.Manages = true
		if err := s.DB.GetContext(r.Context(), &data.Orders, "SELECT COUNT(*) FROM orders WHERE round_id=? AND status='active'", active.ID); err != nil {
			return err
		}
		if data.Round, err = s.LoadBillingTotals(r.Context(), "all", 0, active.ID); err != nil {
			return err
		}
	}
	if s.canViewCollections(r, u) {
		scope := "collector"
		if u.IsAdmin {
			scope = "all"
		}
		t, err := s.LoadBillingTotals(r.Context(), scope, u.ID, 0)
		if err != nil {
			return err
		}
		if data.Manages {
			// La recepción activa ya muestra sus importes.
			t.Pending -= data.Round.Pending
			t.Refund -= data.Round.Refund
			t.Open -= data.Round.Open
		}
		if t.Pending > 0 || t.Refund > 0 {
			data.Collections = &t
		}
	}
	return s.Render(w, r, "home", "Inicio", "home", data)
}

// ---------- Organizar ----------

func (s *Server) organizePage(w http.ResponseWriter, r *http.Request) error {
	active, err := s.activeRound(r)
	if err != nil {
		return err
	}
	data := struct {
		Active *Round
		Venues []Venue
	}{Active: active}
	if err := s.DB.SelectContext(r.Context(), &data.Venues, "SELECT v.* FROM venues v WHERE active=1 AND EXISTS(SELECT 1 FROM products p WHERE p.venue_id=v.id AND p.active=1) ORDER BY name,id"); err != nil {
		return err
	}
	return s.Render(w, r, "organize", "Organizar recepción", "organize", data)
}

// ---------- Historial ----------

type historyRound struct {
	Round
	Orders int64 `db:"order_count"`
	Total  int64 `db:"order_total"`
}

func (h historyRound) StatusLabel() string { return RoundStatusLabels[h.Status] }

func (s *Server) historyPage(w http.ResponseWriter, r *http.Request) error {
	data := struct {
		Q        string
		Status   string
		Statuses []struct{ Value, Label string }
		Rounds   []historyRound
		Pager    Pager
	}{Q: QueryText(r, "q"), Status: QueryText(r, "status")}
	for _, v := range []string{"open", "closed", "cancelled"} {
		data.Statuses = append(data.Statuses, struct{ Value, Label string }{v, RoundStatusLabels[v]})
	}
	q := "SELECT r.*,u.name collector_name," +
		"(SELECT COUNT(*) FROM orders o WHERE o.round_id=r.id AND o.status='active') order_count," +
		"(SELECT COALESCE(SUM(i.quantity*i.unit_price),0) FROM orders o JOIN order_items i ON i.order_id=o.id WHERE o.round_id=r.id AND o.status='active') order_total" +
		" FROM rounds r JOIN users u ON u.id=r.collector_id WHERE 1=1"
	var args []any
	if data.Q != "" {
		q += " AND (search_contains(r.venue_name,?)=1 OR search_contains(u.name,?)=1)"
		args = append(args, data.Q, data.Q)
	}
	if _, ok := RoundStatusLabels[data.Status]; ok {
		q += " AND r.status=?"
		args = append(args, data.Status)
	}
	var err error
	if data.Pager, err = s.Paginate(r, &data.Rounds, q+" ORDER BY r.id DESC", args, 15, "p"); err != nil {
		return err
	}
	return s.Render(w, r, "history", "Historial", "history", data)
}

// ---------- Pedidos del equipo ----------

// teamOrderRow es un pedido individual de la recepción con su total.
type teamOrderRow struct {
	Order
	Name           string `db:"name"`
	Total          int64  `db:"total"`
	RoundCancelled bool   `db:"-"`
}

func (o teamOrderRow) Cancelled() bool { return o.Status == "cancelled" }

// Balance: total menos lo pagado, positivo se cobra y negativo se devuelve.
// Un pedido cancelado, o de una recepción cancelada, no suma total (como BillingQuery).
func (o teamOrderRow) Balance() int64 { return o.EffectiveTotal() - o.PaidAmount }

// EffectiveTotal es el total que se cobra: 0 si el pedido o la recepción están cancelados.
func (o teamOrderRow) EffectiveTotal() int64 {
	if o.Cancelled() || o.RoundCancelled {
		return 0
	}
	return o.Total
}

// EditUserID es la cuenta del pedido, o 0 si es de un invitado sin vincular.
func (o teamOrderRow) EditUserID() int64 {
	if o.UserID == nil {
		return 0
	}
	return *o.UserID
}

// IsGuest indica un pedido cargado sin sesión.
func (o teamOrderRow) IsGuest() bool { return o.GuestTokenHash != nil }

func (o teamOrderRow) BadgeClass() string { return BalanceBadgeClass(o.Balance(), o.Cancelled()) }

func (o teamOrderRow) BadgeLabel() string {
	return BalanceBadgeLabel(o.Balance(), o.PaidAmount, o.Cancelled())
}

type orderPageData struct {
	*OrderContext
	Search    Search
	Orders    []teamOrderRow
	Items     map[int64][]OrderItem
	Pager     Pager
	Totals    BillingTotals
	Active    int64 // pedidos vigentes de la recepción
	Cancelled int64 // pedidos cancelados de la recepción
}

func (s *Server) orderPage(w http.ResponseWriter, r *http.Request) error {
	ctx, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	d := &orderPageData{OrderContext: ctx, Search: NewSearch(r, "Buscar persona")}
	q := `SELECT o.*,COALESCE(u.name,NULLIF(o.guest_name,''),'Sin nombre') name,COALESCE(SUM(i.quantity*i.unit_price),0) total
		FROM orders o LEFT JOIN users u ON u.id=o.user_id LEFT JOIN order_items i ON i.order_id=o.id WHERE o.round_id=? GROUP BY o.id,u.name`
	args := []any{ctx.Round.ID}
	if d.Search.Q != "" {
		q += " HAVING search_contains(COALESCE(u.name,o.guest_name),?)=1"
		args = append(args, d.Search.Q)
	}
	if d.Pager, err = s.Paginate(r, &d.Orders, q+" ORDER BY o.id", args, 15, "p"); err != nil {
		return err
	}
	ids := make([]int64, len(d.Orders))
	for i, o := range d.Orders {
		ids[i] = o.ID
	}
	if d.Items, err = s.LoadItems(r.Context(), ids); err != nil {
		return err
	}
	for i := range d.Orders {
		d.Orders[i].RoundCancelled = ctx.Round.Status == "cancelled"
	}
	if d.Totals, err = s.LoadBillingTotals(r.Context(), "all", 0, ctx.Round.ID); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(r.Context(), "SELECT COALESCE(SUM(status='active'),0),COALESCE(SUM(status='cancelled'),0) FROM orders WHERE round_id=?", ctx.Round.ID).Scan(&d.Active, &d.Cancelled); err != nil {
		return err
	}
	return s.Render(w, r, "order", "Pedidos del equipo", "order", d)
}

// ---------- Editar el pedido de una persona ----------

type editPageData struct {
	*OrderContext
	*EditorData
	EditName          string
	EditOrder         *Order
	PreviousCancelled bool
}

func (s *Server) editPage(w http.ResponseWriter, r *http.Request) error {
	ctx, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	editID, err := PathID(r, "uid")
	if err != nil {
		return err
	}
	u := CurrentUser(r)
	round := ctx.Round
	if !ctx.Open {
		return &HTTPError{Status: http.StatusConflict, Message: roundClosedMessage(round)}
	}
	if editID != u.ID && !ctx.CanEditOrders {
		return forbidden("Solo podés modificar tu pedido.")
	}
	ctx.EditID = editID
	d := &editPageData{OrderContext: ctx}
	err = s.DB.GetContext(r.Context(), &d.EditName, "SELECT name FROM users WHERE id=? AND approval_status='approved'", editID)
	if db.IsNoRows(err) {
		return notFound("Usuario inexistente.")
	}
	if err != nil {
		return err
	}
	var order Order
	err = s.DB.GetContext(r.Context(), &order, "SELECT * FROM orders WHERE round_id=? AND user_id=? AND status='active'", round.ID, editID)
	switch {
	case err == nil:
		d.EditOrder = &order
	case db.IsNoRows(err):
		var one int
		err = s.DB.GetContext(r.Context(), &one, "SELECT 1 FROM orders WHERE round_id=? AND user_id=? AND status='cancelled' LIMIT 1", round.ID, editID)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		d.PreviousCancelled = err == nil
	default:
		return err
	}
	var orderID int64
	if d.EditOrder != nil {
		orderID = d.EditOrder.ID
	}
	if d.EditorData, err = s.LoadEditorData(r, round, orderID); err != nil {
		return err
	}
	if len(d.EditorData.Saved) == 0 {
		if d.EditorData.Repeat, err = s.LoadLastOrder(r.Context(), round, editID); err != nil {
			return err
		}
	}
	d.EditorData.Search.Label = "Buscar por nombre de artículo"
	return s.Render(w, r, "edit", "Elegir mi merienda", "edit", d)
}

// ---------- Pedido para otra persona ----------

type addPersonRow struct {
	ID      int64  `db:"id"`
	Name    string `db:"name"`
	OrderID *int64 `db:"order_id"`
}

func (s *Server) addPersonPage(w http.ResponseWriter, r *http.Request) error {
	ctx, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	if !ctx.CanEditOrders {
		return forbidden("Solo el organizador o un administrador puede agregar pedidos para otras personas.")
	}
	if !ctx.Open {
		return &HTTPError{Status: http.StatusConflict, Message: "La recepción ya no admite nuevos pedidos."}
	}
	d := struct {
		*OrderContext
		Search Search
		People []addPersonRow
		Pager  Pager
	}{OrderContext: ctx, Search: NewSearch(r, "Buscar persona")}
	q := "SELECT u.id,u.name,o.id order_id FROM users u LEFT JOIN orders o ON o.user_id=u.id AND o.round_id=? AND o.status='active' WHERE u.approval_status='approved'"
	args := []any{ctx.Round.ID}
	if d.Search.Q != "" {
		q += " AND search_contains(u.name,?)=1"
		args = append(args, d.Search.Q)
	}
	if d.Pager, err = s.Paginate(r, &d.People, q+" ORDER BY u.name,u.id", args, 15, "p"); err != nil {
		return err
	}
	return s.Render(w, r, "add-person", "Agregar pedido para otra persona", "add-person", d)
}
