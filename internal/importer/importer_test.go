package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"meriendax/internal/db"
)

// Actualizaciones de esquema de la versión PHP, en el orden de app/database.php.
var phpUpdates = []string{
	// app/updates.php (management-v1)
	`CREATE TABLE IF NOT EXISTS app_updates(name TEXT PRIMARY KEY)`,
	`ALTER TABLE orders ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled'))`,
	`ALTER TABLE orders ADD COLUMN cancelled_at TEXT`,
	`ALTER TABLE orders ADD COLUMN cancelled_by INTEGER REFERENCES users(id)`,
	`CREATE TABLE product_usage(product_id INTEGER PRIMARY KEY REFERENCES products(id))`,
	`INSERT INTO product_usage(product_id) SELECT DISTINCT product_id FROM order_items`,
	`CREATE TRIGGER remember_product_usage AFTER INSERT ON order_items BEGIN INSERT OR IGNORE INTO product_usage(product_id) VALUES(NEW.product_id); END`,
	`INSERT INTO app_updates(name) VALUES('management-v1')`,
	// app/operations.php
	`ALTER TABLE users ADD COLUMN auth_token TEXT`,
	`UPDATE users SET auth_token=lower(hex(randomblob(32)))`,
	`CREATE TABLE delivery_received (
		round_id INTEGER NOT NULL REFERENCES rounds(id),
		product_id INTEGER NOT NULL REFERENCES products(id),
		quantity INTEGER NOT NULL CHECK(quantity BETWEEN 0 AND 1000000),
		received_by INTEGER NOT NULL REFERENCES users(id),
		updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
		PRIMARY KEY(round_id,product_id))`,
	`INSERT INTO app_updates(name) VALUES('operations-v1')`,
	`ALTER TABLE rounds ADD COLUMN observation TEXT NOT NULL DEFAULT ''`,
	`INSERT INTO app_updates(name) VALUES('round-observation-v1')`,
	// app/repeat-orders.php
	`CREATE TABLE orders_next (
		id INTEGER PRIMARY KEY,
		round_id INTEGER NOT NULL REFERENCES rounds(id),
		user_id INTEGER NOT NULL REFERENCES users(id),
		notes TEXT NOT NULL DEFAULT '',
		paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
		payment_method TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
		status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled')),
		cancelled_at TEXT,
		cancelled_by INTEGER REFERENCES users(id))`,
	`INSERT INTO orders_next(id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by) SELECT id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by FROM orders`,
	`DROP TABLE orders`,
	`ALTER TABLE orders_next RENAME TO orders`,
	`CREATE INDEX orders_by_user ON orders(user_id)`,
	`CREATE UNIQUE INDEX one_active_order_per_person ON orders(round_id,user_id) WHERE status='active'`,
	`CREATE TRIGGER orders_updated AFTER UPDATE ON orders BEGIN UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id; END`,
	`INSERT INTO app_updates(name) VALUES('repeat-orders-v1')`,
	// app/client-info.php
	`ALTER TABLE users ADD COLUMN registration_ip TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE users ADD COLUMN registration_computer TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE users ADD COLUMN registration_computer_source TEXT NOT NULL DEFAULT ''`,
	`INSERT INTO app_updates(name) VALUES('registration-client-v1')`,
	// app/security.php
	`ALTER TABLE users ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'pending' CHECK(approval_status IN ('pending','approved'))`,
	`UPDATE users SET approval_status='approved'`,
	`CREATE TABLE login_attempts (bucket TEXT PRIMARY KEY, failures INTEGER NOT NULL, last_attempt INTEGER NOT NULL, blocked_until INTEGER NOT NULL)`,
	`CREATE INDEX login_attempts_expiry ON login_attempts(last_attempt)`,
	`INSERT INTO app_updates(name) VALUES('access-security-v1')`,
}

