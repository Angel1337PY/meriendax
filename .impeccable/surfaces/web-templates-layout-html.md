---
version: 1
slug: "web-templates-layout-html"
primary_target: "web/templates/layout.html"
related_targets: ["web/templates","web/tailwind.css"]
---

# Interfaz de MeriendaX (todas las pantallas)

Modo: Operate. Público: equipo de oficina (PC y celular), organizador que recepciona y cobra, administradores, invitados sin cuenta. Tarea principal: elegir mi merienda en la recepción abierta; secundarias: control de entrega, cobranzas, catálogo, usuarios.

## Direction contract

THESIS: Cada pedido es una comanda numerada y la recepción es el talonario. Rechaza el panel SaaS genérico de tarjetas iguales y métricas grandes: las cuentas se leen como en una libreta de comandas de copetín, con sellos de estado.

OWN-WORLD: Barra lateral azul tinta (#1E2A4A) con navegación; fondo papel de comanda (#F2EEE4) y hojas blancas con borde superior troquelado; rojo carbónico (#C8102E) para la acción principal y el sello PENDIENTE; verde sello (#2E7D4F) para PAGADO; azul bolígrafo (#3346C2) para cantidades y montos escritos; numeración N.º 001 en Barlow Condensed; interfaz en Archivo con cifras tabulares.

STORY: La persona ve de inmediato si hay recepción abierta y la elige en un toque; ve sus saldos pendientes. El organizador ve el talonario: quién pidió qué, cuánto pagó, y sella pagos; el local recibe el resumen.

FIRST VIEWPORT: Inicio: barra lateral (Inicio, Historial de pedidos, Cobranzas, Catálogo, Usuarios, Sistema; nombre y Salir abajo). Cabecera de la recepción activa (local, N.º, organiza, observación) con "Elegir mi merienda" en rojo arriba a la derecha; debajo, Mis pedidos pendientes como comandas selladas. Detalle del pedido: tira de totales (Total, Cobrado, Saldo, Personas) y el talonario en grilla de comandas numeradas, cada una con líneas, total y sello. Celular: barra superior con menú desplegable y la acción principal ocupando el primer bloque.

FORM: Comanda, IMPECCABLE'S PICK (candidato 1 de 7 de la lista propia), seed: seed:a02ddb9c6415d44f. Firma: el sello de estado (PAGADO, PENDIENTE, PARCIAL, CANCELADO, A DEVOLVER) estampado y numeración de comanda; navegación, tablas y controles estándar.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
