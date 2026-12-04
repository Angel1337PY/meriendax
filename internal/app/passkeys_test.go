package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"meriendax/internal/webauthn"
	"meriendax/internal/webauthn/webauthntest"
)

const androidUA = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36"

// jsonPost envía JSON con el token CSRF en el encabezado, como el script de la página.
func (c *client) jsonPost(path string, body any) (response, map[string]any) {
	c.a.t.Helper()
	if c.csrf == "" {
		c.get("/ingresar")
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, c.a.URL+path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", c.csrf)
	req.Header.Set("Referer", c.a.URL+c.last)
	req.Header.Set("User-Agent", androidUA)
	res := c.do(req)
	var out map[string]any
	json.Unmarshal([]byte(res.Body), &out)
	return res, out
}

func (a *testApp) site() (origin, rpID string) {
	u := mustURL(a.t, a.URL)
	return a.URL, u.Hostname()
}

func challengeOf(t *testing.T, opts map[string]any) []byte {
	t.Helper()
	c, err := webauthn.B64.DecodeString(opts["challenge"].(string))
	if err != nil || len(c) != 32 {
		t.Fatalf("desafío inválido: %v", opts)
	}
	return c
}

// addPasskey registra el dispositivo en la cuenta del cliente y devuelve la redirección.
func (c *client) addPasskey(dev *webauthntest.Authenticator) string {
	c.a.t.Helper()
	res, opts := c.jsonPost("/cuenta/huellas/opciones", nil)
	if res.Code != 200 || opts["challenge"] == nil {
		c.a.t.Fatalf("opciones de registro: %d %s", res.Code, res.Body)
	}
	origin, rpID := c.a.site()
	if opts["rpId"] != rpID {
		c.a.t.Fatalf("RP ID: %v", opts["rpId"])
	}
	id, cd, att := dev.Create(rpID, origin, challengeOf(c.a.t, opts))
	_, out := c.jsonPost("/cuenta/huellas", map[string]string{
		"id": webauthn.B64.EncodeToString(id), "clientDataJSON": webauthn.B64.EncodeToString(cd), "attestationObject": webauthn.B64.EncodeToString(att),
	})
	r, _ := out["redirect"].(string)
	return r
}

// passkeyLogin ingresa con el dispositivo y devuelve la redirección.
func (c *client) passkeyLogin(dev *webauthntest.Authenticator, handle []byte) string {
	c.a.t.Helper()
	c.get("/ingresar")
	res, opts := c.jsonPost("/ingresar/huella/opciones", nil)
	if res.Code != 200 || opts["challenge"] == nil {
		c.a.t.Fatalf("opciones de ingreso: %d %s", res.Code, res.Body)
	}
	origin, rpID := c.a.site()
	cd, ad, sig := dev.Get(rpID, origin, challengeOf(c.a.t, opts))
	_, out := c.jsonPost("/ingresar/huella", map[string]string{
		"id": webauthn.B64.EncodeToString(dev.CredID), "clientDataJSON": webauthn.B64.EncodeToString(cd),
		"authenticatorData": webauthn.B64.EncodeToString(ad), "signature": webauthn.B64.EncodeToString(sig),
		"userHandle": webauthn.B64.EncodeToString(handle),
	})
	r, _ := out["redirect"].(string)
	return r
}

func TestPasskeys(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Admin", true)
	admin.post("/usuarios", url.Values{"name": {"Ana"}})
	anaID := a.opsUserID("Ana")
	phone := webauthntest.New()

	// Primer ingreso: la misma pantalla ofrece la huella junto con el cambio de contraseña.
	ana := a.newClient()
	if res := ana.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"Ana123"}}); res.Location != "/cuenta/contrasena" {
		t.Fatalf("primer ingreso: %s", res.Location)
	}
	mustContain(t, ana.get("/cuenta/contrasena").Body, "Cambiá tu contraseña", "Ingreso con huella", "data-passkey-add")
	if to := ana.addPasskey(phone); to != "/cuenta/contrasena" {
		t.Fatalf("registro en el primer ingreso: %q", to)
	}
	page := ana.get("/cuenta/contrasena").Body
	mustContain(t, page, "Huella agregada.", "<strong>Android</strong>", "Cambiá tu contraseña")
	if res := ana.get("/"); res.Location != "/cuenta/contrasena" {
		t.Fatal("con la huella agregada todavía hay que cambiar la contraseña")
	}
	// Con la huella también se exige el cambio pendiente.
	if to := a.newClient().passkeyLogin(phone, userHandle(anaID)); to != "/cuenta/contrasena" {
		t.Fatalf("ingreso con huella y contraseña inicial: %q", to)
	}
	ana.follow(ana.post("/cuenta/contrasena", url.Values{"current_password": {"Ana123"}, "new_password": {"pruebaAna9"}, "password_confirmation": {"pruebaAna9"}}))
	mustContain(t, ana.get("/cuenta/contrasena").Body, "Contraseña y huella", "<strong>Android</strong>", "Quitar")

	// Ingreso con huella: sin nombre ni contraseña, sesión larga de persona.
	device := a.newClient()
	if to := device.passkeyLogin(phone, userHandle(anaID)); to != "/" {
		t.Fatalf("ingreso con huella: %q", to)
	}
	mustContain(t, device.get("/").Body, "Hola, Ana.")
	if got := a.sessionExpiresIn(anaID); got < sessionIdleLong-sessionIdle {
		t.Fatalf("la sesión con huella de una persona debe durar 30 días: %s", got)
	}
	var count int64
	a.S.DB.Get(&count, "SELECT sign_count FROM passkeys WHERE user_id=?", anaID)
	if count != 2 {
		t.Fatalf("el contador debe avanzar con cada ingreso: %d", count)
	}

	// Rechazos: otro dispositivo, otra cuenta en la llave, respuesta repetida.
	stranger := a.newClient()
	if to := stranger.passkeyLogin(webauthntest.New(), nil); to != "/ingresar" {
		t.Fatalf("una huella desconocida no debe entrar: %q", to)
	}
	mustContain(t, stranger.get("/ingresar").Body, "No se pudo ingresar con la huella.")
	if to := a.newClient().passkeyLogin(phone, userHandle(anaID+1)); to != "/ingresar" {
		t.Fatalf("una llave de otra cuenta no debe entrar: %q", to)
	}
	replay := a.newClient()
	replay.get("/ingresar")
	_, opts := replay.jsonPost("/ingresar/huella/opciones", nil)
	origin, rpID := a.site()
	cd, ad, sig := phone.Get(rpID, origin, challengeOf(t, opts))
	body := map[string]string{"id": webauthn.B64.EncodeToString(phone.CredID), "clientDataJSON": webauthn.B64.EncodeToString(cd),
		"authenticatorData": webauthn.B64.EncodeToString(ad), "signature": webauthn.B64.EncodeToString(sig)}
	if _, out := replay.jsonPost("/ingresar/huella", body); out["redirect"] != "/" {
		t.Fatalf("ingreso válido: %v", out)
	}
	other := a.newClient()
	other.get("/ingresar")
	other.jsonPost("/ingresar/huella/opciones", nil)
	if _, out := other.jsonPost("/ingresar/huella", body); out["redirect"] != "/ingresar" {
		t.Fatalf("una respuesta repetida no debe entrar: %v", out)
	}
	if _, out := a.newClient().jsonPost("/ingresar/huella", body); out["redirect"] != "/ingresar" {
		t.Fatalf("sin desafío pendiente no se entra: %v", out)
	}

	// Una persona no quita huellas ajenas; la propia sí.
	var passkeyID int64
	a.S.DB.Get(&passkeyID, "SELECT id FROM passkeys WHERE user_id=?", anaID)
	beto := a.login("Beto", false)
	beto.get("/cuenta/contrasena")
	mustContain(t, beto.follow(beto.post("/cuenta/huellas/"+itoa(passkeyID)+"/quitar", nil)).Body, "Esa huella ya no está registrada.")
	ana.get("/cuenta/contrasena")
	mustContain(t, ana.follow(ana.post("/cuenta/huellas/"+itoa(passkeyID)+"/quitar", nil)).Body, "Huella quitada.")
	if to := a.newClient().passkeyLogin(phone, userHandle(anaID)); to != "/ingresar" {
		t.Fatalf("una huella quitada no debe entrar: %q", to)
	}

	// Restablecer la contraseña quita las huellas.
	if to := ana.addPasskey(webauthntest.New()); to != "/cuenta/contrasena" {
		t.Fatalf("segunda huella: %q", to)
	}
	admin.get("/usuarios")
	admin.post("/usuarios/"+itoa(anaID)+"/restablecer", nil)
	var left int
	a.S.DB.Get(&left, "SELECT COUNT(*) FROM passkeys WHERE user_id=?", anaID)
	if left != 0 {
		t.Fatalf("restablecer debe quitar las huellas: %d", left)
	}

	// Sin sesión no se registran huellas.
	if _, out := a.newClient().jsonPost("/cuenta/huellas/opciones", nil); out["redirect"] != "/ingresar" {
		t.Fatalf("registro sin sesión: %v", out)
	}
}

func TestPasskeyRegistrationRejected(t *testing.T) {
	a := newTestApp(t)
	ana := a.login("Ana", false)
	ana.get("/cuenta/contrasena")
	dev := webauthntest.New()
	dev.Flags = 0x01 // solo presencia: el dispositivo no verificó a la persona
	if to := ana.addPasskey(dev); to != "/cuenta/contrasena" {
		t.Fatalf("redirección: %q", to)
	}
	mustContain(t, ana.get("/cuenta/contrasena").Body, "No se pudo registrar la huella.")
	var n int
	a.S.DB.Get(&n, "SELECT COUNT(*) FROM passkeys")
	if n != 0 {
		t.Fatal("se guardó una huella sin verificar a la persona")
	}
	// La misma llave no se registra dos veces.
	ok := webauthntest.New()
	ana.addPasskey(ok)
	ana.addPasskey(ok)
	mustContain(t, ana.get("/cuenta/contrasena").Body, "Esa huella ya está registrada.")
}
