//go:build ignore

// Uso: go run web/iconsrc/generate.go web/static/icons
// Genera los íconos PWA de MeriendaX: talón de comanda blanco sobre azul tinta.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

var (
	ink    = color.RGBA{0x1e, 0x2a, 0x4a, 0xff}
	white  = color.RGBA{0xff, 0xff, 0xff, 0xff}
	carbon = color.RGBA{0xc8, 0x10, 0x2e, 0xff}
	ballpt = color.RGBA{0x33, 0x46, 0xc2, 0xff}
	rule   = color.RGBA{0x1e, 0x2a, 0x4a, 0xff}
)

// draw pinta el ícono en size px. pad es el margen relativo del talón (más grande en "maskable").
func draw(size int, pad float64, rounded bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	radius := s * 0.22
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+.5, float64(y)+.5
			if rounded && !inRounded(fx, fy, 0, 0, s, s, radius) {
				continue
			}
			img.Set(x, y, ink)
		}
	}
	// Talón: proporción 4:5, centrado.
	h := s * (1 - 2*pad)
	w := h * 0.78
	x0, y0 := (s-w)/2, (s-h)/2
	teeth := 7.0
	tw := w / teeth
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+.5, float64(y)+.5
			if fx < x0 || fx > x0+w || fy < y0 || fy > y0+h {
				continue
			}
			// Borde superior troquelado: semicírculos recortados.
			cx := x0 + (math.Floor((fx-x0)/tw)+.5)*tw
			if math.Hypot(fx-cx, fy-y0) < tw*0.38 {
				continue
			}
			if !inRounded(fx, fy, x0, y0-tw, w, h+tw, w*0.06) {
				continue
			}
			img.Set(x, y, white)
		}
	}
	rect := func(rx, ry, rw, rh float64, c color.RGBA) {
		for y := int(ry); y < int(ry+rh); y++ {
			for x := int(rx); x < int(rx+rw); x++ {
				img.Set(x, y, c)
			}
		}
	}
	// Número rojo arriba a la derecha.
	rect(x0+w*0.56, y0+h*0.12, w*0.30, h*0.09, carbon)
	// Líneas de bolígrafo.
	lh := h * 0.055
	rect(x0+w*0.14, y0+h*0.33, w*0.72, lh, ballpt)
	rect(x0+w*0.14, y0+h*0.48, w*0.56, lh, ballpt)
	rect(x0+w*0.14, y0+h*0.63, w*0.72, lh, ballpt)
	// Línea de total punteada.
	dash := w * 0.07
	for i := 0.0; x0+w*0.14+i*dash*2 < x0+w*0.86; i++ {
		rect(x0+w*0.14+i*dash*2, y0+h*0.80, dash, h*0.025, rule)
	}
	return img
}

func inRounded(x, y, rx, ry, w, h, r float64) bool {
	if x < rx || y < ry || x > rx+w || y > ry+h {
		return false
	}
	cx := math.Min(math.Max(x, rx+r), rx+w-r)
	cy := math.Min(math.Max(y, ry+r), ry+h-r)
	return math.Hypot(x-cx, y-cy) <= r
}

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func main() {
	out := os.Args[1]
	save(out+"/icon-192.png", draw(192, 0.17, false))
	save(out+"/icon-512.png", draw(512, 0.17, false))
	save(out+"/maskable-512.png", draw(512, 0.24, false))
	save(out+"/apple-touch-icon.png", draw(180, 0.17, false))
	save(out+"/favicon-32.png", draw(32, 0.12, true))
}
