package app

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// ---------- Permisos ----------

// CanManage indica si la cuenta administra catálogo y usuarios.
func CanManage(u *User) bool { return u != nil && u.IsAdmin }

// CanEditTeamOrders: administradores o quien recepciona la ronda.
func CanEditTeamOrders(u *User, round *Round) bool {
	return u.IsAdmin || round.CollectorID == u.ID
}

// CanRecordPayment: la ronda no está cancelada y la cuenta es administradora o recepciona.
func CanRecordPayment(u *User, round *Round) bool {
	return round.Status != "cancelled" && (u.IsAdmin || round.CollectorID == u.ID)
}

// collectsPayments: administradores y quien organizó alguna recepción (cobran pagos).
func (s *Server) collectsPayments(r *http.Request, u *User) bool {
	if u.IsAdmin {
		return true
	}
	var one int
	return s.DB.GetContext(r.Context(), &one, "SELECT 1 FROM rounds WHERE collector_id=? LIMIT 1", u.ID) == nil
}

// RequireUser exige una sesión iniciada; si no hay, envía a la pantalla de ingreso.
func (s *Server) RequireUser(fn HandlerFunc) http.HandlerFunc {
	return s.h(func(w http.ResponseWriter, r *http.Request) error {
		if CurrentUser(r) == nil {
			if r.Method == http.MethodGet {
				redirect(w, r, "/")
				return nil
			}
			return FailTo("/ingresar", "Iniciá sesión para continuar.")
		}
		return fn(w, r)
	})
}

// RequireAdmin exige una cuenta administradora; msg es el mensaje de rechazo.
func (s *Server) RequireAdmin(msg string, fn HandlerFunc) http.HandlerFunc {
	return s.RequireUser(func(w http.ResponseWriter, r *http.Request) error {
		if !CurrentUser(r).IsAdmin {
			if r.Method == http.MethodGet {
				return forbidden(msg)
			}
			return Fail(msg)
		}
		return fn(w, r)
	})
}

// ---------- Contexto de una recepción ----------

// RoundStatusLabels traduce el estado de una recepción.
var RoundStatusLabels = map[string]string{"open": "Abierta", "closed": "Cerrada", "cancelled": "Cancelada"}

// OrderContext reúne la recepción y los permisos de la cuenta sobre ella.
// Las pantallas de una recepción lo incrustan en sus datos para usar los parciales order-heading y order-tabs.
type OrderContext struct {
	Round             *Round
	Collector         bool // la cuenta recepciona esta ronda
	CanEditOrders     bool
	CanRecordPayments bool
	Open              bool
	StatusLabel       string
	EditID            int64 // usuario cuyo pedido se edita (pestaña "Mi pedido" / "Pedido para otra persona")
}

// NavSection marca en el menú desde dónde se llega a la recepción: Inicio si está abierta, Historial si no.
func (c *OrderContext) NavSection() string {
	if c.Open {
		return "home"
	}
	return "history"
}

// RoundByID carga una recepción con el nombre de quien la recepciona.
func (s *Server) RoundByID(ctx context.Context, q sqlx.QueryerContext, id int64) (*Round, error) {
	var round Round
	err := sqlx.GetContext(ctx, q, &round, "SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.id=?", id)
	if db.IsNoRows(err) {
		return nil, notFound("No se encontró ese pedido.")
	}
	return &round, err
}

// LoadOrderContext carga la recepción {id} de la ruta y los permisos de la cuenta actual.
func (s *Server) LoadOrderContext(r *http.Request) (*OrderContext, error) {
	id, err := PathID(r, "id")
	if err != nil {
		return nil, err
	}
	round, err := s.RoundByID(r.Context(), s.DB, id)
	if err != nil {
		return nil, err
	}
	return NewOrderContext(CurrentUser(r), round), nil
}

// NewOrderContext calcula los permisos de u sobre round.
func NewOrderContext(u *User, round *Round) *OrderContext {
	return &OrderContext{
		Round:             round,
		Collector:         round.CollectorID == u.ID,
		CanEditOrders:     CanEditTeamOrders(u, round),
		CanRecordPayments: CanRecordPayment(u, round),
		Open:              round.Status == "open",
		StatusLabel:       RoundStatusLabels[round.Status],
	}
}

// ---------- Cobranzas ----------

