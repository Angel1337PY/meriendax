package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPersonalCredentials(t *testing.T) {
	a := newTestApp(t)
	visitor := a.newClient()
	if res := visitor.get("/"); res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("sin sesión se pide ingresar: %d %s", res.Code, res.Location)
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
	if page := admin.get("/usuarios"); !strings.Contains(page.Body, "contraseña inicial") {
		t.Fatal("Equipo no indica la contraseña inicial pendiente")
	}

	// Ingreso con la contraseña inicial: obliga a cambiarla.
	if page := visitor.follow(visitor.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"otraCosa1"}})); strings.Contains(page.Body, "Hola, Ana.") {
		t.Fatal("se ingresó con una contraseña incorrecta")
	}
	res := visitor.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"Ana123"}})
	if res.Code != http.StatusSeeOther || res.Location != "/cuenta/contrasena" {
		t.Fatalf("la contraseña inicial debe llevar a cambiarla: %d %s", res.Code, res.Location)
	}
	if res := visitor.get("/"); res.Code != http.StatusSeeOther || res.Location != "/cuenta/contrasena" {
		t.Fatalf("con la contraseña inicial no se navega: %d %s", res.Code, res.Location)
	}
	page := visitor.get("/cuenta/contrasena")
	if !strings.Contains(page.Body, "Cambiá tu contraseña") {
		t.Fatal("no se muestra la pantalla de cambio")
	}
	change := func(c *client, current, next, confirm string) response {
		return c.follow(c.post("/cuenta/contrasena", url.Values{"current_password": {current}, "new_password": {next}, "password_confirmation": {confirm}}))
	}
	if p := change(visitor, "mala", "nuevaClave1", "nuevaClave1"); !strings.Contains(p.Body, "La contraseña actual no es correcta.") {
		t.Fatal("se aceptó una contraseña actual incorrecta")
	}
	if p := change(visitor, "Ana123", "corta", "corta"); !strings.Contains(p.Body, "8 caracteres") {
		t.Fatal("se aceptó una contraseña corta")
	}
	if p := change(visitor, "Ana123", "nuevaClave1", "otraClave1"); !strings.Contains(p.Body, "La confirmación de contraseña no coincide.") {
		t.Fatal("se aceptó una confirmación distinta")
	}
	if p := change(visitor, "Ana123", "nuevaClave1", "nuevaClave1"); !strings.Contains(p.Body, "Contraseña cambiada.") || !strings.Contains(p.Body, "Hola, Ana.") {
		t.Fatal("no se pudo cambiar la contraseña")
	}
	if visitor.get("/usuarios").Code != http.StatusForbidden || visitor.get("/recepciones/nueva").Code != http.StatusForbidden {
		t.Fatal("una persona no debe administrar ni organizar")
	}
	if p := a.newClient().post("/ingresar", url.Values{"name": {"Ana"}, "password": {"Ana123"}}); p.Location == "/" || p.Location == "/cuenta/contrasena" {
		t.Fatal("la contraseña inicial sigue sirviendo después del cambio")
	}
	if res := a.newClient().post("/ingresar", url.Values{"name": {"Ana"}, "password": {"nuevaClave1"}}); res.Code != http.StatusSeeOther || res.Location != "/" {
		t.Fatalf("no se ingresa con la contraseña nueva: %d %s", res.Code, res.Location)
	}

	// Restablecer vuelve a la contraseña inicial y cierra las sesiones.
	admin.follow(admin.post("/usuarios/"+itoa(ana)+"/restablecer", nil))
	if res := visitor.get("/"); res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("la sesión siguió activa tras restablecer: %d %s", res.Code, res.Location)
	}
	if res := a.newClient().post("/ingresar", url.Values{"name": {"Ana"}, "password": {"Ana123"}}); res.Location != "/cuenta/contrasena" {
		t.Fatalf("restablecer no volvió a la contraseña inicial: %s", res.Location)
	}
	// Renombrar a quien no cambió la contraseña inicial la ajusta al nombre nuevo.
	admin.post("/usuarios/"+itoa(ana)+"/nombre", url.Values{"name": {"Anita"}})
	if res := a.newClient().post("/ingresar", url.Values{"name": {"Anita"}, "password": {"Anita123"}}); res.Location != "/cuenta/contrasena" {
		t.Fatalf("la contraseña inicial no siguió al nombre: %s", res.Location)
	}
	// Dar el rol de administrador no pide contraseña.
	admin.post("/usuarios/"+itoa(ana)+"/rol", url.Values{"is_admin": {"1"}})
	var isAdmin bool
	a.S.DB.Get(&isAdmin, "SELECT is_admin FROM users WHERE id=?", ana)
	if !isAdmin {
		t.Fatal("no se dio el rol de administrador")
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
