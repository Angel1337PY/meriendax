package app

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// roundsMsg envía un POST desde la pantalla referer y devuelve la pantalla siguiente con su mensaje.
func roundsMsg(c *client, referer, path string, form url.Values) string {
	c.a.t.Helper()
	c.get(referer)
	form.Del("csrf") // los formularios se reutilizan entre cuentas
	res := c.post(path, form)
	if res.Code != http.StatusSeeOther {
		c.a.t.Fatalf("POST %s: se esperaba 303, llegó %d", path, res.Code)
	}
	return c.follow(res).Body
}

// roundsOK envía un POST que debe guardarse y devuelve la redirección.
func roundsOK(c *client, path string, form url.Values) response {
	c.a.t.Helper()
	if c.last == "/ingresar" {
		c.get("/") // el token CSRF cambia al iniciar sesión
	}
	form.Del("csrf") // los formularios se reutilizan entre cuentas
	res := c.post(path, form)
	if res.Code != http.StatusSeeOther {
		c.a.t.Fatalf("POST %s: %d", path, res.Code)
	}
	if page := c.get(res.Location); !strings.Contains(page.Body, "Cambios guardados.") && !strings.Contains(page.Body, "Cobraste ") && !strings.Contains(page.Body, "Devolviste ") && !strings.Contains(page.Body, "Corregiste lo cobrado") && !strings.Contains(page.Body, "Sin cambios en el pago") {
		c.a.t.Fatalf("POST %s no guardó: %s", path, roundsAlert(page.Body))
	}
	return res
}

var roundsAlertPattern = regexp.MustCompile(`class="alert [a-z]+" role="[a-z]+">([^<]*)<`)

func roundsAlert(body string) string {
	if m := roundsAlertPattern.FindStringSubmatch(body); m != nil {
		return m[1]
	}
	return ""
}

func roundsQty(pairs ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set("quantity["+pairs[i]+"]", pairs[i+1])
	}
	return v
}

