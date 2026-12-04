package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"meriendax/internal/app"
	"meriendax/internal/db"
)

func registerAdmin() {
	register("set-admin", "crea o aprueba una cuenta administradora: set-admin --name NOMBRE (contraseña por MERIENDAX_PASSWORD o stdin)", setAdmin)
}

func setAdmin(args []string) error {
	fs := flag.NewFlagSet("set-admin", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	name := fs.String("name", "", "nombre de la cuenta")
	fs.Parse(args)
	*name = strings.TrimSpace(*name)
	if *name == "" || len(*name) > 80 {
		return fmt.Errorf("indicá --name (hasta 80 caracteres)")
	}
	database, err := db.Open(*dataDir)
	if err != nil {
		return err
	}
	defer database.Close()
	ctx := context.Background()
	var id int64
	database.GetContext(ctx, &id, "SELECT id FROM users WHERE name=?", *name)
	if id != 0 {
		_, err = database.ExecContext(ctx, "UPDATE users SET is_admin=1,approval_status='approved' WHERE id=?", id)
		if err == nil {
			fmt.Println("Cuenta existente promovida a administradora:", *name)
		}
		return err
	}
	password := os.Getenv("MERIENDAX_PASSWORD")
	if password == "" {
		// Una línea completa: la contraseña puede tener espacios.
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		password = strings.TrimRight(line, "\r\n")
	}
	if msg := app.PasswordProblem(password); msg != "" {
		return errors.New(msg)
	}
	hash, err := app.HashPassword(password)
	if err != nil {
		return err
	}
	_, err = database.ExecContext(ctx, "INSERT INTO users(name,password_hash,is_admin,approval_status,auth_token) VALUES(?,?,1,'approved',lower(hex(randomblob(32))))", *name, hash)
	if err == nil {
		fmt.Println("Cuenta administradora creada:", *name)
	}
	return err
}
