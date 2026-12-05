package app

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

// Carga de artículos con una planilla CSV: se descarga el catálogo de un local, se edita en
// Excel y se vuelve a subir. Los artículos se reconocen por el nombre dentro del local; los
// que no están en la planilla quedan como estaban.

const (
	catalogCSVPath    = "/catalogo/articulos.csv"
	catalogImportPath = "/catalogo/articulos/importar"
	catalogCSVMaxRows = 3000
)

func (s *Server) routesCatalogCSV(mux *http.ServeMux) {
	mux.HandleFunc("GET "+catalogCSVPath, s.RequireAdmin(catalogForbidden, s.exportCatalogCSV))
	mux.HandleFunc("POST "+catalogImportPath, s.RequireAdmin(catalogActionForbidden, s.importCatalogCSV))
}

var catalogCSVHeader = []string{"Nombre", "Categoría", "Descripción", "Precio", "Activo"}

func (s *Server) exportCatalogCSV(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var venue Venue
	if err := s.DB.GetContext(ctx, &venue, "SELECT id,name,active FROM venues WHERE id=?", QueryID(r, "venue", 0)); err != nil {
		if db.IsNoRows(err) {
			return notFound("Local inexistente.")
		}
		return err
	}
	var products []Product
	if err := s.DB.SelectContext(ctx, &products, "SELECT "+catalogProductColumns+` FROM products p WHERE venue_id=?
		ORDER BY p.category='',sort_key(p.category),sort_key(p.name),p.id`, venue.ID); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("\uFEFF") // Excel reconoce los acentos con la marca UTF-8
	out := csv.NewWriter(&buf)
	out.Comma = ';' // separador de listas de Excel en español
	out.UseCRLF = true
	rows := [][]string{catalogCSVHeader}
	for _, p := range products {
		active := "Sí"
		if !p.Active {
			active = "No"
		}
		rows = append(rows, []string{csvSafe(p.Name), csvSafe(p.Category), csvSafe(p.Description), strconv.FormatInt(p.UnitPrice, 10), active})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+csvFileName(venue.Name)+`.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, err := w.Write(buf.Bytes())
	return err
}

// csvSafe evita que Excel tome un texto como fórmula.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@", rune(v[0])) {
		return "'" + v
	}
	return v
}

var notFileChar = regexp.MustCompile(`[^a-z0-9]+`)

func csvFileName(venue string) string {
	name := strings.Trim(notFileChar.ReplaceAllString(db.SortKey(venue), "-"), "-")
	if name == "" {
		return "catalogo"
	}
	return "catalogo-" + name
}

// catalogRow es un artículo leído de la planilla. Las columnas ausentes no cambian el dato.
type catalogRow struct {
	Line        int
	Name        string
	Category    *string
	Description *string
	Price       int64
	Active      *bool
}

func (s *Server) importCatalogCSV(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	venueID, err := ParseInt(r.PostForm.Get("venue_id"), 1, 1000000000)
	if err != nil {
		return Fail(hiddenFieldError)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return Fail("Elegí la planilla.")
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	rows, err := parseCatalogCSV(raw)
	if err != nil {
		return err
	}
	var added, updated int
	err = db.WithTx(ctx, s.DB, func(tx *sqlx.Tx) error {
		var found int64
		if err := tx.GetContext(ctx, &found, "SELECT id FROM venues WHERE id=?", venueID); err != nil {
			if db.IsNoRows(err) {
				return Fail("Local inexistente.")
			}
			return err
		}
		var current []Product
		if err := tx.SelectContext(ctx, &current, "SELECT id,name,description,category,unit_price,active FROM products WHERE venue_id=?", venueID); err != nil {
			return err
		}
		byName := make(map[string]Product, len(current))
		for _, p := range current {
			if _, dup := byName[db.SortKey(p.Name)]; !dup {
				byName[db.SortKey(p.Name)] = p
			}
		}
		for _, row := range rows {
			p, exists := byName[db.SortKey(row.Name)]
			if !exists {
				p = Product{Active: true}
			}
			p.Name, p.UnitPrice = row.Name, row.Price
			if row.Category != nil {
				p.Category = *row.Category
			}
			if row.Description != nil {
				p.Description = *row.Description
			}
			if row.Active != nil {
				p.Active = *row.Active
			}
			if exists {
				if _, err := tx.ExecContext(ctx, "UPDATE products SET name=?,description=?,category=?,unit_price=?,active=? WHERE id=?",
					p.Name, p.Description, p.Category, p.UnitPrice, p.Active, p.ID); err != nil {
					return err
				}
				updated++
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO products(venue_id,name,description,category,unit_price,active) VALUES (?,?,?,?,?,?)",
				venueID, p.Name, p.Description, p.Category, p.UnitPrice, p.Active); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.done(w, r, importSummary(added, updated), catalogURL(venueID))
}

func importSummary(added, updated int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, countOf(added, "artículo agregado", "artículos agregados"))
	}
	if updated > 0 {
		parts = append(parts, countOf(updated, "artículo actualizado", "artículos actualizados"))
	}
	return strings.Join(parts, " y ") + "."
}

// countOf: "1 artículo agregado", "3 artículos agregados".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// columnas reconocidas (sin acentos ni mayúsculas).
var catalogColumns = map[string]string{
	"nombre": "name", "articulo": "name", "producto": "name",
	"categoria": "category", "rubro": "category",
	"descripcion": "description", "detalle": "description",
	"precio": "price", "precio unitario": "price", "importe": "price",
	"activo": "active", "activa": "active",
}

// parseCatalogCSV lee la planilla completa y junta todos los problemas antes de cambiar nada.
func parseCatalogCSV(raw []byte) ([]catalogRow, error) {
	raw = bytes.TrimPrefix(raw, []byte("\uFEFF"))
	if !utf8.Valid(raw) {
		raw = fromWindows1252(raw)
	}
	in := csv.NewReader(bytes.NewReader(raw))
	in.Comma = guessComma(raw)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true
	records, err := in.ReadAll()
	if err != nil {
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return nil, Fail("La planilla no se pudo leer (fila " + strconv.Itoa(pe.Line) + "). Guardala como CSV y volvé a intentar.")
		}
		return nil, Fail("La planilla no se pudo leer. Guardala como CSV y volvé a intentar.")
	}
	if len(records) == 0 {
		return nil, Fail("La planilla está vacía.")
	}
	cols := map[string]int{}
	for i, h := range records[0] {
		if key, ok := catalogColumns[strings.Join(strings.Fields(db.SortKey(h)), " ")]; ok {
			if _, dup := cols[key]; !dup {
				cols[key] = i
			}
		}
	}
	if _, ok := cols["name"]; !ok {
		return nil, Fail("Falta la columna «Nombre» en la primera fila.")
	}
	if _, ok := cols["price"]; !ok {
		return nil, Fail("Falta la columna «Precio» en la primera fila.")
	}
	cell := func(rec []string, key string) (string, bool) {
		i, ok := cols[key]
		if !ok {
			return "", false
		}
		if i >= len(rec) {
			return "", true
		}
		return strings.TrimPrefix(strings.TrimSpace(rec[i]), "'"), true
	}
	var rows []catalogRow
	var problems []string
	seen := map[string]int{}
	for n, rec := range records[1:] {
		line := n + 2
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		problem := func(msg string) { problems = append(problems, "fila "+strconv.Itoa(line)+": "+msg) }
		row := catalogRow{Line: line}
		row.Name, _ = cell(rec, "name")
		priceText, _ := cell(rec, "price")
		switch {
		case row.Name == "":
			problem("falta el nombre")
			continue
		case utf8.RuneCountInString(row.Name) > 120 || !cleanText(row.Name, false):
			problem("el nombre no es válido")
			continue
		}
		if first, dup := seen[db.SortKey(row.Name)]; dup {
			problem("«" + row.Name + "» ya está en la fila " + strconv.Itoa(first))
			continue
		}
		seen[db.SortKey(row.Name)] = line
		price, ok := parseCSVPrice(priceText)
		if !ok {
			problem("el precio de «" + row.Name + "» no es válido")
		}
		row.Price = price
		if v, ok := cell(rec, "category"); ok {
			if utf8.RuneCountInString(v) > 60 || !cleanText(v, false) {
				problem("la categoría de «" + row.Name + "» no es válida")
			}
			row.Category = &v
		}
		if v, ok := cell(rec, "description"); ok {
			if utf8.RuneCountInString(v) > 500 || !cleanText(v, true) {
				problem("la descripción de «" + row.Name + "» no es válida")
			}
			row.Description = &v
		}
		if v, ok := cell(rec, "active"); ok && v != "" {
			active, valid := parseCSVBool(v)
			if !valid {
				problem("en «Activo» de «" + row.Name + "» poné Sí o No")
			}
			row.Active = &active
		}
		rows = append(rows, row)
	}
	if len(problems) > 0 {
		more := ""
		if len(problems) > 5 {
			more = " y " + countOf(len(problems)-5, "problema más", "problemas más")
			problems = problems[:5]
		}
		return nil, Fail("No se cargó nada. Revisá la " + strings.Join(problems, "; la ") + more + ".")
	}
	if len(rows) == 0 {
		return nil, Fail("La planilla no tiene artículos.")
	}
	if len(rows) > catalogCSVMaxRows {
		return nil, Fail("La planilla admite hasta " + strconv.Itoa(catalogCSVMaxRows) + " artículos.")
	}
	return rows, nil
}

// guessComma elige el separador más usado en la primera fila: punto y coma (Excel en
// español), coma o tabulación.
func guessComma(raw []byte) rune {
	first, _, _ := bytes.Cut(raw, []byte("\n"))
	best, count := ';', bytes.Count(first, []byte(";"))
	for _, c := range []rune{',', '\t'} {
		if n := bytes.Count(first, []byte(string(c))); n > count {
			best, count = c, n
		}
	}
	return best
}

var (
	pricePrefix  = regexp.MustCompile(`(?i)^(gs\.?|₲|pyg)\s*`)
	priceDecimal = regexp.MustCompile(`[.,]0{1,2}$`)
)

// parseCSVPrice acepta "5000", "5.000", "5,000", "Gs. 5.000" y "5000,00".
func parseCSVPrice(v string) (int64, bool) {
	v = strings.TrimSpace(pricePrefix.ReplaceAllString(strings.TrimSpace(v), ""))
	v = strings.NewReplacer(" ", "", " ", "").Replace(v)
	if !amountPattern.MatchString(strings.ReplaceAll(v, ",", ".")) {
		v = priceDecimal.ReplaceAllString(v, "")
	}
	v = strings.ReplaceAll(v, ",", ".")
	if !amountPattern.MatchString(v) {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(v, ".", ""), 10, 64)
	return n, err == nil && n <= 1000000
}

func parseCSVBool(v string) (bool, bool) {
	switch db.SortKey(strings.TrimSpace(v)) {
	case "si", "s", "1", "x", "true", "verdadero", "activo", "activa":
		return true, true
	case "no", "n", "0", "false", "falso", "inactivo", "inactiva":
		return false, true
	}
	return false, false
}

// fromWindows1252 convierte una planilla guardada por Excel como "CSV (delimitado por comas)".
func fromWindows1252(raw []byte) []byte {
	const high = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"
	table := []rune(high)
	var b strings.Builder
	b.Grow(len(raw) + len(raw)/8)
	for _, c := range raw {
		switch {
		case c < 0x80:
			b.WriteByte(c)
		case c < 0xA0:
			b.WriteRune(table[c-0x80])
		default:
			b.WriteRune(rune(c))
		}
	}
	return []byte(b.String())
}