func (a *testApp) roundsInt(q string, args ...any) int64 {
	a.t.Helper()
	var n int64
	if err := a.S.DB.Get(&n, q, args...); err != nil {
		a.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (a *testApp) roundsStr(q string, args ...any) string {
	a.t.Helper()
	var s string
	if err := a.S.DB.Get(&s, q, args...); err != nil {
		a.t.Fatalf("%s: %v", q, err)
	}
	return s
}

func roundsExpect(t *testing.T, ok bool, msg string) {
	t.Helper()
	if !ok {
		t.Fatal(msg)
	}
}

func TestRoundsLifecycle(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("ANGEL", true)
	person := a.login("Persona prueba", false)

	body := roundsMsg(admin, "/recepciones/nueva", "/recepciones", url.Values{"venue_id": {"1"}, "observation": {strings.Repeat("x", 4001)}})
	roundsExpect(t, strings.Contains(body, "«Observación» admite hasta 4000 caracteres.") && a.roundsInt("SELECT COUNT(*) FROM rounds") == 0, "valida el límite de observación sin crear el pedido")

	observation := "Solo efectivo. Cierre a las 16:00.\n<script>alert('prueba')</script>"
	res := roundsOK(admin, "/recepciones", url.Values{"venue_id": {"1"}, "observation": {observation}})
	roundsExpect(t, res.Location == "/recepciones/1", "la apertura lleva al pedido nuevo: "+res.Location)
	roundsExpect(t, a.roundsStr("SELECT observation FROM rounds WHERE id=1") == observation, "observación guardada con sus saltos de línea")
	page := person.get("/recepciones/1").Body
	roundsExpect(t, strings.Contains(page, "Solo efectivo. Cierre a las 16:00.") && strings.Contains(page, "Observación del organizador"), "todos ven la observación")
	roundsExpect(t, strings.Contains(page, "&lt;script&gt;") && !strings.Contains(page, "<script>alert("), "observación como texto seguro")

	a.S.DB.Exec("UPDATE rounds SET created_at='2026-11-19 15:54:12' WHERE id=1")
	home := admin.get("/").Body
	roundsExpect(t, strings.Contains(home, ">Historial</a>") && strings.Contains(home, "Recepción 001") && strings.Contains(home, "19/11/2026 15:54"), "inicio con recepción activa y fecha")
	roundsExpect(t, strings.Contains(person.get("/").Body, "Elegir mi merienda"), "inicio de la persona con la recepción activa")
	roundsExpect(t, person.get("/recepciones/nueva").Code == http.StatusForbidden, "una persona no organiza recepciones")
	roundsExpect(t, strings.Contains(admin.get("/recepciones/nueva").Body, "Ver pedido activo"), "organizar indica la recepción activa")
	editor := person.get("/recepciones/1/personas/2").Body
	roundsExpect(t, strings.Contains(editor, `<ul class="menu-grid"`) && strings.Contains(editor, `name="q"`) && strings.Contains(editor, `class="order-form"`) && strings.Contains(editor, `id="order-total"`), "editor con listado, buscador y total en vivo")

	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/nueva", "/recepciones", url.Values{"venue_id": {"1"}}), "Ya hay un pedido abierto"), "rechaza un segundo pedido abierto")

	own := roundsQty("1", "2")
	own.Set("notes", "Sin aderezos")
	roundsOK(admin, "/recepciones/1/personas/1", own)
	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2"))
	roundsExpect(t, a.roundsInt("SELECT SUM(quantity*unit_price) FROM order_items") == 20000, "totales calculados")
	roundsExpect(t, regexp.MustCompile(`(?s)id="my-pending-orders".*?Empanada de jamón.*?G\. 10\.000`).MatchString(person.get("/pendientes").Body), "saldo personal con detalle")
	home = person.get("/").Body
	roundsExpect(t, !strings.Contains(home, `id="my-pending-orders"`) && regexp.MustCompile(`(?s)class="home-mine".*?Saldo</span><strong class="owed">G\. 10\.000`).MatchString(home), "inicio muestra el saldo de la recepción activa una sola vez")

	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2", "2", "1"))
	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2"))
	roundsExpect(t, a.roundsInt("SELECT COUNT(*) FROM order_items WHERE order_id=2") == 1, "sin quantity_scope reemplaza el pedido completo")

	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1", "/recepciones/1/pedidos/1/cancelar", nil), "Solo el administrador"), "participante no cancela pedidos ajenos")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1", "/recepciones/1/personas/1", roundsQty("1", "9")), "Solo podés modificar tu pedido"), "autorización de edición en el servidor")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"paid"}}), "Solo el receptor"), "participante no puede cobrar")

	res = roundsOK(admin, "/recepciones/1/pedidos/2/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"3000"}, "payment_method": {"Efectivo"}})
	roundsExpect(t, res.Location == "/recepciones/1" && a.roundsInt("SELECT paid_amount FROM orders WHERE id=2") == 3000, "pago parcial")
	roundsExpect(t, regexp.MustCompile(`(?s)id="my-pending-orders".*?G\. 7\.000`).MatchString(person.get("/pendientes").Body), "saldo personal descuenta el pago parcial")

	byCollector := roundsQty("1", "3")
	byCollector.Set("notes", "Modificado por receptor")
	roundsOK(admin, "/recepciones/1/personas/2", byCollector)
	a.S.DB.Exec("UPDATE products SET unit_price=7000 WHERE id=1")
	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2"))
	roundsExpect(t, a.roundsInt("SELECT unit_price FROM order_items WHERE order_id=2") == 5000, "conserva el precio histórico")

	res = roundsOK(admin, "/recepciones/1/pedidos/2/pago", url.Values{"payment_mode": {"paid"}, "payment_method": {"Transferencia"}, "return_to": {"collections"}, "collection_round": {"1"}, "collection_status": {"pending"}})
	roundsExpect(t, res.Location == "/recepciones/1/cobranzas?status=pending" && a.roundsInt("SELECT paid_amount FROM orders WHERE id=2") == 10000, "pagado exacto vuelve a cobranzas: "+res.Location)
	roundsExpect(t, !strings.Contains(person.get("/").Body, `id="my-pending-orders"`), "sin deuda al pagar")
	roundsOK(admin, "/recepciones/1/pedidos/2/pago", url.Values{"payment_mode": {"pending"}})
	roundsExpect(t, a.roundsInt("SELECT paid_amount FROM orders WHERE id=2") == 0, "marcar pendiente")

	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/cerrar", nil), "Cambios guardados."), "cierre")
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=1") == "closed", "recepción cerrada")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1", "/recepciones/1/personas/2", roundsQty("1", "1")), "ya no admite cambios"), "formulario anterior al cierre rechazado")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/cerrar", nil), "Este pedido ya terminó."), "no se cierra dos veces")
	roundsOK(admin, "/recepciones/1/pedidos/2/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"12000"}, "payment_method": {"Efectivo"}})
	home = person.get("/").Body
	roundsExpect(t, strings.Contains(home, "A devolver G. 2.000") && !strings.Contains(home, `<strong class="debt-total">`), "un saldo a favor se ve como a devolver, no como deuda")
	roundsExpect(t, strings.Contains(admin.get("/recepciones/1").Body, "Devolver G. 2.000"), "muestra el saldo a devolver")

	otherAdmin := a.login("Otro admin", true)
	roundsOK(otherAdmin, "/recepciones", url.Values{"venue_id": {"1"}})
	roundsOK(person, "/recepciones/2/personas/2", roundsQty("1", "1"))
	roundsExpect(t, strings.Contains(admin.get("/recepciones/2").Body, `action="/recepciones/2/cerrar"`), "otro administrador ve Cerrar pedido")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/2", "/recepciones/2/cerrar", nil), "Solo el receptor de este pedido puede realizar esta acción."), "una persona no cierra recepciones")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/2", "/recepciones/2/cerrar", nil), "Cambios guardados."), "cualquier administrador cierra una recepción ajena")
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=2") == "closed", "recepción ajena cerrada por otro administrador")
	roundsOK(admin, "/recepciones/2/cancelar", nil)
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=2") == "cancelled", "el administrador cancela una recepción cerrada ajena")
	roundsExpect(t, !strings.Contains(person.get("/").Body, `<strong class="debt-total">`), "recepción cancelada no genera deuda")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/2", "/recepciones/2/pedidos/3/pago", url.Values{"payment_mode": {"paid"}}), "Solo el receptor"), "una persona no registra pagos")

	roundsOK(admin, "/recepciones/1/pedidos/2/cancelar", nil)
	roundsExpect(t, a.roundsStr("SELECT status FROM orders WHERE id=2") == "cancelled" && a.roundsInt("SELECT paid_amount FROM orders WHERE id=2") == 12000 && a.roundsInt("SELECT COUNT(*) FROM order_items WHERE order_id=2") == 1, "cancelación individual conserva importe y líneas")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/2/cancelar", nil), "El pedido ya está cancelado."), "no se cancela dos veces")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/2/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"1"}}), "pedido cancelado"), "pedido cancelado bloquea pagos")
	page = admin.get("/recepciones/1").Body
	roundsExpect(t, strings.Contains(page, "A devolver") && strings.Contains(page, "Cancelado el") && strings.Contains(page, "Devolver G. 12.000") && !strings.Contains(page, "G. -12.000"), "vista indica cancelación e importe a devolver")
	roundsOK(admin, "/recepciones/1/cancelar", nil)
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=1") == "cancelled", "el administrador cancela una recepción cerrada")

	hist := admin.get("/historial?status=cancelled").Body
	roundsExpect(t, strings.Contains(hist, "Recepción 001") && strings.Contains(hist, "Recepción 002") && strings.Contains(hist, "Cancelada"), "historial filtra por estado")
	roundsExpect(t, !strings.Contains(admin.get("/historial?status=open").Body, "Recepción 001"), "historial excluye otros estados")
	roundsExpect(t, strings.Contains(admin.get("/historial?q=otro").Body, "Recepción 002") && !strings.Contains(admin.get("/historial?q=otro").Body, "Recepción 001"), "historial busca por organizador")
}

