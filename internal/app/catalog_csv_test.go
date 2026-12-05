package app

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestCatalogCSVExportImport(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Carla", true)
	a.S.DB.MustExec("UPDATE products SET active=0 WHERE id=2")

	// La planilla descargada sirve de modelo: punto y coma, acentos para Excel y todos los artículos.
	res := admin.get(catalogCSVPath + "?venue=1")
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/csv") ||
		!strings.Contains(res.Header.Get("Content-Disposition"), `filename="catalogo-local-del-excel-configurar.csv"`) {
		t.Fatalf("descarga: %d %v", res.Code, res.Header)
	}
	if !strings.HasPrefix(res.Body, "\uFEFFNombre;Categoría;Descripción;Precio;Activo\r\n") {
		t.Fatalf("encabezado: %q", res.Body[:60])
	}
	in := csv.NewReader(strings.NewReader(strings.TrimPrefix(res.Body, "\uFEFF")))
	in.Comma = ';'
	rows, err := in.ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatalf("filas: %v %v", rows, err)
	}
	if !strings.Contains(res.Body, "Empanada de carne;;EMPA CARNE en el Excel;5000;No") {
		t.Fatalf("artículo inactivo: %s", res.Body)
	}

	// Actualiza por nombre (sin importar mayúsculas ni acentos), agrega los nuevos y deja el resto igual.
	sheet := "\uFEFFNombre;Precio;Categoría;Activo\r\n" +
		"EMPANADA DE JAMON;Gs. 6.000;Empanadas;\r\n" +
		"Empanada de pollo;5.500;Empanadas;sí\r\n" +
		";;;\r\n" +
		"Chipa;3000;;No\r\n"
	form := url.Values{"venue_id": {"1"}}
	admin.get("/catalogo?venue=1")
	done := admin.follow(admin.postFile(catalogImportPath, form, "file", "catalogo.csv", []byte(sheet)))
	mustContain(t, done.Body, "2 artículos agregados y 1 artículo actualizado.")

	var jamon Product
	a.S.DB.Get(&jamon, "SELECT id,name,description,category,unit_price,active FROM products WHERE id=1")
	if jamon.Name != "EMPANADA DE JAMON" || jamon.UnitPrice != 6000 || jamon.Category != "Empanadas" ||
		jamon.Description != "EMPA JAMON en el Excel" || !jamon.Active {
		t.Fatalf("actualizado: %+v", jamon)
	}
	var chipa Product
	a.S.DB.Get(&chipa, "SELECT id,name,description,category,unit_price,active FROM products WHERE venue_id=1 AND name='Chipa'")
	if chipa.ID == 0 || chipa.Active || chipa.UnitPrice != 3000 {
		t.Fatalf("nuevo inactivo: %+v", chipa)
	}
	var count int
	a.S.DB.Get(&count, "SELECT COUNT(*) FROM products WHERE venue_id=1")
	if count != 5 {
		t.Fatalf("artículos del local: %d", count)
	}

	// Excel en Windows guarda en Windows-1252 y con coma.
	latin := []byte("Nombre,Precio\r\nCaf\xe9 con leche,4000\r\n")
	admin.follow(admin.postFile(catalogImportPath, form, "file", "cafe.csv", latin))
	a.S.DB.Get(&count, "SELECT COUNT(*) FROM products WHERE name='Café con leche'")
	if count != 1 {
		t.Fatal("no se leyó la planilla en Windows-1252")
	}
}

func TestCatalogCSVRejectsWholeSheet(t *testing.T) {
	a := newTestApp(t)
	admin := a.login("Carla", true)
	form := url.Values{"venue_id": {"1"}}
	var before int
	a.S.DB.Get(&before, "SELECT COUNT(*) FROM products")

	cases := map[string]string{
		"Nombre;Precio\nBueno;1000\nMalo;mucho\n;2000\nBueno;3000\n": "No se cargó nada. Revisá la fila 3: el precio de «Malo» no es válido; la fila 4: falta el nombre; la fila 5: «Bueno» ya está en la fila 2.",
		"Artículo;Importe;Activo\nUno;1000;quizás\n":                 "Revisá la fila 2: en «Activo» de «Uno» poné Sí o No.",
		"Nombre;Categoria\nUno;Algo\n":                               "Falta la columna «Precio» en la primera fila.",
		"Nombre;Precio\n":                                            "La planilla no tiene artículos.",
		"Nombre;Precio\nCaro;2.000.000\n":                            "el precio de «Caro» no es válido",
	}
	for sheet, msg := range cases {
		admin.get("/catalogo?venue=1")
		admin.postFile(catalogImportPath, form, "file", "x.csv", []byte(sheet))
		if !a.pendingError(msg) {
			t.Errorf("%q: falta el mensaje %q", sheet, msg)
		}
	}
	var after int
	a.S.DB.Get(&after, "SELECT COUNT(*) FROM products")
	if after != before {
		t.Fatalf("se cargaron artículos de una planilla con errores: %d → %d", before, after)
	}

	// Solo administradores.
	b := a.login("Persona", false)
	if res := b.get(catalogCSVPath + "?venue=1"); res.Code != http.StatusForbidden {
		t.Fatalf("descarga de un participante: %d", res.Code)
	}
	b.postFile(catalogImportPath, form, "file", "x.csv", []byte("Nombre;Precio\nIntruso;1\n"))
	a.S.DB.Get(&after, "SELECT COUNT(*) FROM products WHERE name='Intruso'")
	if after != 0 {
		t.Fatal("un participante importó artículos")
	}
	mustContain(t, admin.get("/catalogo?venue=1").Body, `action="/catalogo/articulos/importar"`)
}
