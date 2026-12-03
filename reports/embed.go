// Package reports contiene las plantillas Typst de los reportes PDF.
package reports

import _ "embed"

// SummaryTemplate es la plantilla del resumen para el local.
//
//go:embed resumen-local.typ
var SummaryTemplate []byte
