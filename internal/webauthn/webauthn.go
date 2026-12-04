// Package webauthn verifica el registro y el ingreso con llaves de acceso (passkeys: huella,
// rostro o PIN del dispositivo) según WebAuthn nivel 2, usando solo la biblioteca estándar.
// Acepta claves ES256 (P-256) y RS256. No valida certificados de atestación: el servidor
// pide atestación "none" y confía en la llave que el dispositivo crea para esta cuenta.
package webauthn

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
)

// B64 es base64url sin relleno, el formato de los datos binarios de WebAuthn en JSON.
var B64 = base64.RawURLEncoding

const (
	flagUserPresent  = 0x01
	flagUserVerified = 0x04
	flagAttested     = 0x40

	algES256 = -7
	algRS256 = -257
)

// ErrInvalid indica una respuesta del dispositivo que no corresponde a lo pedido.
var ErrInvalid = errors.New("respuesta de llave de acceso inválida")

// Ceremony describe lo que se espera de una respuesta: el desafío enviado, el origen
// del sitio (https://host[:puerto]) y el identificador de la parte confiable (el dominio).
type Ceremony struct {
	Challenge []byte
	Origin    string
	RPID      string
}

// Credential es una llave registrada.
type Credential struct {
	ID        []byte
	PublicKey []byte // clave COSE tal como la envió el dispositivo
	SignCount uint32
}

type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

func (c Ceremony) checkClientData(raw []byte, typ string) error {
	var cd clientData
	if len(raw) > 4096 || json.Unmarshal(raw, &cd) != nil {
		return ErrInvalid
	}
	challenge, err := B64.DecodeString(cd.Challenge)
	if err != nil || cd.Type != typ || cd.CrossOrigin || cd.Origin != c.Origin ||
		len(c.Challenge) < 16 || subtle.ConstantTimeCompare(challenge, c.Challenge) != 1 {
		return ErrInvalid
	}
	return nil
}

type authData struct {
	flags     byte
	signCount uint32
	credID    []byte
	key       []byte
}

// parseAuthData lee los datos del autenticador y revisa el dominio y la verificación del usuario.
func (c Ceremony) parseAuthData(raw []byte, attested bool) (*authData, error) {
	if len(raw) < 37 {
		return nil, ErrInvalid
	}
	rpHash := sha256.Sum256([]byte(c.RPID))
	if subtle.ConstantTimeCompare(raw[:32], rpHash[:]) != 1 {
		return nil, ErrInvalid
	}
	a := &authData{flags: raw[32], signCount: binary.BigEndian.Uint32(raw[33:37])}
	// Huella, rostro o PIN: el dispositivo tiene que haber verificado a la persona.
	if a.flags&flagUserPresent == 0 || a.flags&flagUserVerified == 0 {
		return nil, ErrInvalid
	}
	if !attested {
		return a, nil
	}
	rest := raw[37:]
	if a.flags&flagAttested == 0 || len(rest) < 18 {
		return nil, ErrInvalid
	}
	n := int(binary.BigEndian.Uint16(rest[16:18])) // después del AAGUID
	rest = rest[18:]
	if n == 0 || n > 1023 || len(rest) < n {
		return nil, ErrInvalid
	}
	a.credID, rest = append([]byte(nil), rest[:n]...), rest[n:]
	_, after, err := decodeCBOR(rest)
	if err != nil {
		return nil, ErrInvalid
	}
	a.key = append([]byte(nil), rest[:len(rest)-len(after)]...)
	return a, nil
}

// VerifyRegistration revisa la respuesta de navigator.credentials.create y devuelve la llave nueva.
func (c Ceremony) VerifyRegistration(rawID, clientDataJSON, attestationObject []byte) (*Credential, error) {
	if err := c.checkClientData(clientDataJSON, "webauthn.create"); err != nil {
		return nil, err
	}
	obj, rest, err := decodeCBOR(attestationObject)
	m, ok := obj.(map[any]any)
	if err != nil || len(rest) != 0 || !ok {
		return nil, ErrInvalid
	}
	raw, ok := m["authData"].([]byte)
	if !ok {
		return nil, ErrInvalid
	}
	a, err := c.parseAuthData(raw, true)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(a.credID, rawID) {
		return nil, ErrInvalid
	}
	if _, _, err := parseKey(a.key); err != nil {
		return nil, err
	}
	return &Credential{ID: a.credID, PublicKey: a.key, SignCount: a.signCount}, nil
}

// VerifyAssertion revisa la respuesta de navigator.credentials.get para la llave guardada
// y devuelve el contador nuevo. Un contador que no avanza indica una llave copiada.
func (c Ceremony) VerifyAssertion(cred Credential, clientDataJSON, authenticatorData, signature []byte) (uint32, error) {
	if err := c.checkClientData(clientDataJSON, "webauthn.get"); err != nil {
		return 0, err
	}
	a, err := c.parseAuthData(authenticatorData, false)
	if err != nil {
		return 0, err
	}
	key, alg, err := parseKey(cred.PublicKey)
	if err != nil {
		return 0, err
	}
	clientHash := sha256.Sum256(clientDataJSON)
	digest := sha256.Sum256(append(append([]byte(nil), authenticatorData...), clientHash[:]...))
	switch alg {
	case algES256:
		if !ecdsa.VerifyASN1(key.(*ecdsa.PublicKey), digest[:], signature) {
			return 0, ErrInvalid
		}
	case algRS256:
		if rsa.VerifyPKCS1v15(key.(*rsa.PublicKey), crypto.SHA256, digest[:], signature) != nil {
			return 0, ErrInvalid
		}
	}
	if (a.signCount != 0 || cred.SignCount != 0) && a.signCount <= cred.SignCount {
		return 0, ErrInvalid
	}
	return a.signCount, nil
}

// parseKey lee una clave pública COSE (RFC 9053): EC2 P-256 con ES256 o RSA con RS256.
func parseKey(cose []byte) (crypto.PublicKey, int64, error) {
	v, rest, err := decodeCBOR(cose)
	m, ok := v.(map[any]any)
	if err != nil || len(rest) != 0 || !ok {
		return nil, 0, ErrInvalid
	}
	kty, _ := m[int64(1)].(int64)
	alg, _ := m[int64(3)].(int64)
	switch {
	case kty == 2 && alg == algES256:
		crv, _ := m[int64(-1)].(int64)
		x, _ := m[int64(-2)].([]byte)
		y, _ := m[int64(-3)].([]byte)
		if crv != 1 || len(x) != 32 || len(y) != 32 {
			return nil, 0, ErrInvalid
		}
		// Se valida que el punto esté en la curva al convertirlo.
		raw := append(append([]byte{4}, x...), y...)
		key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
		if err != nil {
			return nil, 0, ErrInvalid
		}
		return key, alg, nil
	case kty == 3 && alg == algRS256:
		n, _ := m[int64(-1)].([]byte)
		e, _ := m[int64(-2)].([]byte)
		if len(n) < 256 || len(n) > 512 || len(e) == 0 || len(e) > 4 {
			return nil, 0, ErrInvalid
		}
		exp := new(big.Int).SetBytes(e)
		if !exp.IsInt64() || exp.Int64() < 3 || exp.Int64()%2 == 0 {
			return nil, 0, ErrInvalid
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exp.Int64())}, alg, nil
	}
	return nil, 0, ErrInvalid
}
