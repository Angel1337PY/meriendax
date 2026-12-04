package db

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDailyBackup(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	// Quince respaldos diarios viejos, el último de hace dos días.
	now := time.Now()
	for i := range 15 {
		day := now.AddDate(0, 0, -16+i)
		p := filepath.Join(backups, fmt.Sprintf("meriendax-%s-diario.sqlite", day.Format("20060102-150405")))
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, day, day)
	}
	path, err := DailyBackup(ctx, d, dir, 14, now)
	if err != nil || path == "" {
		t.Fatalf("debería guardar un respaldo nuevo: %q %v", path, err)
	}
	left, _ := filepath.Glob(filepath.Join(backups, "meriendax-*-diario.sqlite"))
	if len(left) != 14 || left[len(left)-1] != path {
		t.Fatalf("deberían quedar los 14 más recientes: %v", left)
	}
	if path, err := DailyBackup(ctx, d, dir, 14, now.Add(time.Hour)); err != nil || path != "" {
		t.Fatalf("no corresponde otro respaldo en el mismo día: %q %v", path, err)
	}
	var n int
	b, _ := OpenFile(left[len(left)-1])
	defer b.Close()
	if err := b.Get(&n, "SELECT COUNT(*) FROM users"); err != nil {
		t.Fatalf("el respaldo no es una base válida: %v", err)
	}
}
