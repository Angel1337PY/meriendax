package db

import (
	"context"
	"testing"
)

func TestFingerprint(t *testing.T) {
	ctx := context.Background()
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.MustExec("CREATE TABLE f(a, b)")
	d.MustExec("INSERT INTO f VALUES(1,'x'),(NULL,X'00')")
	q := "SELECT a,b FROM f ORDER BY rowid"
	first, err := Fingerprint(ctx, d, q)
	if err != nil || len(first) != 64 {
		t.Fatalf("huella: %q %v", first, err)
	}
	if again, _ := Fingerprint(ctx, d, q); again != first {
		t.Fatal("la huella debe ser estable")
	}
	// Mismo texto con otro tipo de valor: otra huella.
	d.MustExec("UPDATE f SET a='1' WHERE a=1")
	if changed, _ := Fingerprint(ctx, d, q); changed == first {
		t.Fatal("la huella debe distinguir el tipo de valor")
	}
}
