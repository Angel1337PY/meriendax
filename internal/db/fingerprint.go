package db

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"math"

	"github.com/jmoiron/sqlx"
)

// Fingerprint devuelve un SHA-256 de todas las filas de la consulta, distinguiendo tipos de valor.
func Fingerprint(ctx context.Context, q sqlx.QueryerContext, query string, args ...any) (string, error) {
	rows, err := q.QueryxContext(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		vals, err := rows.SliceScan()
		if err != nil {
			return "", err
		}
		h.Write([]byte{'R'})
		for _, v := range vals {
			writeValue(h, v)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeValue(h hash.Hash, v any) {
	var n [8]byte
	switch t := v.(type) {
	case nil:
		h.Write([]byte{'N'})
	case int64:
		h.Write([]byte{'I'})
		binary.BigEndian.PutUint64(n[:], uint64(t))
		h.Write(n[:])
	case float64:
		h.Write([]byte{'F'})
		binary.BigEndian.PutUint64(n[:], math.Float64bits(t))
		h.Write(n[:])
	case string:
		h.Write([]byte{'T'})
		binary.BigEndian.PutUint64(n[:], uint64(len(t)))
		h.Write(n[:])
		h.Write([]byte(t))
	case []byte:
		h.Write([]byte{'B'})
		binary.BigEndian.PutUint64(n[:], uint64(len(t)))
		h.Write(n[:])
		h.Write(t)
	default:
		s := fmt.Sprintf("%T:%v", t, t)
		h.Write([]byte{'O'})
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
}
