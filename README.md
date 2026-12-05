# MeriendaX

Pedidos de merienda del equipo y cuentas claras. Una recepción abierta a la vez: cada persona elige su merienda, el organizador entrega al local un resumen y registra quién pagó.

- **Personas del equipo:** ingresan con su nombre y contraseña. La contraseña inicial es su nombre seguido de 123 (Ana → `Ana123`) y se cambia en el primer ingreso, donde también se puede agregar la huella para ingresar sin contraseña. Cada persona edita solo su pedido; ve los pedidos, montos y cobranzas del equipo, sin registrar pagos.
- **Administradores:** organizan las recepciones, cobran, controlan la entrega y mantienen el catálogo y el equipo.
- **Muñecos:** cada persona tiene un muñeco que camina al pie de la pantalla y engorda con los pedidos del mes (vuelve a flaco el día 1). Empiezan ocultos: la cabecita que se asoma en la esquina inferior derecha los hace entrar o salir y la elección queda guardada en cada dispositivo.

Stack: Go (`net/http`, `html/template`), htmx, SQLite (`modernc.org/sqlite`, sin cgo), Tailwind CSS v4 y Typst para el PDF del local. Se instala como PWA.

## Poner en marcha con Docker

```sh
docker compose up -d --build
```

La aplicación queda en el puerto 80 (`MERIENDAX_PORT` lo cambia). Los datos viven en el volumen `meriendax-data` (`/data` dentro del contenedor).

El primer administrador se crea al arrancar con `MERIENDAX_ADMIN_NAME` y `MERIENDAX_ADMIN_PASSWORD` en el `.env` (ver `.env.example`), solo si la base no tiene ninguno. También se puede crear o promover a mano (la contraseña se lee de la variable, no de los argumentos):

```sh
docker compose exec -e MERIENDAX_PASSWORD='una-clave-segura' meriendax meriendax set-admin --name Carla
```

Después, desde **Equipo**, el administrador agrega a cada persona con su nombre. Con **Restablecer contraseña** la cuenta vuelve a la contraseña inicial y se quitan sus huellas.

### Avisos en el celular (Web Push)

Cada persona puede tocar **Activar avisos** en el menú. Se avisa cuando:

- se abre, se cierra o se cancela una recepción (a todo el equipo);
- se recibió toda la entrega (a quienes pidieron);
- se registra, se devuelve o se deshace un pago (a la persona del pedido).

Quien hace la acción no recibe su propio aviso. Solo se aceptan dispositivos de los servicios de avisos de los navegadores (Google, Apple, Mozilla y Microsoft). Los administradores activan o desactivan cada tipo en **Avisos** (`/ajustes/avisos`). Requisitos:

- **HTTPS**: los navegadores solo permiten avisos en un sitio seguro (o en `localhost`). Publicar MeriendaX detrás de un proxy con certificado, por ejemplo Caddy o un túnel.
- **iPhone y iPad** (iOS 16.4 o posterior): primero hay que instalar la app con *Compartir → Agregar a inicio* y activar los avisos desde ahí. En Android y en computadoras funciona también en el navegador.
- **Contacto VAPID**: `MERIENDAX_PUSH_CONTACT` (o `--push-contact`) con un `mailto:` o `https:` del responsable; Apple lo exige. Por defecto se usa `mailto:meriendax@localhost`.

Las claves VAPID se generan solas la primera vez y se guardan en la base (`app_settings`). Si se pierden, cada dispositivo tiene que volver a activar los avisos. El servidor necesita salida a Internet por HTTPS hacia los servicios de avisos (Google, Mozilla, Apple).

### Cargar artículos con una planilla

En **Catálogo → Importar artículos**, un administrador sube un CSV con el catálogo de un local. **Descargar planilla** baja los artículos actuales con las columnas `Nombre`, `Categoría`, `Descripción`, `Precio` y `Activo`; se edita en Excel y se vuelve a subir. Solo son obligatorias `Nombre` y `Precio`. Los artículos se reconocen por el nombre (sin importar mayúsculas ni acentos): los que ya existen se actualizan, los nuevos se agregan y los que no están en la planilla quedan como estaban. Si alguna fila tiene un error no se carga nada y se indica qué filas revisar. Acepta punto y coma, coma o tabulación, UTF-8 o el formato de Excel en Windows, y precios como `5000`, `5.000` o `Gs. 5.000`.

### Copia de los datos

En **Datos**, un administrador descarga una copia completa (equipo, catálogo con fotos, recepciones, pedidos, pagos y ajustes) o importa una copia descargada antes, por ejemplo para pasar los datos a otro servidor. Importar pide la contraseña, reemplaza todos los datos, guarda antes un respaldo en `backups/` (`…-antes-de-importar.sqlite`) y cierra todas las sesiones. Acepta copias de versiones anteriores (se ponen al día al importarlas) y rechaza las de versiones más nuevas, las dañadas y las que no tienen un administrador con contraseña. Tamaño máximo: 512 MB.

