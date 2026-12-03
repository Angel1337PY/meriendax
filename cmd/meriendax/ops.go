package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// registerOps registra los comandos de operación (import, set-admin, create-users, …).
func registerOps() {
	registerAdmin()
	register("import", "importa la base de la versión PHP en una base nueva: import --from viejo.sqlite", importCmd)
	register("create-users", "crea cuentas aprobadas; lee {\"users\":[…],\"password\":\"…\"} por stdin", createUsersCmd)
	register("reprice-round", "actualiza los precios de una recepción según el catálogo: reprice-round --round N --day AAAA-MM-DD [--apply]", repriceRoundCmd)
	register("check-db", "verifica integridad, referencias y versión de esquema de la base", checkDBCmd)
	register("export-database", "guarda una copia verificada de la base: export-database --output ARCHIVO", exportDatabaseCmd)
}

// openExisting abre una base ya creada sin crearla; migra solo si migrate es true.
func openExisting(dataDir string, migrate bool) (*sqlx.DB, error) {
	path := db.Path(dataDir)
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("no se encontró la base %s", path)
	}
	if migrate {
		return db.Open(dataDir)
	}
	return db.OpenFile(path)
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "    ")
	return enc.Encode(v)
}
