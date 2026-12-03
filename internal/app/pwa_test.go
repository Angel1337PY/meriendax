package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPWAEndpoints(t *testing.T) {
	a := newTestApp(t)
	c := a.newClient()

	res := c.get("/manifest.webmanifest")
	if res.Code != 200 || res.Header.Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("manifiesto: %d %s", res.Code, res.Header.Get("Content-Type"))
	}
	var m struct {
		Name    string `json:"name"`
		Display string `json:"display"`
		Icons   []struct{ Src, Sizes, Purpose string }
	}
	if err := json.Unmarshal([]byte(res.Body), &m); err != nil || m.Name != "MeriendaX" || m.Display != "standalone" || len(m.Icons) < 3 {
		t.Fatalf("manifiesto inválido: %v %+v", err, m)
	}
	for _, icon := range m.Icons {
		if r := c.get(icon.Src); r.Code != 200 {
			t.Fatalf("ícono %s: %d", icon.Src, r.Code)
		}
	}

	res = c.get("/sw.js")
	if res.Code != 200 || strings.Contains(res.Body, "__ASSETS__") || !strings.Contains(res.Body, "'"+a.S.assets+"'") {
		t.Fatal("el service worker no lleva la versión de los archivos")
	}
	if res.Header.Get("Set-Cookie") != "" {
		t.Fatal("el service worker no debe crear sesiones")
	}

	res = c.get("/offline")
	if res.Code != 200 || !strings.Contains(res.Body, "Sin conexión") {
		t.Fatalf("pantalla sin conexión: %d", res.Code)
	}
	if res.Header.Get("Set-Cookie") != "" || !strings.Contains(res.Body, `{&#34;X-CSRF-Token&#34;:&#34;&#34;}`) && !strings.Contains(res.Body, `"X-CSRF-Token":""`) {
		t.Fatal("la pantalla sin conexión no debe llevar datos de sesión")
	}

	// Las páginas enlazan el manifiesto.
	if !strings.Contains(c.get("/ingresar").Body, `rel="manifest" href="/manifest.webmanifest"`) {
		t.Fatal("falta el manifiesto en el layout")
	}
}
