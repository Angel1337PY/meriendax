package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"

	"meriendax/internal/db"
)

// Copia completa de los datos: un administrador descarga la base entera (equipo, catálogo con
// fotos, recepciones, pedidos, pagos y ajustes) o la reemplaza por una copia descargada antes.

const (
	dataPath   = "/ajustes/datos"
	importPath = "/ajustes/datos/importar"
	// importMaxBytes limita el archivo subido; la subida se escribe directo en la carpeta de datos.
	importMaxBytes = 512 << 20
	dataForbidden  = "Solo los administradores exportan o importan los datos."
)

// sessionTables no viajan en la copia: son del servidor, no de los datos.
var sessionTables = []string{"sessions", "login_attempts", "guest_limits"}

func (s *Server) routesData(mux *http.ServeMux) {
	mux.HandleFunc("GET "+dataPath, s.RequireAdmin(dataForbidden, s.dataPage))
	mux.HandleFunc("POST /ajustes/datos/exportar", s.RequireAdmin(dataForbidden, s.exportData))
	mux.HandleFunc("POST "+importPath, s.RequireAdmin(dataForbidden, s.importData))
}

func (s *Server) dataPage(w http.ResponseWriter, r *http.Request) error {
	return s.Render(w, r, "data", "Datos", "data", nil)
}

// tempDataFile devuelve una ruta nueva dentro de la carpeta de datos (el /tmp del contenedor es chico).
func (s *Server) tempDataFile(prefix string) (string, error) {
	dir := filepath.Join(s.Config.DataDir, "tmp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	b := make([]byte, 8)
	rand.Read(b)
	return filepath.Join(dir, prefix+"-"+hex.EncodeToString(b)+".sqlite"), nil
}

func removeSQLite(path string) {
	for _, p := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		os.Remove(p)
	}
}

// ---------- Exportar ----------

func (s *Server) exportData(w http.ResponseWriter, r *http.Request) error {
	path, err := s.exportCopy(r.Context())
	if err != nil {
		return err
	}
	defer removeSQLite(path)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	name := "meriendax-" + time.Now().In(Asuncion).Format("20060102-1504") + ".sqlite"
	h := w.Header()
	h.Set("Content-Type", "application/vnd.sqlite3")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	_, err = io.Copy(w, f)
	return err
}

// exportCopy guarda una copia consistente de la base, sin sesiones, y devuelve su ruta.
func (s *Server) exportCopy(ctx context.Context) (string, error) {
	path, err := s.tempDataFile("exportar")
	if err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		removeSQLite(path)
		return "", fmt.Errorf("no se pudo copiar la base: %w", err)
	}
	cp, err := sqlx.Open("sqlite", "file:"+path)
	if err != nil {
		removeSQLite(path)
		return "", err
	}
	defer cp.Close()
	for _, t := range sessionTables {
		if _, err := cp.ExecContext(ctx, "DELETE FROM "+t); err != nil {
			removeSQLite(path)
			return "", err
		}
	}
	if _, err := cp.ExecContext(ctx, "VACUUM"); err != nil {
		removeSQLite(path)
		return "", err
	}
	return path, nil
}

// ---------- Importar ----------

