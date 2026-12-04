package app

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// opsUserID devuelve el id de una cuenta por nombre.
func (a *testApp) opsUserID(name string) int64 {
	a.t.Helper()
	var id int64
	if err := a.S.DB.Get(&id, "SELECT id FROM users WHERE name=?", name); err != nil {
		a.t.Fatal(err)
	}
	return id
}

// opsRound crea una recepción del local 1 con fecha fija.
func (a *testApp) opsRound(collector int64, status string) int64 {
	a.t.Helper()
	res, err := a.S.DB.Exec("INSERT INTO rounds(collector_id,venue_id,venue_name,status,created_at) VALUES(?,1,'COCO LOLI',?,'2026-11-19 15:54:12')", collector, status)
	if err != nil {
		a.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

type opsItem struct {
	product  int64
	name     string
	price    int64
	quantity int64
}

// opsOrder crea un pedido con sus líneas (nombre y precio históricos).
func (a *testApp) opsOrder(round int64, user any, guest string, status string, paid int64, items ...opsItem) int64 {
	a.t.Helper()
	var token any
	if guest != "" {
		token = "token-" + guest
	}
	res, err := a.S.DB.Exec("INSERT INTO orders(round_id,user_id,status,paid_amount,guest_name,guest_token_hash) VALUES(?,?,?,?,?,?)", round, user, status, paid, guest, token)
	if err != nil {
		a.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	for _, it := range items {
		if _, err := a.S.DB.Exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(?,?,?,?,?)", id, it.product, it.name, it.price, it.quantity); err != nil {
			a.t.Fatal(err)
		}
	}
	return id
}

func mustContain(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Fatalf("falta %q en la respuesta", p)
		}
	}
}

func mustNotContain(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(body, p) {
			t.Fatalf("no debía aparecer %q en la respuesta", p)
		}
	}
}

func TestOpsSummary(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Organizador", true)
	person := a.login("Participante", false)
	adminID, personID := a.opsUserID("Organizador"), a.opsUserID("Participante")
	round := a.opsRound(adminID, "open")
	a.opsOrder(round, adminID, "", "active", 0, opsItem{1, "Açaí con frutas", 5000, 2}, opsItem{2, "Empanada de carne", 4000, 1})
	a.opsOrder(round, personID, "", "active", 0, opsItem{1, "Açaí con frutas", 5000, 3})
	a.opsOrder(round, nil, "Invitado", "cancelled", 0, opsItem{3, "NO_DEBE_SALIR_CANCELADO", 5000, 7})
	base := "/recepciones/" + itoa(round) + "/resumen"

	res := person.get(base)
	if res.Code != 200 {
		t.Fatalf("resumen: %d", res.Code)
	}
	mustContain(t, res.Body, "Resumen para el local", "Açaí con frutas", `<td class="amount">5</td>`, "G. 25.000", "Empanada de carne", "G. 4.000",
		`href="/recepciones/`+itoa(round)+`/reporte.pdf" target="_blank" rel="noopener" hx-boost="false"`, `aria-current="page">Resumen<span class="tab-long"> de artículos`)
	mustNotContain(t, res.Body, "NO_DEBE_SALIR_CANCELADO")

	res = admin.get(base + "?q=" + url.QueryEscape("A C A I CON FRUTAS"))
	mustContain(t, res.Body, "Açaí con frutas")
	mustNotContain(t, res.Body, "Empanada de carne")
	res = admin.get(base + "?q=inexistente")
	mustContain(t, res.Body, "No hay artículos para mostrar.")

	if res := a.newClient().get(base); res.Code != 303 || res.Location != "/" {
		t.Fatalf("sin sesión: %d %s", res.Code, res.Location)
	}
	if res := admin.get("/recepciones/999999/resumen"); res.Code != 404 {
		t.Fatalf("recepción inexistente: %d", res.Code)
	}
}

