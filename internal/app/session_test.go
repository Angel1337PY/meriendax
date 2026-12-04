package app

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sessionCookieMaxAge devuelve el Max-Age de la última cookie de sesión de la respuesta.
func sessionCookieMaxAge(t *testing.T, res response) int {
	t.Helper()
	age := -1
	for _, c := range (&http.Response{Header: res.Header}).Cookies() {
		if c.Name == sessionCookie {
			age = c.MaxAge
		}
	}
	if age < 0 {
		t.Fatal("la respuesta no trae la cookie de sesión")
	}
	return age
}

// sessionExpiresIn: cuánto falta para que venza la sesión más reciente de la cuenta.
func (a *testApp) sessionExpiresIn(uid int64) time.Duration {
	a.t.Helper()
	var rows []struct {
		Data    string `db:"data"`
		Expires int64  `db:"expires_at"`
	}
	a.S.DB.Select(&rows, "SELECT data,expires_at FROM sessions")
	var best int64
	for _, r := range rows {
		if strings.Contains(r.Data, `"uid":`+itoa(uid)+`,`) && r.Expires > best {
			best = r.Expires
		}
	}
	if best == 0 {
		a.t.Fatalf("no hay sesión guardada para la cuenta %d", uid)
	}
	return time.Until(time.Unix(best, 0))
}

func TestSessionLifetimes(t *testing.T) {
	a := newTestApp(t)
	adminID := a.createUser("Admin", true)
	personID := a.createUser("Ana", false)
	near := func(got, want time.Duration) bool { return got > want-time.Minute && got <= want }

	admin := a.newClient()
	res := admin.post("/ingresar", url.Values{"name": {"Admin"}, "password": {"claveSegura1"}})
	if age := sessionCookieMaxAge(t, res); age != int(sessionIdle.Seconds()) {
		t.Fatalf("la cookie del administrador debe durar 12 h: %d", age)
	}
	if got := a.sessionExpiresIn(adminID); !near(got, sessionIdle) {
		t.Fatalf("la sesión del administrador debe vencer en 12 h: %s", got)
	}

	person := a.newClient()
	res = person.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"claveSegura1"}})
	if age := sessionCookieMaxAge(t, res); age != int(sessionIdleLong.Seconds()) {
		t.Fatalf("la cookie de una persona debe durar 30 días: %d", age)
	}
	if got := a.sessionExpiresIn(personID); !near(got, sessionIdleLong) {
		t.Fatalf("la sesión de una persona debe vencer en 30 días: %s", got)
	}
	// La duración larga se conserva al usar la sesión y al renovarla.
	a.S.DB.MustExec("UPDATE sessions SET expires_at=? WHERE data LIKE ?", time.Now().Add(24*time.Hour).Unix(), `%"uid":`+itoa(personID)+`,%`)
	if res := person.get("/"); res.Code != 200 || sessionCookieMaxAge(t, res) != int(sessionIdleLong.Seconds()) {
		t.Fatalf("la renovación debe mantener los 30 días: %d", res.Code)
	}
	if got := a.sessionExpiresIn(personID); !near(got, sessionIdleLong) {
		t.Fatalf("la sesión renovada debe vencer en 30 días: %s", got)
	}

	// Una sesión vencida ya no sirve.
	a.S.DB.MustExec("UPDATE sessions SET expires_at=? WHERE data LIKE ?", time.Now().Add(-time.Minute).Unix(), `%"uid":`+itoa(personID)+`,%`)
	if res := person.get("/"); res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("una sesión vencida debe pedir ingresar: %d %s", res.Code, res.Location)
	}
}

