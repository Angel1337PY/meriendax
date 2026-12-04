package app

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// roundForAction carga la recepción dentro de la transacción de una acción.
func roundForAction(ctx context.Context, tx *sqlx.Tx, id int64) (*Round, error) {
	var round Round
	err := tx.GetContext(ctx, &round, "SELECT * FROM rounds WHERE id=?", id)
	if db.IsNoRows(err) {
		return nil, Fail("El pedido no existe.")
	}
	if err != nil {
		return nil, err
	}
	return &round, nil
}

// actorInTx relee la cuenta dentro de la transacción para validar su rol vigente.
func actorInTx(r *http.Request, tx *sqlx.Tx) (*User, error) {
	u := *CurrentUser(r)
	err := tx.GetContext(r.Context(), &u.IsAdmin, "SELECT is_admin FROM users WHERE id=? AND approval_status='approved'", u.ID)
	if db.IsNoRows(err) {
		return nil, FailTo("/ingresar", "Iniciá sesión para continuar.")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func roundPath(id int64) string { return "/recepciones/" + strconv.FormatInt(id, 10) }

// ---------- Abrir, cerrar y cancelar recepciones ----------

func (s *Server) startRound(w http.ResponseWriter, r *http.Request) error {
	var newID int64
	err := db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		ctx := r.Context()
		u, err := actorInTx(r, tx)
		if err != nil {
			return err
		}
		var open int64
		err = tx.GetContext(ctx, &open, "SELECT id FROM rounds WHERE status='open'")
		if err == nil {
			return Fail("Ya hay un pedido abierto.")
		}
		if !db.IsNoRows(err) {
			return err
		}
		venueID, err := FormInt(r, "venue_id", 1, 1000000000)
		if err != nil {
			return err
		}
		var venue Venue
		err = tx.GetContext(ctx, &venue, "SELECT * FROM venues WHERE id=? AND active=1", venueID)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		hasProducts := false
		if err == nil {
			var one int
			err = tx.GetContext(ctx, &one, "SELECT 1 FROM products WHERE venue_id=? AND active=1 LIMIT 1", venue.ID)
			if err != nil && !db.IsNoRows(err) {
				return err
			}
			hasProducts = err == nil
		}
		if !hasProducts {
			return Fail("Elegí un local activo con artículos.")
		}
		observation, err := FormText(r, "observation", 4000, false)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO rounds(collector_id,venue_id,venue_name,observation) VALUES (?,?,?,?)", u.ID, venue.ID, venue.Name, observation)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return err
	}
	s.notifyRoundOpened(newID, CurrentUser(r).ID)
	return s.saved(w, r, roundPath(newID))
}

// finishRound cierra (close) o cancela (cancel) una recepción.
func (s *Server) finishRound(action string) HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := PathID(r, "id")
		if err != nil {
			return err
		}
		err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
			u, err := actorInTx(r, tx)
			if err != nil {
				return err
			}
			round, err := roundForAction(r.Context(), tx, id)
			if err != nil {
				return err
			}
			// Cierra o cancela quien recepciona o cualquier administrador.
			adminCancel := action == "cancel" && u.IsAdmin
			if round.CollectorID != u.ID && !u.IsAdmin {
				return Fail("Solo el receptor de este pedido puede realizar esta acción.")
			}
			if round.Status != "open" && !(adminCancel && round.Status == "closed") {
				return Fail("Este pedido ya terminó.")
			}
			status := "closed"
			if action == "cancel" {
				status = "cancelled"
			}
			_, err = tx.ExecContext(r.Context(), "UPDATE rounds SET status=?,ended_at=datetime('now','-3 hours') WHERE id=?", status, round.ID)
			return err
		})
		if err != nil {
			return err
		}
		s.notifyRoundFinished(id, CurrentUser(r).ID, action == "cancel")
		return s.saved(w, r, roundPath(id))
	}
}

// ---------- Pedidos individuales ----------

