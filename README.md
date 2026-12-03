# MeriendaX

## Pagos después del cierre

El organizador y los administradores pueden registrar pagos, marcar como pagado, volver a pendiente o registrar un importe parcial en recepciones abiertas o cerradas. Los controles están en el detalle del pedido y en Cobranzas. Los administradores tienen acceso a las cobranzas de todos los organizadores; los demás organizadores conservan acceso solo a sus propias recepciones. El permiso se verifica en cada solicitud desde el rol guardado en la base.

Cambiar pagos no reabre la recepción ni modifica sus artículos. Las recepciones y los pedidos individuales cancelados continúan bloqueados para pagos. Al seleccionar pagado o pendiente, el campo de importe manual se deshabilita porque el servidor calcula el importe correspondiente. La apertura, el cierre y el control de entrega mantienen sus permisos anteriores.

`tests/closed-payments.php URL CARPETA_DATOS` verifica pagos después del cierre, administrador ajeno, acceso por rol, revocación en una sesión existente, aislamiento por organizador, CSRF, importes negativos, mezcla de identificadores, cancelaciones e integridad. Solo admite localhost y una base aislada nueva con `/build/payments-`. La prueba de Chrome en `tests/run-search-browser.mjs` comprueba también el formulario pagado/pendiente después del cierre.

## Reporte para el local

En **Resumen**, el botón **Ver reporte** abre un PDF en una pestaña nueva (`Content-Disposition: inline`). Usa `geekcom/phpjasper` 3.4.0, con dependencias fijadas en `composer.lock`, y la plantilla editable [reports/resumen-local.jrxml](reports/resumen-local.jrxml). La plantilla clásica es compatible con el motor JasperReports 6.x instalado; puede editarse con una versión compatible de Jaspersoft Studio.

El PDF es una tabla A5 sin logotipos ni colores: Artículo, Cantidad y Total (G.), con cuadrículas, total general y número de página. Incluye todos los artículos del pedido, sin limitarse a la página o al filtro del buscador, y excluye los pedidos individuales cancelados. Conserva nombres y precios históricos. Un pedido vacío produce un PDF que informa que no hay artículos. La autorización es la misma que la pantalla Resumen.

Los datos se consultan con parámetros preparados en PHP y se envían a Jasper como JSON privado; el motor no recibe SQL, credenciales ni parámetros de comando procedentes del usuario. Las copias PDF se guardan fuera de las rutas web en `MERIENDAX_DATA_DIR/reports/cache`, se reutilizan mientras el contenido no cambie y se invalidan al cambiar los datos o la plantilla. Los temporales se eliminan después de generar el reporte. La generación simultánea se limita a dos procesos y el lanzador Linux aplica 24 segundos y 256 MB de heap Java por proceso.

Para instalar el motor en Debian x64: `bash packaging/linux/install-reports.sh /ruta/merienda`. El instalador usa el JDK 8 fijado en `packaging/linux/jasper-runtime.json`, verifica su SHA-256 e instala Composer sin plugins ni scripts de paquetes. El motor queda en `/opt/meriendax/reporting`, con código y ejecutables propiedad de root. Las variables `MERIENDAX_JASPER_AUTOLOAD` y `MERIENDAX_JASPER_BIN` seleccionan el autoload de Composer y el lanzador. Java y el motor son requisitos externos al EXE de Windows; los nuevos lanzadores y validadores de paquetes admiten plantillas `reports/*.jrxml`. El servidor Linux ya tiene estos requisitos instalados.

`tests/reports.php URL CARPETA_DATOS` valida PDF real, encabezado inline, acceso autenticado, resumen completo de más de una página, cancelaciones, totales históricos, caché, cambios posteriores, nombres con caracteres especiales, pedido vacío y límite de concurrencia. Solo admite localhost y una carpeta nueva con `/build/reports-`. Requiere PHPJasper, el lanzador con Java y `pdftotext` para comprobar el contenido del PDF.

## Buscadores

Los buscadores consultan automáticamente ante cualquier cambio en el texto, tras una pausa de 400 ms. Los resultados se actualizan sin recargar toda la página y conservan el foco, los filtros y la búsqueda en el servidor. Al vaciar el campo se restaura el listado; el botón Buscar también permite ejecutar la consulta manualmente. Al cambiar la búsqueda se vuelve a la primera página.