func TestOpsDelivery(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", false)
	person := a.login("Participante", false)
	admin := a.login("Admin", true)
	collectorID, personID := a.opsUserID("Organizador"), a.opsUserID("Participante")
	round := a.opsRound(collectorID, "open")
	a.opsOrder(round, collectorID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 2}, opsItem{2, "Açaí con frutas", 10000, 1})
	personOrder := a.opsOrder(round, personID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 2})
	base := "/recepciones/" + itoa(round) + "/entrega"
	received := func() int64 {
		var q int64
		a.S.DB.Get(&q, "SELECT COALESCE((SELECT quantity FROM delivery_received WHERE round_id=? AND product_id=1),-1)", round)
		return q
	}
	receive := func(c *client, form url.Values) response {
		c.get(base)
		return c.post(base, form)
	}

	if res := person.get(base); res.Code != 403 || !strings.Contains(res.Body, "Solo el receptor puede controlar esta entrega.") {
		t.Fatalf("participante en entrega: %d", res.Code)
	}
	if res := admin.get(base); res.Code != 200 {
		t.Fatalf("cualquier administrador controla la entrega: %d", res.Code)
	}
	res := person.post(base, url.Values{"product_id": {"1"}, "expected_quantity": {"4"}, "received_mode": {"all"}})
	mustContain(t, person.follow(res).Body, "Solo el receptor puede controlar esta entrega.")
	if received() != -1 {
		t.Fatal("un participante registró la entrega")
	}

	// Abierta: los pedidos todavía cambian, no se recibe.
	mustContain(t, collector.get(base).Body, "Cerrá la recepción para recibir la entrega.")
	mustNotContain(t, collector.get(base).Body, "Recibir toda la entrega")
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"4"}, "received_mode": {"all"}})
	mustContain(t, collector.follow(res).Body, "Cerrá la recepción para recibir la entrega.")
	if received() != -1 {
		t.Fatal("se recibió la entrega con la recepción abierta")
	}
	a.S.DB.MustExec("UPDATE rounds SET status='closed' WHERE id=?", round)

	page := collector.get(base)
	mustContain(t, page.Body, "Artículos de la entrega", "0 de 5 recibidas", `id="delivery-checklist"`, `aria-current="page">Entrega`)
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"4"}, "received_mode": {"quantity"}, "received_quantity": {"1"}})
	if res.Code != 303 || res.Location != base+"#delivery-checklist" || received() != 1 {
		t.Fatalf("entrega parcial: %d %s %d", res.Code, res.Location, received())
	}
	page = collector.follow(res)
	mustContain(t, page.Body, "Cambios guardados.", "Faltan 3", "1 de 5 recibidas", "Recibir toda la entrega")

	// Con búsqueda, vuelve a la misma vista.
	collector.get(base + "?q=empanada")
	res = collector.post(base, url.Values{"product_id": {"1"}, "expected_quantity": {"4"}, "received_mode": {"quantity"}, "received_quantity": {"2"}})
	if res.Location != base+"?q=empanada#delivery-checklist" || received() != 2 {
		t.Fatalf("conservar búsqueda: %s %d", res.Location, received())
	}

	a.S.DB.MustExec("UPDATE order_items SET quantity=3 WHERE order_id=?", personOrder)
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"4"}, "received_mode": {"all"}})
	mustContain(t, collector.follow(res).Body, "Los pedidos cambiaron")
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"quantity"}, "received_quantity": {"6"}})
	mustContain(t, collector.follow(res).Body, "«Cantidad recibida» no puede superar 5.")
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"quantity"}, "received_quantity": {"-1"}})
	mustContain(t, collector.follow(res).Body, "«Cantidad recibida» no puede ser negativo.")
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"otro"}})
	mustContain(t, collector.follow(res).Body, "Acción de recepción inválida.")
	res = receive(collector, url.Values{"product_id": {"3"}, "expected_quantity": {"1"}, "received_mode": {"all"}})
	mustContain(t, collector.follow(res).Body, "Este artículo ya no está en los pedidos activos.")
	if received() != 2 {
		t.Fatal("una validación fallida cambió la entrega")
	}
	receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"all"}})
	receive(collector, url.Values{"product_id": {"2"}, "expected_quantity": {"1"}, "received_mode": {"all"}})
	mustContain(t, collector.get(base).Body, "Entrega completa", "6 de 6 recibidas", "Completo")

	// Búsqueda flexible por nombre.
	page = collector.get(base + "?q=" + url.QueryEscape(" A\tC A I CON FRUTAS "))
	mustContain(t, page.Body, "Açaí con frutas")
	mustNotContain(t, page.Body, "<strong>Empanada de jamón</strong>")

	// Cerrado: se sigue registrando. Cancelado: se bloquea.
	if res := receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"quantity"}, "received_quantity": {"4"}}); res.Code != 303 || received() != 4 {
		t.Fatalf("entrega después del cierre: %d %d", res.Code, received())
	}
	a.S.DB.MustExec("UPDATE rounds SET status='cancelled' WHERE id=?", round)
	res = receive(collector, url.Values{"product_id": {"1"}, "expected_quantity": {"5"}, "received_mode": {"all"}})
	mustContain(t, collector.follow(res).Body, "No se puede recibir una entrega cancelada.", "La recepción está cancelada.")
	mustNotContain(t, collector.get(base).Body, "Recibir toda la entrega", ">Recibir</button>")
	if received() != 4 {
		t.Fatal("se modificó una entrega cancelada")
	}

	empty := a.opsRound(collectorID, "open")
	mustContain(t, collector.get("/recepciones/"+itoa(empty)+"/entrega").Body, "No hay artículos de pedidos activos para recibir.")
}

