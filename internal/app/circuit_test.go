package app

import (
	"net/http"
	"net/url"
	"testing"
)

// TestFullCircuit recorre el uso completo como lo harían el administrador y dos personas:
// catálogo, equipo, primer ingreso, pedidos, permisos, cierre, entrega, cobro y contraseñas.
func TestFullCircuit(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Carla", true)
	id := func(q string, args ...any) (n int64) {
		t.Helper()
		if err := a.S.DB.Get(&n, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return
	}

	// Catálogo: un local con dos artículos.
	mustContain(t, admin.follow(admin.post("/catalogo/locales", url.Values{"name": {"Copetín Prueba"}, "active": {"1"}})).Body, "Copetín Prueba")
	venue := id("SELECT id FROM venues WHERE name='Copetín Prueba'")
	for _, p := range [][2]string{{"Empanada", "5.000"}, {"Café", "8000"}} {
		admin.post("/catalogo/articulos", url.Values{"venue_id": {itoa(venue)}, "name": {p[0]}, "unit_price": {p[1]}, "active": {"1"}})
	}
	empanada := id("SELECT id FROM products WHERE venue_id=? AND name='Empanada' AND unit_price=5000", venue)
	cafe := id("SELECT id FROM products WHERE venue_id=? AND name='Café' AND unit_price=8000", venue)

	// Equipo: dos personas con la contraseña inicial.
	for _, n := range []string{"Ana", "Beto"} {
		mustContain(t, admin.follow(admin.post("/usuarios", url.Values{"name": {n}})).Body, "Cambios guardados.")
	}
	mustContain(t, admin.get("/usuarios").Body, "contraseña inicial")
	anaID, betoID := id("SELECT id FROM users WHERE name='Ana'"), id("SELECT id FROM users WHERE name='Beto'")

	// Primer ingreso: obliga a cambiar la contraseña inicial.
	firstLogin := func(name, next string) *client {
		t.Helper()
		c := a.newClient()
		if res := c.post("/ingresar", url.Values{"name": {name}, "password": {DefaultPassword(name)}}); res.Location != "/cuenta/contrasena" {
			t.Fatalf("%s: la contraseña inicial debe llevar a cambiarla (%s)", name, res.Location)
		}
		c.get("/cuenta/contrasena")
		page := c.follow(c.post("/cuenta/contrasena", url.Values{"current_password": {DefaultPassword(name)}, "new_password": {next}, "password_confirmation": {next}}))
		mustContain(t, page.Body, "Contraseña cambiada.", "Hola, "+name+".")
		return c
	}
	ana := firstLogin("Ana", "pruebaAna9")
	beto := firstLogin("Beto", "pruebaBeto9")
	for _, path := range []string{"/usuarios", "/catalogo", "/recepciones/nueva"} {
		if ana.get(path).Code != http.StatusForbidden {
			t.Fatalf("una persona no debe abrir %s", path)
		}
	}

	// El administrador abre la recepción; cada persona carga su pedido.
	admin.follow(admin.post("/recepciones", url.Values{"venue_id": {itoa(venue)}, "observation": {"Solo efectivo"}}))
	round := id("SELECT id FROM rounds WHERE status='open'")
	rp := "/recepciones/" + itoa(round)
	ana.get(rp + "/personas/" + itoa(anaID))
	ana.post(rp+"/personas/"+itoa(anaID), url.Values{"quantity[" + itoa(empanada) + "]": {"2"}, "quantity[" + itoa(cafe) + "]": {"1"}})
	beto.get(rp + "/personas/" + itoa(betoID))
	beto.post(rp+"/personas/"+itoa(betoID), url.Values{"quantity[" + itoa(empanada) + "]": {"3"}})
	anaOrder := id("SELECT id FROM orders WHERE round_id=? AND user_id=?", round, anaID)
	betoOrder := id("SELECT id FROM orders WHERE round_id=? AND user_id=?", round, betoID)
	if total := id("SELECT SUM(quantity*unit_price) FROM order_items WHERE order_id=?", anaOrder); total != 18000 {
		t.Fatalf("total de Ana: %d", total)
	}

	// Ana no toca lo ajeno ni la recepción.
	if res := ana.get(rp + "/personas/" + itoa(betoID)); res.Code == http.StatusOK {
		t.Fatal("Ana abrió el editor del pedido de Beto")
	}
	ana.get(rp)
	ana.post(rp+"/personas/"+itoa(betoID), url.Values{"quantity[" + itoa(empanada) + "]": {"9"}})
	ana.post(rp+"/pedidos/"+itoa(betoOrder)+"/cancelar", nil)
	ana.post(rp+"/cerrar", nil)
	if q := id("SELECT quantity FROM order_items WHERE order_id=?", betoOrder); q != 3 {
		t.Fatalf("Ana cambió el pedido de Beto: %d", q)
	}
	if id("SELECT COUNT(*) FROM orders WHERE id=? AND status='active'", betoOrder) != 1 || id("SELECT COUNT(*) FROM rounds WHERE id=? AND status='open'", round) != 1 {
		t.Fatal("Ana canceló el pedido de Beto o cerró la recepción")
	}

	// Ana ve los pedidos, los montos, el resumen y las cobranzas, sin acciones de cobro.
	page := ana.get(rp).Body
	mustContain(t, page, "Beto", "G. 15.000", "G. 18.000")
	mustNotContain(t, page, `personas/`+itoa(betoID)+`"`)
	mustContain(t, ana.get(rp+"/resumen").Body, "Empanada", "Café")
	for _, path := range []string{"/cobranzas", rp + "/cobranzas"} {
		res := ana.get(path)
		if res.Code != http.StatusOK {
			t.Fatalf("Ana no abrió %s: %d", path, res.Code)
		}
		mustContain(t, res.Body, "<strong>Ana</strong>", "<strong>Beto</strong>")
		mustNotContain(t, res.Body, "Cobrar G.", "Otro importe", `/pago"`)
	}
	ana.post(rp+"/pedidos/"+itoa(betoOrder)+"/pago", url.Values{"payment_mode": {"paid"}})
	if paid := id("SELECT paid_amount FROM orders WHERE id=?", betoOrder); paid != 0 {
		t.Fatalf("Ana registró un pago: %d", paid)
	}
	if ana.get(rp+"/entrega").Code != http.StatusForbidden {
		t.Fatal("Ana abrió la entrega")
	}

	// El administrador cierra, recibe todo y cobra a Beto.
	admin.get(rp)
	mustContain(t, admin.follow(admin.post(rp+"/cerrar", nil)).Body, "Cerrada")
	admin.get(rp + "/entrega")
	admin.post(rp+"/entrega", url.Values{"received_mode": {"everything"}, "expected_total": {"6"}})
	if got := id("SELECT SUM(quantity) FROM delivery_received WHERE round_id=?", round); got != 6 {
		t.Fatalf("entrega recibida: %d", got)
	}
	mustContain(t, admin.get("/cobranzas").Body, "Cobrar G. 15.000", "Cobrar G. 18.000")
	admin.post(rp+"/pedidos/"+itoa(betoOrder)+"/pago", url.Values{"payment_mode": {"paid"}, "return_to": {"collections"}, "collection_round": {"0"}, "collection_status": {"pending"}})
	if paid := id("SELECT paid_amount FROM orders WHERE id=?", betoOrder); paid != 15000 {
		t.Fatalf("pago de Beto: %d", paid)
	}

	// Cada persona ve su situación y la del equipo.
	mustContain(t, beto.get("/pendientes").Body, "Estás al día.")
	mustContain(t, ana.get("/pendientes").Body, "G. 18.000")
	mustContain(t, ana.get("/cobranzas?status=all").Body, "Pagado")

	// Restablecer: cierra la sesión y vuelve a la contraseña inicial, que sigue al nombre.
	admin.get("/usuarios")
	admin.post("/usuarios/"+itoa(anaID)+"/restablecer", nil)
	if res := ana.get("/"); res.Location != "/ingresar" {
		t.Fatalf("restablecer debe cerrar la sesión de Ana: %s", res.Location)
	}
	if res := a.newClient().post("/ingresar", url.Values{"name": {"Ana"}, "password": {"pruebaAna9"}}); res.Location == "/" {
		t.Fatal("la contraseña anterior siguió sirviendo")
	}
	admin.post("/usuarios/"+itoa(anaID)+"/nombre", url.Values{"name": {"Anita"}})
	anita := a.newClient()
	if res := anita.post("/ingresar", url.Values{"name": {"Anita"}, "password": {"Anita123"}}); res.Location != "/cuenta/contrasena" {
		t.Fatalf("la contraseña inicial debe seguir al nombre nuevo: %s", res.Location)
	}
	if res := anita.post("/salir", nil); res.Location != "/ingresar" {
		t.Fatalf("Salir: %s", res.Location)
	}
}