La comparación ignora mayúsculas Unicode, espacios (incluidos espacios repetidos y no separables) y las tildes contempladas por la normalización. Se mantienen parámetros preparados en todas las consultas, límites de entrada y escape HTML; los textos de búsqueda no pueden ejecutar instrucciones SQL ni expresiones regulares. Las respuestas atrasadas se descartan. Si hay cantidades u otros formularios modificados sin guardar, el buscador pide guardar primero para conservar esos cambios.

`node tests/run-search-browser.mjs` ejecuta pruebas PHP y Chrome sin ventana con una base aislada: búsqueda desde el primer carácter, pausa, foco, filtros, respuestas fuera de orden, imágenes, cantidades y cambios pendientes. Requiere el runtime PHP de `build/php` y Chrome en la ruta indicada en el script. `tests/search.php URL CARPETA_DATOS` comprueba los nueve buscadores, caracteres literales, intentos de inyección, Unicode e integridad; solo admite localhost y una carpeta nueva con `/build/search-` en su ruta.

## Pedidos cargados por el organizador

En una recepción abierta, el encargado o cualquier administrador puede entrar en **Agregar pedido para otra persona**, buscar una cuenta aprobada y elegir los artículos a su nombre. Si esa persona ya tiene un pedido activo, se modifica el mismo pedido. El saldo queda asociado a esa persona, que conserva el acceso y la edición de su pedido. La selección de personas incluye búsqueda por nombre y paginación en el servidor. La opción se oculta al cerrar la recepción y no está disponible para otros participantes sin rol administrador. El permiso de administrador se consulta desde la base en cada solicitud; no depende del nombre. Los administradores también pueden registrar pagos en recepciones abiertas o cerradas; el cierre sigue a cargo del organizador.

La prueba `tests/collector-orders.php URL CARPETA_DATOS` verifica la carga delegada, permisos, cuentas pendientes, edición por el titular, cobranzas, paginación y cierre. Requiere una instancia aislada en localhost con una carpeta vacía cuyo nombre incluya `/build/collector-`; no ejecutarla sobre producción.

## Servidor de la red

La instalación utiliza **http://localhost/**, puerto **80**, como dirección de ejemplo, sobre Debian 13 con Nginx y PHP 8.4-FPM. Para acceder desde otro equipo, usar el nombre del servidor configurado en la red. Los usuarios, contraseñas, roles, catálogo y pedidos existentes se migraron desde Windows. Usar la instalación central para registrar nuevos pedidos.

Los servicios `nginx` y `php8.4-fpm` están habilitados al iniciar el servidor. La aplicación se ejecuta como `meriendax`, sin privilegios de root. El acceso SSH de administración es independiente de los roles de la aplicación. Ver [operación del servidor Linux](packaging/linux/README.md).

## Control de acceso

Esta entrega incluye `dist/MeriendaX-Seguridad.exe` para instalaciones nuevas; el BAT de inicio lo prefiere si está presente. Para el servidor existente, el ZIP indicado en `dist/ultima-actualizacion.txt` aplica los mismos controles sin reiniciar. No copiar un ejecutable antiguo solo a una instalación nueva: usar la entrega actual.

Los registros nuevos quedan pendientes y no crean una sesión de usuario. Un administrador los habilita en **Usuarios > Aprobar acceso**; puede rechazar una solicitud eliminando la cuenta sin pedidos. Las cuentas existentes conservan su acceso y sus roles durante la actualización. Solo los administradores pueden mantener locales, artículos y fotos, aunque otra persona organice una recepción.

El rol se guarda en `users.is_admin` y la aprobación en `users.approval_status`; no se deducen del nombre. Para una instalación nueva, registrar una cuenta y asignarle explícitamente el primer rol desde la base o con la herramienta local (PHP con PDO SQLite):

```powershell
php packaging/set-admin.php --data-dir "C:\ruta\datos" --user "Nombre registrado"
```

Las herramientas de `packaging` no se publican por HTTP. En la instalación actual, ANGEL conserva su rol de administrador. Los demás roles se asignan desde Usuarios.

El acceso registra los fallos en `login_attempts`: después de 5 fallos por cuenta o 20 por IP, bloquea temporalmente durante 15 segundos; nuevos fallos después de vencer la espera duplican el plazo hasta 15 minutos. Los intentos durante un bloqueo no lo prolongan. Los contadores sobreviven a cookies nuevas y reinicios. Una hora sin fallos reinicia la progresión; las entradas inactivas se depuran después de 24 horas cuando se registran nuevos fallos. Se responde HTTP 429 y `Retry-After`, sin detener el servidor con esperas. Un ingreso válido limpia el contador de esa cuenta, no el de la IP compartida. No se confía en cabeceras `X-Forwarded-For` enviadas por el cliente.