func (s *Server) saveOrder(w http.ResponseWriter, r *http.Request) error {
	roundID, err := PathID(r, "id")
	if err != nil {
		return err
	}
	target, err := PathID(r, "uid")
	if err != nil {
		return err
	}
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		ctx := r.Context()
		u, err := actorInTx(r, tx)
		if err != nil {
			return err
		}
		round, err := roundForAction(ctx, tx, roundID)
		if err != nil {
			return err
		}
		if round.Status != "open" {
			return Fail(roundClosedMessage(round))
		}
		if target != u.ID && !CanEditTeamOrders(u, round) {
			return Fail("Solo podés modificar tu pedido.")
		}
		var one int
		err = tx.GetContext(ctx, &one, "SELECT 1 FROM users WHERE id=? AND approval_status='approved'", target)
		if db.IsNoRows(err) {
			return Fail("Elegí una persona con cuenta aprobada.")
		}
		if err != nil {
			return err
		}
		var existing *Order
		var order Order
		err = tx.GetContext(ctx, &order, "SELECT * FROM orders WHERE round_id=? AND user_id=? AND status='active'", round.ID, target)
		switch {
		case err == nil:
			existing = &order
		case !db.IsNoRows(err):
			return err
		}
		return SaveOrderSelection(r, tx, round, existing, &target)
	})
	if err != nil {
		return err
	}
	dest := roundPath(roundID)
	var placed int64
	if s.DB.GetContext(r.Context(), &placed, "SELECT id FROM orders WHERE round_id=? AND user_id=? AND status='active'", roundID, target) == nil {
		sessionFrom(r).SetPlaced(placed)
	}
	if r.PostForm.Get("quantity_scope") == "page" && r.PostForm.Get("save_destination") != "order" {
		// Vuelve a la misma pantalla de edición, con su búsqueda y página.
		dest = sameOriginReferer(r)
		if dest == "/" {
			dest = roundPath(roundID) + "/personas/" + strconv.FormatInt(target, 10)
		}
	}
	return s.saved(w, r, dest)
}

