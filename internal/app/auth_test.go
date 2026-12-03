package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPeopleWithoutRegistration(t *testing.T) {
	a := newTestApp(t)
	visitor := a.newClient()
	if res := visitor.get("/"); res.Code != 200 || !strings.Contains(res.Body, "¿Quién sos?") {
		t.Fatalf("sin persona elegida se muestra la lista del equipo: %d", res.Code)
	}
	if res := visitor.post("/registro", url.Values{"name": {"Nadie"}, "password": {"pruebaSegura123"}}); res.Code != http.StatusNotFound && res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("el registro de cuentas no debe existir: %d", res.Code)
	}

	admin := a.login("Admin", true)
	if page := admin.follow(admin.post("/usuarios", url.Values{"name": {"Ana"}})); !strings.Contains(page.Body, "Cambios guardados.") {
		t.Fatal("el admin no pudo agregar una persona")
	}
	if page := admin.follow(admin.post("/usuarios", url.Values{"name": {"ana"}})); !strings.Contains(page.Body, "Ese nombre ya está en el equipo.") {
		t.Fatal("se permitió un nombre repetido")
	}
	var ana int64
	a.S.DB.Get(&ana, "SELECT id FROM users WHERE name='Ana'")

	list := visitor.get("/")
	if !strings.Contains(list.Body, ">Ana</button>") {
		t.Fatal("Ana no aparece en la lista")
	}
	res := visitor.post("/yo", url.Values{"person_id": {itoa(ana)}})
	if res.Code != http.StatusSeeOther || !strings.Contains(res.Header.Get("Set-Cookie"), personCookie+"=") {
		t.Fatalf("elegir el nombre: %d", res.Code)
	}
	home := visitor.get("/")
	if !strings.Contains(home.Body, "Hola, Ana.") || !strings.Contains(home.Body, "No soy Ana") {
		t.Fatal("el dispositivo no recuerda a la persona")
	}
	if res := visitor.get("/ingresar"); res.Code != 200 || !strings.Contains(res.Body, "Administradores") {
		t.Fatal("un administrador debe poder ingresar desde un dispositivo con una persona elegida")
	}
	if visitor.get("/usuarios").Code != http.StatusForbidden || visitor.get("/recepciones/nueva").Code != http.StatusForbidden {
		t.Fatal("una persona no debe administrar ni organizar")
	}
	// Una persona no ingresa con contraseña.
	if page := a.newClient().follow(a.newClient().post("/ingresar", url.Values{"name": {"Ana"}, "password": {"cualquiera1"}})); strings.Contains(page.Body, "Hola, Ana.") {
		t.Fatal("una persona sin contraseña no debe iniciar sesión")
	}
	visitor.post("/yo/salir", nil)
	if !strings.Contains(visitor.get("/").Body, "¿Quién sos?") {
		t.Fatal("No soy debe volver a la lista")
	}
	// Dar el rol de administrador exige una contraseña.
	if page := admin.follow(admin.post("/usuarios/"+itoa(ana)+"/rol", url.Values{"is_admin": {"1"}})); !strings.Contains(page.Body, "Asigná una contraseña antes") {
		t.Fatal("se dio rol de administrador sin contraseña")
	}
}

func TestCSRFRequired(t *testing.T) {
	a := newTestApp(t)
	c := a.newClient()
	c.get("/ingresar")
	res := c.post("/registro", url.Values{"csrf": {"otro"}, "name": {"X"}, "password": {"pruebaSegura123"}})
	if page := c.follow(res); !strings.Contains(page.Body, "La sesión del formulario venció") {
		t.Fatal("se aceptó un token CSRF inválido")
	}
	var n int
	a.S.DB.Get(&n, "SELECT COUNT(*) FROM users")
	if n != 0 {
		t.Fatal("se creó una cuenta sin CSRF válido")
	}
}

func TestLoginLimit(t *testing.T) {
	a := newTestApp(t)
	a.createUser("Ana", false)
	c := a.newClient()
	var page response
	for i := 0; i < 6; i++ {
		page = c.follow(c.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"incorrecta1"}}))
	}
	if !strings.Contains(page.Body, "Demasiados intentos de acceso") {
		t.Fatal("no se bloquearon los intentos repetidos")
	}
	page = c.follow(c.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"claveSegura1"}}))
	if !strings.Contains(page.Body, "Demasiados intentos de acceso") {
		t.Fatal("el bloqueo debe aplicarse también con la contraseña correcta")
	}
}

func TestUsersAdministration(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Admin", true)
	other := a.createUser("Beto", false)
	if a.login("Beto", false).get("/usuarios").Code != http.StatusForbidden {
		t.Fatal("una persona accedió a Equipo")
	}
	if page := admin.get("/usuarios"); page.Code != 200 || !strings.Contains(page.Body, "Beto") {
		t.Fatal("no se listan los usuarios")
	}
	id := itoa(other)
	admin.post("/usuarios/"+id+"/rol", url.Values{"is_admin": {"1"}})
	var isAdmin int
	a.S.DB.Get(&isAdmin, "SELECT is_admin FROM users WHERE id=?", other)
	if isAdmin != 1 {
		t.Fatal("no se asignó el rol")
	}
	// Reiniciar la contraseña cierra las sesiones anteriores de esa persona.
	beto := a.login("Beto", true)
	admin.post("/usuarios/"+id+"/contrasena", url.Values{"new_password": {"otraClave99"}, "password_confirmation": {"otraClave99"}})
	if res := beto.get("/usuarios"); res.Code != http.StatusSeeOther || res.Location != "/" {
		t.Fatal("la sesión anterior siguió activa tras reiniciar la contraseña")
	}
	var selfID int64
	a.S.DB.Get(&selfID, "SELECT id FROM users WHERE name='Admin'")
	if page := admin.follow(admin.post("/usuarios/"+itoa(selfID)+"/eliminar", nil)); !strings.Contains(page.Body, "No podés eliminar tu propia cuenta.") {
		t.Fatal("se permitió eliminar la propia cuenta")
	}
}
