package app

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestBehindProxy(t *testing.T) {
	proxies, err := ParseTrustedProxies("10.0.0.0/8, 192.168.1.5")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := ParseTrustedProxies(""); !trusted(p, netip.MustParseAddr("172.18.0.1")) || trusted(p, netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("por defecto se confía solo en redes privadas")
	}
	if p, _ := ParseTrustedProxies("none"); len(p) != 0 {
		t.Fatal("none no debería confiar en nadie")
	}
	if _, err := ParseTrustedProxies("no-es-ip"); err == nil {
		t.Fatal("se esperaba error con una dirección inválida")
	}
	s := &Server{proxies: proxies}
	var got struct {
		ip, host string
		https    bool
	}
	h := s.behindProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.ip, got.host, got.https = ClientIP(r), r.Host, IsHTTPS(r)
		http.SetCookie(w, &http.Cookie{Name: "c", Value: "v", Secure: IsHTTPS(r)})
	}))
	call := func(remote string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://app.interna/", nil)
		r.RemoteAddr = remote
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	fwd := map[string]string{"X-Forwarded-For": "1.2.3.4, 10.0.0.7", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "merienda.ejemplo.com"}

	w := call("10.1.2.3:5000", fwd)
	if got.ip != "1.2.3.4" || !got.https || got.host != "merienda.ejemplo.com" {
		t.Fatalf("desde el proxy: %+v", got)
	}
	if !strings.Contains(w.Header().Get("Set-Cookie"), "Secure") {
		t.Fatal("la cookie debería ser Secure detrás del proxy con HTTPS")
	}

	// Sin proxy de confianza, los encabezados reenviados no cuentan.
	w = call("203.0.113.9:5000", fwd)
	if got.ip != "203.0.113.9" || got.https || got.host != "app.interna" {
		t.Fatalf("desde afuera: %+v", got)
	}
	if strings.Contains(w.Header().Get("Set-Cookie"), "Secure") {
		t.Fatal("la cookie no debería ser Secure sin HTTPS")
	}

	// Un cliente que inventa X-Forwarded-For a la izquierda no se hace pasar por otro.
	call("192.168.1.5:5000", map[string]string{"X-Forwarded-For": "9.9.9.9, 5.6.7.8"})
	if got.ip != "5.6.7.8" {
		t.Fatalf("debería tomar la última dirección no confiable: %+v", got)
	}
}

func TestSessionCookiePersists(t *testing.T) {
	a := newTestApp(t)
	w := httptest.NewRecorder()
	a.S.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/ingresar", nil))
	c := w.Header().Get("Set-Cookie")
	if !strings.Contains(c, "meriendax_sid=") || !strings.Contains(c, "Max-Age=43200") {
		t.Fatalf("la cookie de sesión debe durar lo mismo que la sesión: %s", c)
	}
}
