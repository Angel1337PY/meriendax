# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Personas del equipo** (sin registro ni contraseña): eligen su nombre de la lista del equipo y el dispositivo las recuerda. Eligen su merienda en la recepción abierta, cambian su pedido mientras está abierta y ven sus saldos pendientes. Usan la app tanto desde la PC del trabajo como desde el celular, también instalada como PWA.
- **Administradores** (únicas cuentas con contraseña): organizan las recepciones (eligen el local, cierran o cancelan), cargan pedidos para otras personas, controlan la entrega del local, registran los pagos y mantienen el catálogo (locales, artículos, fotos) y la lista del equipo.
- Pedidos de invitados anteriores (importados de la versión PHP) solo se revisan o vinculan; ya no se crean.

## Product Purpose

Coordinar la merienda compartida de un equipo: una sola recepción abierta a la vez, cada persona elige sus artículos del local, el organizador entrega al local un resumen claro y lleva las cuentas de quién pagó y quién debe. Éxito: pedir toma segundos y las cuentas quedan claras sin planillas.

## Operating Context

- Uso en red local (servidor propio en Docker). Moneda guaraníes (G.), zona horaria America/Asuncion, interfaz en español rioplatense/paraguayo con voseo.
- Ciclo: organizar recepción → pedidos del equipo → cerrar → control de entrega con el local → cobranzas (pagos también después del cierre).
- El organizador entrega al local un PDF A5 (Artículo / Cantidad / Total).

## Capabilities and Constraints

- Stack: Go + html/template + htmx (mejora progresiva: todo funciona sin JS) + SQLite + Tailwind CSS v4. Plantillas en `web/templates`, estilos en `web/tailwind.css`.
- CSP estricta: sin scripts ni estilos en línea.
- Precios y nombres históricos en los pedidos; un pedido activo por persona y ronda.
- Textos: no agregar leyendas informativas ni explicaciones de uso evidente (AGENTS.md); mantener etiquetas de acciones y mensajes de validación o error. Excepción pedida por el usuario: un tutorial breve en la primera visita.
- PWA instalable (manifiesto, service worker, pantalla sin conexión); requiere HTTPS o localhost para instalarse.

## Brand Commitments

- Nombre: MeriendaX. Voz cercana y breve, con voseo ("Elegí", "Sumate", "Revisá").
- El aspecto visual anterior (verde, logo "m.", lema, emojis) no es vinculante: se acordó un rediseño completo conservando nombre, textos, funciones y flujos.

## Evidence on Hand

- Catálogo real de ejemplo (Coco Loli: açaí, sundaes, dulces) en `internal/db/migrations/0001_init.sql`. Las fotos de artículos las cargan los administradores; no hay imágenes de marca, logos ni fotografía propia en el repo.

## Product Principles

1. Lo más simple posible: nadie se registra para pedir; tocar tu nombre alcanza. La acción principal del día (elegir mi merienda) siempre a un toque.
2. Cuentas claras: totales, pagado y saldo legibles de un vistazo, sin ambigüedad de signo.
3. El organizador opera, no decora: listas densas, escaneables y confiables.
4. Funciona igual en PC y celular.

## Accessibility & Inclusion

Sin estándar exigido; buenas prácticas (contraste suficiente, foco visible, uso con teclado).
