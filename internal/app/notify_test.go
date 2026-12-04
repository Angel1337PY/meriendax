package app

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func notifySubscription(t *testing.T, endpoint string) []byte {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"endpoint": endpoint, "keys": map[string]string{
		"p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		"auth":   base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef")),
	}})
	return b
}

func (c *client) postJSON(path string, body []byte) response {
	req, _ := http.NewRequest(http.MethodPost, c.a.URL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", c.csrf)
	return c.do(req)
}

func TestNotifyRoundOpened(t *testing.T) {
	a := newTestApp(t)
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/vencida" {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	a.S.push.Client = srv.Client()
	done := make(chan struct{}, 1)
	a.S.pushDone = func() { done <- struct{}{} }

	if !strings.Contains(a.login("Beto", false).get("/").Body, `<meta name="push-key" content="`+a.S.PushKey()+`">`) {
		t.Fatal("la página debe llevar la clave pública para suscribirse")
	}
	ana := a.login("Ana", false)
	if res := ana.postJSON("/avisos", notifySubscription(t, srv.URL+"/ana")); res.Code != http.StatusNoContent {
		t.Fatalf("suscripción: %d %s", res.Code, res.Body)
	}
	if res := ana.postJSON("/avisos", []byte(`{"endpoint":"http://inseguro/x","keys":{"p256dh":"a","auth":"b"}}`)); res.Code != http.StatusBadRequest {
		t.Fatalf("una suscripción inválida se rechaza: %d", res.Code)
	}
	beto := a.login("Beto", false)
	beto.postJSON("/avisos", notifySubscription(t, srv.URL+"/vencida"))
	admin := a.login("Admin", true)
	admin.postJSON("/avisos", notifySubscription(t, srv.URL+"/admin"))

	admin.get("/recepciones/nueva")
	if res := admin.post("/recepciones", url.Values{"venue_id": {"1"}}); res.Code != http.StatusSeeOther {
		t.Fatalf("abrir recepción: %d", res.Code)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("no se enviaron los avisos")
	}
	mu.Lock()
	got := strings.Join(hits, ",")
	mu.Unlock()
	if !strings.Contains(got, "/ana") || !strings.Contains(got, "/vencida") || strings.Contains(got, "/admin") {
		t.Fatalf("avisos enviados: %s", got)
	}
	var left int
	a.S.DB.Get(&left, "SELECT COUNT(*) FROM push_subscriptions WHERE endpoint LIKE '%/vencida'")
	if left != 0 {
		t.Fatal("la suscripción vencida debe borrarse")
	}

	// Desactivar borra la suscripción del dispositivo.
	body, _ := json.Marshal(map[string]string{"endpoint": srv.URL + "/ana"})
	if res := ana.postJSON("/avisos/quitar", body); res.Code != http.StatusNoContent {
		t.Fatalf("quitar: %d", res.Code)
	}
	a.S.DB.Get(&left, "SELECT COUNT(*) FROM push_subscriptions WHERE endpoint LIKE '%/ana'")
	if left != 0 {
		t.Fatal("la suscripción debe borrarse al desactivar")
	}
}

func TestPushRejectsUnknownServices(t *testing.T) {
	a := newTestApp(t)
	a.S.pushAnyHost = false
	ana := a.login("Ana", false)
	if res := ana.postJSON("/avisos", notifySubscription(t, "https://192.168.1.10/push")); res.Code != http.StatusBadRequest {
		t.Fatalf("un destino que no es un servicio de avisos debe rechazarse: %d", res.Code)
	}
	if res := ana.postJSON("/avisos", notifySubscription(t, "https://fcm.googleapis.com/fcm/send/abc")); res.Code != http.StatusNoContent {
		t.Fatalf("un servicio de avisos conocido debe aceptarse: %d", res.Code)
	}
}
