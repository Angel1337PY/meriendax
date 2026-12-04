package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/app"
	"meriendax/internal/db"
)

type createUsersInput struct {
	Users []string `json:"users"`
}

type createdUser struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Role     string `json:"role,omitempty"`
	Approval string `json:"approval,omitempty"`
}

// createUsersCmd agrega personas del equipo (sin contraseña) leídas por stdin: {"users":["Ana","Beto"]}.
func createUsersCmd(args []string) error {
	fs := flag.NewFlagSet("create-users", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	fs.Parse(args)
	database, err := openExisting(*dataDir, true)
	if err != nil {
		return err
	}
	defer database.Close()
	result, err := createUsers(context.Background(), database, os.Stdin)
	if err != nil {
		return err
	}
	return printJSON(os.Stdout, result)
}

func createUsers(ctx context.Context, database *sqlx.DB, r io.Reader) ([]createdUser, error) {
	var in createUsersInput
	dec := json.NewDecoder(io.LimitReader(r, 64<<10))
	if err := dec.Decode(&in); err != nil {
		return nil, fmt.Errorf("entrada JSON inválida: %w", err)
	}
	if len(in.Users) == 0 || len(in.Users) > 200 {
		return nil, errors.New("indicá entre 1 y 200 nombres")
	}
	var list []string
	seen := map[string]bool{}
	for _, raw := range in.Users {
		name := strings.TrimSpace(raw)
		if name == "" || len(raw) > 80 || !utf8.ValidString(raw) || strings.ContainsFunc(raw, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
			return nil, errors.New("nombre inválido")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		list = append(list, name)
	}
	var result []createdUser
	err := db.WithTx(ctx, database, func(tx *sqlx.Tx) error {
		for _, name := range list {
			var existing string
			err := tx.GetContext(ctx, &existing, "SELECT name FROM users WHERE name=?", name)
			if err == nil {
				result = append(result, createdUser{Name: existing, Status: "existing_unchanged"})
				continue
			}
			if !db.IsNoRows(err) {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO users(name,password_hash,is_admin,approval_status) VALUES(?,?,0,'approved')", name, app.NoPassword); err != nil {
				return err
			}
			result = append(result, createdUser{Name: name, Status: "created", Role: "person", Approval: "approved"})
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	// Las personas nuevas reciben la contraseña inicial (nombre seguido de 123).
	_, err = app.AssignDefaultPasswords(ctx, database)
	return result, err
}