func TestOpsCollections(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", false)
	a.login("Otro organizador", false)
	person := a.login("Participante", false)
	admin := a.login("Admin", true)
	collectorID, otherID, personID := a.opsUserID("Organizador"), a.opsUserID("Otro organizador"), a.opsUserID("Participante")

	if res := person.get("/cobranzas"); res.Code != 200 || !strings.Contains(res.Body, ">Cobranzas</a>") {
		t.Fatalf("participante en cobranzas: %d", res.Code)
	}
	if res := admin.get("/cobranzas"); res.Code != 200 || !strings.Contains(res.Body, ">Cobranzas</a>") || !strings.Contains(res.Body, "No hay saldos pendientes") {
		t.Fatalf("administrador sin recepciones: %d", res.Code)
	}

	r1 := a.opsRound(collectorID, "closed")
	a.S.DB.MustExec("UPDATE rounds SET created_at='2026-11-18 10:00:00' WHERE id=?", r1)
	a.opsOrder(r1, collectorID, "", "active", 10000, opsItem{1, "Empanada de jamón", 5000, 2})
	partial := a.opsOrder(r1, personID, "", "active", 3000, opsItem{1, "Empanada de jamón", 5000, 2})
	a.opsOrder(r1, nil, "Jo el Pérez", "active", 0, opsItem{2, "Empanada de carne", 5000, 1})
	a.opsOrder(r1, nil, "Cancelado", "cancelled", 0, opsItem{2, "Empanada de carne", 5000, 9})
	r2 := a.opsRound(otherID, "open")
	a.opsOrder(r2, otherID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 1})
	r3 := a.opsRound(collectorID, "cancelled")
	a.opsOrder(r3, personID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 4})

	res := collector.get("/recepciones/" + itoa(r1) + "/cobranzas")
	if res.Code != 200 {
		t.Fatalf("cobranzas del organizador: %d", res.Code)
	}
	b := res.Body
	mustContain(t, b, "Participante", "Jo el Pérez", "Parcial", "Pendiente", "Cerrada",
		`2 ×</span> Empanada de jamón`, "G. 12.000", "G. 13.000", `Con saldo <span class="count">2</span>`, `Todos <span class="count">3</span>`,
		`name="return_to" value="collections"`, `name="collection_round" value="`+itoa(r1)+`"`, `name="collection_status" value="pending"`,
		`action="/recepciones/`+itoa(r1)+`/pedidos/`+itoa(partial)+`/pago"`)
	mustNotContain(t, b, "<strong>Organizador</strong>", "Cancelado</strong>")

	b = collector.get("/cobranzas?round=" + itoa(r1) + "&status=all").Body
	mustContain(t, b, "<strong>Organizador</strong>", "Pagado", `name="collection_status" value="all"`)

	b = collector.get("/cobranzas?round=" + itoa(r1) + "&q=" + url.QueryEscape("j o e l p e r e z")).Body
	mustContain(t, b, "Jo el Pérez")
	mustNotContain(t, b, "<strong>Participante</strong>")

	// Las cobranzas de otra recepción se consultan sin poder registrar pagos.
	b = collector.get("/cobranzas?round=" + itoa(r2)).Body
	mustContain(t, b, "<strong>Otro organizador</strong>", "Pendiente")
	mustNotContain(t, b, "/pago\"", "Otro importe", "Cobrar G.")
	b = person.get("/recepciones/" + itoa(r1) + "/cobranzas").Body
	mustContain(t, b, "<strong>Participante</strong>", "Jo el Pérez", "G. 13.000")
	mustNotContain(t, b, "/pago\"", "Otro importe", "Cobrar G.")
	if page := person.follow(person.post("/recepciones/"+itoa(r1)+"/pedidos/"+itoa(partial)+"/pago", url.Values{"payment_mode": {"paid"}})); page.Code == 200 && strings.Contains(page.Body, "Pago registrado") {
		t.Fatal("un participante registró un pago")
	}
	var paid int64
	a.S.DB.Get(&paid, "SELECT paid_amount FROM orders WHERE id=?", partial)
	if paid != 3000 {
		t.Fatalf("un participante cambió un pago: %d", paid)
	}
	if res := admin.get("/cobranzas?round=999999"); res.Code != 404 || !strings.Contains(res.Body, "Pedido inexistente.") {
		t.Fatalf("recepción inexistente: %d", res.Code)
	}
	b = collector.get("/cobranzas?status=all").Body
	mustContain(t, b, roundMark(r1), roundMark(r2))
	mustNotContain(t, b, roundMark(r3))

	b = admin.get("/cobranzas?status=all").Body
	mustContain(t, b, "Control de cobranzas", roundMark(r1), roundMark(r2))
	mustNotContain(t, b, roundMark(r3))
	b = admin.get("/cobranzas?round=" + itoa(r1)).Body
	mustContain(t, b, `aria-current="page">Cobranzas`)

	// Pagado de más: queda a devolver, sin signo menos.
	a.S.DB.MustExec("UPDATE orders SET paid_amount=12000 WHERE id=?", partial)
	b = collector.get("/cobranzas?round=" + itoa(r1)).Body
	mustContain(t, b, "A devolver", "Devolver G. 2.000")
	mustNotContain(t, b, "G. -2.000")
	// Un pedido cancelado con pagos aparece a devolver y se salda devolviendo todo.
	cancelled := a.opsOrder(r1, nil, "Devuelto", "cancelled", 4000, opsItem{1, "Empanada de jamón", 5000, 1})
	b = collector.get("/cobranzas?round=" + itoa(r1)).Body
	mustContain(t, b, "Devuelto", `<span class="badge cancelled">Cancelado</span>`, "Devolver G. 4.000", "G. 6.000")
	collector.post("/recepciones/"+itoa(r1)+"/pedidos/"+itoa(cancelled)+"/pago", url.Values{"payment_mode": {"paid"}})
	var refunded int64
	a.S.DB.Get(&refunded, "SELECT paid_amount FROM orders WHERE id=?", cancelled)
	if refunded != 0 {
		t.Fatalf("la devolución no saldó el pedido cancelado: %d", refunded)
	}
	// Con saldo incluye lo que hay que devolver.
	mustContain(t, collector.get("/cobranzas?round="+itoa(r1)).Body, "<strong>Participante</strong>")
}

