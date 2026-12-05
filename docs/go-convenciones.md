# Convenciones del código Go

Producto: [PRODUCT.md](../PRODUCT.md).

## Reglas

- **Textos de interfaz**: breves y con voseo. No agregar leyendas informativas ni explicaciones nuevas (`AGENTS.md`). Sí mensajes de validación y error.
- **Errores visibles**: `Fail("mensaje")` en una acción POST guarda el mensaje y vuelve a la pantalla de origen (Referer). `FailTo(ruta, msg)` vuelve a una ruta concreta. En GET, `notFound(msg)` / `forbidden(msg)` / `&HTTPError{Status, Message}` muestran la pantalla de mensaje.
- **Acciones correctas**: `return s.saved(w, r, destino)` → "Cambios guardados." y 303.
- **Transacciones**: toda acción que modifica datos va en `db.WithTx(ctx, s.DB, func(tx *sqlx.Tx) error {...})` (BEGIN IMMEDIATE). Validar dentro de la transacción lo que depende del estado (ronda abierta, permisos).
- **SQL**: directo, con parámetros `?`. Scans con `sqlx` y etiquetas `db:"..."`. Tipos compartidos en `internal/app/models.go`.
- **Formularios**: `FormText(r, campo, max, obligatorio)`, `FormInt(r, campo, min, max)`, `FormAmount` (importes con separador de miles), `FormBool`, `PathID(r, "id")`, `QueryText`, `QueryID`. CSRF y límite de cuerpo ya los aplica el middleware.
- **Permisos**: `s.RequireUser(h)`, `s.RequireAdmin(msg, h)`, `CanEditTeamOrders`, `CanRecordPayment`, `s.LoadOrderContext(r)` (lee `{id}` de la ruta).
- **No ejecutar `go mod tidy` ni agregar dependencias.** Ya están `sqlx`, `modernc.org/sqlite`, `x/crypto`, `x/image`.

## Plantillas (`web/templates`)

- `layout.html` + todos los `partials/*.html` + **una** página `pages/<nombre>.html` que define `{{define "content"}}`.
- `s.Render(w, r, "<página>", "<título>", "<pantalla>", data)`. La raíz de la plantilla es `*View` (`.User`, `.CSRF`, `.Screen`, `.Data`).
- Pantalla (`screen`) marca la navegación: `home`, `history`, `collections`, `maintenance`, `users`, `system`, `login`, `guest`; dentro de una recepción: `order`, `summary`, `edit`, `add-person`, `delivery`.
- Formularios POST: `<form method="post" action="/ruta">{{template "csrf" $}}…</form>` (`$` = View).
- Parciales disponibles (`partials/common.html`, `partials/orders.html`):
  - `csrf` (View), `pagination` (Pager), `search` (Search), `photo-thumb` (Product/PickerProduct),
  - `payment-form` (dict `View`, `Order`, `Hidden`), `order-heading` y `order-tabs` (View cuyo `.Data` incrusta `*OrderContext`),
  - `article-picker` (*EditorData: todos los artículos agrupados por categoría, sin paginar), `order-danger` (View; Cancelar recepción al pie de Pedidos del equipo), `pending` (dict `View`, `P` *PendingData).
