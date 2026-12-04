package app

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
)

// exportBytes descarga la copia completa como administrador.
func exportBytes(t *testing.T, c *client) []byte {
	t.Helper()
	c.get("/ajustes/datos")
	res := c.post("/ajustes/datos/exportar", nil)
	if res.Code != http.StatusOK {
		t.Fatalf("exportar: %d %s", res.Code, res.Location)
	}
	if res.Header.Get("Content-Type") != "application/vnd.sqlite3" || !strings.Contains(res.Header.Get("Content-Disposition"), "attachment; filename=meriendax-") {
		t.Fatalf("encabezados de la descarga: %v", res.Header)
	}
	if !bytes.HasPrefix([]byte(res.Body), sqliteHeader) {
		t.Fatal("la descarga no es una base SQLite")
	}
	return []byte(res.Body)
}

// importFile sube la copia; los campos van antes del archivo, como en el formulario.
func importFile(c *client, password string, data []byte) response {
	c.get("/ajustes/datos")
	var form = url.Values{"password": {password}}
	return c.postMultipartField("/ajustes/datos/importar", form, "file", "copia.sqlite", data)
}

func (c *client) postMultipartField(path string, form url.Values, field, filename string, data []byte) response {
	c.a.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if form.Get("csrf") == "" {
		mw.WriteField("csrf", c.csrf)
	}
	for k, vs := range form {
		for _, v := range vs {
			mw.WriteField(k, v)
		}
	}
	if filename != "" {
		fw, _ := mw.CreateFormFile(field, filename)
		fw.Write(data)
	}
	mw.Close()
	ct := mw.FormDataContentType()
	req, _ := http.NewRequest(http.MethodPost, c.a.URL+path, &body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Referer", c.a.URL+c.last)
	return c.do(req)
}

// withCopy modifica una copia exportada con SQL y devuelve los bytes nuevos.
func withCopy(t *testing.T, data []byte, stmts ...string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "copia.sqlite")
	os.WriteFile(path, data, 0o600)
	d, err := sqlx.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range stmts {
		d.MustExec(s)
	}
	d.Close()
	out, _ := os.ReadFile(path)
	return out
}

func seedData(t *testing.T, a *testApp) {
	t.Helper()
	collector := a.opsUserID("Carla")
	ana := a.createUser("Ana", false)
	round := a.opsRound(collector, "closed")
	a.opsOrder(round, ana, "", "active", 3000, opsItem{1, "Empanada de jamón", 5000, 2})
	a.S.DB.MustExec("INSERT OR REPLACE INTO product_photos(product_id,mime_type,image) VALUES(1,'image/png',?)", []byte("\x89PNG foto"))
}

func TestDataExportImport(t *testing.T) {
	src := newTestApp(t)
	carla := src.login("Carla", true)
	seedData(t, src)
	data := exportBytes(t, carla)

	// La copia no lleva sesiones.
	copyPath := filepath.Join(t.TempDir(), "c.sqlite")
	os.WriteFile(copyPath, data, 0o600)
	cp, _ := sqlx.Open("sqlite", copyPath)
	var sessions, orders, photos int
	cp.Get(&sessions, "SELECT COUNT(*) FROM sessions")
	cp.Get(&orders, "SELECT COUNT(*) FROM orders")
	cp.Get(&photos, "SELECT COUNT(*) FROM product_photos")
	cp.Close()
	if sessions != 0 || orders != 1 || photos != 1 {
		t.Fatalf("contenido de la copia: sesiones %d, pedidos %d, fotos %d", sessions, orders, photos)
	}
	var leftovers []string
	filepath.Walk(filepath.Join(src.S.Config.DataDir, "tmp"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			leftovers = append(leftovers, p)
		}
		return nil
	})
	if len(leftovers) != 0 {
		t.Fatalf("la exportación dejó archivos temporales: %v", leftovers)
	}

	// Otra instalación con sus propios datos: la importación los reemplaza.
	dst := newTestApp(t)
	admin := dst.login("Admin", true)
	other := dst.login("Beto", false)
	res := importFile(admin, "claveSegura1", data)
	if res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("importar: %d %s", res.Code, res.Location)
	}
	mustContain(t, admin.get("/ingresar").Body, "Datos importados. Ingresá con una cuenta de la copia.")
	var names []string
	dst.S.DB.Select(&names, "SELECT name FROM users ORDER BY name")
	if strings.Join(names, ",") != "Ana,Carla" {
		t.Fatalf("cuentas después de importar: %v", names)
	}
	var n int
	dst.S.DB.Get(&n, "SELECT COUNT(*) FROM orders")
	if n != 1 {
		t.Fatalf("pedidos importados: %d", n)
	}
	dst.S.DB.Get(&n, "SELECT COUNT(*) FROM product_photos")
	if n != 1 {
		t.Fatalf("fotos importadas: %d", n)
	}
	// Todas las sesiones se cierran; se ingresa con las cuentas de la copia.
	if res := other.get("/"); res.Location != "/ingresar" {
		t.Fatalf("las sesiones anteriores siguen abiertas: %s", res.Location)
	}
	if res := dst.newClient().post("/ingresar", url.Values{"name": {"Carla"}, "password": {"claveSegura1"}}); res.Location != "/" {
		t.Fatalf("no se pudo ingresar con la cuenta importada: %s", res.Location)
	}
	backups, _ := filepath.Glob(filepath.Join(dst.S.Config.DataDir, "backups", "*-antes-de-importar.sqlite"))
	if len(backups) != 1 {
		t.Fatalf("falta el respaldo previo a la importación: %v", backups)
	}
	var integrity string
	dst.S.DB.Get(&integrity, "PRAGMA integrity_check")
	dst.S.DB.Get(&n, "SELECT COUNT(*) FROM pragma_foreign_key_check")
	if integrity != "ok" || n != 0 {
		t.Fatalf("la base importada no está íntegra: %s, %d referencias rotas", integrity, n)
	}
}