La base SQLite no escucha conexiones de red. Su protección directa depende de los permisos de Windows sobre la carpeta de datos, archivos de base, WAL, sesiones y respaldos. No compartir esa carpeta ni conceder acceso a usuarios generales. Los administradores del equipo y procesos con la cuenta que ejecuta MeriendaX pueden modificar los archivos; el rol web no restringe esos accesos del sistema operativo. El servicio HTTP sigue necesitando HTTPS y protección de disponibilidad si se usa en redes no confiables. La aprobación de cuentas no limita por sí sola la cantidad de solicitudes de registro pendientes.

Para verificar los cambios: `tests/run.ps1 -ExecutableName MeriendaX-Seguridad.exe`, `tests/run-access-security.ps1` y `tests/run-hot-updates.ps1`. Las pruebas usan bases aisladas. Volver a una versión anterior a este cambio también retira sus controles de aprobación y bloqueo de acceso, aunque se conserven las tablas nuevas.

Aplicación de pedidos de merienda con PHP y SQLite. Distribución en un único **MeriendaX-Servidor.exe para Windows x64**, con la aplicación, PHP 8.4 y las bibliotecas necesarias incluidas. No requiere instalar PHP, MySQL, Apache ni configurar una conexión a base de datos. Requiere Windows 10/11 o Windows Server con .NET Framework 4.8.

## Ejecutar

Copiar `dist/MeriendaX-Servidor.exe` al equipo que funcionará como servidor y abrirlo. Se abre el navegador en `http://127.0.0.1:8080`. Mantener la consola abierta; Ctrl+C detiene el sistema y su proceso PHP.

La actualización con listado, buscador y fotos se entrega como `dist/MeriendaX-Actualizado.exe` para poder generarla mientras la versión anterior sigue abierta. Cerrar la instancia anterior y ejecutar este archivo con las mismas opciones y carpeta de datos. `dist/Iniciar-MeriendaX.bat` prefiere automáticamente este ejecutable si está junto al BAT; en caso contrario usa `MeriendaX.exe`. La base existente se adapta automáticamente para guardar fotos.

En el primer inicio se extrae el runtime y se crea la base automáticamente en `%LOCALAPPDATA%\MeriendaX\meriendax.sqlite`. Los roles se guardan en `users.is_admin`: el nombre de una persona no concede permisos. En la instalación existente, ANGEL conserva el rol ya asignado. En **Catálogo**, los administradores configuran locales y artículos.

Para que el equipo acceda desde otros dispositivos de la misma red, ejecutar:

```powershell
.\MeriendaX-Servidor.exe --host 0.0.0.0 --port 8080
```

Los demás usuarios abren `http://IP_DEL_SERVIDOR:8080`. El puerto debe estar permitido en el firewall del servidor; la aplicación no cambia esas reglas. Usar un solo servidor central para compartir los pedidos: ejecutar el EXE en cada computadora con sus datos predeterminados crea bases independientes.

Al iniciar con `--host 0.0.0.0`, la consola imprime un mensaje listo para reenviar con la IP local y el puerto. Si hay varias conexiones activas, muestra sus direcciones con el nombre de la red para elegir la correspondiente. En modo local (`127.0.0.1`) muestra el comando para habilitar el acceso de la red.

Opciones:

```powershell
.\MeriendaX-Servidor.exe --data-dir "D:\Datos\MeriendaX" --port 8080 --no-browser
.\MeriendaX-Servidor.exe --help
```

`--host` acepta IPv4 y usa `127.0.0.1` por defecto. `--data-dir` prevalece sobre la variable `MERIENDAX_DATA_DIR`. Sin ninguna de ellas se usa `%LOCALAPPDATA%\MeriendaX` del usuario que ejecuta el programa. Se admite una instancia por carpeta de datos. La extracción interna es automática y no requiere administrar archivos PHP.

## Datos, actualizaciones y copias

La instalación inicial usa un único ejecutable; las actualizaciones posteriores de la aplicación se distribuyen como ZIP. La base editable se mantiene fuera para conservar pedidos y usuarios al actualizar. La carpeta de datos contiene:

- `meriendax.sqlite`: cuentas, catálogo, pedidos y cobros.
- `meriendax.sqlite-wal` y `meriendax.sqlite-shm`: auxiliares de SQLite cuando el servidor está activo.
- `sessions/`: sesiones de acceso.
- `runtime/<hash>/`: PHP y aplicación extraídos del ejecutable, separados por versión.
- `php-error.log`: errores si los hubiera, y `.server.lock`: control de instancia.