// BillingOrder es un pedido con su total efectivo, para cobranzas y saldos.
// Un pedido cancelado, o de una recepción cancelada, no suma total: lo pagado queda a devolver.
type BillingOrder struct {
	ID            int64  `db:"id"`
	RoundID       int64  `db:"round_id"`
	UserID        *int64 `db:"user_id"`
	PaidAmount    int64  `db:"paid_amount"`
	PaymentMethod string `db:"payment_method"`
	OrderStatus   string `db:"order_status"`
	Name          string `db:"name"`
	VenueName     string `db:"venue_name"`
	OrderedAt     string `db:"ordered_at"`
	RoundStatus   string `db:"round_status"`
	Total         int64  `db:"total"`
}

// Balance es total menos lo pagado: positivo se cobra, negativo se devuelve.
func (o BillingOrder) Balance() int64 { return o.Total - o.PaidAmount }

// Cancelled indica un pedido sin total por cancelación del pedido o de su recepción.
func (o BillingOrder) Cancelled() bool {
	return o.OrderStatus == "cancelled" || o.RoundStatus == "cancelled"
}

// BillingTotals resume importes de un conjunto de pedidos. Total = Paid + Pending.
type BillingTotals struct {
	Count   int64 `db:"count"`   // pedidos del alcance
	Open    int64 `db:"open"`    // pedidos con saldo a cobrar o a devolver
	Total   int64 `db:"total"`   // total de los pedidos vigentes
	Paid    int64 `db:"paid"`    // cobrado, hasta el total de cada pedido
	Pending int64 `db:"pending"` // a cobrar
	Refund  int64 `db:"refund"`  // a devolver: pagos de más y de pedidos cancelados
}

// BillingFilter elige qué pedidos lista BillingQuery.
type BillingFilter int

const (
	BillAll  BillingFilter = iota // todos los del alcance
	BillOwed                      // con saldo a cobrar
	BillOpen                      // con saldo a cobrar o a devolver
)

// BillingQuery arma la consulta de pedidos vigentes y de pedidos cancelados con pagos.
// scope: "collector" (rondas que recepciona userID), "user" (pedidos de userID) o "all".
func BillingQuery(scope string, userID int64, roundID int64, filter BillingFilter) (string, []any) {
	var args []any
	identity := "1=1"
	switch scope {
	case "collector":
		identity, args = "r.collector_id=?", []any{userID}
	case "user":
		identity, args = "o.user_id=?", []any{userID}
	case "all":
	default:
		panic("consulta de cobranzas inválida")
	}
	where := ""
	if roundID > 0 {
		where = " AND r.id=?"
		args = append(args, roundID)
	}
	having := ""
	switch filter {
	case BillOwed:
		having = " HAVING total>o.paid_amount"
	case BillOpen:
		having = " HAVING total<>o.paid_amount"
	}
	sql := `SELECT o.id,o.round_id,o.user_id,o.paid_amount,o.payment_method,o.status order_status,COALESCE(u.name,NULLIF(o.guest_name,''),'Sin nombre') name,
		r.venue_name,r.created_at ordered_at,r.status round_status,
		CASE WHEN o.status='active' AND r.status<>'cancelled' THEN COALESCE(SUM(i.quantity*i.unit_price),0) ELSE 0 END total
		FROM orders o JOIN rounds r ON r.id=o.round_id LEFT JOIN users u ON u.id=o.user_id
		LEFT JOIN order_items i ON i.order_id=o.id
		WHERE ((o.status='active' AND r.status<>'cancelled') OR o.paid_amount>0) AND ` + identity + where + `
		GROUP BY o.id` + having + ` ORDER BY r.created_at DESC,r.id DESC,name,o.id`
	return sql, args
}

// LoadBillingTotals suma pedidos, cobros y saldos del alcance indicado.
func (s *Server) LoadBillingTotals(ctx context.Context, scope string, userID, roundID int64) (BillingTotals, error) {
	q, args := BillingQuery(scope, userID, roundID, BillAll)
	var t BillingTotals
	err := s.DB.GetContext(ctx, &t, `SELECT COUNT(*) count,COALESCE(SUM(total<>paid_amount),0) open,COALESCE(SUM(total),0) total,
		COALESCE(SUM(MIN(paid_amount,total)),0) paid,COALESCE(SUM(MAX(0,total-paid_amount)),0) pending,COALESCE(SUM(MAX(0,paid_amount-total)),0) refund
		FROM (`+q+`) financial_totals`, args...)
	return t, err
}

