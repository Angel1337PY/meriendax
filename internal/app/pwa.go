package app

import (
	"bytes"
	"net/http"
	"strings"

	"meriendax/web"
)

// routesPWA sirve el manifiesto, el service worker y la pantalla sin conexión.
func (s *Server) routesPWA(mux *http.ServeMux) {
	manifest, _ := web.FS.ReadFile("static/manifest.webmanifest")
	worker, _ := web.FS.ReadFile("static/sw.js")
	worker = bytes.ReplaceAll(worker, []byte("__ASSETS__"), []byte(s.assets))

	mux.HandleFunc("GET /manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(manifest)
	})
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(worker)
	})
	// La pantalla sin conexión se guarda en caché: no lleva datos de la sesión.
	mux.HandleFunc("GET /offline", func(w http.ResponseWriter, r *http.Request) {
		v := &View{Title: "Sin conexión", Screen: "offline", Version: s.Config.Version, Assets: s.assets, Path: r.URL.Path}
		var buf bytes.Buffer
		if err := s.pages.pages["offline"].ExecuteTemplate(&buf, "layout", v); err != nil {
			s.Log.Error("no se pudo mostrar la pantalla sin conexión", "err", err)
			http.Error(w, "Sin conexión", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		buf.WriteTo(w)
	})
}

// sessionless indica las rutas que no necesitan sesión (archivos públicos y PWA).
func sessionless(path string) bool {
	switch path {
	case "/healthz", "/sw.js", "/manifest.webmanifest", "/offline":
		return true
	}
	return strings.HasPrefix(path, "/static/")
}