// importData lee el formulario en el orden en que llega (token, contraseña y archivo) sin
// pasarlo por memoria: el middleware no lo procesa para no limitarlo al tamaño de una foto.
func (s *Server) importData(w http.ResponseWriter, r *http.Request) error {
	back := func(msg string) error { return FailTo(dataPath, msg) }
	mr, err := r.MultipartReader()
	if err != nil {
		return back(hiddenFieldError)
	}
	var csrf, password, path string
	defer func() {
		if path != "" {
			removeSQLite(path)
		}
	}()
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return back("El archivo supera los " + strconv.Itoa(importMaxBytes>>20) + " MB.")
		}
		if err != nil {
			return back(hiddenFieldError)
		}
		switch part.FormName() {
		case "csrf", "password":
			b, err := io.ReadAll(io.LimitReader(part, 200))
			if err != nil {
				return back(hiddenFieldError)
			}
			if part.FormName() == "csrf" {
				csrf = string(b)
			} else {
				password = string(b)
			}
		case "file":
			// Antes de escribir nada: el formulario es de esta sesión y la contraseña es correcta.
			if sess := sessionFrom(r); sess == nil || !equalTokens(sess.CSRF, csrf) {
				return back("La sesión del formulario venció. Recargá la página.")
			}
			if err := s.checkOwnPassword(r, password); err != nil {
				return err
			}
			if path, err = s.tempDataFile("importar"); err != nil {
				return err
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, part)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if errors.As(err, &tooLarge) {
				return back("El archivo supera los " + strconv.Itoa(importMaxBytes>>20) + " MB.")
			}
			if err != nil {
				return back("No se pudo recibir el archivo. Volvé a intentar.")
			}
		}
		part.Close()
	}
	if path == "" {
		if sess := sessionFrom(r); sess == nil || !equalTokens(sess.CSRF, csrf) {
			return back("La sesión del formulario venció. Recargá la página.")
		}
		return back("Elegí el archivo de la copia.")
	}
	if err := s.ImportCopy(r.Context(), path); err != nil {
		return err
	}
	// Las cuentas y sesiones cambiaron: todos vuelven a ingresar, también quien importó.
	sess := sessionFrom(r)
	*sess = Session{CSRF: randomHex(32), id: sess.id, token: sess.token}
	sess.SetFlash("Datos importados. Ingresá con una cuenta de la copia.")
	redirect(w, r, "/ingresar")
	return nil
}

func (s *Server) checkOwnPassword(r *http.Request, password string) error {
	var hash string
	if err := s.DB.GetContext(r.Context(), &hash, "SELECT password_hash FROM users WHERE id=?", CurrentUser(r).ID); err != nil {
		return err
	}
	if password == "" || len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return FailTo(dataPath, "La contraseña no es correcta.")
	}
	return nil
}

var sqliteHeader = []byte("SQLite format 3\x00")

// ImportCopy reemplaza todos los datos por los del archivo, después de validarlo, ponerlo al
// día con las migraciones y guardar un respaldo de los datos actuales. Cierra todas las sesiones.
func (s *Server) ImportCopy(ctx context.Context, path string) error {
	fail := func(msg string) error { return FailTo(dataPath, msg) }
	head := make([]byte, len(sqliteHeader))
	if f, err := os.Open(path); err != nil {
		return err
	} else {
		_, err = io.ReadFull(f, head)
		f.Close()
		if err != nil || !bytes.Equal(head, sqliteHeader) {
			return fail("El archivo no es una copia de MeriendaX.")
		}
	}
	if err := checkImportFile(ctx, path); err != nil {
		return err
	}
	if _, err := db.Backup(ctx, s.DB, s.Config.DataDir, "antes-de-importar"); err != nil {
		return fmt.Errorf("no se pudo guardar el respaldo previo: %w", err)
	}
	if err := s.replaceData(ctx, path); err != nil {
		return err
	}
	if _, err := AssignDefaultPasswords(ctx, s.DB); err != nil {
		return err
	}
	// Las claves de los avisos vienen con la copia.
	if err := s.setupPush(); err != nil {
		return err
	}
	s.Log.Info("datos importados de una copia")
	return nil
}