func TestOpsPending(t *testing.T) {
	a := newTestApp(t)
	a.login("Organizador", false)
	person := a.login("Participante", false)
	collectorID, personID := a.opsUserID("Organizador"), a.opsUserID("Participante")

	mustContain(t, person.get("/pendientes").Body, "Mis pedidos pendientes", "Estás al día. No tenés pedidos con saldo pendiente.")
	round := a.opsRound(collectorID, "open")
	order := a.opsOrder(round, personID, "", "active", 3000, opsItem{1, "Empanada de jamón", 5000, 2})
	a.opsOrder(round, collectorID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 8})
	cancelled := a.opsRound(collectorID, "cancelled")
	a.opsOrder(cancelled, personID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 4})

	b := person.get("/pendientes").Body
	mustContain(t, b, `id="my-pending-orders"`, "19/11/2026 15:54", `2 ×</span> Empanada de jamón`, "G. 7.000", roundMark(round))
	mustNotContain(t, b, roundMark(cancelled), "4 × Empanada")
	a.S.DB.MustExec("UPDATE orders SET paid_amount=10000 WHERE id=?", order)
	mustNotContain(t, person.get("/pendientes").Body, `id="my-pending-orders"`)
}

// opsTypst busca Typst en tools/typst o en el PATH.
func opsTypst(t *testing.T) string {
	t.Helper()
	if p, err := filepath.Abs("../../tools/typst"); err == nil {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("typst"); err == nil {
		return p
	}
	t.Skip("Typst no está disponible (tools/typst ni PATH)")
	return ""
}

func TestOpsSummaryReport(t *testing.T) {
	typst := opsTypst(t)
	a := newTestApp(t)
	a.S.Config.Typst = typst
	admin := a.login("Organizador", true)
	person := a.login("Participante", false)
	adminID, personID := a.opsUserID("Organizador"), a.opsUserID("Participante")
	round := a.opsRound(adminID, "open")
	var items []opsItem
	for i := int64(1); i <= 35; i++ {
		name := "Producto reporte " + itoa(100 + i)[1:]
		switch i {
		case 1:
			name = "Açaí clásico con frutas"
		case 3:
			name = "Texto literal $(touch injected) #[x] \"comillas\""
		}
		items = append(items, opsItem{i, name, 1000 + i, 1})
	}
	order := a.opsOrder(round, adminID, "", "active", 0, items...)
	a.opsOrder(round, personID, "", "active", 0, opsItem{1, "Açaí clásico con frutas", 1001, 2})
	a.opsOrder(round, nil, "Cancelado", "cancelled", 0, opsItem{36, "NO_DEBE_SALIR_CANCELADO", 9999, 7})
	a.S.DB.MustExec("UPDATE products SET unit_price=9000,name='Nombre nuevo' WHERE id=1")
	path := "/recepciones/" + itoa(round) + "/reporte.pdf"

	if res := a.newClient().get(path); res.Code != 303 || strings.HasPrefix(res.Body, "%PDF-") {
		t.Fatalf("el reporte requiere sesión: %d", res.Code)
	}
	pdf := admin.get(path + "?q=inexistente&p=5")
	if pdf.Code != 200 || !strings.HasPrefix(pdf.Body, "%PDF-") {
		t.Fatalf("PDF: %d %.200s", pdf.Code, pdf.Body)
	}
	if pdf.Header.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdf.Header.Get("Content-Disposition"), "inline;") {
		t.Fatalf("encabezados: %v", pdf.Header)
	}
	if _, err := os.Stat("injected"); err == nil {
		t.Fatal("un nombre ejecutó un comando")
	}
	if pdftotext, err := exec.LookPath("pdftotext"); err == nil {
		cmd := exec.Command(pdftotext, "-layout", "-", "-")
		cmd.Stdin = strings.NewReader(pdf.Body)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		text := string(out)
		// Solo el local, los artículos y sus cantidades.
		mustContain(t, text, "COCO LOLI", "Açaí clásico con frutas", "Producto reporte 35", "$(touch injected) #[x]")
		mustNotContain(t, text, "NO_DEBE_SALIR_CANCELADO", "Nombre nuevo", "Recepción", "Abierta", "TOTAL", "Total", "G.", "37.632")
		if !regexp.MustCompile(`\b3 ×\s+Açaí clásico con frutas`).MatchString(text) {
			t.Fatalf("cantidad del artículo agrupado:\n%s", text)
		}
	}

	// Caché compartida entre personas con acceso al resumen.
	cache := filepath.Join(a.S.Config.DataDir, "reports", "cache")
	files, _ := filepath.Glob(filepath.Join(cache, "*.pdf"))
	if len(files) != 1 {
		t.Fatalf("archivos en caché: %v", files)
	}
	if again := person.get(path); again.Body != pdf.Body {
		t.Fatal("no se reutilizó la copia en caché")
	}
	// Cambiar los pedidos invalida la caché.
	a.S.DB.MustExec("UPDATE order_items SET quantity=5 WHERE order_id=? AND product_id=1", order)
	updated := admin.get(path)
	if !strings.HasPrefix(updated.Body, "%PDF-") || updated.Body == pdf.Body {
		t.Fatal("el reporte no se renovó al cambiar los pedidos")
	}

	// Límite de generaciones simultáneas.
	empty := a.opsRound(adminID, "closed")
	emptyPath := "/recepciones/" + itoa(empty) + "/reporte.pdf"
	a.S.reports.TryAcquire()
	a.S.reports.TryAcquire()
	busy := admin.get(emptyPath)
	a.S.reports.Release()
	a.S.reports.Release()
	if busy.Code != 429 || busy.Header.Get("Retry-After") != "3" || !strings.Contains(busy.Body, "Hay reportes generándose. Volvé a intentar en unos segundos.") {
		t.Fatalf("límite: %d", busy.Code)
	}
	// Mientras está ocupado, una copia en caché se sigue entregando.
	a.S.reports.TryAcquire()
	a.S.reports.TryAcquire()
	cached := admin.get(path)
	a.S.reports.Release()
	a.S.reports.Release()
	if cached.Code != 200 || cached.Body != updated.Body {
		t.Fatalf("caché con el límite ocupado: %d", cached.Code)
	}

	res := admin.get(emptyPath)
	if res.Code != 200 || !strings.HasPrefix(res.Body, "%PDF-") {
		t.Fatalf("pedido vacío: %d", res.Code)
	}
	if pdftotext, err := exec.LookPath("pdftotext"); err == nil {
		cmd := exec.Command(pdftotext, "-", "-")
		cmd.Stdin = bytes.NewReader([]byte(res.Body))
		out, _ := cmd.Output()
		mustContain(t, string(out), "No hay artículos en los pedidos activos.")
	}
	if res := admin.get("/recepciones/999999/reporte.pdf"); res.Code != 404 {
		t.Fatalf("recepción inexistente: %d", res.Code)
	}
	tmps, _ := filepath.Glob(filepath.Join(os.TempDir(), "meriendax-report-*"))
	if len(tmps) != 0 {
		t.Fatalf("quedaron carpetas temporales: %v", tmps)
	}
}

