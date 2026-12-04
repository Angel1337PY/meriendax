package app

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// routesOperations: resumen, reporte, entrega, cobranzas y pendientes.
func (s *Server) routesOperations(mux *http.ServeMux) {
	mux.HandleFunc("GET /recepciones/{id}/resumen", s.RequireUser(s.summaryPage))
	mux.HandleFunc("GET /recepciones/{id}/reporte.pdf", s.RequireUser(s.summaryReport))
	mux.HandleFunc("GET /recepciones/{id}/entrega", s.RequireUser(s.deliveryPage))
	mux.HandleFunc("POST /recepciones/{id}/entrega", s.RequireUser(s.receiveDelivery))
	mux.HandleFunc("GET /cobranzas", s.RequireUser(s.collectionsPage))
	mux.HandleFunc("GET /recepciones/{id}/cobranzas", s.RequireUser(s.roundCollectionsPage))
	mux.HandleFunc("GET /pendientes", s.RequireUser(s.pendingPage))
}

// ---------- Resumen ----------

type opsSummaryData struct {
	*OrderContext
	Search Search
	Rows   []SummaryLine
	Pager  Pager
	Grand  struct {
		Quantity int64 `db:"quantity"`
		Total    int64 `db:"total"`
	}
}

func (s *Server) summaryPage(w http.ResponseWriter, r *http.Request) error {
	c, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	d := &opsSummaryData{OrderContext: c, Search: NewSearch(r, "")}
	q, args := SummaryQuery(c.Round.ID, d.Search.Q)
	if d.Pager, err = s.Paginate(r, &d.Rows, q, args, 15, "p"); err != nil {
		return err
	}
	all, allArgs := SummaryQuery(c.Round.ID, "")
	if err = s.DB.GetContext(r.Context(), &d.Grand, "SELECT COALESCE(SUM(quantity),0) quantity,COALESCE(SUM(total),0) total FROM ("+all+")", allArgs...); err != nil {
		return err
	}
	return s.Render(w, r, "summary", "Resumen de artículos", "summary", d)
}