// BalanceBadgeClass y BalanceBadgeLabel dan el sello de un pedido según su saldo.
func BalanceBadgeClass(balance int64, cancelled bool) string {
	switch {
	case balance < 0:
		return "refund"
	case cancelled:
		return "cancelled"
	case balance == 0:
		return "paid"
	}
	return "pending"
}

func BalanceBadgeLabel(balance, paid int64, cancelled bool) string {
	switch {
	case balance < 0:
		return "A devolver"
	case cancelled:
		return "Cancelado"
	case balance == 0:
		return "Pagado"
	case paid > 0:
		return "Parcial"
	}
	return "Pendiente"
}

func (o BillingOrder) BadgeClass() string { return BalanceBadgeClass(o.Balance(), o.Cancelled()) }
func (o BillingOrder) BadgeLabel() string {
	return BalanceBadgeLabel(o.Balance(), o.PaidAmount, o.Cancelled())
}

// LoadItems devuelve las líneas de los pedidos indicados, agrupadas por pedido.
func (s *Server) LoadItems(ctx context.Context, orderIDs []int64) (map[int64][]OrderItem, error) {
	grouped := map[int64][]OrderItem{}
	if len(orderIDs) == 0 {
		return grouped, nil
	}
	q, args, err := sqlx.In("SELECT * FROM order_items WHERE order_id IN (?) ORDER BY id", orderIDs)
	if err != nil {
		return nil, err
	}
	var items []OrderItem
	if err := s.DB.SelectContext(ctx, &items, q, args...); err != nil {
		return nil, err
	}
	for _, it := range items {
		grouped[it.OrderID] = append(grouped[it.OrderID], it)
	}
	return grouped, nil
}

// PendingData alimenta el parcial "pending" (Mis pedidos pendientes).
type PendingData struct {
	Debts        []BillingOrder
	DebtItems    map[int64][]OrderItem
	DebtPager    Pager
	PendingTotal int64
	RefundTotal  int64
	OnHome       bool
}

// LoadPending carga los pedidos con saldo (a cobrar o a devolver) de la cuenta actual.
// size: 5 en inicio, 15 en la pantalla propia. skipRound deja afuera una recepción (la activa, que Inicio ya muestra).
func (s *Server) LoadPending(r *http.Request, size int, onHome bool, skipRound int64) (*PendingData, error) {
	u := CurrentUser(r)
	q, args := BillingQuery("user", u.ID, 0, BillOpen)
	q = "SELECT * FROM (" + q + ") pending_rows WHERE round_id<>?"
	args = append(args, skipRound)
	d := &PendingData{OnHome: onHome}
	var err error
	if d.DebtPager, err = s.Paginate(r, &d.Debts, q+" ORDER BY ordered_at DESC,round_id DESC,id", args, size, "debts_p"); err != nil {
		return nil, err
	}
	ids := make([]int64, len(d.Debts))
	for i, o := range d.Debts {
		ids[i] = o.ID
	}
	if d.DebtItems, err = s.LoadItems(r.Context(), ids); err != nil {
		return nil, err
	}
	err = s.DB.QueryRowContext(r.Context(), "SELECT COALESCE(SUM(MAX(0,total-paid_amount)),0),COALESCE(SUM(MAX(0,paid_amount-total)),0) FROM ("+q+")", args...).Scan(&d.PendingTotal, &d.RefundTotal)
	return d, err
}

// ---------- Elección de artículos ----------

// PickerProduct es un artículo del selector con la cantidad ya pedida.
type PickerProduct struct {
	Product
	SavedQuantity int64  `db:"saved_quantity"`
	OrderPrice    int64  `db:"order_price"`
	DisplayName   string `db:"display_name"`
}

// PickerGroup es una categoría del selector con sus artículos.
type PickerGroup struct {
	Name   string // vacío: artículos sin categoría
	Anchor string
	Items  []PickerItem
}

// PickerItem es una tarjeta del selector: un artículo, o varios tamaños de un mismo sabor
// ("Açaí de Frutas - 300 ml", "Açaí de Frutas - 500 ml").
type PickerItem struct {
	Name     string
	Products []PickerProduct
}

// Variants indica una tarjeta con tamaños.
func (i PickerItem) Variants() bool { return len(i.Products) > 1 }

// Photo es el artículo cuya foto encabeza la tarjeta, o nil.
func (i PickerItem) Photo() *PickerProduct {
	for k := range i.Products {
		if i.Products[k].HasPhoto {
			return &i.Products[k]
		}
	}
	return nil
}

