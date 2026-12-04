package app

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"meriendax/internal/db"
)

// testApp es un servidor de prueba con una base SQLite temporal.
type testApp struct {
	t   *testing.T
	S   *Server
	URL string
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	dir := t.TempDir()
	database, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	srv, err := New(database, Config{DataDir: dir, Version: "test", Typst: "typst"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv.pushAnyHost = true // los avisos de prueba van a un servidor local
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &testApp{t: t, S: srv, URL: ts.URL}
}

// createUser crea una cuenta aprobada y devuelve su id.
func (a *testApp) createUser(name string, admin bool) int64 {
	a.t.Helper()
	hash, err := HashPassword("claveSegura1")
	if err != nil {
		a.t.Fatal(err)
	}
	res, err := a.S.DB.Exec("INSERT INTO users(name,password_hash,is_admin,approval_status,auth_token) VALUES(?,?,?,'approved',lower(hex(randomblob(32))))", name, hash, admin)
	if err != nil {
		a.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// client es un navegador de prueba con cookies. No sigue redirecciones.
type client struct {
	a    *testApp
	http *http.Client
	csrf string
	last string // última página pedida con GET: se envía como Referer
}

func (a *testApp) newClient() *client {
	jar, _ := cookiejar.New(nil)
	return &client{a: a, http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// login crea la cuenta si hace falta y entra: un administrador con contraseña,
// una persona del equipo eligiendo su nombre en "¿Quién sos?".
func (a *testApp) login(name string, admin bool) *client {
	a.t.Helper()
	var id int64
	if a.S.DB.Get(&id, "SELECT id FROM users WHERE name=?", name) != nil {
		id = a.createUser(name, admin)
	}
	c := a.newClient()
	var res response
	if admin {
		res = c.post("/ingresar", url.Values{"name": {name}, "password": {"claveSegura1"}})
	} else {
		res = c.post("/yo", url.Values{"person_id": {itoa(id)}})
	}
	if res.Code != http.StatusSeeOther || res.Location != "/" {
		a.t.Fatalf("no se pudo entrar como %s: %d %s", name, res.Code, res.Location)
	}
	c.get("/") // el token CSRF cambia al iniciar sesión
	return c
}

type response struct {
	Code     int
	Location string
	Body     string
	Header   http.Header
}

var csrfPattern = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (c *client) do(req *http.Request) response {
	c.a.t.Helper()
	res, err := c.http.Do(req)
	if err != nil {
		c.a.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if m := csrfPattern.FindSubmatch(body); m != nil {
		c.csrf = string(m[1])
	}
	loc := res.Header.Get("Location")
	if u, err := url.Parse(loc); err == nil && u.Host != "" {
		loc = u.RequestURI()
	}
	return response{Code: res.StatusCode, Location: loc, Body: string(body), Header: res.Header}
}

// get pide una página.
func (c *client) get(path string) response {
	req, _ := http.NewRequest(http.MethodGet, c.a.URL+path, nil)
	c.last = path
	return c.do(req)
}

// post envía un formulario con el token CSRF vigente (si no hay, abre /ingresar para obtenerlo).
func (c *client) post(path string, form url.Values) response {
	if c.csrf == "" {
		c.get("/ingresar")
	}
	if form == nil {
		form = url.Values{}
	}
	if form.Get("csrf") == "" {
		form.Set("csrf", c.csrf)
	}
	req, _ := http.NewRequest(http.MethodPost, c.a.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", c.a.URL+c.last)
	return c.do(req)
}

// flash sigue una redirección y devuelve el cuerpo de la pantalla con su mensaje.
func (c *client) follow(r response) response {
	c.a.t.Helper()
	if r.Location == "" {
		c.a.t.Fatalf("se esperaba una redirección, llegó %d", r.Code)
	}
	return c.get(r.Location)
}

// itoa convierte un id en texto para armar rutas.
func itoa(n int64) string { return strconv.FormatInt(n, 10) }