func TestRoundsRepeatOrders(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("ANGEL", true)
	person := a.login("Persona prueba", false)
	other := a.login("Otra persona", false)
	roundsOK(admin, "/recepciones", url.Values{"venue_id": {"1"}})
	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2"))
	roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"3000"}, "payment_method": {"Efectivo"}})
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1/personas/2", "/recepciones/1/personas/2", roundsQty("1", "0")), "registrar la devolución"), "no elimina un pedido con pagos")
	roundsOK(admin, "/recepciones/1/pedidos/1/cancelar", nil)
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=1") == "open", "la recepción permanece abierta")
	screen := person.get("/recepciones/1/personas/2")
	roundsExpect(t, screen.Code == 200 && strings.Contains(screen.Body, "podés elegir artículos para uno nuevo"), "editor abierto aunque haya un cancelado")
	roundsExpect(t, strings.Contains(screen.Body, `<output id="order-total">G. 0</output>`), "el nuevo pedido no arrastra el total cancelado")
	roundsExpect(t, other.get("/recepciones/1/personas/3").Code == 200, "la cancelación no bloquea a los demás")
	form := roundsQty("1", "2")
	form.Set("quantity_scope", "page")
	form.Set("notes", "Nuevo pedido")
	roundsOK(person, "/recepciones/1/personas/2", form)
	newID := a.roundsInt("SELECT id FROM orders WHERE round_id=1 AND user_id=2 AND status='active'")
	roundsExpect(t, newID != 1 && a.roundsInt("SELECT paid_amount FROM orders WHERE id=?", newID) == 0, "nuevo pedido con cobros independientes")
	roundsExpect(t, a.roundsInt("SELECT paid_amount FROM orders WHERE id=1") == 3000 && a.roundsInt("SELECT COUNT(*) FROM order_items WHERE order_id=1") == 1, "el cancelado conserva importe y artículos")
	form.Set("quantity[1]", "3")
	roundsOK(person, "/recepciones/1/personas/2", form)
	roundsExpect(t, a.roundsInt("SELECT COUNT(*) FROM orders WHERE round_id=1 AND user_id=2 AND status='active'") == 1, "no duplica el pedido activo")
	roundsOK(admin, "/recepciones/1/cerrar", nil)
	roundsExpect(t, person.get("/recepciones/1/personas/2").Code == http.StatusConflict, "cerrada no permite elegir artículos")
	roundsOK(admin, "/recepciones/1/cancelar", nil)
	cancelled := person.get("/recepciones/1/personas/2")
	roundsExpect(t, cancelled.Code == http.StatusConflict && strings.Contains(cancelled.Body, "la recepción está cancelada"), "distingue la cancelación de la recepción")
}