Para actualizar, detener el programa y reemplazar únicamente el EXE. Iniciarlo con el mismo usuario y la misma carpeta de datos. Para hacer una copia o mover el servidor, detenerlo primero y copiar la carpeta de datos completa. No copiar solo la base mientras está en uso. Mantener los datos en un disco local del servidor, fuera de carpetas sincronizadas o compartidas por red.

La versión del esquema se controla con `PRAGMA user_version`. La inicialización no sobrescribe una base existente. `database.sql` contiene el esquema SQLite y los artículos iniciales; no hay que importarlo manualmente. Esta conversión no importa una base MySQL externa; no se encontró una base MySQL configurada en el proyecto.

## Funcionamiento

- Inicio de sesión y registro con nombre y contraseña. La cuenta ANGEL es administradora; las contraseñas se guardan con `password_hash`.
- Todos pueden agregar su pedido al pedido abierto o recepcionar pedidos abriendo uno. Solo existe un pedido abierto globalmente, protegido por transacciones `BEGIN IMMEDIATE` y un índice único parcial en SQLite.
- Todos ven los pedidos y pagos. Cada persona modifica solamente su pedido mientras el pedido esté abierto. El receptor puede modificar cualquiera de los pedidos de su pedido.
- Cerrar bloquea modificaciones de pedidos y permite seguir cobrando. Cancelar conserva el historial y bloquea cambios y pagos. Ambas acciones permiten abrir otro pedido.
- Solo el receptor registra pagos: pagado (total exacto), pendiente (cero) o importe recibido acumulado y forma de pago. El importe reemplaza al anterior. Se admiten pagos parciales y excedentes, con saldo a favor.
- Administrador y receptor activo pueden mantener locales y artículos, desactivándolos sin eliminar el historial. ANGEL puede cancelar pedidos individuales y recepciones completas de cualquier persona, incluso cerradas. No habilita modificar cantidades ajenas ni cobrar recepciones de otros receptores.
- Los pedidos guardados conservan su precio y nombre originales cuando cambia el catálogo. Para retirar un pedido sin pagos, guardar todas las cantidades en cero. Si tiene pagos, gestionar antes la devolución y registrar cero como recibido.
- Resumen de cantidades por artículo, totales, cobrado, saldo e historial completo paginado.

## Datos del Excel

En **Mantenimiento**, cada artículo permite adjuntar o quitar una foto JPG, PNG o WebP de hasta 3 MB y 10.000 píxeles por lado. La foto se guarda en la misma base SQLite, queda incluida en sus copias y solo es accesible con sesión iniciada. Administrador y receptor activo pueden mantener estas fotos.

Al agregar o modificar un pedido, los artículos se presentan en un listado con miniaturas. Al hacer clic sobre una foto se abre la vista ampliada; se cierra con **Cerrar**, Escape o clic fuera de la ventana. El buscador filtra por nombre sin distinguir mayúsculas ni tildes. Filtrar no cambia las cantidades elegidas ni el total del pedido.

Se revisó `CUBO DE MERIENDA.xlsx`, hoja `Hoja1`, como fuente de datos. Se incorporan empanadas de jamón y carne a G. 5.000 y el concepto `DERLIREVY` como **Delivery**, también a G. 5.000. El delivery es un artículo solicitado por una persona; no se reparte automáticamente. El nombre del local es provisional porque el Excel no lo identifica. No se crean cuentas ni cobros históricos a partir de sus nombres.

## Reconstruir el ejecutable

El catálogo de **Coco Loli** incluye 89 artículos del menú proporcionado: açaí (25), dulces (23), helados soft (9), helados a granel (4), batidos (21) y sundae (7). Se incorpora automáticamente en el primer inicio de esta versión, también sobre una base existente, sin repetir la carga ni cambiar precios o estados de artículos que ya tengan el mismo nombre. Los pedidos y cobros históricos se conservan. Las presentaciones sin tamaño indicado se distinguen por precio; las opciones sin precio no se ofrecen.

Para aplicar el catálogo a una base que sigue atendida por una versión anterior, ejecutar con PHP y `pdo_sqlite`: `php packaging/import-catalog.php RUTA_DE_DATOS`. El comando crea primero una copia consistente de SQLite y luego aplica la carga de forma transaccional.

Desde la carpeta `merienda`, en PowerShell de 64 bits:

```powershell
.\packaging\build.ps1
.\tests\run.ps1
```

