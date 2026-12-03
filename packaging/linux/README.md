# Servidor Linux de MeriendaX

Dirección de ejemplo: `http://localhost/`, puerto 80. Debian 13, Nginx y PHP 8.4-FPM. Para acceder desde otro equipo, usar el nombre del servidor configurado en la red. La contraseña SSH no se guarda en el proyecto.

## Ubicaciones

| Elemento | Ubicación |
| --- | --- |
| Aplicación activa | `/opt/meriendax/current` (enlace a una versión en `releases`) |
| Base de datos | `/var/lib/meriendax/meriendax.sqlite` |
| Sesiones | `/var/lib/meriendax/sessions` |
| Respaldo inicial | `/var/backups/meriendax/migration-initial.sqlite` |
| Configuración Nginx | `/etc/nginx/sites-available/meriendax` |
| Pool PHP | `/etc/php/8.4/fpm/pool.d/meriendax.conf` |
| Logs HTTP | `/var/log/nginx/meriendax-access.log`, `/var/log/nginx/meriendax-error.log` |
| Logs de instalación y pruebas | `/root/meriendax-*.log` |

El usuario del servicio es `meriendax`, sin inicio de sesión. La carpeta de datos tiene permisos `0700`, la base `0600`, y los respaldos iniciales pertenecen a root. El código pertenece a root: la aplicación no puede modificar sus propios archivos. PHP-FPM atiende por un socket Unix, sin exponer otro puerto de aplicación.

## Operación

```sh
systemctl status nginx php8.4-fpm --no-pager
nginx -t
php-fpm8.4 -t
journalctl -u php8.4-fpm --since today --no-pager
```

Los dos servicios están habilitados para iniciar automáticamente. No hace falta mantener una conexión SSH abierta ni ejecutar el EXE de Windows. Los paquetes PHP se generan en Windows con `packaging/build.ps1 -UpdateOnly`; no se envía el runtime Windows al servidor Debian.

Para actualizar, el administrador del servidor debe validar el ZIP y la sintaxis PHP, respaldar SQLite y comprobar cualquier migración sobre una copia antes de activar la versión nueva. `unpack.py PAQUETE.zip /opt/meriendax/releases` verifica el manifiesto, los hashes, rutas y tamaños antes de extraer. Los archivos del paquete deben venir de una fuente confiable: el manifiesto no es una firma de editor. Un cambio de código compatible con el esquema puede publicarse cambiando atómicamente el enlace `current`, sin reiniciar Nginx ni PHP; `SCRIPT_FILENAME` usa la ruta real de cada versión y OPcache comprueba los cambios. Las migraciones de esquema requieren coordinar las escrituras antes de aplicarlas. Los BAT de actualización son exclusivos de Windows.

## Instalación inicial

`setup.sh` prepara una instalación nueva con una base aislada y acceso HTTP limitado a localhost. `activate-import.sh` verifica el hash, integridad y cantidades de la copia exportada antes de importar la base real y habilitar el acceso de la red. No sobrescribe una base existente. **No volver a ejecutar `setup.sh` sobre el servidor en producción:** cambia el pool PHP a los datos de prueba.

Se comprobaron sobre una base aislada los pedidos, cobros, fotos, permisos, aprobación, bloqueo progresivo, persistencia del bloqueo tras recargar PHP, paginación y pedidos cancelados. La migración conservó 10 usuarios, 3 locales, 196 artículos, 5 recepciones, 7 pedidos individuales y 7 líneas de pedido; esas cifras son la foto inicial de migración, no un límite del sistema. Se comparó el SHA-256 de la copia y se verificaron integridad SQLite y claves foráneas antes de abrir el sitio.

El servidor publica HTTP por el puerto 80 según lo solicitado; esta configuración no incorpora un certificado HTTPS. La copia de Windows se conserva como respaldo anterior a la migración y no debe utilizarse como otra base activa.