func TestDataImportRejects(t *testing.T) {
	src := newTestApp(t)
	data := exportBytes(t, src.login("Carla", true))

	dst := newTestApp(t)
	admin := dst.login("Admin", true)
	unchanged := func(name string) {
		t.Helper()
		var n int
		dst.S.DB.Get(&n, "SELECT COUNT(*) FROM users WHERE name='Admin'")
		if n != 1 {
			t.Fatalf("%s: los datos cambiaron", name)
		}
	}
	cases := []struct {
		name, password, msg string
		data                []byte
	}{
		{"contraseña incorrecta", "otra", "La contraseña no es correcta.", data},
		{"no es SQLite", "claveSegura1", "El archivo no es una copia de MeriendaX.", []byte("hola, esto no es una base")},
		{"versión más nueva", "claveSegura1", "versión más reciente", withCopy(t, data, "PRAGMA user_version=999")},
		{"sin administradores", "claveSegura1", "no tiene ningún administrador", withCopy(t, data, "UPDATE users SET is_admin=0")},
		{"sin archivo", "claveSegura1", "Elegí el archivo de la copia.", nil},
	}
	for _, c := range cases {
		res := importFile(admin, c.password, c.data)
		if c.data == nil {
			admin.get("/ajustes/datos")
			res = admin.postMultipartField("/ajustes/datos/importar", url.Values{"password": {c.password}}, "", "", nil)
		}
		if res.Code != http.StatusSeeOther || res.Location != "/ajustes/datos" {
			t.Fatalf("%s: %d %s", c.name, res.Code, res.Location)
		}
		mustContain(t, admin.get("/ajustes/datos").Body, c.msg)
		unchanged(c.name)
	}
	// Sin el token del formulario no se recibe nada.
	admin.get("/ajustes/datos")
	res := admin.postMultipartField("/ajustes/datos/importar", url.Values{"csrf": {"otro"}, "password": {"claveSegura1"}}, "file", "c.sqlite", data)
	if res.Location != "/ajustes/datos" {
		t.Fatalf("token inválido: %s", res.Location)
	}
	unchanged("token inválido")
	// Una persona no exporta ni importa.
	beto := dst.login("Beto", false)
	if beto.get("/ajustes/datos").Code != http.StatusForbidden {
		t.Fatal("una persona abrió Datos")
	}
	if res := beto.post("/ajustes/datos/exportar", nil); res.Code == http.StatusOK {
		t.Fatal("una persona descargó la copia")
	}
	importFile(beto, "claveSegura1", data)
	unchanged("persona")
}

func TestDataImportMigratesOldCopy(t *testing.T) {
	src := newTestApp(t)
	data := exportBytes(t, src.login("Carla", true))
	// Copia de la versión anterior: sin la tabla de huellas.
	old := withCopy(t, data, "DROP TABLE passkeys", "PRAGMA user_version=5")
	dst := newTestApp(t)
	admin := dst.login("Admin", true)
	if res := importFile(admin, "claveSegura1", old); res.Location != "/ingresar" {
		t.Fatalf("importar una copia anterior: %s", res.Location)
	}
	var n sql.NullInt64
	if err := dst.S.DB.Get(&n, "SELECT COUNT(*) FROM passkeys"); err != nil {
		t.Fatalf("la tabla de huellas debe seguir existiendo: %v", err)
	}
}