func TestRoundsClosedPayments(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", true)
	other := a.login("Otro organizador", true)
	person := a.login("Participante", false)
	admin := a.login("Administrador", true)
	paid := func(id int) int64 { return a.roundsInt("SELECT paid_amount FROM orders WHERE id=?", id) }

	roundsOK(collector, "/recepciones", url.Values{"venue_id": {"1"}})
	form := roundsQty("1", "2")
	form.Set("notes", "Conservar detalle")
	roundsOK(person, "/recepciones/1/personas/3", form)
	roundsOK(collector, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"3000"}})
	roundsOK(collector, "/recepciones/1/cerrar", nil)
	for _, c := range []*client{collector, admin} {
		roundsExpect(t, strings.Contains(c.get("/recepciones/1").Body, "Registrar pago"), "organizador y administrador ven el pago después del cierre")
	}
	roundsOK(collector, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"paid"}})
	roundsExpect(t, paid(1) == 10000, "marca pagado después del cierre")
	roundsOK(collector, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"pending"}})
	roundsExpect(t, paid(1) == 0, "vuelve a pendiente")
	roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"4000"}, "payment_method": {"Transferencia"}})
	roundsExpect(t, paid(1) == 4000, "administrador registra pago en recepción ajena cerrada")
	roundsExpect(t, !strings.Contains(person.get("/recepciones/1").Body, "Registrar pago"), "participante sin controles de cobro")
	roundsExpect(t, strings.Contains(roundsMsg(person, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"pending"}, "is_admin": {"1"}}), "Solo el receptor") && paid(1) == 4000, "no se falsifica el rol")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"-1"}}), "«Cobrado en total» no puede ser negativo.") && paid(1) == 4000, "rechaza importes negativos")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"otro"}}), "Estado de pago inválido."), "rechaza modos desconocidos")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/personas/3", roundsQty("1", "99")), "recepción está cerrada") && a.roundsInt("SELECT quantity FROM order_items WHERE order_id=1") == 2, "el cobro no reabre los artículos")
	roundsExpect(t, a.roundsStr("SELECT status FROM rounds WHERE id=1") == "closed", "los pagos no reabren la recepción")

	roundsOK(other, "/recepciones", url.Values{"venue_id": {"1"}})
	roundsOK(person, "/recepciones/2/personas/3", roundsQty("1", "1"))
	roundsOK(other, "/recepciones/2/cerrar", nil)
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/2", "/recepciones/2/pedidos/1/pago", url.Values{"payment_mode": {"pending"}}), "Pedido inexistente") && paid(1) == 4000, "no mezcla pedidos de otra recepción")
	res := roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"pending"}, "return_to": {"collections"}, "collection_round": {"1"}, "collection_status": {"all"}})
	roundsExpect(t, res.Location == "/recepciones/1/cobranzas?status=all" && paid(1) == 0, "conserva filtro y recepción al volver a cobranzas")

	a.S.DB.Exec("UPDATE users SET is_admin=0 WHERE id=4")
	roundsExpect(t, !strings.Contains(admin.get("/recepciones/1").Body, "Registrar pago"), "revocar administración retira controles de pago")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"paid"}}), "Solo el receptor") && paid(1) == 0, "el permiso se comprueba en cada guardado")
	a.S.DB.Exec("UPDATE users SET is_admin=1 WHERE id=4")
	roundsOK(admin, "/recepciones/1/pedidos/1/cancelar", nil)
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"5000"}}), "pedido cancelado"), "no se cobra un pedido cancelado")
	a.S.DB.Exec("UPDATE orders SET paid_amount=3000 WHERE id=1")
	roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"paid"}})
	roundsExpect(t, paid(1) == 0, "devolver lo cobrado salda un pedido cancelado")
	roundsOK(admin, "/recepciones/2/cancelar", nil)
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/2", "/recepciones/2/pedidos/2/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"5000"}}), "pedido cancelado") && paid(2) == 0, "recepción cancelada bloquea pagos al administrador")
	roundsExpect(t, !strings.Contains(admin.get("/recepciones/2").Body, "Registrar pago"), "sin controles de pago en recepción cancelada")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/2", "/recepciones/2/cancelar", nil), "Este pedido ya terminó."), "no se cancela dos veces")
}

