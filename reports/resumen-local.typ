// Resumen para el local: artículos de los pedidos activos de una recepción.
// Los datos llegan en JSON (--input data=<archivo>); los textos se usan como datos, nunca como marcado.
#let data = json(sys.inputs.at("data", default: "data.json"))
#let rows = data.rows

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

#set document(title: "Resumen para el local")
#set text(font: "Libertinus Serif", size: 9pt, lang: "es")
#set page(
  paper: "a5",
  margin: (x: 14pt, top: 14pt, bottom: 28pt),
  footer-descent: 6pt,
  footer: context align(right, text(size: 7pt)[Página #counter(page).display()]),
)

#if rows.len() == 0 [
  Resumen para el local: no hay artículos activos en este pedido.
] else [
  #text(size: 10pt, weight: "bold", data.venue)
  #v(2pt, weak: true)
  #text(size: 8pt, data.heading)
  #v(8pt, weak: true)
  #table(
    columns: (1fr, 55pt, 85pt),
    stroke: 0.4pt + black,
    inset: (x: 4pt, y: 3pt),
    align: (col, _) => (left, center, right).at(col) + horizon,
    table.header(
      text(weight: "bold", "Artículo"),
      text(weight: "bold", "Cantidad"),
      text(weight: "bold", "Total (G.)"),
    ),
    ..rows.map(r => (
      text(r.name),
      text(miles(r.quantity)),
      text(miles(r.total)),
    )).flatten(),
    text(weight: "bold", "TOTAL"),
    text(weight: "bold", miles(rows.map(r => r.quantity).sum())),
    text(weight: "bold", miles(rows.map(r => r.total).sum())),
  )
]
