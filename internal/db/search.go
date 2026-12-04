package db

import (
	"strings"
	"unicode"
)

var accentReplacer = strings.NewReplacer(
	"Á", "a", "À", "a", "Ä", "a", "Â", "a", "á", "a", "à", "a", "ä", "a", "â", "a",
	"É", "e", "È", "e", "Ë", "e", "Ê", "e", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"Í", "i", "Ì", "i", "Ï", "i", "Î", "i", "í", "i", "ì", "i", "ï", "i", "î", "i",
	"Ó", "o", "Ò", "o", "Ö", "o", "Ô", "o", "ó", "o", "ò", "o", "ö", "o", "ô", "o",
	"Ú", "u", "Ù", "u", "Ü", "u", "Û", "u", "ú", "u", "ù", "u", "ü", "u", "û", "u",
	"Ñ", "n", "ñ", "n", "Ç", "c", "ç", "c", "Ã", "a", "ã", "a", "Õ", "o", "õ", "o",
)

// SearchKey normaliza un texto para buscar: sin espacios, sin acentos y en minúsculas ASCII.
func SearchKey(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.Z, r) {
			return -1
		}
		return r
	}, value)
	value = accentReplacer.Replace(value)
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, value)
}

// SortKey ordena textos en español: sin acentos y en minúsculas ("Açaí" antes que "Alfajor").
func SortKey(value string) string { return strings.ToLower(accentReplacer.Replace(value)) }

// SearchContains indica si value contiene los fragmentos de query en orden.
// "%" separa fragmentos; las comparaciones ignoran mayúsculas, acentos y espacios.
func SearchContains(value, query string) bool {
	value = strings.ToLower(SearchKey(value))
	for _, part := range strings.Split(strings.ToLower(SearchKey(query)), "%") {
		if part == "" {
			continue
		}
		i := strings.Index(value, part)
		if i < 0 {
			return false
		}
		value = value[i+len(part):]
	}
	return true
}
