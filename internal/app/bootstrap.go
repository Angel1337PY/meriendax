package app

import (
	"context"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"
)

// EnsureInitialAdmin crea el primer administrador con el nombre y la contraseña dados
// (MERIENDAX_ADMIN_NAME y MERIENDAX_ADMIN_PASSWORD) cuando la base todavía no tiene ninguno.
// Si ya hay un administrador no cambia nada, así que las variables pueden quedar puestas.
// Si el nombre ya existe como persona, la promueve sin tocar su contraseña.
// Devuelve "created", "promoted" o "" si no hizo falta.
func EnsureInitialAdmin(ctx context.Context, database *sqlx.DB, name, password string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" && password == "" {
		return "", nil
	}
	if name == "" || password == "" {
		return "", errors.New("para crear el administrador inicial hacen falta MERIENDAX_ADMIN_NAME y MERIENDAX_ADMIN_PASSWORD")
	}
	if !validPersonName(name) {
		return "", errors.New("MERIENDAX_ADMIN_NAME no es un nombre válido (hasta 80 caracteres, sin caracteres de control)")
	}
	var admins int
	if err := database.GetContext(ctx, &admins, "SELECT COUNT(*) FROM users WHERE is_admin=1"); err != nil {
		return "", err
	}
	if admins > 0 {
		return "", nil
	}
	if msg := PasswordProblem(password); msg != "" {
		return "", errors.New("MERIENDAX_ADMIN_PASSWORD: " + strings.Replace(msg, "La nueva contraseña", "la contraseña", 1))
	}
	res, err := database.ExecContext(ctx, "UPDATE users SET is_admin=1,approval_status='approved' WHERE name=?", name)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return "promoted", nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return "", err
	}
	_, err = database.ExecContext(ctx, "INSERT INTO users(name,password_hash,is_admin,approval_status,auth_token) VALUES(?,?,1,'approved',lower(hex(randomblob(32))))", name, hash)
	if err != nil {
		return "", err
	}
	return "created", nil
}
