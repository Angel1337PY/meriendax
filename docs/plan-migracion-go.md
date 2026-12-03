# Plan de migración: PHP → Go + htmx + SQLite + Tailwind CSS

## Decisiones

| Tema | Decisión |
| --- | --- |
| Alcance | Proyecto nuevo en Go. El código PHP actual es solo la referencia funcional: pantallas, reglas, validaciones, textos y casos de prueba. No convive con PHP ni comparte su despliegue. |
| Despliegue | Docker. El contenedor Go atiende HTTP directamente, sin Nginx. |
| Reportes | Typst incluido en la imagen, en lugar de JasperReports. |
| Datos | Esquema propio con migraciones versionadas. Un subcomando importa la base SQLite actual. |

## Stack

- **Go** (≥ 1.24): `net/http` de la biblioteca estándar, con rutas `GET /pedidos/{id}`, y `html/template`. Sin framework ni ORM.
- **SQLite** con `modernc.org/sqlite` (Go puro, sin cgo). Las funciones de búsqueda sin acentos ni espacios (`search_key`, `search_contains` de `app/pagination.php`) se registran como funciones SQL.
- **Contraseñas**: `golang.org/x/crypto/bcrypt`. Acepta los hashes `$2y$` de PHP, así que las cuentas importadas mantienen su contraseña.
- **htmx**, incluido en el binario, como mejora progresiva: los formularios funcionan también sin JavaScript. Reemplaza `assets/app.js`.
- **Tailwind CSS v4** con el CLI standalone (sin Node).
- **Typst** como proceso externo para el PDF del local.
- **Docker** con un `Dockerfile` multietapa y `compose.yaml`.

## Estructura

```
cmd/meriendax/          main y subcomandos
internal/db/            conexión, pragmas, funciones SQL, migraciones (migrations/*.sql embebidas)
internal/auth/          sesiones, CSRF, login, límite de intentos, aprobación de cuentas
internal/app/           handlers por dominio: catalog, rounds, orders, guests, delivery, payments, users
internal/billing/       totales y saldos
internal/reports/       PDF con Typst, caché y límite de concurrencia
internal/importer/      importación de la base PHP
web/templates/          layout, pantallas y parciales
web/static/             htmx.min.js, app.css generado
web/tailwind.css
reports/resumen-local.typ
Dockerfile
compose.yaml
.dockerignore
```

## Referencia funcional (proyecto PHP)

| Tema | Dónde mirar |
| --- | --- |
| Pantallas y títulos | `app/routes.php`, `app/controllers/*`, `app/views/*` |
| Acciones y validaciones | `app/actions.php`, `app/actions/*` |
| Esquema final | `database.sql` + migraciones en `app/updates.php`, `operations.php`, `repeat-orders.php`, `client-info.php`, `security.php`, `guest-schema.php` |
| Cálculos | `app/billing.php`, `app/summary-data.php`, `app/operations.php` (`delivery_summary`) |
| Invitados | `app/guests.php`, `app/actions/guests.php` |
| Seguridad | `app/bootstrap.php`, `app/security.php`, `app/client-info.php` |
| Reglas de negocio | `README.md` |
| Casos de prueba | `tests/*.php`, que se portan a pruebas Go |

Al portar, no se copia el error de sintaxis de `app/controllers/order.php:3`. Los textos de interfaz se mantienen (ver `AGENTS.md`: no agregar leyendas nuevas).

## Rutas

Rutas limpias en lugar de `?page=`:

| PHP | Go |
| --- | --- |
| `?page=login` | `GET/POST /ingresar`, `POST /registro`, `POST /salir` |
| `home`, `organize`, `history` | `/`, `/recepciones/nueva`, `/historial` |
| `?round=N`, `edit`, `add-person`, `delivery` | `/recepciones/{id}`, `/recepciones/{id}/mi-pedido`, `/recepciones/{id}/agregar`, `/recepciones/{id}/entrega` |
| `summary`, `summary-report` | `/recepciones/{id}/resumen`, `/recepciones/{id}/reporte.pdf` |
| `collections`, `pending` | `/cobranzas`, `/pendientes` |
| `guest`, `guest-edit`, `guest-review` | `/invitado`, `/invitado/editar`, `/invitados/{id}/revisar` |
| `maintenance`, `product` | `/catalogo`, `/catalogo/articulos/{id}` |
| `photo.php?product=N` | `/fotos/{id}` |
| `users`, `system` | `/usuarios`, `/sistema` |

Las acciones son POST a la ruta de su recurso (no un `action` genérico). Con `HX-Request` se responde un fragmento o `HX-Redirect`; sin htmx, la página completa o un 303.

## Datos

- Esquema inicial (`0001_init.sql`) = esquema final de PHP, ordenado. A partir de ahí, migraciones numeradas con `PRAGMA user_version`, aplicadas en una transacción al arrancar, con respaldo `VACUUM INTO` previo.
- Fechas con `datetime('now','-3 hours')` en SQL y zona `America/Asuncion` (`time/tzdata` embebido) para mostrarlas.
- Montos enteros en guaraníes.
- Sesiones en una tabla `sessions` de SQLite.
- `meriendax import --from viejo.sqlite`: valida la base PHP (`integrity_check`, `foreign_key_check`, columnas esperadas), copia usuarios, catálogo, fotos, recepciones, pedidos, pagos y entregas, y verifica cantidades y totales al final. Se niega a importar sobre una base con datos.