// variantParts separa "Base - Tamaño"; sin guion, el tamaño queda vacío.
func variantParts(name string) (base, size string) {
	if k := strings.LastIndex(name, " - "); k > 0 {
		return strings.TrimSpace(name[:k]), strings.TrimSpace(name[k+3:])
	}
	return name, ""
}

// Size es la parte del nombre que distingue la variante ("300 ml").
func (p PickerProduct) Size() string {
	_, size := variantParts(p.DisplayName)
	return size
}

// EditorData alimenta el parcial "article-picker".
type EditorData struct {
	Search    Search
	Groups    []PickerGroup
	Count     int
	BaseTotal int64
	Saved     []SavedLine // artículos guardados del pedido
	Repeat    []SavedLine // último pedido de la persona en este local, con precios actuales
}

// LoadLastOrder devuelve los artículos, aún activos, del último pedido vigente de userID en otra recepción del mismo local.
func (s *Server) LoadLastOrder(ctx context.Context, round *Round, userID int64) ([]SavedLine, error) {
	var lines []SavedLine
	err := s.DB.SelectContext(ctx, &lines, `SELECT p.id,i.quantity qty,p.name,p.unit_price price FROM order_items i JOIN products p ON p.id=i.product_id AND p.active=1 AND p.venue_id=?
		WHERE i.order_id=(SELECT o.id FROM orders o JOIN rounds r ON r.id=o.round_id WHERE o.user_id=? AND o.status='active' AND r.id<>? AND r.venue_id=? AND r.status<>'cancelled'
			AND EXISTS(SELECT 1 FROM order_items x WHERE x.order_id=o.id) ORDER BY r.created_at DESC,r.id DESC LIMIT 1)
		ORDER BY sort_key(p.name)`, round.VenueID, userID, round.ID, round.VenueID)
	return lines, err
}

// SavedLine es un artículo ya guardado; el navegador lo combina con las cantidades sin guardar.
type SavedLine struct {
	ID    int64  `json:"id" db:"id"`
	Qty   int64  `json:"qty" db:"qty"`
	Name  string `json:"name" db:"name"`
	Price int64  `json:"price" db:"price"`
}

// LoadEditorData carga los artículos del local de la ronda (activos o ya pedidos en orderID), con búsqueda y paginación.
func (s *Server) LoadEditorData(r *http.Request, round *Round, orderID int64) (*EditorData, error) {
	d := &EditorData{Search: NewSearch(r, "Buscar artículo")}
	q := `SELECT p.*,EXISTS(SELECT 1 FROM product_photos f WHERE f.product_id=p.id) has_photo,COALESCE(oi.quantity,0) saved_quantity,
		COALESCE(oi.unit_price,p.unit_price) order_price,COALESCE(oi.product_name,p.name) display_name
		FROM products p LEFT JOIN order_items oi ON oi.product_id=p.id AND oi.order_id=?
		WHERE p.venue_id=? AND (p.active=1 OR oi.id IS NOT NULL)`
	args := []any{orderID, round.VenueID}
	if d.Search.Q != "" {
		q += " AND search_contains(COALESCE(oi.product_name,p.name),?)=1"
		args = append(args, d.Search.Q)
	}
	var products []PickerProduct
	if err := s.DB.SelectContext(r.Context(), &products, q+" ORDER BY p.category='',sort_key(p.category),sort_key(COALESCE(oi.product_name,p.name)),p.id", args...); err != nil {
		return nil, err
	}
	d.Count = len(products)
	for _, p := range products {
		if n := len(d.Groups); n == 0 || d.Groups[n-1].Name != p.Category {
			d.Groups = append(d.Groups, PickerGroup{Name: p.Category, Anchor: "categoria-" + strconv.Itoa(n+1)})
		}
		g := &d.Groups[len(d.Groups)-1]
		base, size := variantParts(p.DisplayName)
		if n := len(g.Items); size != "" && n > 0 && g.Items[n-1].Name == base && g.Items[n-1].Products[0].Size() != "" {
			g.Items[n-1].Products = append(g.Items[n-1].Products, p)
			continue
		}
		if size == "" {
			base = p.DisplayName
		}
		g.Items = append(g.Items, PickerItem{Name: base, Products: []PickerProduct{p}})
	}
	d.Saved = []SavedLine{}
	if orderID > 0 {
		items, err := s.LoadItems(r.Context(), []int64{orderID})
		if err != nil {
			return nil, err
		}
		for _, it := range items[orderID] {
			d.Saved = append(d.Saved, SavedLine{it.ProductID, it.Quantity, it.ProductName, it.UnitPrice})
			d.BaseTotal += it.Quantity * it.UnitPrice
		}
	}
	return d, nil
}