func TestRoundsCollectorOrders(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", true)
	joel := a.login("Joel", false)
	other := a.login("Participante", false)
	admin := a.login("Admin ajeno", true)
	a.S.DB.Exec("INSERT INTO users(name,password_hash,approval_status) VALUES('Pendiente','x','pending')")

	roundsOK(collector, "/recepciones", url.Values{"venue_id": {"1"}})
	roundsExpect(t, strings.Contains(collector.get("/recepciones/1").Body, "Agregar pedido para otra persona"), "el organizador ve el botón")
	roundsExpect(t, !strings.Contains(other.get("/recepciones/1").Body, "Agregar pedido para otra persona"), "un participante no ve el botón")
	roundsExpect(t, other.get("/recepciones/1/agregar").Code == http.StatusForbidden, "un participante no accede al selector")
	roundsExpect(t, admin.get("/recepciones/1/agregar").Code == 200 && strings.Contains(admin.get("/recepciones/1").Body, "Agregar pedido para otra persona"), "un administrador accede al selector")
	list := collector.get("/recepciones/1/agregar?q=jOeL")
	roundsExpect(t, list.Code == 200 && strings.Contains(list.Body, "/personas/2#") && !strings.Contains(list.Body, "/personas/3#"), "busca personas sin distinguir mayúsculas")
	roundsExpect(t, !strings.Contains(collector.get("/recepciones/1/agregar").Body, "/personas/5#"), "no ofrece cuentas pendientes")
	roundsExpect(t, collector.get("/recepciones/1/personas/5").Code == http.StatusNotFound, "el editor rechaza cuentas pendientes")
	roundsExpect(t, collector.get("/recepciones/1/personas/2").Code == 200, "abre un pedido nuevo para Joel")
	form := roundsQty("1", "2")
	form.Set("quantity_scope", "page")
	form.Set("notes", "Anotado por el organizador")
	roundsOK(collector, "/recepciones/1/personas/2", form)
	roundsExpect(t, a.roundsInt("SELECT user_id FROM orders WHERE id=1") == 2 && a.roundsInt("SELECT quantity FROM order_items WHERE order_id=1") == 2, "pedido a nombre de la persona elegida")
	roundsExpect(t, admin.get("/recepciones/1/personas/2").Code == 200 && strings.Contains(admin.get("/recepciones/1").Body, "/personas/2#order-editor"), "el administrador edita pedidos ajenos")
	form.Set("quantity[1]", "3")
	roundsOK(admin, "/recepciones/1/personas/2", form)
	roundsExpect(t, a.roundsInt("SELECT quantity FROM order_items WHERE order_id=1") == 3, "el administrador modifica artículos ajenos")
	roundsOK(admin, "/recepciones/1/personas/3", roundsQty("1", "2"))
	roundsExpect(t, a.roundsInt("SELECT user_id FROM orders WHERE id=2") == 3, "el administrador crea pedidos para otra persona")

	a.S.DB.Exec("UPDATE users SET is_admin=0 WHERE id=4")
	roundsExpect(t, admin.get("/recepciones/1/agregar").Code == http.StatusForbidden && admin.get("/recepciones/1/personas/2").Code == http.StatusForbidden, "la revocación se aplica a la sesión existente")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/personas/3", roundsQty("1", "99")), "Solo podés modificar tu pedido") && a.roundsInt("SELECT quantity FROM order_items WHERE order_id=2") == 2, "no falsifica el rol por POST")
	a.S.DB.Exec("UPDATE users SET is_admin=1 WHERE id=4")
	roundsExpect(t, admin.get("/recepciones/1/agregar").Code == 200, "recupera el permiso sin volver a ingresar")
	roundsExpect(t, strings.Contains(roundsMsg(admin, "/recepciones/1", "/recepciones/1/personas/5", roundsQty("1", "1")), "cuenta aprobada"), "no carga pedidos para cuentas pendientes")
	roundsExpect(t, strings.Contains(admin.get("/recepciones/1").Body, `action="/recepciones/1/cerrar"`), "cualquier administrador puede cerrar la recepción")
	roundsExpect(t, strings.Contains(collector.get("/recepciones/1/agregar?q=Joel").Body, "Modificar pedido"), "ofrece modificar si ya tiene pedido")
	roundsExpect(t, strings.Contains(joel.get("/recepciones/1/personas/2").Body, "Anotado por el organizador"), "la persona ve el pedido a su nombre")
	roundsExpect(t, strings.Contains(roundsMsg(other, "/recepciones/1", "/recepciones/1/personas/2", roundsQty("1", "99")), "Solo podés modificar tu pedido"), "otro participante no lo modifica")
	form.Set("quantity[1]", "4")
	roundsOK(joel, "/recepciones/1/personas/2", form)
	roundsExpect(t, a.roundsInt("SELECT COUNT(*) FROM orders WHERE user_id=2") == 1, "actualizar no duplica el pedido")

	for i := 0; i < 20; i++ {
		a.S.DB.Exec("INSERT INTO users(name,password_hash,approval_status) VALUES(?,'x','approved')", fmt.Sprintf("Persona %02d", i))
	}
	roundsExpect(t, strings.Contains(collector.get("/recepciones/1/agregar").Body, "Página 1 de 2") && strings.Contains(collector.get("/recepciones/1/agregar?p=2").Body, "Página 2 de 2"), "selector de personas paginado")
	roundsOK(collector, "/recepciones/1/cerrar", nil)
	roundsExpect(t, collector.get("/recepciones/1/agregar").Code == http.StatusConflict, "cerrada no permite agregar personas")
	roundsExpect(t, admin.get("/recepciones/1/agregar").Code == http.StatusConflict && !strings.Contains(admin.get("/recepciones/1").Body, "Agregar pedido para otra persona"), "tampoco al administrador")
	roundsOK(admin, "/recepciones/1/cancelar", nil)
	roundsExpect(t, admin.get("/recepciones/1/agregar").Code == http.StatusConflict, "cancelada bloquea el selector")
}

