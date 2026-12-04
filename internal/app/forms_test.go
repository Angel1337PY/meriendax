package app

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestFormValidation(t *testing.T) {
	msg := func(err error) string {
		var ue *UserError
		if errors.As(err, &ue) {
			return ue.Message
		}
		return ""
	}
	amounts := map[string]string{
		"15000":                "",
		"15.000":               "",
		" 1.000.000 ":          "",
		"0":                    "",
		"-5":                   "no puede ser negativo",
		"-5.000":               "no puede ser negativo",
		"4,5":                  "sin decimales",
		"4.5":                  "sin decimales",
		"15.00":                "sin decimales",
		"1..000":               "sin decimales",
		"+5":                   "sin decimales",
		"1e3":                  "sin decimales",
		"١٢":                   "sin decimales", // dígitos arábigos
		"1000001":              "no puede superar G. 1.000.000",
		"99999999999999999999": "no puede superar",
		"":                     "Completá",
	}
	for in, want := range amounts {
		r := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"unit_price": {in}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ParseForm()
		_, err := FormAmount(r, "unit_price", 0, 1000000)
		if got := msg(err); want == "" && err != nil || want != "" && !strings.Contains(got, want) {
			t.Errorf("importe %q: %q, quiero %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"3": "", "0": "", "-1": "no puede ser negativo", "1.5": "número entero", "1000": "no puede superar 999", "": "Completá"} {
		if _, err := ParseQuantity(in, 999); want == "" && err != nil || want != "" && !strings.Contains(msg(err), want) {
			t.Errorf("cantidad %q: %q, quiero %q", in, msg(err), want)
		}
	}
	// Identificadores ocultos: mensaje general, sin nombres internos.
	for _, in := range []string{"-1", "abc", "+3", "0"} {
		if _, err := ParseInt(in, 1, 100); msg(err) != hiddenFieldError {
			t.Errorf("identificador %q: %q", in, msg(err))
		}
	}
	texts := map[string]string{
		"Merienda":               "",
		"Línea uno\nLínea dos":   "",
		"con\x00nulo":            "caracteres no válidos",
		"con\x1bescape":          "caracteres no válidos",
		strings.Repeat("ñ", 500): "",
		strings.Repeat("ñ", 501): "admite hasta 500 caracteres",
	}
	for in, want := range texts {
		r := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"notes": {in}, "name": {in}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.ParseForm()
		if _, err := FormText(r, "notes", 500, false); want == "" && err != nil || want != "" && !strings.Contains(msg(err), want) {
			t.Errorf("texto %q: %q, quiero %q", in, msg(err), want)
		}
	}
	// Un nombre no admite saltos de línea.
	r := httptest.NewRequest("POST", "/", strings.NewReader("name=Ana%0ABeto"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.ParseForm()
	if _, err := FormText(r, "name", 80, true); !strings.Contains(msg(err), "caracteres no válidos") {
		t.Errorf("nombre con salto de línea: %q", msg(err))
	}
	if PasswordProblem("corta") == "" || PasswordProblem("ñandúñandú") != "" || PasswordProblem(strings.Repeat("ñ", 40)) == "" {
		t.Error("validación de contraseña")
	}
}
