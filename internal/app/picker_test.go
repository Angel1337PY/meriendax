package app

import "testing"

func TestShortDescription(t *testing.T) {
	cases := map[[3]string]string{
		{"Açaí de Frutas - 300 ml", "Açaí · Frutas · vaso de 300 ml", "Açaí"}:                   "vaso de 300 ml",
		{"Pastafrola", "Dulces · Precio por unidad del menú", "Dulces"}:                         "",
		{"Helado de Oreo", "Helados · Con Oreo · Tamaño no especificado en el menú", "Helados"}: "Con Oreo",
		{"Empanada de jamón", "EMPA JAMON en el Excel", ""}:                                     "EMPA JAMON en el Excel",
	}
	for in, want := range cases {
		p := PickerProduct{Product: Product{Description: in[1], Category: in[2]}, DisplayName: in[0]}
		if got := p.ShortDescription(); got != want {
			t.Errorf("%v: %q, quería %q", in, got, want)
		}
	}
}