func TestRoundsGuestOrderLinks(t *testing.T) {
	a := newTestApp(t)
	collector := a.login("Organizador", true)
	person := a.login("Participante", false)
	roundsOK(collector, "/recepciones", url.Values{"venue_id": {"1"}})
	a.S.DB.Exec("INSERT INTO orders(round_id,user_id,guest_name,guest_token_hash,guest_link_status) VALUES(1,NULL,'Visitante','abc','pending')")
	a.S.DB.Exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Empanada de jamón',5000,1)")
	page := collector.get("/recepciones/1").Body
	roundsExpect(t, strings.Contains(page, "Visitante") && strings.Contains(page, "/recepciones/1/invitados/1#order-editor") && strings.Contains(page, "/recepciones/1/invitados/1/revisar"), "el organizador ve el pedido sin sesión y sus enlaces")
	page = person.get("/recepciones/1").Body
	roundsExpect(t, strings.Contains(page, "Visitante") && !strings.Contains(page, "/invitados/1"), "un participante no recibe los enlaces")
	roundsExpect(t, strings.Contains(collector.get("/recepciones/1?q=visit").Body, "Visitante"), "busca pedidos sin sesión por nombre")
}

func TestRoundsPagination(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("ANGEL", true)
	participant := a.login("Persona prueba", false)
	tx := a.S.DB.MustBegin()
	for i := 0; i < 110; i++ {
		tx.MustExec("INSERT INTO rounds(collector_id,venue_id,venue_name,status) VALUES(1,1,'Local','closed')")
	}
	res := tx.MustExec("INSERT INTO rounds(collector_id,venue_id,venue_name,status) VALUES(1,2,'Coco Loli','open')")
	roundID, _ := res.LastInsertId()
	var products []Product
	if err := tx.Select(&products, "SELECT * FROM products WHERE venue_id=2 AND active=1 ORDER BY id"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		r := tx.MustExec("INSERT INTO users(name,password_hash,approval_status) VALUES(?,'x','approved')", fmt.Sprintf("Página usuario %02d", i))
		uid, _ := r.LastInsertId()
		o := tx.MustExec("INSERT INTO orders(round_id,user_id) VALUES(?,?)", roundID, uid)
		oid, _ := o.LastInsertId()
		p := products[i%len(products)]
		tx.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(?,?,?,?,1)", oid, p.ID, p.Name, p.UnitPrice)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	ids := func(html, pattern string) []string {
		var out []string
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(html, -1) {
			out = append(out, m[1])
		}
		return out
	}
	path := "/recepciones/" + itoa(roundID) + "/personas/2"
	first := participant.get(path).Body
	all := ids(first, `data-product-id="(\d+)"`)
	roundsExpect(t, len(all) == len(products), "el selector muestra todos los artículos, sin páginas")
	roundsExpect(t, strings.Contains(first, `class="menu-sections"`) && strings.Contains(first, `<h2 class="menu-section-title">Açaí</h2>`), "agrupa por categoría")
	roundsExpect(t, strings.Index(first, ">Açaí</a>") < strings.Index(first, ">Sundae</a>"), "categorías en orden alfabético español")
	acai := participant.get(path + "?q=ACAI").Body
	roundsExpect(t, strings.Join(ids(acai, `data-product-id="(\d+)"`), ",") == strings.Join(ids(participant.get(path+"?q="+url.QueryEscape("açaí")).Body, `data-product-id="(\d+)"`), ","), "búsqueda sin tildes ni mayúsculas")
	roundsExpect(t, len(ids(acai, `data-product-id="(\d+)"`)) == 25, "la búsqueda filtra los artículos")
	roundsExpect(t, len(ids(participant.get(path+"?q="+url.QueryEscape("%' OR 1=1 --")).Body, `data-product-id="(\d+)"`)) == 0, "búsqueda literal")

	participant.get(path + "?q=ACAI")
	form := roundsQty(all[0], "2")
	form.Set("quantity_scope", "page")
	form.Set("save_destination", "edit")
	res2 := roundsOK(participant, path, form)
	roundsExpect(t, res2.Location == path+"?q=ACAI", "guardar cantidades vuelve a la misma búsqueda: "+res2.Location)
	form = roundsQty(all[len(all)-1], "3")
	form.Set("quantity_scope", "page")
	form.Set("save_destination", "order")
	res2 = roundsOK(participant, path, form)
	roundsExpect(t, res2.Location == "/recepciones/"+itoa(roundID), "guardar y volver lleva al pedido")
	own := a.roundsInt("SELECT id FROM orders WHERE round_id=? AND user_id=2", roundID)
	roundsExpect(t, a.roundsInt("SELECT COUNT(*) FROM order_items WHERE order_id=?", own) == 2, "otra búsqueda conserva la selección anterior")
	total := a.roundsInt("SELECT SUM(quantity*unit_price) FROM order_items WHERE order_id=?", own)
	roundsExpect(t, strings.Contains(participant.get(path).Body, `<output id="order-total">`+Money(total)+`</output>`), "el total incluye todo el pedido")
	form = roundsQty(all[0], "0")
	form.Set("quantity_scope", "page")
	roundsOK(participant, path, form)
	roundsExpect(t, a.roundsInt("SELECT COUNT(*) FROM order_items WHERE order_id=?", own) == 1, "quitar un artículo no borra los demás")
	form = roundsQty("1", "5")
	form.Set("quantity_scope", "page")
	roundsExpect(t, strings.Contains(roundsMsg(participant, path, path, form), "Artículo inválido"), "valida que el artículo sea del local")

	h1 := ids(admin.get("/historial").Body, `href="/recepciones/(\d+)"`)
	h2 := ids(admin.get("/historial?p=2").Body, `href="/recepciones/(\d+)"`)
	roundsExpect(t, len(h1) == 15 && len(h2) == 15 && h1[14] != h2[0] && h1[0] == itoa(roundID), "historial paginado sin solapamientos")
	roundsExpect(t, strings.Contains(admin.get("/historial?p=99999").Body, "Página 8 de 8"), "página fuera de rango se ajusta")
	order := admin.get("/recepciones/" + itoa(roundID)).Body
	roundsExpect(t, len(regexp.MustCompile(`id="comanda-\d+"`).FindAllString(order, -1)) == 15, "pedidos del equipo paginados")
	home := participant.get("/").Body
	roundsExpect(t, !strings.Contains(home, `class="order-form"`) && !strings.Contains(home, `class="history"`), "el inicio no carga selector ni historial")
}

