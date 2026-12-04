package app

import (
	"net/url"
	"testing"
)

func TestUsersRename(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Admin", true)
	ana := a.createUser("Ana", false)
	a.createUser("Beto", false)
	admin.get("/usuarios")
	admin.post("/usuarios/"+itoa(ana)+"/nombre", url.Values{"name": {"Beto"}})
	var name string
	a.S.DB.Get(&name, "SELECT name FROM users WHERE id=?", ana)
	if name != "Ana" {
		t.Fatalf("no se debe repetir un nombre: %q", name)
	}
	admin.post("/usuarios/"+itoa(ana)+"/nombre", url.Values{"name": {"Ana Pérez"}})
	a.S.DB.Get(&name, "SELECT name FROM users WHERE id=?", ana)
	if name != "Ana Pérez" {
		t.Fatalf("el nombre no cambió: %q", name)
	}
}
