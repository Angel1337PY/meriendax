// Package importer copia la base SQLite de la versión PHP a la base de MeriendaX en Go.
package importer

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// copyTables se copian en este orden (padres antes que hijos) conservando los id.
var copyTables = []string{
	"users", "venues", "products", "product_photos", "product_usage",
	"rounds", "orders", "order_items", "delivery_received", "guest_link_reviews",
}

// presentTables deben existir en el origen (esquema final de PHP) pero no se copian.
var presentTables = []string{"login_attempts", "guest_limits"}

// catalogTables contiene la semilla de la base nueva; se borran en este orden antes de copiar.
var catalogTables = []string{"product_photos", "product_usage", "products", "venues"}

// userTables con filas indican que la base destino ya está en uso.
var userTables = []string{"users", "rounds", "orders"}

// pausedTriggers se quitan durante la copia para conservar updated_at y product_usage tal cual.
var pausedTriggers = []string{"orders_updated", "remember_product_usage"}

var orderBy = map[string]string{
	"product_photos":    "product_id",
	"product_usage":     "product_id",
	"delivery_received": "round_id,product_id",
}

// Total es una cifra de control calculada igual en el origen y en el destino.
type Total struct {
	Label string
	Expr  string
	Value int64
}

var controls = map[string][]Total{
	"users":              {{Label: "administradores", Expr: "SUM(is_admin)"}, {Label: "aprobados", Expr: "SUM(approval_status='approved')"}, {Label: "largo de hashes", Expr: "SUM(length(password_hash))"}},
	"venues":             {{Label: "activos", Expr: "SUM(active)"}},
	"products":           {{Label: "suma de precios", Expr: "SUM(unit_price)"}, {Label: "activos", Expr: "SUM(active)"}},
	"product_photos":     {{Label: "bytes de imágenes", Expr: "SUM(length(image))"}},
	"product_usage":      {{Label: "suma de id", Expr: "SUM(product_id)"}},
	"rounds":             {{Label: "abiertas", Expr: "SUM(status='open')"}, {Label: "cerradas", Expr: "SUM(status='closed')"}},
	"orders":             {{Label: "pagado", Expr: "SUM(paid_amount)"}, {Label: "activos", Expr: "SUM(status='active')"}, {Label: "de invitados", Expr: "SUM(user_id IS NULL)"}},
	"order_items":        {{Label: "cantidad", Expr: "SUM(quantity)"}, {Label: "importe", Expr: "SUM(quantity*unit_price)"}},
	"delivery_received":  {{Label: "cantidad", Expr: "SUM(quantity)"}},
	"guest_link_reviews": {{Label: "suma de id", Expr: "SUM(id)"}},
}

// TableSummary resume una tabla importada.
type TableSummary struct {
	Name   string
	Rows   int64
	Totals []Total
	Hash   string
}

// Result describe una importación terminada.
type Result struct {
	Backup string
	Tables []TableSummary
}

