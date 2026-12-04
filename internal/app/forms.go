package app

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// fieldLabels: nombre de cada campo tal como se ve en el formulario, para los mensajes.
// Los campos que no figuran son ocultos (identificadores, modos) y fallan con un mensaje general.
var fieldLabels = map[string]string{
	"name":              "Nombre",
	"observation":       "Observación",
	"notes":             "Observaciones del pedido",
	"payment_method":    "Forma de pago",
	"description":       "Descripción",
	"category":          "Categoría",
	"unit_price":        "Precio unitario",
	"received":          "Recibí",
	"paid_amount":       "Cobrado en total",
	"received_quantity": "Cantidad recibida",
	"quantity":          "Cantidad",
}

// multiline: campos de texto largo, que admiten saltos de línea.
var multiline = map[string]bool{"observation": true, "notes": true, "description": true}

const hiddenFieldError = "Dato inválido. Recargá la página y volvé a intentar."

func fieldLabel(key string) (string, bool) {
	l, ok := fieldLabels[key]
	return "«" + l + "»", ok
}

// FormText lee un campo de texto recortado. Falla si es obligatorio y está vacío, si supera
// max caracteres o si trae caracteres de control.
func FormText(r *http.Request, key string, max int, required bool) (string, error) {
	values, ok := r.PostForm[key]
	if ok && len(values) != 1 {
		return "", Fail(hiddenFieldError)
	}
	v := strings.TrimSpace(r.PostForm.Get(key))
	label, visible := fieldLabel(key)
	switch {
	case !visible && (v == "" && required || utf8.RuneCountInString(v) > max || !cleanText(v, false)):
		return "", Fail(hiddenFieldError)
	case required && v == "":
		return "", Fail("Completá " + label + ".")
	case utf8.RuneCountInString(v) > max:
		return "", Fail(label + " admite hasta " + strconv.Itoa(max) + " caracteres.")
	case !cleanText(v, multiline[key]):
		return "", Fail(label + " tiene caracteres no válidos.")
	}
	return v, nil
}

// cleanText: UTF-8 válido y sin caracteres de control (salvo saltos de línea y tabulaciones
// en los textos largos).
func cleanText(v string, lines bool) bool {
	if !utf8.ValidString(v) {
		return false
	}
	return !strings.ContainsFunc(v, func(c rune) bool {
		if lines && (c == '\n' || c == '\r' || c == '\t') {
			return false
		}
		return unicode.IsControl(c) || c == ' ' || c == ' '
	})
}

// FormInt lee un entero dentro de [min,max].
func FormInt(r *http.Request, key string, min, max int64) (int64, error) {
	return parseField(key, r.PostForm.Get(key), min, max, false)
}

// amountPattern: guaraníes sin signo ni decimales, con o sin separador de miles ("4000" o "4.000").
var amountPattern = regexp.MustCompile(`^(?:[0-9]+|[0-9]{1,3}(?:\.[0-9]{3})+)$`)

// FormAmount lee un importe en guaraníes que puede traer separador de miles ("4.000").
func FormAmount(r *http.Request, key string, min, max int64) (int64, error) {
	return parseField(key, r.PostForm.Get(key), min, max, true)
}

// ParseInt convierte v en entero dentro de [min,max] (identificadores y datos ocultos).
func ParseInt(v string, min, max int64) (int64, error) {
	return parseField("", v, min, max, false)
}

// ParseQuantity convierte la cantidad de un artículo, con el mensaje del campo Cantidad.
func ParseQuantity(v string, max int64) (int64, error) {
	return parseField("quantity", v, 0, max, false)
}

var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

func parseField(key, v string, min, max int64, amount bool) (int64, error) {
	v = strings.TrimSpace(v)
	label, visible := fieldLabel(key)
	valid := digitsOnly.MatchString(v)
	if amount {
		valid = amountPattern.MatchString(v)
		v = strings.ReplaceAll(v, ".", "")
	}
	var n int64
	var err error
	if valid {
		n, err = strconv.ParseInt(v, 10, 64)
	}
	switch {
	case !visible && (!valid || err != nil || n < min || n > max):
		return 0, Fail(hiddenFieldError)
	case v == "":
		return 0, Fail("Completá " + label + ".")
	case !valid && strings.HasPrefix(v, "-"):
		return 0, Fail(label + " no puede ser negativo.")
	case !valid && amount:
		return 0, Fail(label + " debe ser un importe en guaraníes, sin decimales (por ejemplo, 15.000).")
	case !valid:
		return 0, Fail(label + " debe ser un número entero, sin decimales.")
	case err != nil || n > max:
		if amount {
			return 0, Fail(label + " no puede superar " + Money(max) + ".")
		}
		return 0, Fail(label + " no puede superar " + strconv.FormatInt(max, 10) + ".")
	case n < min && min == 1:
		return 0, Fail(label + " debe ser mayor que cero.")
	case n < min:
		return 0, Fail(label + " debe ser al menos " + strconv.FormatInt(min, 10) + ".")
	}
	return n, nil
}

// FormBool indica si un checkbox fue marcado.
func FormBool(r *http.Request, key string) bool {
	_, ok := r.PostForm[key]
	return ok
}

// PathID lee un identificador positivo de la ruta ({id}). Devuelve 404 si no es válido.
func PathID(r *http.Request, name string) (int64, error) {
	v := r.PathValue(name)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 1 || !digitsOnly.MatchString(v) {
		return 0, notFound("No se encontró esa pantalla.")
	}
	return n, nil
}

// QueryText lee un parámetro GET recortado (máximo 300 bytes).
func QueryText(r *http.Request, key string) string {
	v := r.URL.Query().Get(key)
	if len(v) > 300 || !utf8.ValidString(v) {
		return ""
	}
	// Tabulaciones y otros caracteres de control cuentan como espacios.
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, v))
}

// QueryID lee un entero no negativo de la consulta; devuelve def si falta o es inválido.
func QueryID(r *http.Request, key string, def int64) int64 {
	v := r.URL.Query().Get(key)
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 || !digitsOnly.MatchString(v) {
		return def
	}
	return n
}