// app/guest-schema.php (guest-orders-v1)
var phpGuestUpdate = []string{
	`CREATE TABLE orders_guest_next (
		id INTEGER PRIMARY KEY,
		round_id INTEGER NOT NULL REFERENCES rounds(id),
		user_id INTEGER REFERENCES users(id),
		notes TEXT NOT NULL DEFAULT '',
		paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
		payment_method TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
		status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled')),
		cancelled_at TEXT, cancelled_by INTEGER REFERENCES users(id),
		guest_name TEXT NOT NULL DEFAULT '',
		guest_token_hash TEXT,
		guest_ip TEXT NOT NULL DEFAULT '',
		guest_computer TEXT NOT NULL DEFAULT '',
		guest_computer_source TEXT NOT NULL DEFAULT '',
		guest_suggested_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
		guest_link_status TEXT NOT NULL DEFAULT 'registered' CHECK(guest_link_status IN ('registered','pending','approved')),
		guest_reviewed_by INTEGER REFERENCES users(id),
		guest_reviewed_at TEXT,
		guest_created_at TEXT,
		CHECK(user_id IS NOT NULL OR (guest_token_hash IS NOT NULL AND length(guest_name)>0)))`,
	`INSERT INTO orders_guest_next(id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by) SELECT id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by FROM orders`,
	`DROP TABLE orders`,
	`ALTER TABLE orders_guest_next RENAME TO orders`,
	`CREATE INDEX orders_by_user ON orders(user_id)`,
	`CREATE UNIQUE INDEX one_active_order_per_person ON orders(round_id,user_id) WHERE status='active'`,
	`CREATE UNIQUE INDEX one_active_guest_order ON orders(round_id,guest_token_hash) WHERE status='active' AND guest_token_hash IS NOT NULL`,
	`CREATE TRIGGER orders_updated AFTER UPDATE ON orders BEGIN UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id; END`,
	`CREATE TABLE guest_link_reviews (
		id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		old_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
		new_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
		reviewed_by INTEGER NOT NULL REFERENCES users(id),
		created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')))`,
	`CREATE TABLE guest_limits(bucket TEXT PRIMARY KEY, started_at INTEGER NOT NULL, hits INTEGER NOT NULL)`,
	`INSERT INTO app_updates(name) VALUES('guest-orders-v1')`,
	`CREATE TABLE IF NOT EXISTS catalog_imports (import_key TEXT PRIMARY KEY, imported_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')))`,
}

var photo = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0, 1, 2, 0xff}, 5000)...)

// newPHPDatabase crea una base con el esquema de la versión PHP (database.sql + actualizaciones).
// Las conexiones sin _pragma tienen foreign_keys desactivado, como PHP durante sus reconstrucciones.
func newPHPDatabase(t *testing.T, guest bool) (string, *sqlx.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "viejo.sqlite")
	php, err := sqlx.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	php.SetMaxOpenConns(1)
	t.Cleanup(func() { php.Close() })
	schema, err := os.ReadFile("testdata/legacy-database.sql")
	if err != nil {
		t.Fatal(err)
	}
	stmts := append([]string{string(schema)}, phpUpdates...)
	if guest {
		stmts = append(stmts, phpGuestUpdate...)
	}
	for _, s := range stmts {
		if _, err := php.Exec(s); err != nil {
			t.Fatalf("%v\n%s", err, s)
		}
	}
	return path, php
}

func phpHash(t *testing.T, password string) string {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return "$2y$" + string(h[4:])
}

func loadSample(t *testing.T, php *sqlx.DB) {
	t.Helper()
	exec(t, php,
		`INSERT INTO users(id,name,password_hash,is_admin,created_at,auth_token,registration_ip,registration_computer,registration_computer_source,approval_status) VALUES
		 (1,'Ana',?,1,'2026-01-02 08:00:00','tok-ana','10.0.0.5','PC-ANA','netbios','approved'),
		 (2,'Beto',?,0,'2026-01-03 09:00:00','tok-beto','','','','approved'),
		 (5,'Ceci',?,0,'2026-01-04 10:00:00','tok-ceci','10.0.0.9','','','pending')`,
		phpHash(t, "clave-ana-1"), phpHash(t, "clave-beto-1"), phpHash(t, "clave-ceci-1"))
	exec(t, php, `INSERT INTO venues(id,name,active) VALUES(7,'Panadería Sur',1),(8,'Cerrado',0)`)
	exec(t, php, `INSERT INTO products(id,venue_id,name,description,unit_price,active) VALUES
		(10,7,'Chipa','',3000,1),(11,7,'Cocido','con leche',4000,1),(12,8,'Viejo','',1000,0)`)
	exec(t, php, `INSERT INTO product_photos(product_id,mime_type,image) VALUES(10,'image/png',?)`, photo)
	exec(t, php, `INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at,ended_at,observation) VALUES
		(1,1,1,'Local del Excel','closed','2026-02-01 12:00:00','2026-02-01 15:00:00','primera'),
		(2,2,7,'Panadería Sur','cancelled','2026-02-02 12:00:00','2026-02-02 13:00:00',''),
		(3,1,7,'Panadería Sur','open','2026-02-03 12:00:00',NULL,'hoy')`)
	exec(t, php, `INSERT INTO orders(id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by) VALUES
		(1,1,1,'sin sal',10000,'Efectivo','2026-02-01 12:10:00','active',NULL,NULL),
		(2,1,2,'',0,'','2026-02-01 12:20:00','cancelled','2026-02-01 12:30:00',1),
		(3,3,2,'',7000,'Transferencia','2026-02-03 12:05:00','active',NULL,NULL)`)
	exec(t, php, `INSERT INTO orders(id,round_id,user_id,updated_at,guest_name,guest_token_hash,guest_ip,guest_computer,guest_computer_source,guest_suggested_user_id,guest_link_status,guest_created_at) VALUES
		(4,3,NULL,'2026-02-03 12:07:00','Visitante','abc123hash','10.0.0.77','PC-X','netbios',5,'pending','2026-02-03 12:06:00')`)
	exec(t, php, `INSERT INTO order_items(id,order_id,product_id,product_name,unit_price,quantity) VALUES
		(1,1,1,'Empanada de jamón',5000,2),(2,2,2,'Empanada de carne',5000,1),
		(3,3,10,'Chipa',3000,1),(4,3,11,'Cocido',4000,1),(5,4,10,'Chipa',3000,3)`)
	exec(t, php, `INSERT OR IGNORE INTO product_usage(product_id) VALUES(12)`)
	exec(t, php, `INSERT INTO delivery_received(round_id,product_id,quantity,received_by,updated_at) VALUES(1,1,2,1,'2026-02-01 14:00:00')`)
	exec(t, php, `INSERT INTO guest_link_reviews(id,order_id,old_user_id,new_user_id,reviewed_by,created_at) VALUES(1,4,NULL,5,1,'2026-02-03 13:00:00')`)
	exec(t, php, `INSERT INTO login_attempts VALUES('name:ana',3,1700000000,0)`)
	exec(t, php, `INSERT INTO guest_limits VALUES('ip:10.0.0.77',1700000000,2)`)
	exec(t, php, `INSERT INTO catalog_imports(import_key) VALUES('coco-loli-v1')`)
}

