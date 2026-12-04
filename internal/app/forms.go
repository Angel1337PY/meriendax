package app

import (
	"net/http"
	"strconv"
	"strings"
)

// FormText lee un campo de texto recortado. Falla si es obligatorio y está vacío o si supera max bytes.
func FormText(r *http.Request, key string, max int, required bool) (string, error) {
	values, ok := r.PostForm[key]
	if ok && len(values) != 1 {
		return "", Fail("Dato inválido.")
	}
	v := strings.TrimSpace(r.PostForm.Get(key))
	if (required && v == "") || len(v) > max {
		return "", Fail("Revisá el campo " + key + ".")
	}
	return v, nil
}

// FormInt lee un entero dentro de [min,max].
func FormInt(r *http.Request, key string, min, max int64) (int64, error) {
	return ParseInt(r.PostForm.Get(key), min, max)
}

// FormAmount lee un importe en guaraníes que puede traer separador de miles ("4.000").
func FormAmount(r *http.Request, key string, min, max int64) (int64, error) {
	return ParseInt(strings.NewReplacer(".", "", " ", "").Replace(r.PostForm.Get(key)), min, max)
}

// ParseInt convierte v en entero dentro de [min,max].
func ParseInt(v string, min, max int64) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < min || n > max {
		return 0, Fail("Importe, cantidad o identificador inválido.")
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
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n < 1 {
		return 0, notFound("No se encontró esa pantalla.")
	}
	return n, nil
}

// QueryText lee un parámetro GET recortado (máximo 300 bytes).
func QueryText(r *http.Request, key string) string {
	v := r.URL.Query().Get(key)
	if len(v) > 300 {
		return ""
	}
	return strings.TrimSpace(v)
}

// QueryID lee un entero no negativo de la consulta; devuelve def si falta o es inválido.
func QueryID(r *http.Request, key string, def int64) int64 {
	n, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	if err != nil || n < 0 {
		return def
	}
	return n
}