// Run valida la base PHP en from y la copia a la base de dataDir, que debe estar sin datos de usuario.
func Run(ctx context.Context, from, dataDir string) (*Result, error) {
	src, err := openSource(from)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	conn, err := src.Connx(ctx)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir la base PHP: %w", err)
	}
	defer conn.Close()
	// Una transacción de lectura da una vista consistente aunque PHP siga escribiendo.
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return nil, fmt.Errorf("no se pudo leer la base PHP: %w", err)
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	if err := checkIntegrity(ctx, conn, "la base PHP"); err != nil {
		return nil, err
	}

	if sameFile(from, db.Path(dataDir)) {
		return nil, errors.New("la base PHP y la base destino son el mismo archivo")
	}
	dest, err := db.Open(dataDir)
	if err != nil {
		return nil, err
	}
	defer dest.Close()
	columns, err := tableColumns(ctx, dest, copyTables)
	if err != nil {
		return nil, err
	}
	// Columnas propias de la versión Go: la base PHP no las tiene y se completan después de copiar.
	for t, extra := range goOnlyColumns {
		columns[t] = slices.DeleteFunc(columns[t], func(c string) bool { return slices.Contains(extra, c) })
	}
	if err := checkSourceSchema(ctx, conn, columns); err != nil {
		return nil, err
	}
	if err := checkEmpty(ctx, dest); err != nil {
		return nil, err
	}

	source := make(map[string]TableSummary, len(copyTables))
	for _, t := range copyTables {
		s, err := summarize(ctx, conn, t, columns[t])
		if err != nil {
			return nil, fmt.Errorf("origen, tabla %s: %w", t, err)
		}
		source[t] = s
	}

	backup, err := db.Backup(ctx, dest, dataDir, "antes-de-importar")
	if err != nil {
		return nil, err
	}
	result := &Result{Backup: backup}
	err = db.WithTx(ctx, dest, func(tx *sqlx.Tx) error {
		if err := checkEmpty(ctx, tx); err != nil {
			return err
		}
		triggers, err := dropTriggers(ctx, tx)
		if err != nil {
			return err
		}
		for _, t := range catalogTables {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+quote(t)); err != nil {
				return fmt.Errorf("no se pudo quitar el catálogo inicial (%s): %w", t, err)
			}
		}
		for _, t := range copyTables {
			if err := copyTable(ctx, conn, tx, t, columns[t]); err != nil {
				return fmt.Errorf("tabla %s: %w", t, err)
			}
		}
		if _, err := tx.ExecContext(ctx, categoryFromDescription); err != nil {
			return fmt.Errorf("no se pudieron completar las categorías: %w", err)
		}
		for _, sql := range triggers {
			if _, err := tx.ExecContext(ctx, sql); err != nil {
				return fmt.Errorf("no se pudo restaurar un trigger: %w", err)
			}
		}
		for _, t := range copyTables {
			got, err := summarize(ctx, tx, t, columns[t])
			if err != nil {
				return fmt.Errorf("destino, tabla %s: %w", t, err)
			}
			if err := compare(source[t], got); err != nil {
				return err
			}
			result.Tables = append(result.Tables, got)
		}
		// Después de verificar la copia: sin registro propio no quedan cuentas por aprobar.
		if err := resolvePendingUsers(ctx, tx); err != nil {
			return fmt.Errorf("no se pudieron resolver las cuentas pendientes: %w", err)
		}
		return checkForeignKeys(ctx, tx, "la base importada")
	})
	if err != nil {
		return nil, fmt.Errorf("%w (no se modificó la base destino)", err)
	}
	if err := checkIntegrity(ctx, dest, "la base importada"); err != nil {
		return nil, fmt.Errorf("%w; restaurar el respaldo %s", err, backup)
	}
	return result, nil
}

func openSource(path string) (*sqlx.DB, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("no se encontró la base PHP: %w", err)
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s no es un archivo", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(abs))
	dsn := "file:" + escaped + "?mode=ro&_pragma=busy_timeout(10000)&_pragma=query_only(1)"
	src, err := sqlx.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	src.SetMaxOpenConns(1)
	return src, nil
}