El script descarga la versión de PHP fijada en `packaging/php-runtime.json` desde el [sitio oficial de PHP para Windows](https://www.php.net/downloads/windows.php), verifica su SHA-256, valida la sintaxis PHP, incorpora los DLL x64 de Visual C++ y compila el lanzador C# con el compilador de .NET Framework incluido en Windows. Si es necesario, indicar `-VCRuntimeDirectory RUTA` con los DLL x64 del runtime de Microsoft. Se genera `dist/MeriendaX.exe` y su archivo SHA-256. La carpeta `build` es de trabajo y no se distribuye; no se incorporan datos reales, sesiones ni pruebas al ejecutable.

El lanzador extrae un paquete interno identificado por su hash, inicializa PHP con `pdo_sqlite`, publica solo la página y sus CSS/JS mediante `router.php` y supervisa el proceso con un Job Object de Windows para detenerlo al cerrar el lanzador.

## Verificación y alcance

`tests/run.ps1` ejecuta el EXE real con una base temporal aislada, prueba dos cuentas por HTTP y reinicia el programa para comprobar persistencia. Incluye registro, acceso, permisos, bloqueo de rutas privadas, CSRF, pedidos, precios históricos, pagos, cierre, cancelación, integridad, rollback, bloqueo de escrituras concurrentes y restricción de pedido único.

El ejecutable utiliza el servidor HTTP integrado de PHP: procesa una solicitud a la vez y está pensado para uso interno de un equipo pequeño. Sirve HTTP; para exposición a Internet o mayor carga, usar el código PHP con un servidor web adecuado y HTTPS. No instala un servicio de Windows ni configura inicio automático. El EXE no tiene firma de editor; Windows puede mostrar una advertencia de reputación al copiarlo a otro equipo.

También se puede ejecutar el código directamente con PHP 8.1+ y `pdo_sqlite`:

```powershell
php -S 127.0.0.1:8080 router.php
```

En ese modo, los datos se guardan en `data/` salvo que se configure `MERIENDAX_DATA_DIR`. Si se usa Apache/IIS, conservar las reglas de bloqueo incluidas para datos y código privado. No publicar las carpetas de compilación ni pruebas.

## Administración y eliminación

La actualización asigna el rol administrador a la cuenta existente **ANGEL** (sin distinguir mayúsculas) y retira la asignación automática de administrador a la primera cuenta. Si ANGEL aún no existe, recibe el rol al registrarse. No cambia contraseñas. La versión con estas opciones se distribuye como `MeriendaX-Administracion.exe`; el BAT la prefiere sobre las anteriores.

En Mantenimiento, administrador y receptor activo pueden eliminar un artículo que no tenga uso registrado en ningún pedido. Se elimina también su foto. Los artículos con uso solo se desactivan: se conserva una marca de uso incluso si posteriormente se retira su línea de un pedido. Al actualizar se reconstruye la marca desde las líneas conservadas; el sistema anterior no guardaba las líneas que ya se habían eliminado.

ANGEL puede cancelar pedidos individuales de cualquier usuario, incluso en recepciones cerradas. El pedido queda marcado, se conservan líneas, importe recibido, fecha y responsable de la cancelación, y se impiden nuevas ediciones y cobros. Se excluye del total y del resumen para el local. Si tenía dinero recibido, se muestra como **A devolver**; no se registra una devolución bancaria automática ni se borra el cobro. También puede cancelar recepciones completas de otros usuarios o ya cerradas.

## Control de entrega y mantenimiento de usuarios

Esta actualización se entrega como `MeriendaX-Entrega-Usuarios.exe`. Cerrar la instancia anterior y abrir `Iniciar-MeriendaX.bat`, que selecciona esta versión si está presente. La base se actualiza automáticamente sin borrar pedidos, fotos ni contraseñas. Al actualizar, las cuentas deben volver a iniciar sesión.

El encargado del pedido dispone del botón **Control de entrega** junto a los botones de cierre y cancelación. El listado consolida los pedidos activos por artículo y muestra solicitado, recibido y pendiente. Permite registrar una cantidad parcial, corregirla o **Marcar todo recibido** para ese artículo. Al completar todos los artículos muestra **Entrega completa**. El control queda guardado en SQLite y puede utilizarse después de cerrar los pedidos. Una recepción cancelada conserva el control como historial sin admitir cambios. Si cambian las cantidades mientras el receptor verifica la entrega, se rechaza la confirmación anterior y se solicita revisar el nuevo total.

Los administradores disponen del menú **Usuarios** para asignar o retirar el rol administrador, establecer y confirmar una nueva contraseña y eliminar cuentas sin pedidos ni recepciones u otros vínculos de historial. No se puede eliminar la cuenta en uso ni retirar el último administrador. Los pedidos cancelados también cuentan como asociaciones. ANGEL es el administrador inicial y puede delegar este rol; las asignaciones posteriores se conservan al reiniciar.

El reinicio de contraseña invalida las otras sesiones de esa cuenta y conserva su historial. Si un administrador cambia su propia contraseña, mantiene su sesión actual. Las contraseñas nuevas se guardan cifradas mediante hash, no se muestran en el listado y deben comunicarse a la persona por un medio privado. Las cuentas eliminadas pierden acceso aunque una cuenta posterior reciba el mismo identificador interno.

## Cobranzas y saldos personales

La versión `MeriendaX-Cobranzas.exe` incorpora el menú **Cobranzas** y el botón **Control de cobranzas** para el organizador. El menú permite consultar todos los pedidos que organizó; el botón del pedido limita la consulta a ese pedido. Incluye total cobrado, saldo pendiente, fecha, persona y artículos, con filtros para pendientes o todos los pedidos, incluidos los pagados. Se pueden registrar pagos parciales, marcar pagado o volver a pendiente, también después del cierre. Los importes recibidos se cargan de forma acumulada, reemplazando el valor anterior. Solo el organizador puede registrar esos cobros, incluso si otro usuario tiene rol administrador.

La pantalla principal incluye **Mis pedidos pendientes** únicamente cuando la persona tiene un saldo positivo en alguno de sus pedidos. Se muestran fecha, local, detalle de artículos, total, pagado y saldo. No se crea una región vacía para quienes están al día o tienen saldo a favor. Los pedidos individuales cancelados y los pedidos completos cancelados no generan deudas ni aparecen en las cobranzas; los importes pendientes de devolución se conservan en su historial.

La interfaz utiliza **Pedido** y **Historial de pedidos**. Todas las fechas visibles se presentan como `DD/MM/YYYY HH24:MI:SS`, por ejemplo `19/11/2026 15:54:12`. La fecha de referencia de cada pedido es la de apertura por el organizador. La base conserva su formato interno para ordenar correctamente.

Para activar esta versión, cerrar la anterior y abrir `Iniciar-MeriendaX.bat`, que da prioridad a `MeriendaX-Cobranzas.exe` cuando está presente. Se conservan la misma carpeta de datos y las cuentas existentes.

Al organizar una recepción se puede completar una **Observación** opcional de hasta 1.000 caracteres para indicar cuenta bancaria, medios de pago, horario de cierre u otra información. Se muestra a todos en el encabezado del pedido y se conserva en su historial. Es texto informativo: no configura cobros ni cierre automático. Los pedidos anteriores quedan con la observación vacía.
## Pantallas y paginación del servidor

La versión `MeriendaX-Pantallas.exe` separa las pantallas y pagina los listados desde SQLite, con 15 registros por página. El inicio presenta el pedido activo, los accesos principales y hasta cinco pedidos personales pendientes. El historial completo se consulta en su propia pantalla, sin el antiguo corte de 100 pedidos.

Flujo de uso:

1. **Inicio**: sumarse al pedido activo o abrir **Organizar recepción de pedidos** para elegir local y observación.
2. **Elegir mi merienda**: buscar artículos y editar cantidades. Guardar las cantidades de la página antes de pasar a otra o buscar; las cantidades ya guardadas de otras páginas se conservan. **Guardar y volver al pedido** lleva al detalle del equipo.
3. **Detalle del pedido**: consultar las personas con sus pedidos, con totales calculados sobre todos los registros. Las pestañas permiten pasar al resumen, al pedido propio y, para el organizador, a entrega y cobranzas.
4. **Catálogo**: seleccionar un local, buscar artículos y abrir una pantalla individual para editar o crear un artículo, incluida su foto. Los locales se mantienen en la configuración de esta pantalla.
5. **Usuarios**, **Cobranzas** e **Historial de pedidos** tienen listados paginados y búsqueda en el servidor. Los permisos se verifican también al abrir páginas posteriores y al enviar cambios.

La búsqueda por nombre ignora mayúsculas y acentos. `q` contiene el texto y `p` el número de página; los enlaces conservan los filtros. Un número fuera de rango se ajusta a una página válida. Cada listado realiza una consulta de conteo y otra con `LIMIT/OFFSET`: no descarga todos los registros para ocultarlos con JavaScript. Los saldos, totales y progreso de entrega se calculan mediante consultas agregadas sobre el conjunto completo, independientemente de la página visible.

Organización del código:

| Ruta | Responsabilidad |
| --- | --- |
| `index.php` | Entrada HTTP, autenticación y selección de la pantalla |
| `app/routes.php` | Lista cerrada de pantallas permitidas |
| `app/controllers/` | Permisos, filtros, consultas y datos de cada pantalla |
| `app/views/` | Vistas separadas y diseño común |
| `app/views/partials/` | Formularios, búsqueda, cabeceras y bloques reutilizables |
| `app/actions/` | Acciones de cuentas, pedidos, catálogo, entregas y pagos |
| `app/pagination.php` | Paginación SQL, búsqueda normalizada y enlaces |

Se conservan los enlaces anteriores con `?round=`, `?edit=` y `?delivery=1`. El empaquetador incluye automáticamente los subdirectorios PHP. La base SQLite y los archivos de datos no cambian de ubicación.

Para activar la versión, cerrar el programa anterior y abrir `Iniciar-MeriendaX.bat`, que prefiere `MeriendaX-Pantallas.exe`. Las pruebas incluyen más de 100 pedidos de ejemplo en una base aislada y verifican páginas sin solapamiento, búsqueda antes de paginar, cantidades guardadas en varias páginas, totales completos, permisos y persistencia.
## Corrección de pedidos individuales cancelados

`MeriendaX-Pedidos.exe` permite volver a elegir artículos cuando se canceló el pedido individual de una persona y la recepción general continúa abierta. Se crea un pedido individual nuevo, con cantidades y pagos independientes. El pedido cancelado conserva sus artículos, importes recibidos, fecha y responsable de cancelación. Los demás participantes no se bloquean por esa cancelación.

Solo puede existir un pedido individual activo por persona y recepción, pero se conservan todos sus pedidos cancelados. La actualización crea un respaldo automático antes de adaptar esa restricción de SQLite y verifica las referencias para conservar las líneas históricas. Si la recepción general está cerrada o cancelada, se siguen rechazando pedidos nuevos y se muestra el motivo correspondiente.

Para aplicar la corrección, cerrar la instancia anterior y abrir `Iniciar-MeriendaX.bat`, que selecciona `MeriendaX-Pedidos.exe`. No es necesario reabrir la recepción activa ni borrar el pedido cancelado.
## Actualizaciones sin reiniciar el servidor

La versión **MeriendaX-Servidor.exe** incorpora un servidor estable y un cargador de versiones independiente de la aplicación. Para instalar esta capacidad hay que cerrar la instancia anterior y abrir `Iniciar-MeriendaX.bat` **una sola vez**. Después, los cambios PHP, HTML, CSS y JavaScript se aplican mediante paquetes ZIP sin reemplazar el proceso PHP ni el ejecutable que está atendiendo a los usuarios. La siguiente solicitud utiliza el código nuevo; las solicitudes pueden esperar brevemente durante la validación y la actualización de SQLite.

Para una actualización posterior:

1. Generar el paquete desde la carpeta del proyecto: `packaging/build.ps1 -UpdateOnly`. No recompilar ni reemplazar el EXE cuando el cambio sea solo de la aplicación.
2. Copiar el ZIP indicado en `dist/ultima-actualizacion.txt` al servidor.
3. Arrastrarlo sobre `Actualizar-MeriendaX.bat`, junto a `MeriendaX-Servidor.exe`, con el servidor abierto. También se puede ejecutar:

   ```powershell
   .\MeriendaX-Servidor.exe --update "MeriendaX-Actualizacion-IDENTIFICADOR.zip"
   ```

4. Refrescar el navegador. Los administradores pueden consultar la versión activa en **Sistema**.

Si se usa otra carpeta de datos, ejecutarlo con el mismo usuario de Windows y `--data-dir "D:\Datos\MeriendaX"`, tanto para iniciar como para actualizar. La activación requiere acceso local a los archivos del servidor y una clave generada en esa carpeta; una sesión web administradora no permite subir o ejecutar paquetes por HTTP.

Cada paquete tiene un manifiesto con SHA-256 de todos sus archivos. El instalador limita tamaños, rechaza rutas fuera de la aplicación, verifica integridad y sintaxis PHP. El servidor prueba las migraciones sobre una copia consistente de la base, conserva un respaldo previo y publica la nueva versión cambiando una referencia entre solicitudes. Si falla la aplicación de las migraciones, mantiene la versión anterior y restaura la copia tomada inmediatamente antes del intento. Usar los paquetes generados por este proyecto y recibidos por un canal de confianza: los hashes verifican integridad, no son una firma de editor.

Para volver de versión, ejecutar `Volver-Version-Anterior.bat` o:

```powershell
.\MeriendaX-Servidor.exe --rollback
```

El regreso conserva la base **actual**, incluidos pedidos y cobros posteriores a la actualización. Se comprueba primero que el código anterior puede funcionar con esa base; si no es compatible, el cambio se rechaza. No se restaura silenciosamente una copia vieja de los pedidos.

Los archivos de operación se guardan junto a la base en `updates/releases/`, `updates/active.json` y `updates/backups/`. Las versiones instaladas persisten al reiniciar manualmente el servidor. `.update-key` permite al instalador local autenticarse y `.server.json` identifica la dirección de esta instancia; no son archivos públicos. Las versiones antiguas y los respaldos se conservan para recuperación.

Los cambios del intérprete PHP, DLL, lanzador C# o cargador estable de `packaging/host/` sí requieren generar otro EXE y reiniciar. La actualización de una aplicación es compatible con el host API indicado en su manifiesto; no actualiza esos componentes del servidor.

Pruebas: `tests/run-hot-updates.ps1` comprueba una actualización real de PHP y CSS sin cambiar el PID, rechazo de un ZIP alterado y de PHP inválido, restauración tras una migración parcialmente fallida, regreso de código conservando datos nuevos y persistencia tras reiniciar. `tests/run.ps1 -ExecutableName MeriendaX-Servidor.exe` mantiene las pruebas funcionales y de paginación.

## Pedidos sin iniciar sesión

La entrada pública permite indicar un nombre y cargar el pedido en la recepción abierta. El botón **Iniciar sesión** conserva el acceso a las funciones habituales. Los visitantes no pueden abrir recepciones, mantener el catálogo, consultar pedidos ajenos ni administrar usuarios o cobros.

Cada pedido público conserva el nombre ingresado, la IP de conexión y el equipo deducido por el servidor. La coincidencia única de IP y/o equipo propone una cuenta aprobada; una coincidencia ambigua queda sin propuesta. La propuesta no autentica al visitante ni imputa deuda a otra cuenta: el organizador o un administrador usa **Revisar usuario** para aprobarla, cambiarla o aprobar el pedido sin cuenta. Las revisiones se registran y se rechaza asignar una cuenta que ya tenga un pedido activo en esa recepción.

El navegador conserva acceso únicamente al pedido creado con su identificador aleatorio de sesión. Compartir IP, nombre o equipo no permite consultar ni modificar pedidos de otro navegador. Los artículos, cantidades, precios históricos, resumen, entrega y cobranzas usan el mismo circuito que los pedidos registrados. Después del cierre se permite revisar la vinculación y registrar pagos, pero no cambiar artículos.

La migración lleva SQLite a `user_version=2`, conserva los registros anteriores y genera un respaldo. Una versión anterior que solo admita el esquema 1 rechazará esta base; no debe forzarse el regreso perdiendo pedidos nuevos. En Linux, `packaging/linux/migrate-guests.php` verifica la conservación del historial y `publish-guests.sh` publica con una pausa de mantenimiento y respaldo previo. Las pruebas aisladas están en `tests/guests.php`; `node tests/run-php-suite.mjs guests` las ejecuta con el PHP local de `build/php`.

## Detección del equipo

Los registros nuevos guardan la IP de la conexión, el nombre de equipo y el origen del nombre. La IP se toma de `REMOTE_ADDR`; no se confía en `X-Forwarded-For` ni en cabeceras de nombre de equipo enviadas por el cliente. Es la dirección que ve el servidor, que podría corresponder a un proxy si se instala uno posteriormente.

El navegador no expone el nombre de Windows. El servidor intenta obtenerlo mediante resolución inversa de la IP y, para conexiones locales, mediante el nombre del propio equipo. El formulario ya no solicita ese dato. Si no se consigue resolver un nombre, se guarda la IP de conexión como identificación del equipo; si tampoco hay una IP válida, se deja vacío. Los nombres enviados manualmente por formulario o cabeceras se ignoran y estos datos no se utilizan para autenticar ni asignar permisos.

Estos datos se muestran solo a administradores en **Usuarios**. Las cuentas anteriores conservan su información y sus contraseñas; sus datos históricos de equipo/IP se dejan vacíos porque no pueden reconstruirse correctamente. No se reemplazan por los datos del equipo donde se instala la actualización.
