// Package reports contiene las plantillas Typst de los reportes PDF y sus fuentes.
package reports

import (
	"crypto/sha256"
	"embed"
	"io/fs"
)

// SummaryTemplate es la plantilla del resumen para el local.
//
//go:embed resumen-local.typ
var SummaryTemplate []byte

// Fonts son las fuentes de la app (Archivo y Barlow Condensed, licencia OFL) en TTF,
// el formato que lee Typst.
//
//go:embed fonts/*.ttf
var Fonts embed.FS

// FontsDigest resume las fuentes, para invalidar los PDF guardados si cambian.
var FontsDigest = func() []byte {
	h := sha256.New()
	fs.WalkDir(Fonts, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := Fonts.ReadFile(path)
			h.Write([]byte(path))
			h.Write(b)
		}
		return nil
	})
	return h.Sum(nil)
}()
