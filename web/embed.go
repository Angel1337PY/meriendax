// Package web contiene las plantillas y los archivos estáticos embebidos en el binario.
package web

import "embed"

//go:embed templates static
var FS embed.FS
