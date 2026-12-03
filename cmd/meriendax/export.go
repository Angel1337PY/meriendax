package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jmoiron/sqlx"
)

type exportReport struct {
	Output    string           `json:"output"`
	SHA256    string           `json:"sha256"`
	Counts    map[string]int64 `json:"counts"`
	Integrity string           `json:"integrity"`
}

var exportCounted = []string{"users", "venues", "products", "rounds", "orders", "order_items", "product_photos"}

func exportDatabaseCmd(args []string) error {
	fs := flag.NewFlagSet("export-database", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	output := fs.String("output", "", "archivo nuevo para la copia")
	fs.Parse(args)
	if *output == "" {
		return errors.New("indicá --output con un archivo nuevo")
	}
	database, err := openExisting(*dataDir, false)
	if err != nil {
		return err
	}
	defer database.Close()
	report, err := exportDatabase(context.Background(), database, *output)
	if err != nil {
		return err
	}
	return printJSON(os.Stdout, report)
}

// exportDatabase copia la base con VACUUM INTO a un archivo nuevo y verifica la copia.
func exportDatabase(ctx context.Context, database *sqlx.DB, output string) (*exportReport, error) {
	abs, err := filepath.Abs(output)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(abs); err == nil {
		return nil, fmt.Errorf("%s ya existe", abs)
	}
	if _, err := database.ExecContext(ctx, "VACUUM INTO ?", abs); err != nil {
		return nil, fmt.Errorf("no se pudo copiar la base: %w", err)
	}
	report := &exportReport{Output: abs, Counts: map[string]int64{}}
	if err := verifyCopy(ctx, abs, report); err != nil {
		os.Remove(abs)
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	report.SHA256 = hex.EncodeToString(h.Sum(nil))
	return report, nil
}

func verifyCopy(ctx context.Context, path string, report *exportReport) error {
	copyDB, err := sqlx.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer copyDB.Close()
	var integrity []string
	var broken int
	if err := copyDB.SelectContext(ctx, &integrity, "PRAGMA integrity_check"); err != nil {
		return err
	}
	if err := copyDB.GetContext(ctx, &broken, "SELECT COUNT(*) FROM pragma_foreign_key_check"); err != nil {
		return err
	}
	if len(integrity) != 1 || integrity[0] != "ok" || broken != 0 {
		return errors.New("la copia no pasa la verificación de integridad")
	}
	report.Integrity = "ok"
	for _, t := range exportCounted {
		var n int64
		if err := copyDB.GetContext(ctx, &n, "SELECT COUNT(*) FROM "+t); err != nil {
			return err
		}
		report.Counts[t] = n
	}
	return nil
}