// ---------- Resumen y entrega ----------

// SummaryQuery agrupa los artículos pedidos (pedidos activos) de una ronda.
func SummaryQuery(roundID int64, search string) (string, []any) {
	q := "SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) quantity,SUM(i.quantity*i.unit_price) total FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.round_id=? AND o.status='active'"
	args := []any{roundID}
	if search != "" {
		q += " AND search_contains(i.product_name,?)=1"
		args = append(args, search)
	}
	return q + " GROUP BY i.product_id ORDER BY sort_key(product_name),i.product_id", args
}

// SummaryLine es un artículo agrupado del resumen.
type SummaryLine struct {
	ProductID   int64  `db:"product_id"`
	ProductName string `db:"product_name"`
	Quantity    int64  `db:"quantity"`
	Total       int64  `db:"total"`
}

// DeliveryLine compara lo pedido con lo recibido para un artículo.
type DeliveryLine struct {
	ProductID        int64  `db:"product_id"`
	ProductName      string `db:"product_name"`
	ExpectedQuantity int64  `db:"expected_quantity"`
	ReceivedQuantity int64  `db:"received_quantity"`
}

// DeliverySummary devuelve lo pedido y lo recibido por artículo en una ronda.
func DeliverySummary(ctx context.Context, q sqlx.QueryerContext, roundID int64) ([]DeliveryLine, error) {
	var lines []DeliveryLine
	err := sqlx.SelectContext(ctx, q, &lines, `SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) expected_quantity,
		COALESCE(MAX(d.quantity),0) received_quantity
		FROM order_items i JOIN orders o ON o.id=i.order_id
		LEFT JOIN delivery_received d ON d.round_id=o.round_id AND d.product_id=i.product_id
		WHERE o.round_id=? AND o.status='active' GROUP BY i.product_id ORDER BY sort_key(product_name)`, roundID)
	return lines, err
}

// UserHasLinks indica si la cuenta tiene pedidos, recepciones o revisiones asociadas.
func UserHasLinks(ctx context.Context, q sqlx.QueryerContext, id int64) (bool, error) {
	var found int
	err := sqlx.GetContext(ctx, q, &found, `SELECT EXISTS(SELECT 1 FROM orders WHERE user_id=?) OR EXISTS(SELECT 1 FROM rounds WHERE collector_id=?)
		OR EXISTS(SELECT 1 FROM orders WHERE cancelled_by=?) OR EXISTS(SELECT 1 FROM delivery_received WHERE received_by=?)
		OR EXISTS(SELECT 1 FROM guest_link_reviews WHERE reviewed_by=?) OR EXISTS(SELECT 1 FROM orders WHERE guest_reviewed_by=?)`, id, id, id, id, id, id)
	return found == 1, err
}

// ---------- Cliente e invitados ----------

// ClientIP es la dirección del cliente: la de la conexión, o la que informa el proxy de confianza.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if net.ParseIP(host) == nil {
		return ""
	}
	return host
}

// RepeatTotal es el importe del último pedido con los precios actuales.
func (d *EditorData) RepeatTotal() int64 {
	var t int64
	for _, l := range d.Repeat {
		t += l.Qty * l.Price
	}
	return t
}

// ShortDescription deja de la descripción lo que suma algo al nombre: sin la categoría,
// sin notas del menú importado ("… del menú", "… en el menú") y sin partes cuyas palabras ya están en el nombre.
func (p PickerProduct) ShortDescription() string {
	return shortDescription(p.DisplayName, p.Category, p.Description)
}

func shortDescription(displayName, category, description string) string {
	name := " " + strings.NewReplacer("-", " ", "·", " ").Replace(db.SortKey(displayName)) + " "
	var keep []string
	for i, part := range strings.Split(description, " · ") {
		part = strings.TrimSpace(part)
		key := db.SortKey(part)
		if part == "" || (i == 0 && part == category) || strings.Contains(key, "del menu") || strings.Contains(key, "en el menu") {
			continue
		}
		redundant := true
		for _, w := range strings.Fields(key) {
			if !strings.Contains(name, " "+w+" ") {
				redundant = false
				break
			}
		}
		if !redundant {
			keep = append(keep, part)
		}
	}
	return strings.Join(keep, " · ")
}
