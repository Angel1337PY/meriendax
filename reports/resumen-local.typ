// Resumen para el local: el nombre del local y los artículos de los pedidos activos con su cantidad.
// Los datos llegan en JSON (--input data=<archivo>); los textos se usan como datos, nunca como marcado.
// Se dibuja como una comanda de la app (DESIGN.md, "El talonario de comandas"): hoja blanca con
// el borde superior troquelado, regla discontinua y líneas "2 × Artículo" con la cantidad en bolígrafo.
#let data = json(sys.inputs.at("data", default: "data.json"))
#let rows = data.rows

#let ink = rgb("#1e2a4a")
#let ink-muted = rgb("#5c6378")
#let paper = rgb("#f2eee4")
#let rule = rgb("#ddd6c6")
#let rule-strong = rgb("#c9c1ae")
#let ballpoint = rgb("#3346c2")

// Entero con separador de miles: 37632 -> 37.632
#let miles(n) = {
  let digits = str(calc.abs(n))
  let size = digits.len()
  let out = ""
  for (i, c) in digits.clusters().enumerate() {
    if i > 0 and calc.rem(size - i, 3) == 0 { out += "." }
    out += c
  }
  if n < 0 { "-" + out } else { out }
}

#let ticket-width = 300pt

// Borde superior troquelado, como en la app: una regla con semicírculos recortados en la hoja
// (del color del papel) cada 7pt. Se dibuja encima de la hoja, recortado a su interior.
#let troquel(width) = {
  let step = 7pt
  let r = 2.6pt
  let n = calc.floor(width / step)
  let start = (width - (n - 1) * step) / 2
  box(width: width, height: r, clip: true, {
    place(line(length: width, stroke: 0.8pt + rule))
    for i in range(n) {
      place(dx: start + i * step - r, dy: -r, circle(radius: r, fill: paper, stroke: 0.8pt + rule))
    }
  })
}

#set document(title: "Resumen para " + data.venue)
#set text(font: "Archivo", size: 10.5pt, fill: ink, lang: "es", number-type: "lining", number-width: "tabular")
#set page(
  paper: "a5",
  fill: paper,
  margin: (x: (148mm - ticket-width) / 2, top: 34pt, bottom: 40pt),
  footer-descent: 12pt,
  footer: context {
    let total = counter(page).final().first()
    if total > 1 {
      align(center, text(font: "Barlow", stretch: 75%, weight: 700, size: 10pt, fill: ink-muted)[#counter(page).display() / #total])
    }
  },
)

// Líneas "2 × Artículo": la cantidad en bolígrafo, alineada a la derecha en su columna.
#let line-items(rows) = grid(
  columns: (auto, 1fr),
  column-gutter: 7pt,
  row-gutter: 7.5pt,
  align: (right + top, left + top),
  ..rows.map(r => (text(weight: 700, fill: ballpoint)[#miles(r.quantity) ×], text(r.name))).flatten(),
)

#block(width: ticket-width, spacing: 0pt, {
  // Hoja con bordes laterales e inferior en regla y esquinas de abajo redondeadas; el troquel va encima.
  block(
    width: 100%,
    breakable: true,
    fill: white,
    stroke: (left: 0.8pt + rule, right: 0.8pt + rule, bottom: 0.8pt + rule),
    radius: (bottom: 6pt),
    inset: (x: 18pt, top: 24pt, bottom: 18pt),
    {
      // El troquel se dibuja dentro de la hoja (encima de su fondo), pegado al borde superior.
      place(top + left, dx: -18pt, dy: -24pt, troquel(ticket-width))
      text(size: 17pt, weight: 700, data.venue)
      v(10pt, weak: true)
      line(length: 100%, stroke: (paint: rule-strong, thickness: 0.8pt, dash: (4pt, 2.5pt)))
      v(9pt, weak: true)
      if rows.len() == 0 {
        text(fill: ink-muted)[No hay artículos en los pedidos activos.]
      } else {
        line-items(rows)
      }
    },
  )
})