- Los nombres de `define` son globales entre parciales: prefijar los nuevos con el dominio (`catalog-…`, `rounds-…`). Cada dominio usa su propio archivo `partials/<dominio>.html`.
- Funciones: `money`, `amount` (número con separador, sin «G.»), `datetime`, `now`, `add`, `sub`, `mul`, `int`, `deref`, `dict`, `abs`, `plural`, `json`.
- Orden alfabético en español: `ORDER BY sort_key(columna)` (sin acentos ni mayúsculas).
- Clases CSS: semánticas, definidas en `web/tailwind.css` (mundo visual «Comanda»). Para recompilar: `tools/tailwindcss -i web/tailwind.css -o web/static/app.css --minify`.
- htmx (2.0.x), según su documentación:
  - `hx-boost` en `<body>`: los enlaces que abren otra pantalla reemplazan el `<body>` y suben al principio (es lo esperable).
  - Acciones que quedan en la misma pantalla (paginación, cobrar, cancelar, entrega, Equipo): `hx-target="#main" hx-select="#main" hx-swap="outerHTML show:none"` en el formulario o en el `<nav>` de paginación, para no saltar al principio. No ponerlo en contenedores que también tienen enlaces a otras pantallas.
  - Búsquedas en vivo: el formulario actualiza solo `#results` (`hx-target="#results" hx-select="#results"`), nunca el campo de búsqueda, y usa `hx-sync="this:replace"` para que gane la última búsqueda. Toda pantalla con buscador envuelve su lista y su paginación en `<div id="results">`.
  - El servidor devuelve siempre la página completa y htmx elige la parte con `hx-select`; por eso no se usa el encabezado `HX-Request` ni hace falta `Vary`.
  - Configuración en `<meta name="htmx-config">` (compatible con la CSP): `allowEval:false`, `allowScriptTags:false`, `selfRequestsOnly:true`, `historyCacheSize:0`, `refreshOnHistoryMiss:true`, `historyRestoreAsHxRequest:false`, `includeIndicatorStyles:false`. No usar `hx-on`, filtros de eventos (`keyup[...]`) ni `js:` en `hx-vals`: requieren eval.
  - Doble envío: `hx-disabled-elt` en `<body>` deshabilita el botón del formulario mientras la petición está en curso.

## Glosario de la interfaz

Usar siempre estas palabras, en singular o plural según la cantidad:

- **Recepción**: la ronda de pedidos a un local. Se muestra como "Recepción 012" (tres dígitos). Estados: Abierta, Cerrada, Cancelada.
- **Organiza**: la persona que abre y recibe la recepción.
- **Pedido**: lo que pide una persona en una recepción; en pantalla es una comanda con su número "N.º 008".
- **Artículo**: cada producto del catálogo de un local; las variantes de tamaño se escriben "Sabor - Tamaño".
- **Catálogo**: locales y artículos. **Equipo**: las personas que eligen su nombre. **Historial**: recepciones anteriores.
- **Entrega**: lo recibido del local, artículo por artículo.
- Cifras: **Total**, **Pagado**, **Saldo** (lo que falta cobrar), **A cobrar** (suma de saldos), **A devolver** (pagos de más o de pedidos cancelados). Acciones: **Cobrar**, **Registrar pago**, **Corregir lo cobrado**.
- Pedidos sin nombre del sistema anterior: "¿De quién es este pedido?", con "Es de X" y "No es de nadie del equipo".

## Rutas

