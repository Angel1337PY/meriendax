package webauthn

import (
	"encoding/binary"
	"errors"
)

// Decodificador CBOR (RFC 8949) mínimo para los datos de WebAuthn: enteros, cadenas de
// bytes y de texto, listas, mapas, booleanos y null, sin longitudes indefinidas.

var errCBOR = errors.New("CBOR inválido")

const cborMaxDepth = 8

// decodeCBOR lee un valor y devuelve el resto de los bytes.
func decodeCBOR(data []byte) (any, []byte, error) {
	return decodeItem(data, 0)
}

func decodeItem(data []byte, depth int) (any, []byte, error) {
	if depth > cborMaxDepth || len(data) == 0 {
		return nil, nil, errCBOR
	}
	major, info := data[0]>>5, data[0]&0x1f
	data = data[1:]
	if major == 7 {
		switch info {
		case 20:
			return false, data, nil
		case 21:
			return true, data, nil
		case 22, 23:
			return nil, data, nil
		}
		return nil, nil, errCBOR
	}
	var n uint64
	switch {
	case info < 24:
		n = uint64(info)
	case info == 24 && len(data) >= 1:
		n, data = uint64(data[0]), data[1:]
	case info == 25 && len(data) >= 2:
		n, data = uint64(binary.BigEndian.Uint16(data)), data[2:]
	case info == 26 && len(data) >= 4:
		n, data = uint64(binary.BigEndian.Uint32(data)), data[4:]
	case info == 27 && len(data) >= 8:
		n, data = binary.BigEndian.Uint64(data), data[8:]
	default:
		return nil, nil, errCBOR
	}
	switch major {
	case 0:
		if n > 1<<62 {
			return nil, nil, errCBOR
		}
		return int64(n), data, nil
	case 1:
		if n > 1<<62 {
			return nil, nil, errCBOR
		}
		return -1 - int64(n), data, nil
	case 2, 3:
		if n > uint64(len(data)) {
			return nil, nil, errCBOR
		}
		b := append([]byte(nil), data[:n]...)
		if major == 3 {
			return string(b), data[n:], nil
		}
		return b, data[n:], nil
	case 4:
		if n > uint64(len(data)) {
			return nil, nil, errCBOR
		}
		list := make([]any, 0, n)
		for i := uint64(0); i < n; i++ {
			v, rest, err := decodeItem(data, depth+1)
			if err != nil {
				return nil, nil, err
			}
			list, data = append(list, v), rest
		}
		return list, data, nil
	case 5:
		if n > uint64(len(data)) {
			return nil, nil, errCBOR
		}
		m := make(map[any]any, n)
		for i := uint64(0); i < n; i++ {
			k, rest, err := decodeItem(data, depth+1)
			if err != nil {
				return nil, nil, err
			}
			switch k.(type) {
			case int64, string:
			default:
				return nil, nil, errCBOR
			}
			v, rest, err := decodeItem(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			if _, dup := m[k]; dup {
				return nil, nil, errCBOR
			}
			m[k], data = v, rest
		}
		return m, data, nil
	}
	return nil, nil, errCBOR // etiquetas (6) no se usan
}