func exec(t *testing.T, q *sqlx.DB, sql string, args ...any) {
	t.Helper()
	if _, err := q.Exec(sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func fileSum(t *testing.T, path string) [32]byte {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	from, php := newPHPDatabase(t, true)
	loadSample(t, php)
	php.Close()
	before := fileSum(t, from)
	dir := t.TempDir()

	res, err := Run(ctx, from, dir)
	if err != nil {
		t.Fatal(err)
	}
	if fileSum(t, from) != before {
		t.Fatal("la base PHP se modificó")
	}
	if _, err := os.Stat(res.Backup); err != nil {
		t.Fatalf("respaldo previo: %v", err)
	}
	rows := map[string]int64{}
	for _, s := range res.Tables {
		rows[s.Name] = s.Rows
	}
	want := map[string]int64{"users": 3, "venues": 3, "products": 6, "product_photos": 1, "product_usage": 5,
		"rounds": 3, "orders": 4, "order_items": 5, "delivery_received": 1, "guest_link_reviews": 1}
	for k, v := range want {
		if rows[k] != v {
			t.Errorf("%s: %d filas, quiero %d", k, rows[k], v)
		}
	}

	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var n int
	d.Get(&n, "SELECT COUNT(*) FROM products WHERE id>12")
	if n != 0 {
		t.Error("quedó el catálogo de semilla")
	}
	var hash string
	d.Get(&hash, "SELECT password_hash FROM users WHERE name='Ana'")
	if !strings.HasPrefix(hash, "$2y$") || bcrypt.CompareHashAndPassword([]byte(hash), []byte("clave-ana-1")) != nil {
		t.Errorf("hash de contraseña no conservado: %q", hash)
	}
	var u struct {
		Token, IP, Computer, Source, Approval string
	}
	d.QueryRow("SELECT auth_token,registration_ip,registration_computer,registration_computer_source,approval_status FROM users WHERE id=1").
		Scan(&u.Token, &u.IP, &u.Computer, &u.Source, &u.Approval)
	if u.Token != "tok-ana" || u.IP != "10.0.0.5" || u.Computer != "PC-ANA" || u.Source != "netbios" || u.Approval != "approved" {
		t.Errorf("datos de registro: %+v", u)
	}
	var approval string
	d.Get(&approval, "SELECT approval_status FROM users WHERE id=5")
	if approval != "approved" {
		t.Error("una cuenta pendiente con pedidos sugeridos debe quedar aprobada")
	}
	var img []byte
	d.Get(&img, "SELECT image FROM product_photos WHERE product_id=10")
	if !bytes.Equal(img, photo) {
		t.Error("foto distinta")
	}
	var updated []string
	d.Select(&updated, "SELECT updated_at FROM orders ORDER BY id")
	if strings.Join(updated, ",") != "2026-02-01 12:10:00,2026-02-01 12:20:00,2026-02-03 12:05:00,2026-02-03 12:07:00" {
		t.Errorf("updated_at no conservado: %v", updated)
	}
	var usage []int
	d.Select(&usage, "SELECT product_id FROM product_usage ORDER BY product_id")
	if len(usage) != 5 || usage[4] != 12 {
		t.Errorf("product_usage: %v", usage)
	}
	var guest struct {
		Name, Token, Status string
		Suggested           int
	}
	d.QueryRow("SELECT guest_name,guest_token_hash,guest_link_status,guest_suggested_user_id FROM orders WHERE id=4 AND user_id IS NULL").
		Scan(&guest.Name, &guest.Token, &guest.Status, &guest.Suggested)
	if guest.Name != "Visitante" || guest.Token != "abc123hash" || guest.Status != "pending" || guest.Suggested != 5 {
		t.Errorf("pedido de invitado: %+v", guest)
	}
	d.Get(&n, "SELECT COUNT(*) FROM login_attempts")
	if n != 0 {
		t.Error("se copiaron intentos de login")
	}
	d.Get(&n, "SELECT COUNT(*) FROM guest_limits")
	if n != 0 {
		t.Error("se copiaron límites de invitados")
	}
	// Los triggers vuelven a funcionar después de importar.
	d.MustExec("UPDATE orders SET notes='x' WHERE id=1")
	var stamp string
	d.Get(&stamp, "SELECT updated_at FROM orders WHERE id=1")
	if stamp == "2026-02-01 12:10:00" {
		t.Error("orders_updated no se restauró")
	}
	d.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,3,'Delivery',5000,1)")
	d.Get(&n, "SELECT COUNT(*) FROM product_usage WHERE product_id=3")
	if n != 1 {
		t.Error("remember_product_usage no se restauró")
	}

	// Una segunda importación se rechaza: la base ya tiene datos.
	d.Close()
	if _, err := Run(ctx, from, dir); err == nil || !strings.Contains(err.Error(), "ya tiene datos") {
		t.Fatalf("debía rechazar un destino con datos: %v", err)
	}
}

func TestImportRejectsUsedDestination(t *testing.T) {
	from, php := newPHPDatabase(t, true)
	loadSample(t, php)
	php.Close()
	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.MustExec("INSERT INTO users(name,password_hash,approval_status) VALUES('Otra','x','approved')")
	d.Close()
	if _, err := Run(context.Background(), from, dir); err == nil || !strings.Contains(err.Error(), "ya tiene datos") {
		t.Fatalf("debía rechazar: %v", err)
	}
	d, _ = db.Open(dir)
	defer d.Close()
	var n int
	d.Get(&n, "SELECT COUNT(*) FROM products")
	if n != 92 {
		t.Errorf("se modificó el catálogo del destino: %d", n)
	}
}

func TestImportRejectsInvalidSource(t *testing.T) {
	ctx := context.Background()

	garbage := filepath.Join(t.TempDir(), "roto.sqlite")
	os.WriteFile(garbage, bytes.Repeat([]byte("no es una base "), 400), 0o600)
	if _, err := Run(ctx, garbage, t.TempDir()); err == nil {
		t.Error("aceptó un archivo que no es SQLite")
	}

	if _, err := Run(ctx, filepath.Join(t.TempDir(), "no-existe.sqlite"), t.TempDir()); err == nil {
		t.Error("aceptó un archivo inexistente")
	}

	// Sin la actualización de invitados faltan columnas y tablas.
	old, php := newPHPDatabase(t, false)
	php.Close()
	_, err := Run(ctx, old, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "orders.guest_name") || !strings.Contains(err.Error(), "guest_link_reviews") {
		t.Errorf("esquema incompleto: %v", err)
	}

	// Referencias rotas.
	broken, php := newPHPDatabase(t, true)
	loadSample(t, php)
	exec(t, php, "INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(99,1,'Huérfano',1,1)")
	php.Close()
	dir := t.TempDir()
	_, err = Run(ctx, broken, dir)
	if err == nil || !strings.Contains(err.Error(), "referencias inválidas") {
		t.Errorf("referencias rotas: %v", err)
	}
	if _, err := os.Stat(db.Path(dir)); err == nil {
		t.Error("creó la base destino aunque el origen era inválido")
	}

	// Columna desconocida.
	extra, php := newPHPDatabase(t, true)
	exec(t, php, "ALTER TABLE users ADD COLUMN apodo TEXT")
	php.Close()
	if _, err := Run(ctx, extra, t.TempDir()); err == nil || !strings.Contains(err.Error(), "users.apodo") {
		t.Errorf("columna desconocida: %v", err)
	}
}

func TestImportRejectsSameFile(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := Run(context.Background(), db.Path(dir), dir); err == nil {
		t.Error("aceptó importar la base sobre sí misma")
	}
}