// checkImportFile abre la copia, revisa integridad, versión y administradores, y la migra.
func checkImportFile(ctx context.Context, path string) error {
	fail := func(msg string) error { return FailTo(dataPath, msg) }
	cp, err := db.OpenFile(path)
	if err != nil {
		return fail("El archivo no es una copia de MeriendaX.")
	}
	defer cp.Close()
	var version int
	var integrity []string
	var broken int
	if cp.GetContext(ctx, &version, "PRAGMA user_version") != nil ||
		cp.SelectContext(ctx, &integrity, "PRAGMA integrity_check") != nil ||
		cp.GetContext(ctx, &broken, "SELECT COUNT(*) FROM pragma_foreign_key_check") != nil {
		return fail("El archivo no es una copia de MeriendaX.")
	}
	switch {
	case version == 0:
		return fail("El archivo no es una copia de MeriendaX.")
	case version > db.LatestVersion():
		return fail("La copia es de una versión más reciente de MeriendaX. Actualizá la aplicación antes de importarla.")
	case len(integrity) != 1 || integrity[0] != "ok" || broken != 0:
		return fail("La copia está dañada: no pasa la verificación de integridad.")
	}
	if err := db.Migrate(ctx, cp, ""); err != nil {
		return fail("No se pudo poner al día la copia: " + err.Error())
	}
	var admins int
	if err := cp.GetContext(ctx, &admins, "SELECT COUNT(*) FROM users WHERE is_admin=1 AND approval_status='approved' AND password_hash<>?", NoPassword); err != nil {
		return fail("El archivo no es una copia de MeriendaX.")
	}
	if admins == 0 {
		return fail("La copia no tiene ningún administrador con contraseña: nadie podría ingresar.")
	}
	// Deja el archivo en un solo bloque, sin diario WAL, para adjuntarlo.
	if _, err := cp.ExecContext(ctx, "PRAGMA journal_mode=DELETE"); err != nil {
		return err
	}
	return nil
}

var triggerTarget = regexp.MustCompile(`(?i)\bINTO\s+"?(\w+)"?`)

// replaceData copia, en una sola transacción, cada tabla de la copia sobre la base actual.
func (s *Server) replaceData(ctx context.Context, path string) error {
	conn, err := s.DB.Connx(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS imp", path); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "DETACH DATABASE imp")

	var tables []string
	if err := conn.SelectContext(ctx, &tables, "SELECT name FROM main.sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"); err != nil {
		return err
	}
	columns := map[string][]string{}
	for _, t := range tables {
		if slices.Contains(sessionTables, t) {
			continue
		}
		var mine, theirs []string
		if err := conn.SelectContext(ctx, &mine, "SELECT name FROM pragma_table_info(?, 'main') ORDER BY cid", t); err != nil {
			return err
		}
		if err := conn.SelectContext(ctx, &theirs, "SELECT name FROM pragma_table_info(?, 'imp') ORDER BY cid", t); err != nil {
			return err
		}
		slices.Sort(theirs)
		sorted := slices.Clone(mine)
		slices.Sort(sorted)
		if !slices.Equal(sorted, theirs) {
			return FailTo(dataPath, "La copia no tiene la misma estructura que esta versión de MeriendaX.")
		}
		columns[t] = mine
	}
	// Las tablas que llenan los disparadores al insertar se copian al final, otra vez desde cero.
	var triggers []string
	if err := conn.SelectContext(ctx, &triggers, "SELECT sql FROM main.sqlite_master WHERE type='trigger'"); err != nil {
		return err
	}
	var last []string
	for _, sql := range triggers {
		for _, m := range triggerTarget.FindAllStringSubmatch(sql, -1) {
			if _, ok := columns[m[1]]; ok && !slices.Contains(last, m[1]) {
				last = append(last, m[1])
			}
		}
	}
	order := slices.DeleteFunc(slices.Clone(tables), func(t string) bool { return columns[t] == nil || slices.Contains(last, t) })
	order = append(order, last...)

	tx, err := conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Las referencias se revisan al confirmar, cuando ya están todas las tablas.
	if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys=ON"); err != nil {
		return err
	}
	for _, t := range append(slices.Clone(order), sessionTables...) {
		if _, err := tx.ExecContext(ctx, "DELETE FROM main."+quoteIdent(t)); err != nil {
			return err
		}
	}
	for _, t := range order {
		cols := make([]string, len(columns[t]))
		for i, c := range columns[t] {
			cols[i] = quoteIdent(c)
		}
		list := strings.Join(cols, ",")
		if slices.Contains(last, t) {
			if _, err := tx.ExecContext(ctx, "DELETE FROM main."+quoteIdent(t)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO main."+quoteIdent(t)+"("+list+") SELECT "+list+" FROM imp."+quoteIdent(t)); err != nil {
			return fmt.Errorf("copiar %s: %w", t, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return FailTo(dataPath, "La copia tiene referencias rotas y no se importó.")
	}
	return nil
}

func quoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
