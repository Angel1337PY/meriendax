package main

import (
	"golang.org/x/crypto/bcrypt"

	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"meriendax/internal/app"

	"meriendax/internal/db"
)

func openTestDB(t *testing.T) (*sqlx.DB, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database, dir
}

// Casos de tests/reprice-round.php.
func TestRepriceRound(t *testing.T) {
	ctx := context.Background()
	d, dir := openTestDB(t)
	d.MustExec("INSERT INTO users(id,name,password_hash,is_admin,auth_token,approval_status) VALUES(1,'Persona uno','hash',0,'token1','approved'),(2,'Persona dos','hash',0,'token2','approved')")
	d.MustExec("UPDATE products SET unit_price=15000 WHERE id IN(1,2)")
	d.MustExec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at) VALUES(1,1,1,'Local anterior','closed','2026-11-26 12:00:00'),(2,1,1,'Local de hoy','closed','2026-11-27 12:00:00'),(3,1,1,'Cancelado','cancelled','2026-11-27 13:00:00')")
	d.MustExec("INSERT INTO orders(id,round_id,user_id,status,paid_amount,payment_method) VALUES(1,1,1,'active',0,''),(2,2,1,'active',12000,'Transferencia'),(3,2,2,'cancelled',0,''),(4,3,1,'active',0,'')")
	d.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Anterior',12000,1),(2,1,'Hoy',12000,2),(3,1,'Individual cancelado',12000,3),(4,1,'Recepción cancelada',12000,1)")

	preview, err := repriceRound(ctx, d, dir, 2, "2026-11-27", false)
	if err != nil {
		t.Fatal(err)
	}
	if p := preview.(repricePreview); len(p.Changes) != 1 || p.Changes[0].OldPrice != 12000 || p.Changes[0].NewPrice != 15000 {
		t.Fatalf("vista previa: %+v", p)
	}
	var price int64
	d.Get(&price, "SELECT unit_price FROM order_items WHERE order_id=2")
	if price != 12000 {
		t.Fatal("la vista previa modificó datos")
	}

	out, err := repriceRound(ctx, d, dir, 2, "2026-11-27", true)
	if err != nil {
		t.Fatalf("se actualiza un pedido cerrado de la fecha indicada: %v", err)
	}
	r := out.(repriceApplied)
	if r.ChangedLines != 1 || r.BeforeTotal != 24000 || r.AfterTotal != 30000 || r.Difference != 6000 || r.AffectedOrders != 1 {
		t.Fatalf("recalcula según cantidades y precios del catálogo: %+v", r)
	}
	var paid int64
	var method string
	d.QueryRow("SELECT paid_amount,payment_method FROM orders WHERE id=2").Scan(&paid, &method)
	if paid != 12000 || method != "Transferencia" {
		t.Error("conserva importes y medios de pago")
	}
	var others []int64
	d.Select(&others, "SELECT unit_price FROM order_items WHERE order_id IN (1,3,4)")
	for _, p := range others {
		if p != 12000 {
			t.Error("conserva fechas anteriores, cancelaciones y otras recepciones")
		}
	}
	var status string
	d.Get(&status, "SELECT status FROM rounds WHERE id=2")
	if status != "closed" {
		t.Error("no reabre la recepción")
	}
	if _, err := os.Stat(r.Backup); err != nil || !strings.HasPrefix(r.Backup, filepath.Join(dir, "backups")) {
		t.Errorf("crea un respaldo antes de aplicar: %v", err)
	}

	again, err := repriceRound(ctx, d, dir, 2, "2026-11-27", true)
	if err != nil || again.(repriceNoop).ChangedLines != 0 {
		t.Errorf("la operación es idempotente: %v %+v", err, again)
	}
	if _, err := repriceRound(ctx, d, dir, 2, "2026-11-26", true); err == nil {
		t.Error("rechaza una fecha que no corresponde a la recepción")
	}
	if _, err := repriceRound(ctx, d, dir, 3, "2026-11-27", true); err == nil {
		t.Error("rechaza una recepción cancelada")
	}

	d.MustExec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at) VALUES(4,1,1,'Límite','closed','2026-11-27 14:00:00')")
	d.MustExec("INSERT INTO orders(id,round_id,user_id) VALUES(5,4,1)")
	d.MustExec("UPDATE products SET unit_price=1000000 WHERE id IN(1,2)")
	d.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(5,1,'Límite 1',1000,999),(5,2,'Límite 2',1000,999)")
	var sum int64
	if _, err := repriceRound(ctx, d, dir, 4, "2026-11-27", true); err == nil {
		t.Error("debía rechazar un total que excede el límite")
	}
	d.Get(&sum, "SELECT SUM(unit_price) FROM order_items WHERE order_id=5")
	if sum != 2000 {
		t.Error("revierte todas las líneas si el total excede el límite")
	}

	report, err := checkDB(ctx, d)
	if err != nil || report.Schema != "ok" || report.Integrity[0] != "ok" || len(report.BrokenForeignKeys) != 0 {
		t.Errorf("integridad SQLite conservada: %v %+v", err, report)
	}
}

func TestCreateUsers(t *testing.T) {
	ctx := context.Background()
	d, _ := openTestDB(t)
	d.MustExec("INSERT INTO users(name,password_hash,approval_status) VALUES('Ana','x','approved')")
	res, err := createUsers(ctx, d, strings.NewReader(`{"users":[" Beto ","ana","Beto"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Name != "Beto" || res[0].Status != "created" || res[1].Name != "Ana" || res[1].Status != "existing_unchanged" {
		t.Fatalf("resultado: %+v", res)
	}
	var u struct {
		Hash     string `db:"password_hash"`
		Approval string `db:"approval_status"`
		Admin    int    `db:"is_admin"`
		Must     int    `db:"must_change_password"`
	}
	d.Get(&u, "SELECT password_hash,approval_status,is_admin,must_change_password FROM users WHERE name='Beto'")
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(app.DefaultPassword("Beto"))) != nil || u.Approval != "approved" || u.Admin != 0 || u.Must != 1 {
		t.Errorf("cuenta creada: %+v", u)
	}
	for _, in := range []string{
		`{"users":[]}`,
		`{"users":["Uno\u0007"]}`,
		`{"users":["  "]}`,
		`no es json`,
	} {
		if _, err := createUsers(ctx, d, strings.NewReader(in)); err == nil {
			t.Errorf("aceptó %s", in)
		}
	}
}

func TestExportDatabase(t *testing.T) {
	ctx := context.Background()
	d, dir := openTestDB(t)
	out := filepath.Join(dir, "copia.sqlite")
	r, err := exportDatabase(ctx, d, out)
	if err != nil {
		t.Fatal(err)
	}
	if r.Integrity != "ok" || r.Counts["products"] != 92 || len(r.SHA256) != 64 {
		t.Errorf("reporte: %+v", r)
	}
	if _, err := exportDatabase(ctx, d, out); err == nil {
		t.Error("sobrescribió un archivo existente")
	}
}
