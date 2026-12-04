package webauthn_test

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"testing"

	"meriendax/internal/webauthn"
	"meriendax/internal/webauthn/webauthntest"
)

const (
	rpID   = "merienda.ejemplo.com"
	origin = "https://merienda.ejemplo.com"
)

func challenge() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}

func register(t *testing.T, dev *webauthntest.Authenticator) *webauthn.Credential {
	t.Helper()
	ch := challenge()
	id, cd, att := dev.Create(rpID, origin, ch)
	cred, err := webauthn.Ceremony{Challenge: ch, Origin: origin, RPID: rpID}.VerifyRegistration(id, cd, att)
	if err != nil {
		t.Fatalf("registro: %v", err)
	}
	return cred
}

func TestRegistrationAndLogin(t *testing.T) {
	dev := webauthntest.New()
	cred := register(t, dev)
	if !bytes.Equal(cred.ID, dev.CredID) || cred.SignCount != 0 {
		t.Fatalf("llave registrada: %x %d", cred.ID, cred.SignCount)
	}
	for i := 1; i <= 2; i++ {
		ch := challenge()
		cd, ad, sig := dev.Get(rpID, origin, ch)
		count, err := webauthn.Ceremony{Challenge: ch, Origin: origin, RPID: rpID}.VerifyAssertion(*cred, cd, ad, sig)
		if err != nil || count != uint32(i) {
			t.Fatalf("ingreso %d: %v %d", i, err, count)
		}
		cred.SignCount = count
	}
}

func TestRegistrationRejects(t *testing.T) {
	cases := map[string]func(dev *webauthntest.Authenticator, c *webauthn.Ceremony, id, cd, att *[]byte){
		"otro desafío": func(_ *webauthntest.Authenticator, c *webauthn.Ceremony, _, _, _ *[]byte) { c.Challenge = challenge() },
		"otro origen": func(_ *webauthntest.Authenticator, c *webauthn.Ceremony, _, _, _ *[]byte) {
			c.Origin = "https://otro.com"
		},
		"otro dominio": func(_ *webauthntest.Authenticator, c *webauthn.Ceremony, _, _, _ *[]byte) { c.RPID = "otro.com" },
		"tipo get": func(_ *webauthntest.Authenticator, c *webauthn.Ceremony, _, cd, _ *[]byte) {
			*cd = webauthntest.ClientData("webauthn.get", c.Challenge, origin)
		},
		"sin verificar a la persona": func(dev *webauthntest.Authenticator, c *webauthn.Ceremony, id, cd, att *[]byte) {
			dev.Flags = 0x01
			*id, *cd, *att = dev.Create(rpID, origin, c.Challenge)
		},
		"otro id": func(_ *webauthntest.Authenticator, _ *webauthn.Ceremony, id, _, _ *[]byte) { *id = []byte("otra") },
		"atestación rota": func(_ *webauthntest.Authenticator, _ *webauthn.Ceremony, _, _, att *[]byte) {
			*att = (*att)[:len(*att)-3]
		},
		"atestación vacía":   func(_ *webauthntest.Authenticator, _ *webauthn.Ceremony, _, _, att *[]byte) { *att = nil },
		"clientData no JSON": func(_ *webauthntest.Authenticator, _ *webauthn.Ceremony, _, cd, _ *[]byte) { *cd = []byte("{") },
	}
	for name, mutate := range cases {
		dev := webauthntest.New()
		c := webauthn.Ceremony{Challenge: challenge(), Origin: origin, RPID: rpID}
		id, cd, att := dev.Create(rpID, origin, c.Challenge)
		mutate(dev, &c, &id, &cd, &att)
		if _, err := c.VerifyRegistration(id, cd, att); err == nil {
			t.Errorf("%s: se aceptó el registro", name)
		}
	}
}

func TestAssertionRejects(t *testing.T) {
	dev := webauthntest.New()
	cred := register(t, dev)
	other := webauthntest.New()
	check := func(name string, c webauthn.Ceremony, cred webauthn.Credential, cd, ad, sig []byte) {
		t.Helper()
		if _, err := c.VerifyAssertion(cred, cd, ad, sig); err == nil {
			t.Errorf("%s: se aceptó el ingreso", name)
		}
	}
	ch := challenge()
	ok := webauthn.Ceremony{Challenge: ch, Origin: origin, RPID: rpID}
	cd, ad, sig := dev.Get(rpID, origin, ch)

	check("otro desafío", webauthn.Ceremony{Challenge: challenge(), Origin: origin, RPID: rpID}, *cred, cd, ad, sig)
	check("otro origen", webauthn.Ceremony{Challenge: ch, Origin: "https://otro.com", RPID: rpID}, *cred, cd, ad, sig)
	bad := append([]byte{}, sig...)
	bad[len(bad)-1] ^= 1
	check("firma alterada", ok, *cred, cd, ad, bad)
	_, oad, osig := other.Get(rpID, origin, ch)
	check("firma de otro dispositivo", ok, *cred, cd, oad, osig)
	check("contador que no avanza", ok, webauthn.Credential{ID: cred.ID, PublicKey: cred.PublicKey, SignCount: 5}, cd, ad, sig)
	// Sin verificación de la persona (solo presencia).
	unverified := append([]byte{}, ad...)
	unverified[32] = 0x01
	check("sin verificar a la persona", ok, *cred, cd, unverified, dev.Sign(unverified, cd))
	check("registro en lugar de ingreso", ok, *cred, webauthntest.ClientData("webauthn.create", ch, origin), ad, sig)
	check("datos cortos", ok, *cred, cd, ad[:30], sig)

	if _, err := ok.VerifyAssertion(*cred, cd, ad, sig); err != nil {
		t.Fatalf("el ingreso válido falló: %v", err)
	}
}

func TestRS256(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	e := binary.BigEndian.AppendUint32(nil, uint32(key.E))
	for len(e) > 1 && e[0] == 0 {
		e = e[1:]
	}
	// Clave COSE RSA: {1: 3, 3: -257, -1: n, -2: e}
	cose := []byte{0xa4, 0x01, 0x03, 0x03, 0x39, 0x01, 0x00, 0x20, 0x59, 0x01, 0x00}
	cose = append(cose, key.N.Bytes()...)
	cose = append(append(cose, 0x21, 0x40|byte(len(e))), e...)
	cred := webauthn.Credential{ID: []byte("rsa"), PublicKey: cose}

	ch := challenge()
	cd := webauthntest.ClientData("webauthn.get", ch, origin)
	h := sha256.Sum256([]byte(rpID))
	ad := append(append([]byte{}, h[:]...), 0x05, 0, 0, 0, 0)
	ch2 := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), ch2[:]...))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (webauthn.Ceremony{Challenge: ch, Origin: origin, RPID: rpID}).VerifyAssertion(cred, cd, ad, sig); err != nil {
		t.Fatalf("RS256: %v", err)
	}
}
