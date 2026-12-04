package webauthn

import (
	"crypto/rand"
	"testing"
)

func TestDecodeCBOR(t *testing.T) {
	// {"a": [1, -2, h'0102', true, null]}
	v, rest, err := decodeCBOR([]byte{0xa1, 0x61, 'a', 0x85, 0x01, 0x21, 0x42, 0x01, 0x02, 0xf5, 0xf6, 0xff})
	if err != nil || len(rest) != 1 {
		t.Fatalf("%v %v", err, rest)
	}
	list := v.(map[any]any)["a"].([]any)
	if list[0] != int64(1) || list[1] != int64(-2) || string(list[2].([]byte)) != "\x01\x02" || list[3] != true || list[4] != nil {
		t.Fatalf("valor: %#v", list)
	}
	for name, bad := range map[string][]byte{
		"vacío":            {},
		"largo excesivo":   {0x5a, 0xff, 0xff, 0xff, 0xff},
		"lista sin datos":  {0x9a, 0xff, 0xff, 0xff, 0xff},
		"clave repetida":   {0xa2, 0x01, 0x01, 0x01, 0x02},
		"clave de lista":   {0xa1, 0x80, 0x01},
		"largo indefinido": {0x5f},
		"etiqueta":         {0xc0, 0x01},
		"anidado profundo": {0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0x01},
	} {
		if _, _, err := decodeCBOR(bad); err == nil {
			t.Errorf("%s: se aceptó", name)
		}
	}
	// Datos al azar: nunca entra en pánico.
	buf := make([]byte, 64)
	for i := 0; i < 20000; i++ {
		rand.Read(buf)
		decodeCBOR(buf)
	}
}