func (s *Server) summaryReport(w http.ResponseWriter, r *http.Request) error {
	c, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	pdf, err := s.SummaryPDF(r.Context(), c.Round)
	if errors.Is(err, errReportsBusy) {
		w.Header().Set("Retry-After", "3")
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="resumen-local-`+strconv.FormatInt(c.Round.ID, 10)+`.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(pdf)))
	_, err = w.Write(pdf)
	return err
}

// ---------- Entrega ----------

const deliveryForbidden = "Solo el receptor puede controlar esta entrega."

// La entrega se recibe con la recepción cerrada, cuando los pedidos ya no cambian.
const deliveryOpenMessage = "Cerrá la recepción para recibir la entrega."

// deliveryLinesSQL agrupa lo pedido (pedidos activos) y lo recibido por artículo.
const deliveryLinesSQL = `SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) expected_quantity,COALESCE(MAX(d.quantity),0) received_quantity
	FROM order_items i JOIN orders o ON o.id=i.order_id LEFT JOIN delivery_received d ON d.round_id=o.round_id AND d.product_id=i.product_id
	WHERE o.round_id=? AND o.status='active' GROUP BY i.product_id`

type opsDeliveryLine struct{ DeliveryLine }

// Pending son las unidades que faltan recibir.
func (l opsDeliveryLine) Pending() int64 { return max(0, l.ExpectedQuantity-l.ReceivedQuantity) }

// Shown es la cantidad que se propone en el formulario: lo pedido mientras falte recibir.
func (l opsDeliveryLine) Shown() int64 {
	if l.Pending() > 0 {
		return l.ExpectedQuantity
	}
	return min(l.ExpectedQuantity, l.ReceivedQuantity)
}

type opsDeliveryData struct {
	*OrderContext
	Search     Search
	Lines      []opsDeliveryLine
	Pager      Pager
	Expected   int64
	Received   int64
	Complete   bool
	CanReceive bool
	Open       bool
}

func (s *Server) deliveryPage(w http.ResponseWriter, r *http.Request) error {
	c, err := s.LoadOrderContext(r)
	if err != nil {
		return err
	}
	// Controla la entrega quien recepciona o cualquier administrador.
	if !c.Collector && !CurrentUser(r).IsAdmin {
		return forbidden(deliveryForbidden)
	}
	d := &opsDeliveryData{OrderContext: c, Search: NewSearch(r, ""), CanReceive: c.Round.Status == "closed", Open: c.Round.Status == "open"}
	var totals struct {
		Expected int64 `db:"expected"`
		Received int64 `db:"received"`
	}
	if err := s.DB.GetContext(r.Context(), &totals, "SELECT COALESCE(SUM(expected_quantity),0) expected,COALESCE(SUM(MIN(expected_quantity,received_quantity)),0) received FROM ("+deliveryLinesSQL+")", c.Round.ID); err != nil {
		return err
	}
	d.Expected, d.Received = totals.Expected, totals.Received
	d.Complete = d.Expected > 0 && d.Expected == d.Received
	q := "SELECT * FROM (" + deliveryLinesSQL + ") delivery_lines"
	args := []any{c.Round.ID}
	if d.Search.Q != "" {
		q += " WHERE search_contains(product_name,?)=1"
		args = append(args, d.Search.Q)
	}
	if d.Pager, err = s.Paginate(r, &d.Lines, q+" ORDER BY sort_key(product_name),product_id", args, 15, "p"); err != nil {
		return err
	}
	return s.Render(w, r, "delivery", "Control de entrega", "delivery", d)
}

func (s *Server) receiveDelivery(w http.ResponseWriter, r *http.Request) error {
	id, err := PathID(r, "id")
	if err != nil {
		return err
	}
	u := CurrentUser(r)
	var completed bool
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		round, err := s.RoundByID(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if round.CollectorID != u.ID && !u.IsAdmin {
			return Fail(deliveryForbidden)
		}
		if round.Status == "cancelled" {
			return Fail("No se puede recibir una entrega cancelada.")
		}
		if round.Status == "open" {
			return Fail(deliveryOpenMessage)
		}
		lines, err := DeliverySummary(r.Context(), tx, round.ID)
		if err != nil {
			return err
		}
		if !deliveryComplete(lines) {
			defer func() {
				if after, err := DeliverySummary(r.Context(), tx, round.ID); err == nil {
					completed = deliveryComplete(after)
				}
			}()
		}
		if r.PostForm.Get("received_mode") == "everything" {
			// Toda la entrega: cada artículo con lo pedido; si los pedidos cambiaron, se revisa antes.
			expected, err := FormInt(r, "expected_total", 1, 1000000000)
			if err != nil {
				return err
			}
			var sum int64
			for _, l := range lines {
				sum += l.ExpectedQuantity
			}
			if sum != expected {
				return Fail("Los pedidos cambiaron. Revisá las cantidades y volvé a marcar la entrega.")
			}
			for _, l := range lines {
				if _, err := tx.ExecContext(r.Context(), `INSERT INTO delivery_received(round_id,product_id,quantity,received_by) VALUES(?,?,?,?)
					ON CONFLICT(round_id,product_id) DO UPDATE SET quantity=excluded.quantity,received_by=excluded.received_by,updated_at=datetime('now','-3 hours')`,
					round.ID, l.ProductID, l.ExpectedQuantity, u.ID); err != nil {
					return err
				}
			}
			return nil
		}
		productID, err := FormInt(r, "product_id", 1, 1000000000)
		if err != nil {
			return err
		}
		var line *DeliveryLine
		for i := range lines {
			if lines[i].ProductID == productID {
				line = &lines[i]
			}
		}
		if line == nil {
			return Fail("Este artículo ya no está en los pedidos activos.")
		}
		expected, err := FormInt(r, "expected_quantity", 1, 1000000)
		if err != nil {
			return err
		}
		if expected != line.ExpectedQuantity {
			return Fail("Los pedidos cambiaron. Revisá las cantidades y volvé a marcar la entrega.")
		}
		mode, err := FormText(r, "received_mode", 20, true)
		if err != nil {
			return err
		}
		if mode != "all" && mode != "quantity" {
			return Fail("Acción de recepción inválida.")
		}
		quantity := line.ExpectedQuantity
		if mode == "quantity" {
			if quantity, err = FormInt(r, "received_quantity", 0, line.ExpectedQuantity); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO delivery_received(round_id,product_id,quantity,received_by) VALUES(?,?,?,?)
			ON CONFLICT(round_id,product_id) DO UPDATE SET quantity=excluded.quantity,received_by=excluded.received_by,updated_at=datetime('now','-3 hours')`,
			round.ID, productID, quantity, u.ID)
		return err
	})
	if err != nil {
		return err
	}
	if completed {
		s.notifyDeliveryComplete(id, u.ID)
	}
	// Vuelve al control conservando la búsqueda y la página.
	base := "/recepciones/" + strconv.FormatInt(id, 10) + "/entrega"
	dest := sameOriginReferer(r)
	if dest != base && !strings.HasPrefix(dest, base+"?") {
		dest = base
	}
	return s.saved(w, r, dest+"#delivery-checklist")
}

// deliveryComplete: hay artículos pedidos y se recibió todo lo pedido de cada uno.
func deliveryComplete(lines []DeliveryLine) bool {
	for _, l := range lines {
		if l.ReceivedQuantity < l.ExpectedQuantity {
			return false
		}
	}
	return len(lines) > 0
}

// ---------- Cobranzas ----------

type opsCollectionsData struct {
	Round   int64
	ShowAll bool
	Q       string
	Orders  []BillingOrder
	Items   map[int64][]OrderItem
	Pager   Pager
	Summary BillingTotals
	Hidden  map[string]string
	Groups  []opsCollectionGroup
	Status  string // pending o all
	// Recepciones en las que la cuenta registra pagos; AllPayable para administradores.
	Payable    map[int64]bool
	AllPayable bool
}

// opsCollectionGroup reúne los pedidos de una misma recepción en Cobranzas.
type opsCollectionGroup struct {
	RoundID     int64
	VenueName   string
	OrderedAt   string
	RoundStatus string
	Orders      []BillingOrder
}

// roundCollectionsData son las cobranzas de una recepción, dentro de sus pestañas.
type roundCollectionsData struct {
	*OrderContext
	C *opsCollectionsData
}

func (s *Server) collectionsPage(w http.ResponseWriter, r *http.Request) error {
	return s.renderCollections(w, r, QueryID(r, "round", 0))
}

func (s *Server) roundCollectionsPage(w http.ResponseWriter, r *http.Request) error {
	id, err := PathID(r, "id")
	if err != nil {
		return err
	}
	return s.renderCollections(w, r, id)
}

// renderCollections muestra todas las cobranzas o, con round, las de esa recepción con su cabecera y pestañas.
func (s *Server) renderCollections(w http.ResponseWriter, r *http.Request, round int64) error {
	d, err := s.loadCollections(r, round)
	if err != nil {
		return err
	}
	if round == 0 {
		return s.Render(w, r, "collections", "Control de cobranzas", "collections", d)
	}
	rd, err := s.RoundByID(r.Context(), s.DB, round)
	if err != nil {
		return err
	}
	return s.Render(w, r, "round-collections", "Cobranzas", "round-collections", &roundCollectionsData{OrderContext: NewOrderContext(CurrentUser(r), rd), C: d})
}

func (s *Server) loadCollections(r *http.Request, round int64) (*opsCollectionsData, error) {
	u := CurrentUser(r)
	ctx := r.Context()
	// Todo el equipo consulta las cobranzas; los pagos los registra quien organiza o un administrador.
	d := &opsCollectionsData{Round: round, ShowAll: QueryText(r, "status") == "all", Q: QueryText(r, "q"), AllPayable: u.IsAdmin, Payable: map[int64]bool{}}
	if !u.IsAdmin {
		var mine []int64
		if err := s.DB.SelectContext(ctx, &mine, "SELECT id FROM rounds WHERE collector_id=?", u.ID); err != nil {
			return nil, err
		}
		for _, id := range mine {
			d.Payable[id] = true
		}
	}
	var one int
	if d.Round > 0 {
		err := s.DB.GetContext(ctx, &one, "SELECT 1 FROM rounds WHERE id=?", d.Round)
		if db.IsNoRows(err) {
			return nil, notFound("Pedido inexistente.")
		} else if err != nil {
			return nil, err
		}
	}
	scope := "all"
	q, args := BillingQuery(scope, u.ID, d.Round, BillAll)
	var where []string
	if !d.ShowAll {
		// Con saldo; el pedido recién cobrado sigue a la vista una vez para mostrar su sello.
		where = append(where, "(total<>paid_amount OR id=?)")
		args = append(args, sessionFrom(r).Placed)
	}
	if d.Q != "" {
		where = append(where, "search_contains(name,?)=1")
		args = append(args, d.Q)
	}
	filtered := "SELECT * FROM (" + q + ") billing_rows"
	if len(where) > 0 {
		filtered += " WHERE " + strings.Join(where, " AND ")
	}
	var err error
	if d.Pager, err = s.Paginate(r, &d.Orders, filtered+" ORDER BY ordered_at DESC,round_id DESC,name,id", args, 15, "p"); err != nil {
		return nil, err
	}
	ids := make([]int64, len(d.Orders))
	for i, o := range d.Orders {
		ids[i] = o.ID
	}
	if d.Items, err = s.LoadItems(ctx, ids); err != nil {
		return nil, err
	}
	if d.Summary, err = s.LoadBillingTotals(ctx, scope, u.ID, d.Round); err != nil {
		return nil, err
	}
	status := "pending"
	if d.ShowAll {
		status = "all"
	}
	d.Hidden = map[string]string{"return_to": "collections", "collection_round": strconv.FormatInt(d.Round, 10), "collection_status": status}
	d.Status = status
	for _, o := range d.Orders {
		if n := len(d.Groups); n == 0 || d.Groups[n-1].RoundID != o.RoundID {
			d.Groups = append(d.Groups, opsCollectionGroup{RoundID: o.RoundID, VenueName: o.VenueName, OrderedAt: o.OrderedAt, RoundStatus: o.RoundStatus})
		}
		g := &d.Groups[len(d.Groups)-1]
		g.Orders = append(g.Orders, o)
	}
	return d, nil
}

// ---------- Pendientes ----------

func (s *Server) pendingPage(w http.ResponseWriter, r *http.Request) error {
	p, err := s.LoadPending(r, 15, false, 0)
	if err != nil {
		return err
	}
	return s.Render(w, r, "pending", "Mis pedidos pendientes", "pending", p)
}