// SaveOrderSelection guarda los artículos elegidos (campos quantity[<producto>]) y las observaciones (notes)
// de un pedido dentro de tx. existing es el pedido activo o nil; para crear uno, target es la cuenta
// (persona del equipo). Con quantity_scope=page solo cambian los artículos enviados.
// Conserva los nombres y precios históricos de las líneas ya guardadas.
// Sin líneas: si existía, se elimina (salvo que tenga pagos); si no, se rechaza.
func SaveOrderSelection(r *http.Request, tx *sqlx.Tx, round *Round, existing *Order, target *int64) error {
	ctx := r.Context()
	prices := map[int64]OrderItem{}
	if existing != nil {
		var items []OrderItem
		if err := tx.SelectContext(ctx, &items, "SELECT * FROM order_items WHERE order_id=?", existing.ID); err != nil {
			return err
		}
		for _, it := range items {
			prices[it.ProductID] = it
		}
	}
	submitted, err := submittedQuantities(r)
	if err != nil {
		return err
	}
	quantities := submitted
	if r.PostForm.Get("quantity_scope") == "page" {
		merged := map[int64]int64{}
		for pid, it := range prices {
			merged[pid] = it.Quantity
		}
		for pid, q := range submitted {
			merged[pid] = q
		}
		quantities = merged
	}
	var products []Product
	if len(quantities) > 0 {
		ids := make([]int64, 0, len(quantities))
		for pid := range quantities {
			ids = append(ids, pid)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		q, args, err := sqlx.In("SELECT * FROM products WHERE venue_id=? AND id IN (?) ORDER BY id", round.VenueID, ids)
		if err != nil {
			return err
		}
		if err := tx.SelectContext(ctx, &products, q, args...); err != nil {
			return err
		}
	}
	found := map[int64]bool{}
	for _, p := range products {
		found[p.ID] = true
	}
	for pid := range submitted {
		if !found[pid] {
			return Fail("Artículo inválido para este pedido.")
		}
	}
	var lines []OrderItem
	var total int64
	for _, p := range products {
		qty := quantities[p.ID]
		if qty == 0 {
			continue
		}
		old, hadLine := prices[p.ID]
		if !p.Active && !hadLine {
			return Fail("Hay un artículo inactivo. Recargá la página.")
		}
		line := OrderItem{ProductID: p.ID, ProductName: p.Name, UnitPrice: p.UnitPrice, Quantity: qty}
		if hadLine {
			line.ProductName, line.UnitPrice = old.ProductName, old.UnitPrice
		}
		lines = append(lines, line)
		total += line.UnitPrice * line.Quantity
	}
	if total > 1000000000 {
		return Fail("El total supera el límite permitido.")
	}
	if len(lines) == 0 && existing != nil && existing.PaidAmount > 0 {
		return Fail("El receptor debe registrar la devolución antes de eliminar un pedido con pagos.")
	}
	var id int64
	if existing == nil {
		if len(lines) == 0 {
			return Fail("Elegí al menos un artículo.")
		}
		notes, err := FormText(r, "notes", 500, false)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO orders(round_id,user_id,notes) VALUES (?,?,?)", round.ID, target, notes)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
	} else {
		id = existing.ID
		if len(lines) == 0 {
			_, err := tx.ExecContext(ctx, "DELETE FROM orders WHERE id=?", id)
			return err
		}
		notes, err := FormText(r, "notes", 500, false)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE orders SET notes=? WHERE id=?", notes, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM order_items WHERE order_id=?", id); err != nil {
			return err
		}
	}
	for _, l := range lines {
		if _, err := tx.ExecContext(ctx, "INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES (?,?,?,?,?)", id, l.ProductID, l.ProductName, l.UnitPrice, l.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// submittedQuantities lee los campos quantity[<producto>] del formulario.
func submittedQuantities(r *http.Request) (map[int64]int64, error) {
	out := map[int64]int64{}
	for key, values := range r.PostForm {
		if key == "quantity" {
			return nil, Fail("Cantidades inválidas.")
		}
		if !strings.HasPrefix(key, "quantity[") {
			continue
		}
		if !strings.HasSuffix(key, "]") || len(values) == 0 {
			return nil, Fail("Importe, cantidad o identificador inválido.")
		}
		pid, err := ParseInt(key[len("quantity["):len(key)-1], 1, 1000000000)
		if err != nil {
			return nil, err
		}
		qty, err := ParseInt(values[len(values)-1], 0, 999)
		if err != nil {
			return nil, err
		}
		out[pid] = qty
	}
	return out, nil
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) error {
	roundID, err := PathID(r, "id")
	if err != nil {
		return err
	}
	orderID, err := PathID(r, "oid")
	if err != nil {
		return err
	}
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		ctx := r.Context()
		u, err := actorInTx(r, tx)
		if err != nil {
			return err
		}
		if !u.IsAdmin {
			return Fail("Solo el administrador puede cancelar pedidos de cualquier usuario.")
		}
		round, err := roundForAction(ctx, tx, roundID)
		if err != nil {
			return err
		}
		var status string
		err = tx.GetContext(ctx, &status, "SELECT status FROM orders WHERE id=? AND round_id=?", orderID, round.ID)
		if db.IsNoRows(err) {
			return Fail("Pedido inexistente.")
		}
		if err != nil {
			return err
		}
		if status == "cancelled" {
			return Fail("El pedido ya está cancelado.")
		}
		_, err = tx.ExecContext(ctx, "UPDATE orders SET status='cancelled',cancelled_at=datetime('now','-3 hours'),cancelled_by=? WHERE id=?", u.ID, orderID)
		return err
	})
	if err != nil {
		return err
	}
	return s.saved(w, r, roundPath(roundID))
}

// ---------- Pagos ----------

func (s *Server) recordPayment(w http.ResponseWriter, r *http.Request) error {
	roundID, err := PathID(r, "id")
	if err != nil {
		return err
	}
	orderID, err := PathID(r, "oid")
	if err != nil {
		return err
	}
	var undo *PaymentUndo
	var msg string
	var paidBefore, paidAfter, orderTotal int64
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		ctx := r.Context()
		u, err := actorInTx(r, tx)
		if err != nil {
			return err
		}
		round, err := roundForAction(ctx, tx, roundID)
		if err != nil {
			return err
		}
		// Quien recepciona o cualquier administrador registra pagos; en una recepción cancelada solo se devuelve lo cobrado.
		if !u.IsAdmin && round.CollectorID != u.ID {
			return Fail("Solo el receptor de este pedido o un administrador puede registrar pagos.")
		}
		var order struct {
			ID     int64  `db:"id"`
			Status string `db:"status"`
			Paid   int64  `db:"paid_amount"`
			Method string `db:"payment_method"`
			Total  int64  `db:"total"`
			Name   string `db:"name"`
		}
		err = tx.GetContext(ctx, &order, "SELECT o.id,o.status,o.paid_amount,o.payment_method,COALESCE(SUM(i.quantity*i.unit_price),0) total,COALESCE(u.name,NULLIF(o.guest_name,''),'Sin nombre') name FROM orders o LEFT JOIN users u ON u.id=o.user_id LEFT JOIN order_items i ON i.order_id=o.id WHERE o.id=? AND o.round_id=? GROUP BY o.id", orderID, round.ID)
		if db.IsNoRows(err) {
			return Fail("Pedido inexistente.")
		}
		if err != nil {
			return err
		}
		mode, err := FormText(r, "payment_mode", 20, true)
		if err != nil {
			return err
		}
		if order.Status == "cancelled" || round.Status == "cancelled" {
			// Sin total: "paid" salda el pedido devolviendo todo lo cobrado; "Deshacer" lo restituye.
			if mode != "paid" && !(mode == "amount" && r.PostForm.Get("undo") == "1") {
				return Fail("No se pueden registrar pagos en un pedido cancelado.")
			}
			order.Total = 0
		}
		var amount int64
		switch mode {
		case "paid":
			amount = order.Total
		case "pending":
			amount = 0
		case "add":
			received, err := FormAmount(r, "received", 1, 1000000000)
			if err != nil {
				return Fail("Ingresá el importe recibido.")
			}
			amount = order.Paid + received
		case "amount":
			if amount, err = FormAmount(r, "paid_amount", 0, 1000000000); err != nil {
				return err
			}
		default:
			return Fail("Estado de pago inválido.")
		}
		method, err := FormText(r, "payment_method", 80, false)
		if err != nil {
			return err
		}
		undo = &PaymentUndo{RoundID: roundID, OrderID: order.ID, Paid: order.Paid, Method: order.Method}
		switch {
		case r.PostForm.Get("undo") == "1":
			msg = "Pago de " + order.Name + " deshecho."
		case mode == "amount":
			msg = "Corregiste lo cobrado a " + order.Name + ": " + Money(amount) + "."
		case amount < order.Paid:
			msg = "Devolviste " + Money(order.Paid-amount) + " a " + order.Name + "."
		case amount == order.Paid:
			msg = "Sin cambios en el pago de " + order.Name + "."
		default:
			msg = "Cobraste " + Money(amount-order.Paid) + " a " + order.Name + "."
		}
		paidBefore, paidAfter, orderTotal = order.Paid, amount, order.Total
		_, err = tx.ExecContext(ctx, "UPDATE orders SET paid_amount=?,payment_method=? WHERE id=?", amount, method, order.ID)
		return err
	})
	if err != nil {
		return err
	}
	if r.PostForm.Get("undo") != "1" {
		s.notifyPayment(roundID, orderID, CurrentUser(r).ID, paidBefore, paidAfter, orderTotal)
	}
	sess := sessionFrom(r)
	sess.SetPlaced(orderID)
	if r.PostForm.Get("undo") != "1" {
		sess.Undo = undo
	}
	if r.PostForm.Get("return_to") == "collections" {
		undo.Hidden = map[string]string{"return_to": "collections", "collection_round": r.PostForm.Get("collection_round"), "collection_status": r.PostForm.Get("collection_status")}
		status := "pending"
		if r.PostForm.Get("collection_status") == "all" {
			status = "all"
		}
		dest := "/cobranzas?status=" + status
		if n, err := ParseInt(r.PostForm.Get("collection_round"), 1, 1<<62); err == nil {
			dest = roundPath(n) + "/cobranzas?status=" + status
		}
		return s.done(w, r, msg, dest)
	}
	return s.done(w, r, msg, roundPath(roundID))
}