| Dominio (archivo) | Método y ruta | Pantalla / acción |
| --- | --- | --- |
| base (`auth.go`) | `GET /ingresar`, `POST /ingresar`, `POST /salir` (`GET /` sin sesión redirige a `/ingresar`) | ingreso con nombre y contraseña |
| cuenta (`people.go`) | `GET /cuenta/contrasena`, `POST /cuenta/contrasena` | password (contraseña y huellas) |
| datos (`data.go`) | `GET /ajustes/datos`, `POST /ajustes/datos/exportar` (descarga la base sin sesiones), `POST /ajustes/datos/importar` (multipart leído en partes por el manejador, que revisa el token; el middleware no lo procesa) | data (solo administradores) |
| muñecos (`munecos.go`) | `GET /equipo/munecos` (JSON: cuenta actual y pedidos del mes de cada persona, en recepciones no canceladas) | franja de muñecos (`web/static/munecos.js`) |
| huellas (`passkeys.go`) | `POST /ingresar/huella/opciones`, `POST /ingresar/huella`, `POST /cuenta/huellas/opciones`, `POST /cuenta/huellas` (JSON, CSRF en `X-CSRF-Token`, responden `{"redirect"}`), `POST /cuenta/huellas/{id}/quitar` | ingreso y registro con llaves de acceso |
| PWA (`pwa.go`) | `GET /manifest.webmanifest`, `GET /sw.js`, `GET /offline` | instalación y pantalla sin conexión |
| base (`users.go`) | `GET /usuarios` (Equipo), `POST /usuarios` (agregar persona), `POST /usuarios/{id}/nombre|rol|contrasena|restablecer|eliminar` | users… |
| base (`photos.go`) | `GET /fotos/{id}` | foto de un artículo |
| recepciones (`rounds.go`) | `GET /` con sesión (`homeUser`) | home |
| | `GET /historial` | history |
| | `GET /recepciones/nueva`, `POST /recepciones` (solo administradores) | organize, start |
| | `GET /recepciones/{id}` | order |
| | `POST /recepciones/{id}/cerrar`, `POST /recepciones/{id}/cancelar` | close, cancel |
| | `GET /recepciones/{id}/personas/{uid}`, `POST /recepciones/{id}/personas/{uid}` | edit, save_order |
| | `GET /recepciones/{id}/agregar` | add-person |
| | `POST /recepciones/{id}/pedidos/{oid}/cancelar` | cancel_order |
| | `POST /recepciones/{id}/pedidos/{oid}/pago` | payment (`return_to=collections` vuelve a `/cobranzas` o a `/recepciones/{id}/cobranzas`) |
| | `GET|POST /recepciones/{id}/invitados/{oid}` | guest-edit, save_guest_staff |
| | `GET|POST /recepciones/{id}/invitados/{oid}/revisar` | guest-review, review_guest |
| operaciones (`operations.go`) | `GET /recepciones/{id}/resumen` | summary |
| | `GET /recepciones/{id}/reporte.pdf` | summary-report (Typst) |
| | `GET /recepciones/{id}/entrega`, `POST /recepciones/{id}/entrega` | delivery, receive_delivery |
| | `GET /cobranzas` (`?status=pending|all`), `GET /recepciones/{id}/cobranzas` (con cabecera y pestañas) | collections, round-collections |
| | `GET /pendientes` | pending |
| catálogo (`catalog.go`) | `GET /catalogo` (`?venue=`) | maintenance |
| | `POST /catalogo/locales` | venue |
| | `GET /catalogo/articulos/nuevo?venue=`, `GET /catalogo/articulos/{id}` | product |
| | `POST /catalogo/articulos`, `POST /catalogo/articulos/{id}/eliminar` | product, delete_product |
| catálogo en CSV (`catalog_csv.go`) | `GET /catalogo/articulos.csv` (`?venue=`), `POST /catalogo/articulos/importar` | planilla del local (`;`, UTF-8 con BOM); importa por nombre, todo o nada |
| avisos (`notify.go`) | `POST /avisos` (JSON de `PushSubscription`), `POST /avisos/quitar` (`{"endpoint"}`); CSRF en `X-CSRF-Token`; `GET`/`POST /ajustes/avisos` (tipos de aviso) | `notices` |

## Pruebas

- `internal/app/helpers_test.go`: `newTestApp(t)`, `a.login(nombre, admin)`, `c.get`, `c.post`, `c.follow`, `itoa`.
- Cada dominio tiene su `<dominio>_test.go`.
- `go vet ./... && go test ./...`.

## Identidad

- Todas las cuentas ingresan con nombre y contraseña (sesión `meriendax_sid`): 12 h sin uso para administradores, 30 días para personas.
- Contraseña inicial: `app.DefaultPassword(nombre)` (nombre + `123`), con `must_change_password=1`; mientras tanto `withUser` solo deja usar `/cuenta/contrasena`, `/salir` y `/avisos` (`mustChangeAllowed`).
- Las personas se crean desde Equipo o con `meriendax create-users` (`{"users":["Ana","Beto"]}` por stdin). Al arrancar, las cuentas sin contraseña (`app.NoPassword`) reciben la inicial (`AssignDefaultPasswords`).
- Huellas: llaves de acceso WebAuthn verificadas en `internal/webauthn` (solo biblioteca estándar; ES256 y RS256, atestación "none", verificación del usuario obligatoria). Tabla `passkeys`; el desafío vive en la sesión y sirve una vez. Se pueden agregar durante el primer ingreso; restablecer o reiniciar la contraseña de otra cuenta las borra. Pruebas con `internal/webauthn/webauthntest`.
- Permisos de persona: edita solo su pedido; ve pedidos, montos y cobranzas (sin acciones de pago: `opsCollectionsData.Payable`). Registra pagos quien organiza la recepción o un administrador.
