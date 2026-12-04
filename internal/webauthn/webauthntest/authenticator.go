// Package webauthntest simula un dispositivo con llave de acceso (huella) para las pruebas.
package webauthntest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"sort"
)

var b64 = base64.RawURLEncoding

// Authenticator guarda una llave ES256 por sitio, como un celular con huella.
type Authenticator struct {
	Key        *ecdsa.PrivateKey
	CredID     []byte
	UserHandle []byte
	Count      uint32
	// Flags de los datos del autenticador; por defecto presencia y verificación del usuario.
	Flags byte
}

// New crea un dispositivo con una llave nueva.
func New() *Authenticator {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	return &Authenticator{Key: key, CredID: id, Flags: 0x05}
}

// ClientData arma el clientDataJSON que enviaría el navegador.
func ClientData(typ string, challenge []byte, origin string) []byte {
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": b64.EncodeToString(challenge), "origin": origin, "crossOrigin": false})
	return b
}

func (a *Authenticator) authData(rpID string, flags byte, attested []byte) []byte {
	h := sha256.Sum256([]byte(rpID))
	out := append([]byte{}, h[:]...)
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, a.Count)
	return append(out, attested...)
}

// COSEKey devuelve la clave pública en formato COSE (EC2, P-256, ES256).
func (a *Authenticator) COSEKey() []byte {
	raw, _ := a.Key.PublicKey.Bytes() // 0x04 || X || Y
	return encode(map[int64]any{1: int64(2), 3: int64(-7), -1: int64(1), -2: raw[1:33], -3: raw[33:65]})
}

// Create responde a navigator.credentials.create: rawId, clientDataJSON y attestationObject.
func (a *Authenticator) Create(rpID, origin string, challenge []byte) (rawID, clientDataJSON, attestationObject []byte) {
	attested := make([]byte, 16) // AAGUID en cero
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(a.CredID)))
	attested = append(attested, a.CredID...)
	attested = append(attested, a.COSEKey()...)
	ad := a.authData(rpID, a.Flags|0x40, attested)
	obj := encode(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": ad})
	return a.CredID, ClientData("webauthn.create", challenge, origin), obj
}

// Get responde a navigator.credentials.get: clientDataJSON, authenticatorData y la firma.
// Cada ingreso avanza el contador.
func (a *Authenticator) Get(rpID, origin string, challenge []byte) (clientDataJSON, authenticatorData, signature []byte) {
	a.Count++
	clientDataJSON = ClientData("webauthn.get", challenge, origin)
	authenticatorData = a.authData(rpID, a.Flags, nil)
	signature = a.Sign(authenticatorData, clientDataJSON)
	return
}

// Sign firma datos del autenticador y clientDataJSON como lo hace el dispositivo.
func (a *Authenticator) Sign(authenticatorData, clientDataJSON []byte) []byte {
	ch := sha256.Sum256(clientDataJSON)
	digest := sha256.Sum256(append(append([]byte{}, authenticatorData...), ch[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.Key, digest[:])
	if err != nil {
		panic(err)
	}
	return sig
}

// encode es un codificador CBOR mínimo (enteros, bytes, texto y mapas) con claves ordenadas.
func encode(v any) []byte {
	switch t := v.(type) {
	case int64:
		if t >= 0 {
			return head(0, uint64(t))
		}
		return head(1, uint64(-1-t))
	case []byte:
		return append(head(2, uint64(len(t))), t...)
	case string:
		return append(head(3, uint64(len(t))), t...)
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := head(5, uint64(len(t)))
		for _, k := range keys {
			out = append(out, encode(k)...)
			out = append(out, encode(t[k])...)
		}
		return out
	case map[int64]any:
		keys := make([]int64, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		out := head(5, uint64(len(t)))
		for _, k := range keys {
			out = append(out, encode(k)...)
			out = append(out, encode(t[k])...)
		}
		return out
	}
	panic("tipo CBOR no soportado")
}

func head(major byte, n uint64) []byte {
	switch {
	case n < 24:
		return []byte{major<<5 | byte(n)}
	case n < 1<<8:
		return []byte{major<<5 | 24, byte(n)}
	case n < 1<<16:
		return binary.BigEndian.AppendUint16([]byte{major<<5 | 25}, uint16(n))
	default:
		return binary.BigEndian.AppendUint32([]byte{major<<5 | 26}, uint32(n))
	}
}
