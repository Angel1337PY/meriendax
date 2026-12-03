package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// guestsSeedRound crea un local con dos artículos y una recepción con el estado indicado.
func guestsSeedRound(a *testApp, collectorID int64, status string) (roundID, p1, p2 int64) {
	a.t.Helper()
	db := a.S.DB
	res, err := db.Exec("INSERT INTO venues(name) VALUES('Confitería Sol')")
	if err != nil {
		a.t.Fatal(err)
	}
	venue, _ := res.LastInsertId()
	res, _ = db.Exec("INSERT INTO products(venue_id,name,unit_price) VALUES(?,?,?)", venue, "Chipa", 5000)
	p1, _ = res.LastInsertId()
	res, _ = db.Exec("INSERT INTO products(venue_id,name,unit_price) VALUES(?,?,?)", venue, "Cocido", 3000)
	p2, _ = res.LastInsertId()
	res, err = db.Exec("INSERT INTO rounds(collector_id,venue_id,venue_name,status) VALUES(?,?,'Confitería Sol',?)", collectorID, venue, status)
	if err != nil {
		a.t.Fatal(err)
	}
	roundID, _ = res.LastInsertId()
	return
}

func guestsForm(roundID int64, quantities map[int64]string, extra ...string) url.Values {
	f := url.Values{"round_id": {itoa(roundID)}, "quantity_scope": {"page"}}
	for id, q := range quantities {
		f.Set("quantity["+itoa(id)+"]", q)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		f.Set(extra[i], extra[i+1])
	}
	return f
}

type guestsOrderRow struct {
	ID         int64  `db:"id"`
	UserID     *int64 `db:"user_id"`
	GuestName  string `db:"guest_name"`
	GuestIP    string `db:"guest_ip"`
	Suggested  *int64 `db:"guest_suggested_user_id"`
	LinkStatus string `db:"guest_link_status"`
	Status     string `db:"status"`
}

func guestsOrders(a *testApp, roundID int64) []guestsOrderRow {
	a.t.Helper()
	var rows []guestsOrderRow
	if err := a.S.DB.Select(&rows, "SELECT id,user_id,guest_name,guest_ip,guest_suggested_user_id,guest_link_status,status FROM orders WHERE round_id=? ORDER BY id", roundID); err != nil {
		a.t.Fatal(err)
	}
	return rows
}

func guestsQuantity(a *testApp, orderID, productID int64) int64 {
	var q int64
	a.S.DB.Get(&q, "SELECT quantity FROM order_items WHERE order_id=? AND product_id=?", orderID, productID)
	return q
}

