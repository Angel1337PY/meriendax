#!/bin/bash
set -euo pipefail
test "$(id -u)" = 0
bundle=$(cd -- "$(dirname -- "$0")" && pwd)
package=${1:?Indicar paquete ZIP}
id meriendax >/dev/null 2>&1 || useradd --system --home-dir /var/lib/meriendax --shell /usr/sbin/nologin meriendax
install -d -m 0755 /opt/meriendax/releases
install -d -o meriendax -g meriendax -m 0700 /var/lib/meriendax /var/lib/meriendax/build /var/lib/meriendax/build/test-deployment
release=$(python3 "$bundle/unpack.py" "$package" /opt/meriendax/releases)
find "$release" -type f -name '*.php' -exec php -l '{}' \; > "$bundle/php-lint.log"
ln -s "$release" /opt/meriendax/current.next
mv -Tf /opt/meriendax/current.next /opt/meriendax/current
install -m 0644 "$bundle/meriendax.pool.conf" /etc/php/8.4/fpm/pool.d/meriendax.conf
# Primera validación: base aislada. El cambio a los datos reales es un paso explícito.
sed -i 's@/var/lib/meriendax$@/var/lib/meriendax/build/test-deployment@' /etc/php/8.4/fpm/pool.d/meriendax.conf
install -m 0644 "$bundle/nginx.conf" /etc/nginx/sites-available/meriendax
# Impedir el acceso de usuarios durante las pruebas y la importación de datos.
sed -i '/server_name _;/a\    allow 127.0.0.1;\n    allow ::1;\n    deny all;' /etc/nginx/sites-available/meriendax
if test -L /etc/nginx/sites-enabled/default; then mv /etc/nginx/sites-enabled/default "$bundle/nginx-default-before"; fi
ln -sf /etc/nginx/sites-available/meriendax /etc/nginx/sites-enabled/meriendax
php-fpm8.4 -t
nginx -t
systemctl enable php8.4-fpm nginx
systemctl reload php8.4-fpm
systemctl reload nginx
echo "Instalación preparada con datos de prueba y acceso solo local: $release"