func sameFile(a, b string) bool {
	sa, err := os.Stat(a)
	if err != nil {
		return false
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

func checkIntegrity(ctx context.Context, q sqlx.QueryerContext, what string) error {
	var rows []string
	if err := sqlx.SelectContext(ctx, q, &rows, "PRAGMA integrity_check"); err != nil {
		return fmt.Errorf("%s no es una base SQLite válida: %w", what, err)
	}
	if len(rows) != 1 || rows[0] != "ok" {
		return fmt.Errorf("%s no pasa la verificación de integridad: %s", what, strings.Join(rows, "; "))
	}
	return checkForeignKeys(ctx, q, what)
}

func checkForeignKeys(ctx context.Context, q sqlx.QueryerContext, what string) error {
	rows, err := q.QueryxContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		v, err := rows.SliceScan()
		if err != nil {
			return err
		}
		if len(problems) < 5 {
			problems = append(problems, fmt.Sprintf("%v fila %v → %v", v[0], v[1], v[2]))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s tiene referencias inválidas: %s", what, strings.Join(problems, "; "))
	}
	return nil
}

// resolvePendingUsers aplica a lo importado la migración 0003: sin registro propio no quedan cuentas por aprobar.
func resolvePendingUsers(ctx context.Context, tx *sqlx.Tx) error {
	sql, err := db.MigrationSQL("0003_no_approval.sql")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, sql)
	return err
}

// goOnlyColumns son columnas que la base PHP no tiene.
var goOnlyColumns = map[string][]string{"products": {"category"}, "users": {"must_change_password"}}

// categoryFromDescription completa la categoría con el principio de la descripción ("Açaí · Frutas · …"), como la migración 0002.
const categoryFromDescription = `UPDATE products SET category=trim(substr(description,1,instr(description,' · ')-1)) WHERE category='' AND instr(description,' · ')>1`

func tableColumns(ctx context.Context, q sqlx.QueryerContext, tables []string) (map[string][]string, error) {
	out := make(map[string][]string, len(tables))
	for _, t := range tables {
		var cols []string
		if err := sqlx.SelectContext(ctx, q, &cols, "SELECT name FROM pragma_table_info(?) ORDER BY cid", t); err != nil {
			return nil, err
		}
		out[t] = cols
	}
	return out, nil
}

func checkSourceSchema(ctx context.Context, q sqlx.QueryerContext, want map[string][]string) error {
	tables := append(append([]string{}, copyTables...), presentTables...)
	got, err := tableColumns(ctx, q, tables)
	if err != nil {
		return fmt.Errorf("no se pudo leer el esquema de la base PHP: %w", err)
	}
	var problems []string
	for _, t := range tables {
		if len(got[t]) == 0 {
			problems = append(problems, "falta la tabla "+t)
			continue
		}
		if _, copied := want[t]; !copied {
			continue
		}
		have := map[string]bool{}
		for _, c := range got[t] {
			have[c] = true
		}
		expected := map[string]bool{}
		for _, c := range want[t] {
			expected[c] = true
			if !have[c] {
				problems = append(problems, "falta la columna "+t+"."+c)
			}
		}
		for _, c := range got[t] {
			if !expected[c] {
				problems = append(problems, "columna no reconocida "+t+"."+c)
			}
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("la base PHP no tiene el esquema esperado (abrirla una vez con la versión PHP final aplica sus actualizaciones): %s", strings.Join(problems, "; "))
	}
	return nil
}

func checkEmpty(ctx context.Context, q sqlx.QueryerContext) error {
	for _, t := range userTables {
		var n int64
		if err := sqlx.GetContext(ctx, q, &n, "SELECT COUNT(*) FROM "+quote(t)); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("la base destino ya tiene datos (%s: %d filas); importar solo sobre una base nueva", t, n)
		}
	}
	return nil
}

func dropTriggers(ctx context.Context, tx *sqlx.Tx) ([]string, error) {
	var sqls []string
	for _, name := range pausedTriggers {
		var sql string
		if err := tx.GetContext(ctx, &sql, "SELECT sql FROM sqlite_master WHERE type='trigger' AND name=?", name); err != nil {
			return nil, fmt.Errorf("no se encontró el trigger %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER "+quote(name)); err != nil {
			return nil, err
		}
		sqls = append(sqls, sql)
	}
	return sqls, nil
}

func copyTable(ctx context.Context, src *sqlx.Conn, tx *sqlx.Tx, table string, cols []string) error {
	quoted := quoteAll(cols)
	rows, err := src.QueryxContext(ctx, "SELECT "+quoted+" FROM "+quote(table)+" ORDER BY "+order(table))
	if err != nil {
		return err
	}
	defer rows.Close()
	marks := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
	ins, err := tx.PreparexContext(ctx, "INSERT INTO "+quote(table)+"("+quoted+") VALUES("+marks+")")
	if err != nil {
		return err
	}
	defer ins.Close()
	for rows.Next() {
		vals, err := rows.SliceScan()
		if err != nil {
			return err
		}
		if _, err := ins.ExecContext(ctx, vals...); err != nil {
			return err
		}
	}
	return rows.Err()
}

func summarize(ctx context.Context, q sqlx.QueryerContext, table string, cols []string) (TableSummary, error) {
	s := TableSummary{Name: table, Totals: append([]Total{}, controls[table]...)}
	exprs := []string{"COUNT(*)"}
	for _, t := range s.Totals {
		exprs = append(exprs, "COALESCE("+t.Expr+",0)")
	}
	row := q.QueryRowxContext(ctx, "SELECT "+strings.Join(exprs, ",")+" FROM "+quote(table))
	dest := make([]any, len(exprs))
	dest[0] = &s.Rows
	for i := range s.Totals {
		dest[i+1] = &s.Totals[i].Value
	}
	if err := row.Scan(dest...); err != nil {
		return s, err
	}
	h, err := Fingerprint(ctx, q, "SELECT "+quoteAll(cols)+" FROM "+quote(table)+" ORDER BY "+order(table))
	if err != nil {
		return s, err
	}
	s.Hash = h
	return s, nil
}

func compare(src, dst TableSummary) error {
	if src.Rows != dst.Rows {
		return fmt.Errorf("verificación fallida en %s: %d filas en el origen y %d en el destino", src.Name, src.Rows, dst.Rows)
	}
	for i, t := range src.Totals {
		if dst.Totals[i].Value != t.Value {
			return fmt.Errorf("verificación fallida en %s (%s): %d en el origen y %d en el destino", src.Name, t.Label, t.Value, dst.Totals[i].Value)
		}
	}
	if src.Hash != dst.Hash {
		return fmt.Errorf("verificación fallida en %s: el contenido copiado no coincide con el origen", src.Name)
	}
	return nil
}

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

func order(table string) string {
	if o, ok := orderBy[table]; ok {
		return o
	}
	return "id"
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func quoteAll(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = quote(n)
	}
	return strings.Join(q, ",")
}
