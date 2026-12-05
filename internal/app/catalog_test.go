package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// tinyPNG es un PNG de 1×1.
var tinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a4x8AAAAASUVORK5CYII=")

// tinyWebP es un WebP sin pérdida de 1×1.
var tinyWebP, _ = base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")

func tinyJPEG(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// postMultipart envía un formulario multipart con un archivo opcional en el campo "photo".
func (c *client) postMultipart(path string, form url.Values, filename string, data []byte) response {
	return c.postFile(path, form, "photo", filename, data)
}

// postFile envía un formulario multipart con un archivo opcional en el campo indicado.
func (c *client) postFile(path string, form url.Values, field, filename string, data []byte) response {
	if c.csrf == "" {
		c.get("/ingresar")
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if form.Get("csrf") == "" {
		form.Set("csrf", c.csrf)
	}
	for k, vs := range form {
		for _, v := range vs {
			mw.WriteField(k, v)
		}
	}
	if filename != "" {
		fw, _ := mw.CreateFormFile(field, filename)
		fw.Write(data)
	}
	mw.Close()
	req, _ := http.NewRequest(http.MethodPost, c.a.URL+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Referer", c.a.URL+c.last)
	return c.do(req)
}

// pendingError indica si alguna sesión guardó el mensaje de error (sin depender de otra pantalla para mostrarlo).
func (a *testApp) pendingError(msg string) bool {
	var n int
	a.S.DB.Get(&n, "SELECT COUNT(*) FROM sessions WHERE instr(data,?)>0", msg)
	return n > 0
}

func productFields(price string) url.Values {
	return url.Values{"id": {"1"}, "venue_id": {"1"}, "name": {"Empanada de jamón"}, "description": {"EMPA JAMON en el Excel"}, "unit_price": {price}, "active": {"1"}}
}

func TestCatalogAccessDenied(t *testing.T) {
	a := newTestApp(t)
	b := a.login("Persona", false)
	if res := b.get("/catalogo"); res.Code != http.StatusForbidden || !strings.Contains(res.Body, "No tenés permisos para mantener el catálogo.") {
		t.Fatalf("un usuario común accedió al catálogo: %d", res.Code)
	}
	if res := b.get("/catalogo/articulos/1"); res.Code != http.StatusForbidden {
		t.Fatalf("un usuario común accedió a un artículo: %d", res.Code)
	}
	b.postMultipart("/catalogo/articulos", productFields("5000"), "foto.png", tinyPNG)
	if !a.pendingError("El mantenimiento está disponible solo para administradores.") {
		t.Fatal("un participante pudo subir fotos del catálogo")
	}
	b.post("/catalogo/locales", url.Values{"name": {"Otro"}, "active": {"1"}})
	if !a.pendingError("El mantenimiento está disponible solo para administradores.") {
		t.Fatal("un participante pudo crear locales")
	}
	b.post("/catalogo/articulos/3/eliminar", url.Values{"venue_id": {"1"}})
	if !a.pendingError("No tenés permisos para eliminar artículos.") {
		t.Fatal("un participante pudo eliminar artículos")
	}
	var n int
	a.S.DB.Get(&n, "SELECT COUNT(*)+(SELECT COUNT(*) FROM product_photos)+(SELECT COUNT(*) FROM products WHERE id=3) FROM venues")
	if n != 3 {
		t.Fatal("se modificó el catálogo sin permisos")
	}
}

func TestCatalogVenuesAndProducts(t *testing.T) {
	a := newTestApp(t)
	c := a.login("ANGEL", true)
	page := c.get("/catalogo")
	if page.Code != 200 || !strings.Contains(page.Body, "<h1>Catálogo</h1>") || !strings.Contains(page.Body, "Coco Loli") {
		t.Fatalf("catálogo: %d", page.Code)
	}
	if c.get("/catalogo?venue=999").Code != http.StatusNotFound {
		t.Fatal("se aceptó un local inexistente")
	}
	// Crear y editar un local.
	res := c.post("/catalogo/locales", url.Values{"name": {"Panadería Nueva"}, "active": {"1"}})
	var venueID int64
	a.S.DB.Get(&venueID, "SELECT id FROM venues WHERE name='Panadería Nueva'")
	if res.Code != http.StatusSeeOther || venueID == 0 || res.Location != "/catalogo?venue="+itoa(venueID) {
		t.Fatalf("crear local: %d %s", res.Code, res.Location)
	}
	if !strings.Contains(c.follow(res).Body, "Cambios guardados.") {
		t.Fatal("falta la confirmación")
	}
	c.post("/catalogo/locales", url.Values{"id": {itoa(venueID)}, "name": {"Panadería"}})
	var name string
	var active bool
	a.S.DB.QueryRow("SELECT name,active FROM venues WHERE id=?", venueID).Scan(&name, &active)
	if name != "Panadería" || active {
		t.Fatal("no se editó el local")
	}
	if !strings.Contains(c.get("/catalogo").Body, "Panadería (inactivo)") {
		t.Fatal("no se marca el local inactivo")
	}
	if page := c.follow(c.post("/catalogo/locales", url.Values{"name": {"  "}})); !strings.Contains(page.Body, "Completá «Nombre».") {
		t.Fatal("se aceptó un local sin nombre")
	}
	// Crear un artículo en el local nuevo.
	if p := c.get("/catalogo/articulos/nuevo?venue=" + itoa(venueID)); p.Code != 200 || !strings.Contains(p.Body, "Nuevo artículo") || !strings.Contains(p.Body, `enctype="multipart/form-data"`) {
		t.Fatalf("pantalla de nuevo artículo: %d", p.Code)
	}
	if c.get("/catalogo/articulos/nuevo").Code != http.StatusNotFound {
		t.Fatal("se abrió un artículo nuevo sin local")
	}
	res = c.postMultipart("/catalogo/articulos", url.Values{"id": {"0"}, "venue_id": {itoa(venueID)}, "name": {"Medialuna"}, "description": {"Dulce"}, "unit_price": {"3500"}, "active": {"1"}}, "", nil)
	if res.Code != http.StatusSeeOther || res.Location != "/catalogo?venue="+itoa(venueID) {
		t.Fatalf("crear artículo: %d %s", res.Code, res.Location)
	}
	var price int64
	a.S.DB.Get(&price, "SELECT unit_price FROM products WHERE venue_id=? AND name='Medialuna'", venueID)
	if price != 3500 {
		t.Fatal("no se creó el artículo")
	}
	if !strings.Contains(c.get("/catalogo?venue="+itoa(venueID)).Body, "Medialuna") {
		t.Fatal("el artículo no aparece en el listado")
	}
	// Validaciones de precio y nombre.
	for price, msg := range map[string]string{
		"-1":      "«Precio unitario» no puede ser negativo.",
		"1000001": "«Precio unitario» no puede superar G. 1.000.000.",
		"abc":     "«Precio unitario» debe ser un importe en guaraníes",
		"4.5":     "«Precio unitario» debe ser un importe en guaraníes",
		"3,500":   "«Precio unitario» debe ser un importe en guaraníes",
		"":        "Completá «Precio unitario».",
	} {
		if p := c.follow(c.post("/catalogo/articulos", productFields(price))); !strings.Contains(p.Body, msg) {
			t.Fatalf("precio %q: falta %q", price, msg)
		}
	}
	noName := productFields("5000")
	noName.Set("name", "")
	if p := c.follow(c.post("/catalogo/articulos", noName)); !strings.Contains(p.Body, "Completá «Nombre».") {
		t.Fatal("se aceptó un artículo sin nombre")
	}
	long := productFields("5000")
	long.Set("name", strings.Repeat("x", 121))
	if p := c.follow(c.post("/catalogo/articulos", long)); !strings.Contains(p.Body, "«Nombre» admite hasta 120 caracteres.") {
		t.Fatal("se aceptó un nombre demasiado largo")
	}
	other := productFields("5000")
	other.Set("venue_id", itoa(venueID))
	if p := c.follow(c.post("/catalogo/articulos", other)); !strings.Contains(p.Body, "Artículo inexistente en este local.") {
		t.Fatal("se editó un artículo desde otro local")
	}
	// Editar y desactivar.
	edit := productFields("7000")
	edit.Del("active")
	edit.Set("description", "Actualizada")
	if res := c.post("/catalogo/articulos", edit); res.Code != http.StatusSeeOther {
		t.Fatalf("editar artículo: %d", res.Code)
	}
	var desc string
	a.S.DB.QueryRow("SELECT unit_price,description,active FROM products WHERE id=1").Scan(&price, &desc, &active)
	if price != 7000 || desc != "Actualizada" || active {
		t.Fatal("no se guardó la edición del artículo")
	}
	if p := c.get("/catalogo/articulos/1"); !strings.Contains(p.Body, "Editar artículo") {
		t.Fatal("pantalla de edición")
	}
	if c.get("/catalogo/articulos/9999").Code != http.StatusNotFound {
		t.Fatal("se abrió un artículo inexistente")
	}
}

func TestCatalogSearchAndPagination(t *testing.T) {
	a := newTestApp(t)
	c := a.login("ANGEL", true)
	page := c.get("/catalogo?venue=2")
	if !strings.Contains(page.Body, "resultados · Página 1 de") || !strings.Contains(page.Body, "Siguiente") {
		t.Fatal("falta la paginación del catálogo")
	}
	page = c.get("/catalogo?venue=2&q=batido+de+chocolate")
	if !strings.Contains(page.Body, "Batido de Chocolate") || strings.Contains(page.Body, "Açaí de Frutas") {
		t.Fatal("la búsqueda no filtra artículos")
	}
	if !strings.Contains(c.get("/catalogo?venue=1&q=zzzz").Body, "No se encontraron artículos.") {
		t.Fatal("falta el mensaje sin resultados")
	}
}

func TestCatalogPhotos(t *testing.T) {
	a := newTestApp(t)
	c := a.login("ANGEL", true)
	c.get("/catalogo/articulos/1")
	for _, f := range []struct {
		name, mime string
		data       []byte
	}{{"foto.jpg", "image/jpeg", tinyJPEG(t)}, {"foto.webp", "image/webp", tinyWebP}, {"foto.png", "image/png", tinyPNG}} {
		if res := c.postMultipart("/catalogo/articulos", productFields("5000"), f.name, f.data); res.Code != http.StatusSeeOther || res.Location != "/catalogo?venue=1" {
			t.Fatalf("adjuntar %s: %d", f.name, res.Code)
		}
		var mime string
		a.S.DB.Get(&mime, "SELECT mime_type FROM product_photos WHERE product_id=1")
		if mime != f.mime {
			t.Fatalf("tipo guardado %q, se esperaba %q", mime, f.mime)
		}
	}
	guest := a.newClient()
	if res := guest.get("/fotos/1"); res.Code != 200 || res.Body != string(tinyPNG) {
		t.Fatalf("foto servida: %d", res.Code)
	}
	if p := c.get("/catalogo/articulos/1"); !strings.Contains(p.Body, `data-photo-preview="/fotos/1"`) || !strings.Contains(p.Body, "Quitar foto actual") {
		t.Fatal("la edición no muestra la foto")
	}
	if !strings.Contains(c.get("/catalogo?venue=1").Body, `data-photo-preview="/fotos/1"`) {
		t.Fatal("el listado no muestra la miniatura")
	}
	// Archivo falso: rechaza y revierte el artículo.
	c.get("/catalogo/articulos/1")
	page := c.follow(c.postMultipart("/catalogo/articulos", productFields("9999"), "falso.png", []byte(`<?php echo "no es imagen";`)))
	if !strings.Contains(page.Body, "imagen JPG, PNG o WebP válida") {
		t.Fatal("se aceptó un archivo que no es imagen")
	}
	var price int64
	a.S.DB.Get(&price, "SELECT unit_price FROM products WHERE id=1")
	if price != 5000 {
		t.Fatal("una foto inválida no revirtió el artículo")
	}
	// Más de 3 MB.
	big := append(append([]byte{}, tinyPNG...), bytes.Repeat([]byte("x"), 3*1024*1024)...)
	if page := c.follow(c.postMultipart("/catalogo/articulos", productFields("5000"), "grande.png", big)); !strings.Contains(page.Body, "3 MB") {
		t.Fatal("se aceptó una foto de más de 3 MB")
	}
	// Quitar foto.
	rm := productFields("5000")
	rm.Set("remove_photo", "on")
	if res := c.postMultipart("/catalogo/articulos", rm, "", nil); res.Code != http.StatusSeeOther {
		t.Fatalf("quitar foto: %d", res.Code)
	}
	if guest.get("/fotos/1").Code != http.StatusNotFound {
		t.Fatal("la foto quitada se sigue sirviendo")
	}
	if res := c.postMultipart("/catalogo/articulos", productFields("5000"), "foto.png", tinyPNG); res.Code != http.StatusSeeOther {
		t.Fatal("no se pudo volver a adjuntar la foto")
	}
}

func TestCatalogDeleteProduct(t *testing.T) {
	a := newTestApp(t)
	c := a.login("ANGEL", true)
	// Artículo con foto y nunca pedido: se elimina con su foto.
	c.postMultipart("/catalogo/articulos", url.Values{"id": {"3"}, "venue_id": {"1"}, "name": {"Delivery"}, "unit_price": {"5000"}, "active": {"1"}}, "foto.png", tinyPNG)
	c.get("/catalogo?venue=1")
	res := c.post("/catalogo/articulos/3/eliminar", url.Values{"venue_id": {"1"}})
	if res.Code != http.StatusSeeOther || res.Location != "/catalogo?venue=1" {
		t.Fatalf("eliminar artículo: %d %s", res.Code, res.Location)
	}
	var n int
	a.S.DB.Get(&n, "SELECT (SELECT COUNT(*) FROM products WHERE id=3)+(SELECT COUNT(*) FROM product_photos WHERE product_id=3)")
	if n != 0 {
		t.Fatal("no se eliminó el artículo o su foto")
	}
	if page := c.follow(c.post("/catalogo/articulos/3/eliminar", url.Values{"venue_id": {"1"}})); !strings.Contains(page.Body, "Artículo inexistente.") {
		t.Fatal("se eliminó un artículo inexistente")
	}
	// Artículo pedido (aunque luego se retire la línea): no se elimina, se puede desactivar.
	uid := a.createUser("Pedro", false)
	a.S.DB.MustExec("INSERT INTO rounds(collector_id,venue_id,venue_name) VALUES(?,1,'Local')", uid)
	a.S.DB.MustExec("INSERT INTO orders(round_id,user_id) VALUES(1,?)", uid)
	a.S.DB.MustExec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Empanada de jamón',5000,2),(1,2,'Empanada de carne',5000,1)")
	a.S.DB.MustExec("DELETE FROM order_items WHERE product_id=2")
	page := c.get("/catalogo/articulos/1")
	if !strings.Contains(page.Body, "Usado en pedidos: solo se puede desactivar.") || strings.Contains(page.Body, `action="/catalogo/articulos/1/eliminar"`) {
		t.Fatal("se ofrece eliminar un artículo usado")
	}
	if !strings.Contains(c.get("/catalogo/articulos/2").Body, "Usado en pedidos") {
		t.Fatal("un artículo pedido y luego retirado sigue contando como usado")
	}
	for _, id := range []string{"1", "2"} {
		if page := c.follow(c.post("/catalogo/articulos/"+id+"/eliminar", url.Values{"venue_id": {"1"}})); !strings.Contains(page.Body, "ya fue utilizado") {
			t.Fatalf("se eliminó el artículo usado %s", id)
		}
	}
	off := productFields("8000")
	off.Del("active")
	c.post("/catalogo/articulos", off)
	var active bool
	var histPrice int64
	var histName string
	a.S.DB.Get(&active, "SELECT active FROM products WHERE id=1")
	a.S.DB.QueryRow("SELECT product_name,unit_price FROM order_items WHERE product_id=1").Scan(&histName, &histPrice)
	if active || histPrice != 5000 || histName != "Empanada de jamón" {
		t.Fatal("desactivar un artículo usado alteró el pedido histórico")
	}
}
