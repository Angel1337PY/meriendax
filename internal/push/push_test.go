package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Ejemplo de la sección 5 de RFC 8291.
func TestEncryptRFC8291Example(t *testing.T) {
	asPriv, _ := b64.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	server, err := ecdh.P256().NewPrivateKey(asPriv)
	if err != nil {
		t.Fatal(err)
	}
	salt, _ := b64.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	var sub Subscription
	sub.Endpoint = "https://push.example.net/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV"
	sub.Keys.P256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	sub.Keys.Auth = "BTBZMqHH6r4Tts7J_aSIgg"
	got, err := encrypt(sub, []byte("When I grow up, I want to be a watermelon"), salt, server)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("cifrado distinto del ejemplo de RFC 8291:\n%s", b64.EncodeToString(got))
	}
}

func TestKeysRoundTrip(t *testing.T) {
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseKeys(k.Private())
	if err != nil || again.Public() != k.Public() {
		t.Fatalf("la clave guardada no se recupera: %v", err)
	}
	if raw, _ := b64.DecodeString(k.Public()); len(raw) != 65 || raw[0] != 4 {
		t.Fatal("la clave pública debe ser un punto P-256 sin comprimir")
	}
}

func TestSendSignsAndReportsGone(t *testing.T) {
	keys, _ := NewKeys()
	ua, _ := ecdh.P256().GenerateKey(nil)
	var gotAuth, gotEncoding string
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotEncoding = r.Header.Get("Authorization"), r.Header.Get("Content-Encoding")
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	var sub Subscription
	sub.Endpoint = srv.URL + "/push/abc"
	sub.Keys.P256dh = b64.EncodeToString(ua.PublicKey().Bytes())
	sub.Keys.Auth = b64.EncodeToString([]byte("0123456789abcdef"))
	s := &Sender{Keys: keys, Subject: "mailto:equipo@example.com", Client: srv.Client()}
	if err := s.Send(context.Background(), sub, []byte(`{"title":"Hola"}`), time.Hour); err != nil {
		t.Fatal(err)
	}
	if gotEncoding != "aes128gcm" || !strings.HasPrefix(gotAuth, "vapid t=") || !strings.HasSuffix(gotAuth, ", k="+keys.Public()) {
		t.Fatalf("encabezados: %q %q", gotEncoding, gotAuth)
	}
	// La firma ES256 se verifica con la clave pública y el aud es el origen del servicio.
	token := strings.TrimSuffix(strings.TrimPrefix(gotAuth, "vapid t="), ", k="+keys.Public())
	parts := strings.Split(token, ".")
	claimsRaw, _ := b64.DecodeString(parts[1])
	var claims map[string]any
	json.Unmarshal(claimsRaw, &claims)
	if claims["aud"] != srv.URL || claims["sub"] != "mailto:equipo@example.com" {
		t.Fatalf("claims: %v", claims)
	}
	sig, _ := b64.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&keys.private.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("firma VAPID inválida")
	}
	status = http.StatusGone
	if err := s.Send(context.Background(), sub, []byte("x"), time.Hour); err != ErrGone {
		t.Fatalf("410 debe indicar suscripción vencida: %v", err)
	}
}

func TestValidate(t *testing.T) {
	var sub Subscription
	sub.Endpoint = "http://inseguro.example/push"
	if sub.Validate() == nil {
		t.Fatal("solo se aceptan destinos https")
	}
}

func TestKnownService(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":                true,
		"https://updates.push.services.mozilla.com/wpush/v2/abc": true,
		"https://web.push.apple.com/QGx":                         true,
		"https://wns2-bn3p.notify.windows.com/w/?token=abc":      true,
		"https://example.com/push":                               false,
		"https://fcm.googleapis.com.evil.example/push":           false,
		"https://192.168.1.10/push":                              false,
		"https://notfcm.googleapis.com.example/push":             false,
	} {
		if got := KnownService(endpoint); got != want {
			t.Errorf("KnownService(%q) = %v", endpoint, got)
		}
	}
}
