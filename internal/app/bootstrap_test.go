package app

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestEnsureInitialAdmin(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()

	if done, err := EnsureInitialAdmin(ctx, a.S.DB, "", ""); done != "" || err != nil {
		t.Fatalf("sin variables no hace nada: %q %v", done, err)
	}
	for _, c := range [][2]string{{"Carla", ""}, {"", "claveSegura9"}, {"Carla", "corta"}, {"Ca\x07rla", "claveSegura9"}} {
		if _, err := EnsureInitialAdmin(ctx, a.S.DB, c[0], c[1]); err == nil {
			t.Fatalf("debía rechazar %q", c)
		}
	}
	if done, err := EnsureInitialAdmin(ctx, a.S.DB, " Carla ", "clave segura 9"); done != "created" || err != nil {
		t.Fatalf("crear: %q %v", done, err)
	}
	c := a.newClient()
	if res := c.post("/ingresar", url.Values{"name": {"Carla"}, "password": {"clave segura 9"}}); res.Location != "/" {
		t.Fatalf("el administrador inicial no pudo ingresar: %s", res.Location)
	}
	if c.get("/usuarios").Code != 200 {
		t.Fatal("el administrador inicial debe abrir Equipo")
	}
	// Con un administrador ya creado, las variables no cambian nada (ni la contraseña).
	if done, err := EnsureInitialAdmin(ctx, a.S.DB, "Carla", "otraClave99"); done != "" || err != nil {
		t.Fatalf("segunda vez: %q %v", done, err)
	}
	if done, _ := EnsureInitialAdmin(ctx, a.S.DB, "Otro", "otraClave99"); done != "" {
		t.Fatal("no debe crear otro administrador")
	}
	if res := a.newClient().post("/ingresar", url.Values{"name": {"Carla"}, "password": {"clave segura 9"}}); res.Location != "/" {
		t.Fatal("la contraseña del administrador no debe cambiar al reiniciar")
	}
}

func TestEnsureInitialAdminPromotes(t *testing.T) {
	a := newTestApp(t)
	a.createUser("Ana", false)
	if done, err := EnsureInitialAdmin(context.Background(), a.S.DB, "Ana", "otraClave99"); done != "promoted" || err != nil {
		t.Fatalf("promover: %q %v", done, err)
	}
	c := a.login("Ana", true) // conserva su contraseña
	if !strings.Contains(c.get("/usuarios").Body, "Ana") {
		t.Fatal("Ana debe ser administradora")
	}
}