func TestOpsSummaryReportFailure(t *testing.T) {
	a := newTestApp(t)
	a.S.Config.Typst = filepath.Join(t.TempDir(), "no-existe")
	admin := a.login("Organizador", true)
	round := a.opsRound(a.opsUserID("Organizador"), "open")
	res := admin.get("/recepciones/" + itoa(round) + "/reporte.pdf")
	if res.Code != 500 || !strings.Contains(res.Body, "No se pudo generar el reporte. Volvé a intentar o avisá al administrador.") {
		t.Fatalf("sin Typst: %d", res.Code)
	}
}

// roundMark es la numeración visible de una recepción: "Recepción 001".
func roundMark(id int64) string { return fmt.Sprintf("Recepción %03d", id) }

func TestOpsDeliveryEverything(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", false)
	collectorID := a.opsUserID("Organizador")
	round := a.opsRound(collectorID, "closed")
	a.opsOrder(round, collectorID, "", "active", 0, opsItem{1, "Empanada de jamón", 5000, 2}, opsItem{2, "Açaí con frutas", 10000, 1})
	base := "/recepciones/" + itoa(round) + "/entrega"
	collector.get(base)
	res := collector.post(base, url.Values{"received_mode": {"everything"}, "expected_total": {"2"}})
	mustContain(t, collector.follow(res).Body, "Los pedidos cambiaron.")
	collector.get(base)
	res = collector.post(base, url.Values{"received_mode": {"everything"}, "expected_total": {"3"}})
	mustContain(t, collector.follow(res).Body, "Entrega completa", "3 de 3 recibidas")
	mustNotContain(t, collector.get(base).Body, "Recibir toda la entrega")
}
