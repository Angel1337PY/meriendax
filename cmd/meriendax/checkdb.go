package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

type namedUser struct {
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

type dbReport struct {
	Path              string           `json:"path"`
	SchemaVersion     int              `json:"schema_version"`
	ExpectedVersion   int              `json:"expected_schema_version"`
	Schema            string           `json:"schema"`
	Integrity         []string         `json:"integrity"`
	BrokenForeignKeys []map[string]any `json:"broken_foreign_keys"`
	Users             int64            `json:"users"`
	PendingUsers      int64            `json:"pending_users"`
	Administrators    []namedUser      `json:"administrators"`
}

// checkDBCmd revisa la base sin migrarla ni modificarla.
func checkDBCmd(args []string) error {
	fs := flag.NewFlagSet("check-db", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	fs.Parse(args)
	database, err := openExisting(*dataDir, false)
	if err != nil {
		return err
	}
	defer database.Close()
	report, err := checkDB(context.Background(), database)
	if err != nil {
		return err
	}
	report.Path = db.Path(*dataDir)
	if err := printJSON(os.Stdout, report); err != nil {
		return err
	}
	if report.Schema != "ok" || len(report.Integrity) != 1 || report.Integrity[0] != "ok" || len(report.BrokenForeignKeys) > 0 {
		return errors.New("la base tiene problemas")
	}
	return nil
}

func checkDB(ctx context.Context, database *sqlx.DB) (*dbReport, error) {
	conn, err := database.Connx(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA query_only=1"); err != nil {
		return nil, err
	}
	defer conn.ExecContext(context.Background(), "PRAGMA query_only=0")
	r := &dbReport{ExpectedVersion: db.LatestVersion(), BrokenForeignKeys: []map[string]any{}, Administrators: []namedUser{}}
	if err := conn.GetContext(ctx, &r.SchemaVersion, "PRAGMA user_version"); err != nil {
		return nil, fmt.Errorf("no se pudo leer la base: %w", err)
	}
	switch {
	case r.SchemaVersion == r.ExpectedVersion:
		r.Schema = "ok"
	case r.SchemaVersion < r.ExpectedVersion:
		r.Schema = "migraciones pendientes (se aplican al iniciar el servidor)"
	default:
		r.Schema = "versión más reciente que este binario"
	}
	if err := conn.SelectContext(ctx, &r.Integrity, "PRAGMA integrity_check"); err != nil {
		return nil, err
	}
	rows, err := conn.QueryxContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		m := map[string]any{}
		if err := rows.MapScan(m); err != nil {
			rows.Close()
			return nil, err
		}
		r.BrokenForeignKeys = append(r.BrokenForeignKeys, m)
	}
	rows.Close()
	if r.SchemaVersion == 0 {
		return r, nil
	}
	if err := conn.GetContext(ctx, &r.Users, "SELECT COUNT(*) FROM users"); err != nil {
		return nil, err
	}
	if err := conn.GetContext(ctx, &r.PendingUsers, "SELECT COUNT(*) FROM users WHERE approval_status='pending'"); err != nil {
		return nil, err
	}
	if err := conn.SelectContext(ctx, &r.Administrators, "SELECT id,name FROM users WHERE is_admin=1 ORDER BY id"); err != nil {
		return nil, err
	}
	return r, nil
}
