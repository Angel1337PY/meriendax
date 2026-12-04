// Resumen para el local: el nombre del local y los artículos de los pedidos activos con su cantidad.
// Los datos llegan en JSON (--input data=<archivo>); los textos se usan como datos, nunca como marcado.
// Estética de la app (DESIGN.md, "El talonario de comandas"): Archivo para el texto,
// Barlow Condensed para las cifras, tinta azul sobre hoja blanca y borde superior troquelado.
#let data = json(sys.inputs.at("data", default: "data.json"))
#let rows = data.rows

#let ink = rgb("#1e2a4a")
#let ink-muted = rgb("#5c6378")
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

#let numeral(body, size: 13pt, fill: ink) = text(font: "Barlow", stretch: 75%, weight: 700, size: size, fill: fill, number-type: "lining", number-width: "tabular", body)
#let label(body) = text(size: 7pt, weight: 600, tracking: 0.06em, fill: ink-muted, upper(body))

// Borde troquelado: una fila de perforaciones como la hoja recién arrancada del talonario.
#let troquel = layout(size => {
  let step = 7pt
  let n = calc.floor(size.width / step)
  box(width: size.width, height: 4pt, {
    for i in range(n) {
      place(dx: i * step + (size.width - n * step + step) / 2 - 1.5pt, dy: 0.5pt, circle(radius: 1.5pt, fill: rule-strong))
    }
  })
})

#set document(title: "Resumen para " + data.venue)
#set text(font: "Archivo", size: 10pt, fill: ink, lang: "es")
#set page(
  paper: "a5",
  margin: (x: 28pt, top: 30pt, bottom: 36pt),
  footer-descent: 10pt,
  footer: context {
    let total = counter(page).final().first()
    if total > 1 { align(right, numeral(size: 9pt, fill: ink-muted)[#counter(page).display() / #total]) }
  },
)

#troquel
#v(14pt)
#text(size: 20pt, weight: 700, data.venue)
#v(10pt)

#if rows.len() == 0 [
  #text(fill: ink-muted)[No hay artículos en los pedidos activos.]
] else [
  #table(
    columns: (1fr, auto),
    stroke: (x, y) => (
      bottom: if y == 0 { 2pt + ink } else { (paint: rule-strong, thickness: 0.6pt, dash: (3pt, 2pt)) },
    ),
    inset: (x, _) => (left: if x == 1 { 16pt } else { 0pt }, right: 0pt, y: 6pt),
    align: (col, _) => (left, right).at(col) + horizon,
    table.header(label[Artículo], label[Cantidad]),
    ..rows.map(r => (
      text(r.name),
      numeral(fill: ballpoint, miles(r.quantity)),
    )).flatten(),
  )
]
