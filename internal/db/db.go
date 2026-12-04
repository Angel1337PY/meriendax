// Package db abre la base SQLite, aplica migraciones y registra funciones SQL.
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

var registerOnce sync.Once

func registerFunctions() {
	registerOnce.Do(func() {
		must(sqlite.RegisterDeterministicScalarFunction("search_key", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return SearchKey(asString(args[0])), nil
		}))
		must(sqlite.RegisterDeterministicScalarFunction("sort_key", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return SortKey(asString(args[0])), nil
		}))
		must(sqlite.RegisterDeterministicScalarFunction("search_contains", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if SearchContains(asString(args[0]), asString(args[1])) {
				return int64(1), nil
			}
			return int64(0), nil
		}))
	})
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func asString(v driver.Value) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []byte:
		return string(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

// Path devuelve la ruta del archivo SQLite dentro de la carpeta de datos.
func Path(dataDir string) string { return filepath.Join(dataDir, "meriendax.sqlite") }

// Open abre (o crea) la base y aplica las migraciones pendientes.
func Open(dataDir string) (*sqlx.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("no se pudo crear la carpeta de datos: %w", err)
	}
	db, err := OpenFile(Path(dataDir))
	if err != nil {
		return nil, err
	}
	if err := Migrate(context.Background(), db, dataDir); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// OpenFile abre un archivo SQLite con la configuración de la aplicación, sin migrar.
func OpenFile(path string) (*sqlx.DB, error) {
	registerFunctions()
	q := url.Values{}
	for _, p := range []string{"busy_timeout(10000)", "foreign_keys(1)", "journal_mode(WAL)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	q.Set("_time_format", "sqlite")
	db, err := sqlx.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("no se pudo acceder a SQLite: %w", err)
	}
	return db, nil
}

type migration struct {
	version int
	name    string
	sql     string
}

func migrations() ([]migration, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var list []migration
	for _, e := range entries {
		n, err := strconv.Atoi(strings.SplitN(e.Name(), "_", 2)[0])
		if err != nil {
			return nil, fmt.Errorf("migración con nombre inválido: %s", e.Name())
		}
		b, err := migrationFiles.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, migration{n, e.Name(), string(b)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].version < list[j].version })
	return list, nil
}

// LatestVersion es la versión de esquema que espera este binario.
func LatestVersion() int {
	list, err := migrations()
	if err != nil || len(list) == 0 {
		return 0
	}
	return list[len(list)-1].version
}

// Migrate aplica en orden las migraciones con versión mayor a PRAGMA user_version.
// Antes de migrar una base con datos guarda una copia en DATA_DIR/backups.
func Migrate(ctx context.Context, db *sqlx.DB, dataDir string) error {
	list, err := migrations()
	if err != nil {
		return err
	}
	var current int
	if err := db.GetContext(ctx, &current, "PRAGMA user_version"); err != nil {
		return err
	}
	latest := list[len(list)-1].version
	if current > latest {
		return fmt.Errorf("esta base (versión %d) necesita una versión más reciente de MeriendaX", current)
	}
	if current == latest {
		return nil
	}
	if current > 0 && dataDir != "" {
		if _, err := Backup(ctx, db, dataDir, fmt.Sprintf("antes-de-migrar-v%d", current)); err != nil {
			return err
		}
	}
	for _, m := range list {
		if m.version <= current {
			continue
		}
		if err := WithTx(ctx, db, func(tx *sqlx.Tx) error {
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return fmt.Errorf("migración %s: %w", m.name, err)
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", m.version))
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// Backup guarda una copia consistente de la base con VACUUM INTO y devuelve su ruta.
func Backup(ctx context.Context, db *sqlx.DB, dataDir, label string) (string, error) {
	dir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := fmt.Sprintf("meriendax-%s-%s.sqlite", time.Now().Format("20060102-150405"), label)
	path := filepath.Join(dir, name)
	// Se escribe con otro nombre y se renombra al terminar: un respaldo interrumpido
	// nunca queda con el nombre final ni cuenta como respaldo del día.
	tmp := path + ".parcial"
	os.Remove(tmp)
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("no se pudo respaldar la base: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("no se pudo respaldar la base: %w", err)
	}
	return path, nil
}

// DailyBackup guarda un respaldo "diario" si el último tiene 24 horas o más, y borra los
// respaldos diarios más viejos dejando los keep más recientes. Devuelve la ruta del
// respaldo creado, o "" si todavía no correspondía.
func DailyBackup(ctx context.Context, db *sqlx.DB, dataDir string, keep int, now time.Time) (string, error) {
	dir := filepath.Join(dataDir, "backups")
	old, _ := filepath.Glob(filepath.Join(dir, "meriendax-*-diario.sqlite"))
	sort.Strings(old) // el nombre empieza con la fecha: orden cronológico
	created := ""
	if n := len(old); n == 0 || olderThanADay(old[n-1], now) {
		path, err := Backup(ctx, db, dataDir, "diario")
		if err != nil {
			return "", err
		}
		created = path
		old = append(old, path)
	}
	for len(old) > keep {
		if err := os.Remove(old[0]); err != nil {
			return created, fmt.Errorf("no se pudo borrar un respaldo viejo: %w", err)
		}
		old = old[1:]
	}
	return created, nil
}

func olderThanADay(path string, now time.Time) bool {
	info, err := os.Stat(path)
	return err != nil || now.Sub(info.ModTime()) >= 24*time.Hour-time.Minute
}

// WithTx ejecuta fn en una transacción BEGIN IMMEDIATE. Revierte si fn devuelve error o entra en pánico.
func WithTx(ctx context.Context, db *sqlx.DB, fn func(tx *sqlx.Tx) error) (err error) {
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
		if err != nil {
			tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// IsNoRows indica si err corresponde a una consulta sin filas.
func IsNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