### Ingreso con huella

Usa llaves de acceso (WebAuthn): la huella, el rostro o el PIN del dispositivo. Como los avisos, necesita HTTPS (o `localhost`) y queda atada al dominio con el que se registró: si cambia la dirección del sitio, cada persona tiene que volver a agregar su huella.

### Instalar como aplicación (PWA)

Los navegadores solo permiten instalar una PWA servida por HTTPS o desde `localhost`. Para usarla instalada desde otros equipos de la red hay que publicar la aplicación con un certificado (por ejemplo, agregando Caddy al `compose.yaml`).

En Chrome, Edge y Android aparece el botón **Instalar app** en el menú cuando el navegador lo permite. En iPhone y iPad se instala desde Compartir → "Agregar a inicio".

### Dokploy

Dokploy ya ocupa los puertos 80 y 443 con su proxy, así que se usa `compose.dokploy.yaml`, que no publica puertos:

1. Crear un servicio **Docker Compose** desde este repositorio con *Compose Path* `./compose.dokploy.yaml`.
2. En **Domains**, agregar el dominio con *Container Port* `8080` y HTTPS (Let's Encrypt).
3. En **Environment**, cargar el primer administrador (ver `.env.example`):

   ```sh
   MERIENDAX_ADMIN_NAME=Carla
   MERIENDAX_ADMIN_PASSWORD=una-clave-segura
   ```

4. Desplegar. Al arrancar se crea la cuenta si la base no tiene ningún administrador; después las variables no cambian nada y se pueden borrar.

El proxy de Dokploy queda en una red privada, en la que MeriendaX confía por defecto: con el dominio en HTTPS funcionan la huella, los avisos y la instalación.

### Detrás de un proxy inverso con HTTPS

Funciona sin configurar nada si el proxy está en el mismo equipo o en la red local: por defecto se confía en las redes privadas (`127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` y sus equivalentes IPv6). Desde ahí se toman `X-Forwarded-Proto`, `X-Forwarded-For` y `X-Forwarded-Host`: las cookies se marcan seguras y el límite de intentos de ingreso usa la dirección real de cada persona. De direcciones públicas esos encabezados se ignoran. El proxy debe reenviar el host original (`Host` o `X-Forwarded-Host`).

Para restringirlo, `MERIENDAX_TRUSTED_PROXY` (o `--trusted-proxy`) acepta una o varias IP o redes CIDR separadas por comas; `none` no confía en ningún proxy.

## Respaldos

El servidor guarda solo una copia de la base por día en `/data/backups` (`meriendax-…-diario.sqlite`) y conserva las últimas 14. También se guarda una copia antes de cada migración. Para no perderlas junto con el disco, conviene copiar esa carpeta a otro equipo.

## Comandos

Se ejecutan con `docker compose exec meriendax meriendax <comando>`:

| Comando | Uso |
| --- | --- |
| `serve` | Servidor web (por defecto). |
| `healthcheck` | Verificación de salud para Docker. |
| `backup` | Copia consistente de la base en `/data/backups`. |
| `export-database --output ARCHIVO` | Copia verificada de la base, con su SHA-256. |
| `set-admin --name NOMBRE` | Crea o promueve un administrador. |
| `create-users` | Agrega personas del equipo con la contraseña inicial: `{"users":["Ana","Beto"]}` por stdin. |
| `reprice-round --round N --day AAAA-MM-DD [--apply]` | Recalcula precios de una recepción cerrada. |
| `check-db` | Integridad, versión de esquema y administradores. |

## Desarrollo

```sh
go test ./...
go run ./cmd/meriendax serve --data-dir ./data --listen 127.0.0.1:8080
```

Estilos: `web/tailwind.css` se compila con el CLI standalone de Tailwind a `web/static/app.css` (el `Dockerfile` lo hace en la imagen):

```sh
tailwindcss -i web/tailwind.css -o web/static/app.css --minify
```

El reporte PDF necesita el binario de Typst (`--typst` o `MERIENDAX_TYPST`).

## Estructura

| Ruta | Contenido |
| --- | --- |
| `cmd/meriendax` | Binario y subcomandos. |
| `internal/app` | Rutas, pantallas, acciones, sesiones y seguridad. |
| `internal/db` | SQLite, migraciones (`migrations/*.sql`) y funciones de búsqueda. |
| `internal/push` | Envío de avisos Web Push (VAPID y cifrado RFC 8291). |
| `web/templates`, `web/static` | Plantillas, estilos, scripts, fuentes, íconos y service worker. |
| `reports` | Plantilla Typst del reporte para el local y sus fuentes (Archivo y Barlow Condensed en TTF, licencia OFL). |
| `docs` | Convenciones del código. |

Diseño: `PRODUCT.md` (producto) y `.impeccable/surfaces/` (dirección visual).