func TestLogout(t *testing.T) {
	a := newTestApp(t)
	ana := a.login("Ana", false)
	old := ana.http.Jar.Cookies(mustURL(t, a.URL))
	var before int
	a.S.DB.Get(&before, "SELECT COUNT(*) FROM sessions WHERE data LIKE '%\"uid\":%'")

	res := ana.post("/salir", nil)
	if res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("Salir debe volver a Ingresar: %d %s", res.Code, res.Location)
	}
	var after int
	a.S.DB.Get(&after, "SELECT COUNT(*) FROM sessions WHERE data LIKE '%\"uid\":%'")
	if after != before-1 {
		t.Fatalf("Salir debe borrar la sesión: antes %d, después %d", before, after)
	}
	if res := ana.get("/"); res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("después de Salir no hay sesión: %d %s", res.Code, res.Location)
	}
	// La cookie anterior, reenviada, tampoco sirve.
	replay := a.newClient()
	replay.http.Jar.SetCookies(mustURL(t, a.URL), old)
	if res := replay.get("/"); res.Code != http.StatusSeeOther || res.Location != "/ingresar" {
		t.Fatalf("la cookie anterior siguió valiendo: %d %s", res.Code, res.Location)
	}
	// Sin sesión, Salir no falla.
	if res := a.newClient().post("/salir", nil); res.Code != http.StatusSeeOther {
		t.Fatalf("Salir sin sesión: %d", res.Code)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMustChangePasswordBlocksActions(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Admin", true)
	admin.post("/usuarios", url.Values{"name": {"Ana"}})
	anaID := a.opsUserID("Ana")
	collector := a.opsUserID("Admin")
	round := a.opsRound(collector, "open")
	var product int64
	a.S.DB.Get(&product, "SELECT id FROM products WHERE active=1 ORDER BY id LIMIT 1")

	ana := a.newClient()
	if res := ana.post("/ingresar", url.Values{"name": {"Ana"}, "password": {"Ana123"}}); res.Location != "/cuenta/contrasena" {
		t.Fatalf("debía pedir el cambio: %s", res.Location)
	}
	ana.get("/cuenta/contrasena")

	// Pantallas: todas llevan a cambiar la contraseña.
	for _, path := range []string{"/", "/historial", "/cobranzas", "/pendientes", "/recepciones/" + itoa(round), "/ajustes/avisos"} {
		if res := ana.get(path); res.Code != http.StatusSeeOther || res.Location != "/cuenta/contrasena" {
			t.Fatalf("%s con la contraseña inicial: %d %s", path, res.Code, res.Location)
		}
	}
	// Acciones: se rechazan sin cambiar nada.
	res := ana.post("/recepciones/"+itoa(round)+"/personas/"+itoa(anaID), url.Values{"quantity[" + itoa(product) + "]": {"2"}})
	if page := ana.follow(res); !strings.Contains(page.Body, "Cambiá tu contraseña para continuar.") {
		t.Fatal("guardar un pedido con la contraseña inicial debe pedir cambiarla")
	}
	var orders int
	a.S.DB.Get(&orders, "SELECT COUNT(*) FROM orders WHERE user_id=?", anaID)
	if orders != 0 {
		t.Fatal("se guardó un pedido con la contraseña inicial")
	}
	if page := ana.follow(ana.post("/ajustes/avisos", url.Values{})); !strings.Contains(page.Body, "Cambiá tu contraseña para continuar.") {
		t.Fatal("cambiar los avisos con la contraseña inicial debe pedir cambiarla")
	}
	// Salir sí está permitido.
	if res := ana.post("/salir", nil); res.Location != "/ingresar" {
		t.Fatalf("Salir con la contraseña inicial: %s", res.Location)
	}
}

func TestJanitorCleanupAndBackup(t *testing.T) {
	a := newTestApp(t)
	now := time.Now().Unix()
	a.S.DB.MustExec("INSERT INTO sessions(id,data,expires_at) VALUES('vencida','{}',?),('vigente','{}',?)", now-10, now+3600)
	a.S.DB.MustExec("INSERT INTO login_attempts(bucket,failures,last_attempt,blocked_until) VALUES('viejo',3,?,0),('nuevo',3,?,0)", now-90000, now-60)
	a.S.DB.MustExec("INSERT INTO guest_limits(bucket,started_at,hits) VALUES('viejo',?,1),('nuevo',?,1)", now-7200, now-60)

	backups := filepath.Join(a.S.Config.DataDir, "backups")
	ctx, cancel := context.WithCancel(context.Background())
	a.S.StartJanitor(ctx)
	deadline := time.Now().Add(5 * time.Second)
	var files []string
	for time.Now().Before(deadline) {
		files, _ = filepath.Glob(filepath.Join(backups, "meriendax-*-diario.sqlite"))
		if len(files) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if len(files) != 1 {
		t.Fatalf("la limpieza periódica debe guardar un respaldo diario: %v", files)
	}

	count := func(q string) (n int) { a.S.DB.Get(&n, q); return }
	if count("SELECT COUNT(*) FROM sessions WHERE id='vencida'") != 0 || count("SELECT COUNT(*) FROM sessions WHERE id='vigente'") != 1 {
		t.Fatal("la limpieza debe borrar solo las sesiones vencidas")
	}
	if count("SELECT COUNT(*) FROM login_attempts WHERE bucket='viejo'") != 0 || count("SELECT COUNT(*) FROM login_attempts WHERE bucket='nuevo'") != 1 {
		t.Fatal("la limpieza debe borrar los intentos de más de un día")
	}
	if count("SELECT COUNT(*) FROM guest_limits WHERE bucket='viejo'") != 0 || count("SELECT COUNT(*) FROM guest_limits WHERE bucket='nuevo'") != 1 {
		t.Fatal("la limpieza debe borrar los límites de más de una hora")
	}

	// El mismo día no se repite el respaldo.
	a.S.dailyBackup(context.Background())
	again, _ := filepath.Glob(filepath.Join(backups, "meriendax-*-diario.sqlite"))
	if len(again) != 1 {
		t.Fatalf("no debe haber dos respaldos el mismo día: %v", again)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Size() == 0 {
		t.Fatalf("el respaldo debe tener datos: %v", err)
	}
	// Sin carpeta de datos no hay respaldo (ni error).
	a.S.Config.DataDir = ""
	a.S.dailyBackup(context.Background())
}