func TestGuestSuggestionReviewAndStaffEdit(t *testing.T) {
	a := newTestApp(t)
	orgClient := a.login("Organiza", true)
	var org int64
	a.S.DB.Get(&org, "SELECT id FROM users WHERE name='Organiza'")
	beto := a.createUser("Beto", false)
	a.S.DB.MustExec("UPDATE users SET registration_ip='127.0.0.1' WHERE id=?", beto)
	round, p1, _ := guestsSeedRound(a, org, "open")

	// Pedido de invitado importado de la versión anterior.
	a.S.DB.MustExec("INSERT INTO orders(round_id,user_id,guest_name,guest_token_hash,guest_ip,guest_suggested_user_id,guest_link_status) VALUES(?,NULL,'Betito','abc','127.0.0.1',?,'pending')", round, beto)
	a.S.DB.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(last_insert_rowid(),?,'Chipa',5000,1)", p1)
	g := a.newClient()
	orders := guestsOrders(a, round)
	if len(orders) != 1 || orders[0].Suggested == nil || *orders[0].Suggested != beto {
		t.Fatalf("se esperaba sugerir la cuenta de Beto por IP: %+v", orders)
	}
	order := orders[0].ID
	reviewPath := "/recepciones/" + itoa(round) + "/invitados/" + itoa(order) + "/revisar"
	editPath := "/recepciones/" + itoa(round) + "/invitados/" + itoa(order)

	// Sin sesión no se accede a la revisión.
	if res := g.get(reviewPath); res.Code != http.StatusSeeOther || res.Location != "/" {
		t.Fatalf("la revisión requiere sesión: %d %s", res.Code, res.Location)
	}
	// Otra cuenta sin rol no revisa ni edita.
	someone := a.login("Cualquiera", false)
	if res := someone.get(reviewPath); res.Code != http.StatusForbidden || !strings.Contains(res.Body, "Solo el organizador o un administrador puede revisar este pedido.") {
		t.Fatalf("otra cuenta no debe revisar: %d", res.Code)
	}
	if res := someone.get(editPath); res.Code != http.StatusForbidden {
		t.Fatalf("otra cuenta no debe editar: %d", res.Code)
	}
	someone.post(reviewPath, url.Values{"linked_user_id": {itoa(beto)}})
	someone.post(editPath, url.Values{"quantity[" + itoa(p1) + "]": {"7"}, "quantity_scope": {"page"}})
	if o := guestsOrders(a, round)[0]; o.UserID != nil || o.LinkStatus != "pending" || guestsQuantity(a, order, p1) != 1 {
		t.Fatalf("otra cuenta modificó el pedido: %+v", o)
	}

	// El organizador revisa y edita.
	body := orgClient.get(reviewPath).Body
	for _, want := range []string{"Revisar usuario del pedido", "Betito", "127.0.0.1", "Aprobar vinculación con Beto", "Pendiente", "Vincular y aprobar"} {
		if !strings.Contains(body, want) {
			t.Fatalf("la revisión no muestra %q", want)
		}
	}
	body = orgClient.get(editPath).Body
	if !strings.Contains(body, "Pedido de Betito") || !strings.Contains(body, `class="order-form"`) {
		t.Fatal("el organizador debe poder editar el pedido sin sesión")
	}
	res := orgClient.post(editPath, url.Values{"quantity[" + itoa(p1) + "]": {"3"}, "quantity_scope": {"page"}})
	if res.Location != "/recepciones/"+itoa(round) || guestsQuantity(a, order, p1) != 3 {
		t.Fatalf("la edición del organizador no se guardó: %s", res.Location)
	}

	res = orgClient.post(reviewPath, url.Values{"linked_user_id": {itoa(beto)}})
	if res.Code != http.StatusSeeOther {
		t.Fatalf("revisión: %d", res.Code)
	}
	o := guestsOrders(a, round)[0]
	if o.UserID == nil || *o.UserID != beto || o.LinkStatus != "approved" {
		t.Fatalf("el vínculo no se aprobó: %+v", o)
	}
	var reviews int
	a.S.DB.Get(&reviews, "SELECT COUNT(*) FROM guest_link_reviews WHERE order_id=? AND new_user_id=?", order, beto)
	if reviews != 1 {
		t.Fatal("falta el registro de revisión")
	}
	if body := orgClient.get(reviewPath).Body; !strings.Contains(body, "Aprobado") || !strings.Contains(body, "Revisiones") {
		t.Fatal("la revisión aprobada debe verse en el historial")
	}

	// Un administrador desvincula; una cuenta con pedido activo no puede recibir otro.
	admin := a.login("Admin", true)
	admin.get(reviewPath)
	admin.post(reviewPath, url.Values{"linked_user_id": {"0"}})
	if o := guestsOrders(a, round)[0]; o.UserID != nil || o.LinkStatus != "approved" {
		t.Fatalf("el administrador debe poder aprobar sin usuario: %+v", o)
	}
	a.S.DB.MustExec("INSERT INTO orders(round_id,user_id) VALUES(?,?)", round, beto)
	res = admin.post(reviewPath, url.Values{"linked_user_id": {itoa(beto)}})
	if body := admin.follow(res).Body; !strings.Contains(body, "Esa persona ya tiene un pedido activo en esta recepción.") {
		t.Fatal("no se debe vincular a una cuenta con pedido activo")
	}
	pending := a.S.DB.MustExec("INSERT INTO users(name,password_hash) VALUES('Pendiente','x')")
	pendingID, _ := pending.LastInsertId()
	res = admin.post(reviewPath, url.Values{"linked_user_id": {itoa(pendingID)}})
	if body := admin.follow(res).Body; !strings.Contains(body, "Elegí una cuenta aprobada.") {
		t.Fatal("solo se vinculan cuentas aprobadas")
	}

	// Un pedido de cuenta no se revisa como pedido sin sesión.
	var userOrder int64
	a.S.DB.Get(&userOrder, "SELECT id FROM orders WHERE round_id=? AND user_id=?", round, beto)
	if res := admin.get("/recepciones/" + itoa(round) + "/invitados/" + itoa(userOrder) + "/revisar"); res.Code != http.StatusNotFound {
		t.Fatalf("un pedido con cuenta no es un pedido sin sesión: %d", res.Code)
	}

	// Recepción cerrada: no se edita, pero se puede revisar; cancelada: nada.
	a.S.DB.MustExec("UPDATE rounds SET status='closed' WHERE id=?", round)
	if res := orgClient.get(editPath); res.Code != http.StatusConflict {
		t.Fatalf("con la recepción cerrada no se edita: %d", res.Code)
	}
	if res := orgClient.get(reviewPath); res.Code != http.StatusOK {
		t.Fatalf("con la recepción cerrada se puede revisar: %d", res.Code)
	}
	a.S.DB.MustExec("UPDATE rounds SET status='cancelled' WHERE id=?", round)
	if res := orgClient.get(reviewPath); res.Code != http.StatusConflict {
		t.Fatalf("con la recepción cancelada no se revisa: %d", res.Code)
	}
}