func TestRoundsPaymentReceivedAndUndo(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Admin", true)
	person := a.login("Ana", false)
	roundsOK(admin, "/recepciones", url.Values{"venue_id": {"1"}})
	roundsOK(person, "/recepciones/1/personas/2", roundsQty("1", "2"))
	roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"add"}, "received": {"3000"}})
	roundsOK(admin, "/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"add"}, "received": {"2000"}})
	roundsExpect(t, a.roundsInt("SELECT paid_amount FROM orders WHERE id=1") == 5000, "Recibí ahora suma a lo cobrado")
	page := admin.follow(admin.post("/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"paid"}}))
	roundsExpect(t, strings.Contains(page.Body, "Cobraste ") && strings.Contains(page.Body, `name="undo" value="1"`) && strings.Contains(page.Body, `name="paid_amount" value="5000"`), "ofrece deshacer el pago")
	page = admin.follow(admin.post("/recepciones/1/pedidos/1/pago", url.Values{"undo": {"1"}, "payment_mode": {"amount"}, "paid_amount": {"5000"}}))
	roundsExpect(t, strings.Contains(page.Body, " deshecho.") && a.roundsInt("SELECT paid_amount FROM orders WHERE id=1") == 5000, "deshacer restituye lo cobrado")
	page = admin.follow(admin.post("/recepciones/1/pedidos/1/pago", url.Values{"payment_mode": {"add"}, "received": {"1.000"}}))
	roundsExpect(t, strings.Contains(page.Body, "Cobraste G. 1.000 a Ana.") && a.roundsInt("SELECT paid_amount FROM orders WHERE id=1") == 6000, "importe con separador y aviso con lo recién cobrado")
}

func TestRoundsRepeatLastOrder(t *testing.T) {
	a := newTestApp(t)
	person := a.login("Persona prueba", false)
	uid := a.roundsInt("SELECT id FROM users WHERE name='Persona prueba'")
	a.S.DB.MustExec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at) VALUES(1,?,1,'Local','closed','2026-11-01 10:00:00')", uid)
	a.S.DB.MustExec("INSERT INTO orders(id,round_id,user_id) VALUES(1,1,?)", uid)
	a.S.DB.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Empanada de jamón',4000,2)")
	a.S.DB.MustExec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status) VALUES(2,?,1,'Local','open')", uid)
	price := a.roundsInt("SELECT unit_price FROM products WHERE id=1")
	page := person.get("/recepciones/2/personas/" + itoa(uid)).Body
	roundsExpect(t, strings.Contains(page, "Repetir mi último pedido · "+Money(2*price)) && strings.Contains(page, "2 × Empanada de jamón"), "ofrece repetir el último pedido con precios actuales")
	a.S.DB.MustExec("INSERT INTO orders(id,round_id,user_id) VALUES(2,2,?)", uid)
	a.S.DB.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(2,2,'Empanada de carne',5000,1)")
	roundsExpect(t, !strings.Contains(person.get("/recepciones/2/personas/"+itoa(uid)).Body, "Repetir mi último pedido"), "no lo ofrece si ya hay pedido")
	roundsExpect(t, regexp.MustCompile(`(?s)Total</span><strong>G\. 5\.000.*?Cambiar mi pedido`).MatchString(person.get("/").Body), "inicio muestra mi pedido y su total")
}
