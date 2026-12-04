// Comando meriendax: servidor web y tareas de operación.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // zona America/Asuncion sin depender del sistema

	"meriendax/internal/app"
	"meriendax/internal/db"
)

var version = "desarrollo"

type command struct {
	help string
	run  func(args []string) error
}

var commands = map[string]command{}

func register(name, help string, run func(args []string) error) {
	commands[name] = command{help, run}
}

func main() {
	register("serve", "inicia el servidor web", serve)
	register("healthcheck", "verifica que el servidor responda (para Docker)", healthcheck)
	register("backup", "guarda una copia consistente de la base en DATA_DIR/backups", backup)
	register("version", "muestra la versión", func([]string) error { fmt.Println(version); return nil })
	registerOps()

	name := "serve"
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		name, args = args[0], args[1:]
	}
	cmd, ok := commands[name]
	if !ok || name == "help" {
		usage(os.Stderr)
		os.Exit(2)
	}
	if err := cmd.run(args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Uso: meriendax <comando> [opciones]\n\nComandos:")
	for name, c := range commands {
		fmt.Fprintf(w, "  %-16s %s\n", name, c.help)
	}
}

// dataDirFlag agrega --data-dir con valor por defecto MERIENDAX_DATA_DIR o ./data.
func dataDirFlag(fs *flag.FlagSet) *string {
	def := os.Getenv("MERIENDAX_DATA_DIR")
	if def == "" {
		def = "data"
	}
	return fs.String("data-dir", def, "carpeta de datos (base SQLite, respaldos y caché)")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	listen := fs.String("listen", envOr("MERIENDAX_LISTEN", ":8080"), "dirección de escucha")
	typst := fs.String("typst", envOr("MERIENDAX_TYPST", "typst"), "ejecutable de Typst")
	pushContact := fs.String("push-contact", envOr("MERIENDAX_PUSH_CONTACT", ""), "contacto VAPID para los avisos (mailto: o https:)")
	proxies := fs.String("trusted-proxy", envOr("MERIENDAX_TRUSTED_PROXY", ""), "IP o redes CIDR del proxy inverso, separadas por comas (vacío: redes privadas; none: ninguno)")
	fs.Parse(args)

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	database, err := db.Open(*dataDir)
	if err != nil {
		return err
	}
	defer database.Close()
	// Primer administrador desde el entorno (.env): solo si la base no tiene ninguno.
	switch done, err := app.EnsureInitialAdmin(context.Background(), database, os.Getenv("MERIENDAX_ADMIN_NAME"), os.Getenv("MERIENDAX_ADMIN_PASSWORD")); {
	case err != nil:
		return err
	case done == "created":
		log.Info("administrador inicial creado", "nombre", strings.TrimSpace(os.Getenv("MERIENDAX_ADMIN_NAME")))
	case done == "promoted":
		log.Info("cuenta existente promovida a administradora", "nombre", strings.TrimSpace(os.Getenv("MERIENDAX_ADMIN_NAME")))
	}
	srv, err := app.New(database, app.Config{DataDir: *dataDir, Version: version, Typst: *typst, PushContact: *pushContact, TrustedProxies: *proxies}, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv.StartJanitor(ctx)

	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- httpServer.ListenAndServe() }()
	log.Info("MeriendaX iniciado", "version", version, "listen", *listen, "data", *dataDir)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("MeriendaX detenido")
	return nil
}

func healthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ExitOnError)
	url := fs.String("url", "http://127.0.0.1:8080/healthz", "dirección a verificar")
	fs.Parse(args)
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get(*url)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("estado %d", res.StatusCode)
	}
	return nil
}

func backup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	fs.Parse(args)
	database, err := db.Open(*dataDir)
	if err != nil {
		return err
	}
	defer database.Close()
	path, err := db.Backup(context.Background(), database, *dataDir, "manual")
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}