## Seguridad

- CSRF por sesión, enviado por htmx con `hx-headers` desde el `<body>`.
- Cookies `HttpOnly`, `SameSite=Lax`; sesión regenerada al iniciar sesión.
- Límite progresivo de intentos de login y aprobación de cuentas por un administrador.
- CSP `default-src 'self'` sin scripts ni estilos en línea (`htmx.config.includeIndicatorStyles=false`), `X-Frame-Options: DENY`, `nosniff`, `Cache-Control: no-store`.
- Pedidos de invitados con token guardado como hash, límites por IP y revisión de vínculo.
- Fotos: tipo real verificado (`image.DecodeConfig` + `x/image/webp`), máximo 3 MB.
- Límites de tamaño de cuerpo y timeouts del servidor HTTP (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`), ya que no hay proxy delante.
- IP del cliente desde la conexión (`RemoteAddr`). Sin proxy, no se confía en `X-Forwarded-For`.

## Reportes con Typst

- Plantilla `reports/resumen-local.typ`: tabla A5 Artículo / Cantidad / Total (G.), con cuadrícula, total general, número de página y el mensaje para un pedido vacío. Excluye pedidos cancelados y conserva nombres y precios históricos.
- Go escribe los datos en un JSON en una carpeta temporal privada y ejecuta `typst compile --root <tmp> --input data=data.json` con un tiempo límite de 24 s.
- Caché en `/data/reports/cache` con clave = hash(datos + plantilla + versión de Typst). Máximo 2 generaciones simultáneas.

## Docker

**Dockerfile multietapa**
1. Tailwind standalone (versión y SHA-256 fijados) genera `web/static/app.css`.
2. `golang`: compila con `CGO_ENABLED=0 -trimpath` e inyecta la versión con `-ldflags -X` para mostrarla en **Sistema**.
3. Descarga y verifica Typst (build musl estático; trae sus fuentes).
4. Imagen final `gcr.io/distroless/static-debian12:nonroot` con `meriendax` y `typst`, usuario UID 65532, sin shell.

**compose.yaml**
- Servicio `meriendax`, imagen `meriendax:<versión>`, `restart: unless-stopped`.
- Puerto `80:8080` (el contenedor escucha en 8080 sin privilegios).
- Volumen local `meriendax-data` en `/data` (`MERIENDAX_DATA_DIR=/data`): base, sesiones, respaldos y caché de reportes.
- `healthcheck` con `meriendax healthcheck` (GET local; la imagen no tiene curl).
- `read_only: true`, `tmpfs: /tmp`, `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, límites de memoria y CPU.

**Operación**
- Subcomandos: `serve`, `healthcheck`, `backup`, `import`, `export-database`, `set-admin`, `create-users`, `reprice-round`, `check-db`. Se ejecutan con `docker compose exec meriendax meriendax <comando>`.
- Logs: `docker compose logs`.
- Actualizar: construir la imagen nueva y `docker compose up -d`. Volver atrás: levantar la etiqueta anterior; si hubo migraciones, restaurar el respaldo automático.

Sin HTTPS, como el sistema actual. Si se necesita más adelante, se agrega un proxy (por ejemplo Caddy) en el mismo compose.

## Fases

1. **Base**: `go.mod`, `serve`, `healthcheck`, configuración por flags/variables, SQLite con migraciones y funciones de búsqueda, sesiones, CSRF, encabezados, layout, Tailwind, htmx, `Dockerfile` y `compose.yaml`.
2. **Cuentas**: registro, aprobación, login con límite de intentos, roles, usuarios.
3. **Catálogo**: locales, artículos y fotos.
4. **Recepciones**: abrir con observación, cerrar, cancelar, historial.
5. **Pedidos**: mi pedido, agregar para otra persona, cancelación individual, repetir pedido.
6. **Invitados**: pedido de invitado, edición y revisión del vínculo.
7. **Resumen y entrega**: resumen de artículos, control de entrega.
8. **Cobranzas**: pagos (también después del cierre), saldos personales, pendientes.
9. **Reporte** con Typst.
10. **Importación** de la base PHP y comandos de operación.
11. **Verificación**: pruebas Go (unitarias e integración con `httptest`) portadas de `tests/*.php`; importación de una copia de producción y revisión de cada pantalla en el navegador, en escritorio y celular.
12. **Puesta en marcha**: importar la base, `docker compose up -d`, verificar.

## Riesgos

| Riesgo | Mitigación |
| --- | --- |
| Diferencias en saldos o búsquedas respecto de PHP | Comparar resultados de ambos sobre la misma base importada. |
| Importación incompleta | Verificación de cantidades y totales por tabla al final de `import`; la base original no se modifica. |
| SQLite en un volumen | Volumen local de Docker, no NFS ni carpetas en red. |
| Servidor expuesto sin proxy | Timeouts y límites de tamaño en `http.Server`; contenedor sin privilegios y de solo lectura. |
| PDF distinto al actual | Comparar el texto con `pdftotext` sobre los casos de `tests/reports.php`. |
