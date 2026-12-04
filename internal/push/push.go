// Package push envía notificaciones Web Push (RFC 8030) con claves VAPID (RFC 8292)
// y contenido cifrado aes128gcm (RFC 8291), usando solo la biblioteca estándar.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Keys es el par de claves VAPID del servidor.
type Keys struct {
	private *ecdsa.PrivateKey
}

// NewKeys genera un par de claves VAPID nuevo.
func NewKeys() (*Keys, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Keys{private: k}, nil
}

// ParseKeys lee la clave privada guardada con Private.
func ParseKeys(private string) (*Keys, error) {
	raw, err := b64.DecodeString(private)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("clave VAPID inválida")
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("clave VAPID inválida: %w", err)
	}
	return &Keys{private: k}, nil
}

// Private devuelve la clave privada en base64url, para guardarla.
func (k *Keys) Private() string {
	raw, _ := k.private.Bytes()
	return b64.EncodeToString(raw)
}

// Public devuelve la clave pública sin comprimir en base64url (applicationServerKey del navegador).
func (k *Keys) Public() string {
	raw, _ := k.private.PublicKey.Bytes()
	return b64.EncodeToString(raw)
}

// Subscription es lo que entrega PushManager.subscribe() en el navegador.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Validate revisa que la suscripción tenga un destino HTTPS y claves del tamaño correcto.
func (s Subscription) Validate() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(s.Endpoint) > 1000 {
		return errors.New("suscripción inválida")
	}
	if p, err := b64.DecodeString(strings.TrimRight(s.Keys.P256dh, "=")); err != nil || len(p) != 65 {
		return errors.New("suscripción inválida")
	}
	if a, err := b64.DecodeString(strings.TrimRight(s.Keys.Auth, "=")); err != nil || len(a) != 16 {
		return errors.New("suscripción inválida")
	}
	return nil
}

// pushServices son los servicios de avisos de los navegadores: Chrome, Edge, Firefox, Safari
// y los navegadores basados en Chromium.
var pushServices = []string{
	"fcm.googleapis.com", "android.googleapis.com",
	"push.services.mozilla.com",
	"push.apple.com",
	"notify.windows.com",
}

// KnownService indica si el destino pertenece a un servicio de avisos de navegador,
// para no enviar mensajes del servidor a direcciones arbitrarias.
func KnownService(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushServices {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// ErrGone indica que la suscripción ya no existe y debe borrarse.
var ErrGone = errors.New("suscripción vencida")

// Sender envía mensajes firmados con las claves VAPID.
type Sender struct {
	Keys    *Keys
	Subject string // contacto del servidor: mailto: o https:
	Client  *http.Client
}

// Send cifra el mensaje y lo entrega al servicio de notificaciones de la suscripción.
func (s *Sender) Send(ctx context.Context, sub Subscription, message []byte, ttl time.Duration) error {
	if err := sub.Validate(); err != nil {
		return err
	}
	body, err := Encrypt(sub, message)
	if err != nil {
		return err
	}
	endpoint, _ := url.Parse(sub.Endpoint)
	token, err := s.token(endpoint.Scheme + "://" + endpoint.Host)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", "vapid t="+token+", k="+s.Keys.Public())
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode >= 300:
		return fmt.Errorf("el servicio de notificaciones respondió %d", res.StatusCode)
	}
	return nil
}

// token arma el JWT VAPID (ES256) para el origen del servicio de notificaciones.
func (s *Sender) token(audience string) (string, error) {
	header := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": audience, "exp": time.Now().Add(12 * time.Hour).Unix(), "sub": s.Subject})
	unsigned := header + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, sv, err := ecdsa.Sign(rand.Reader, s.Keys.private, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sv.FillBytes(sig[32:])
	return unsigned + "." + b64.EncodeToString(sig), nil
}

// Encrypt cifra el mensaje para la suscripción según RFC 8291 (un solo registro aes128gcm).
func Encrypt(sub Subscription, message []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	server, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return encrypt(sub, message, salt, server)
}

func encrypt(sub Subscription, message, salt []byte, server *ecdh.PrivateKey) ([]byte, error) {
	if len(message) > 3800 {
		return nil, errors.New("mensaje demasiado largo")
	}
	uaRaw, err := b64.DecodeString(strings.TrimRight(sub.Keys.P256dh, "="))
	if err != nil {
		return nil, err
	}
	auth, err := b64.DecodeString(strings.TrimRight(sub.Keys.Auth, "="))
	if err != nil {
		return nil, err
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw)
	if err != nil {
		return nil, err
	}
	shared, err := server.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := server.PublicKey().Bytes()

	// IKM = HKDF(auth, shared, "WebPush: info\0" || ua_public || as_public, 32)
	info := append(append([]byte("WebPush: info\x00"), uaRaw...), asPublic...)
	ikm := hkdfExpand(hmacSum(auth, shared), info, 32)
	prk := hmacSum(salt, ikm)
	cek := hkdfExpand(prk, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfExpand(prk, []byte("Content-Encoding: nonce\x00"), 12)

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain := append(append([]byte{}, message...), 0x02) // delimitador del último registro
	header := make([]byte, 0, 16+4+1+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, 4096)
	header = append(header, byte(len(asPublic)))
	header = append(header, asPublic...)
	return gcm.Seal(header, nonce, plain, nil), nil
}

func hmacSum(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

// hkdfExpand es HKDF-Expand con SHA-256 para salidas de hasta 32 bytes (un solo bloque).
func hkdfExpand(prk, info []byte, length int) []byte {
	return hmacSum(prk, append(append([]byte{}, info...), 0x01))[:length]
}
