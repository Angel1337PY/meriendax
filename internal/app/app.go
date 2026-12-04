// Package app contiene el servidor HTTP de MeriendaX: rutas, pantallas y acciones.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
	"meriendax/internal/push"
	"meriendax/web"
)

// Config reúne los parámetros del servidor.
type Config struct {
	DataDir string
	Version string
	Typst   string // ejecutable de Typst para el reporte PDF
	// PushContact es el contacto VAPID (mailto: o https:) que se informa a los servicios de avisos.
	PushContact string
	// TrustedProxies: direcciones o redes del proxy inverso, separadas por comas.
	// Vacío confía en las redes privadas; "none" no confía en ninguna.
	TrustedProxies string
}

// Server atiende las solicitudes HTTP.
type Server struct {
	DB      *sqlx.DB
	Config  Config
	Log     *slog.Logger
	pages   *templates
	reports *reportLimiter
	assets  string // hash corto del contenido de los archivos estáticos, para invalidar la caché
	push    *push.Sender
	proxies []netip.Prefix
	// pushAnyHost acepta suscripciones de cualquier destino HTTPS (pruebas).
	pushAnyHost bool
	// pushDone, si está, se llama al terminar cada envío de avisos (pruebas).
	pushDone func()
}

// New prepara el servidor y carga las plantillas embebidas.
func New(db *sqlx.DB, cfg Config, log *slog.Logger) (*Server, error) {
	if cfg.Typst == "" {
		cfg.Typst = "typst"
	}
	s := &Server{DB: db, Config: cfg, Log: log, reports: newReportLimiter(2)}
	proxies, err := ParseTrustedProxies(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}
	s.proxies = proxies
	t, err := loadTemplates(web.FS)
	if err != nil {
		return nil, err
	}
	s.pages = t
	s.assets = assetHash(web.FS)
	if err := s.setupPush(); err != nil {
		return nil, err
	}
	// Cuentas de versiones anteriores sin contraseña: reciben la contraseña inicial.
	if n, err := AssignDefaultPasswords(context.Background(), db); err != nil {
		return nil, err
	} else if n > 0 {
		log.Info("contraseñas iniciales asignadas", "cuentas", n)
	}
	return s, nil
}

// Handler devuelve el manejador HTTP completo con sus middlewares.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(web.FS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler(static)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DB.PingContext(r.Context()); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	s.routes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.renderError(w, r, &HTTPError{Status: http.StatusNotFound, Message: "No se encontró esa pantalla."})
	})
	return s.recoverer(s.behindProxy(securityHeaders(s.sessions(s.withUser(s.csrfCheck(mux))))))
}

// backupsKept es la cantidad de respaldos diarios que se conservan.
const backupsKept = 14

// StartJanitor limpia periódicamente sesiones e intentos vencidos y guarda el respaldo diario.
func (s *Server) StartJanitor(ctx context.Context) {
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			s.cleanup(ctx)
			s.dailyBackup(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (s *Server) dailyBackup(ctx context.Context) {
	if s.Config.DataDir == "" {
		return
	}
	path, err := db.DailyBackup(ctx, s.DB, s.Config.DataDir, backupsKept, time.Now())
	if err != nil {
		s.Log.Error("no se pudo guardar el respaldo diario", "err", err)
		return
	}
	if path != "" {
		s.Log.Info("respaldo diario guardado", "archivo", path)
	}
}

func (s *Server) cleanup(ctx context.Context) {
	now := time.Now().Unix()
	s.DB.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<?", now)
	s.DB.ExecContext(ctx, "DELETE FROM login_attempts WHERE last_attempt<?", now-86400)
	s.DB.ExecContext(ctx, "DELETE FROM guest_limits WHERE started_at<?", now-3600)
}

// assetHash resume el contenido de web/static para versionar sus URL.
func assetHash(fsys fs.FS) string {
	h := sha256.New()
	fs.WalkDir(fsys, "static", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, err := fs.ReadFile(fsys, path); err == nil {
				h.Write([]byte(path))
				h.Write(b)
			}
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func staticHandler(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Los archivos llevan ?v=versión en las páginas: pueden guardarse en caché.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	})
}
