package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNoticeKinds(t *testing.T) {
	a := newTestApp(t)
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	a.S.push.Client = srv.Client()
	done := make(chan struct{}, 4)
	a.S.pushDone = func() { done <- struct{}{} }
	sent := func(what string) string {
		t.Helper()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: no se enviaron los avisos", what)
		}
		mu.Lock()
		defer mu.Unlock()
		got := strings.Join(hits, ",")
		hits = nil
		return got
	}

	ana := a.login("Ana", false)
	ana.postJSON("/avisos", notifySubscription(t, srv.URL+"/ana"))
	beto := a.login("Beto", false)
	beto.postJSON("/avisos", notifySubscription(t, srv.URL+"/beto"))
	admin := a.login("Admin", true)

	if ana.get("/ajustes/avisos").Code != http.StatusForbidden {
		t.Fatal("una persona no configura los avisos")
	}
	page := admin.get("/ajustes/avisos").Body
	for _, k := range noticeKinds {
		if !strings.Contains(page, `name="`+k.Key+`" value="1" checked`) {
			t.Fatalf("%s debería estar activado por defecto", k.Key)
		}
	}

	admin.get("/recepciones/nueva")
	admin.post("/recepciones", url.Values{"venue_id": {"1"}})
	if got := sent("recepción abierta"); !strings.Contains(got, "/ana") || !strings.Contains(got, "/beto") {
		t.Fatalf("recepción abierta: %s", got)
	}

	ana.get("/recepciones/1/personas/" + itoa(a.roundsInt("SELECT id FROM users WHERE name='Ana'")))
	ana.post("/recepciones/1/personas/"+itoa(a.roundsInt("SELECT id FROM users WHERE name='Ana'")), roundsQty("1", "2"))
	order := a.roundsInt("SELECT id FROM orders WHERE round_id=1")
	admin.get("/recepciones/1")
	admin.post("/recepciones/1/pedidos/"+itoa(order)+"/pago", url.Values{"payment_mode": {"paid"}})
	if got := sent("pago"); got != "/ana" {
		t.Fatalf("el pago se avisa solo a la persona del pedido: %s", got)
	}
	// Deshacer el cobro también se avisa, para corregir el aviso anterior.
	admin.get("/recepciones/1")
	admin.post("/recepciones/1/pedidos/"+itoa(order)+"/pago", url.Values{"payment_mode": {"amount"}, "paid_amount": {"0"}, "undo": {"1"}})
	if got := sent("pago deshecho"); got != "/ana" {
		t.Fatalf("deshacer el pago se avisa a la persona del pedido: %s", got)
	}

	// Apagar "Recepción cerrada": no se envía nada al cerrar.
	admin.get("/ajustes/avisos")
	off := url.Values{}
	for _, k := range noticeKinds {
		if k.Key != "round_closed" {
			off.Set(k.Key, "1")
		}
	}
	admin.post("/ajustes/avisos", off)
	if a.S.noticeEnabled(t.Context(), "round_closed") || !a.S.noticeEnabled(t.Context(), "round_opened") {
		t.Fatal("no se guardaron los ajustes de avisos")
	}
	admin.get("/recepciones/1")
	admin.post("/recepciones/1/cerrar", nil)
	select {
	case <-done:
		t.Fatal("con el aviso apagado no se debe enviar nada")
	case <-time.After(300 * time.Millisecond):
	}

	admin.get("/recepciones/1/entrega")
	admin.post("/recepciones/1/entrega", url.Values{"received_mode": {"everything"}, "expected_total": {"2"}})
	if got := sent("entrega"); got != "/ana" {
		t.Fatalf("la entrega completa se avisa a quienes pidieron: %s", got)
	}

	admin.get("/recepciones/1")
	admin.post("/recepciones/1/cancelar", nil)
	if got := sent("cancelada"); !strings.Contains(got, "/ana") || !strings.Contains(got, "/beto") {
		t.Fatalf("la cancelación se avisa a todo el equipo: %s", got)
	}

	// Aviso de prueba: solo a los dispositivos de quien lo pide.
	admin.get("/ajustes/avisos")
	if res := admin.post("/ajustes/avisos/prueba", nil); !strings.Contains(admin.follow(res).Body, "No tenés avisos activados") {
		t.Fatal("sin dispositivos, la prueba debe avisar que no hay avisos activados")
	}
	admin.postJSON("/avisos", notifySubscription(t, srv.URL+"/admin"))
	admin.get("/ajustes/avisos")
	if res := admin.post("/ajustes/avisos/prueba", nil); !strings.Contains(admin.follow(res).Body, "Aviso de prueba enviado a 1 dispositivo.") {
		t.Fatal("falta la confirmación del aviso de prueba")
	}
	if got := sent("prueba"); got != "/admin" {
		t.Fatalf("la prueba va solo a quien la pide: %s", got)
	}
}
