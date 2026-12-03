#!/bin/bash
# Activación inicial, después de las pruebas. No sobrescribe una base existente.
set -euo pipefail
test "$(id -u)" = 0
source_dir=${1:?Indicar carpeta con meriendax-migration.sqlite y migration-manifest.json}
python3 - "$source_dir" <<'PY'
import hashlib, json, sqlite3, sys
from pathlib import Path
folder=Path(sys.argv[1])
raw=(folder/'migration-manifest.json').read_bytes()
manifest=json.loads(raw.decode('utf-16') if raw.startswith((b'\xff\xfe',b'\xfe\xff')) else raw.decode('utf-8-sig'))
database=folder/'meriendax-migration.sqlite'
assert hashlib.sha256(database.read_bytes()).hexdigest()==manifest['sha256'], 'Checksum incorrecto'
db=sqlite3.connect(f'file:{database}?mode=ro',uri=True)
assert db.execute('PRAGMA integrity_check').fetchone()[0]=='ok'
assert not db.execute('PRAGMA foreign_key_check').fetchall()
for table,count in manifest['counts'].items():
    assert table in ('users','venues','products','rounds','orders','order_items','product_photos')
    assert db.execute(f'SELECT COUNT(*) FROM {table}').fetchone()[0]==count
print('Integridad, checksum y cantidades de la migración verificados')
PY
test ! -e /var/lib/meriendax/meriendax.sqlite
install -d -m 0700 /var/backups/meriendax
install -m 0600 "$source_dir/meriendax-migration.sqlite" /var/backups/meriendax/migration-initial.sqlite
install -m 0600 -o meriendax -g meriendax "$source_dir/meriendax-migration.sqlite" /var/lib/meriendax/meriendax.sqlite
runuser -u meriendax -- env MERIENDAX_DATA_DIR=/var/lib/meriendax php -r 'require "/opt/meriendax/current/app/database.php"; db(); echo "SQLite inicializado correctamente\n";'
sed -i 's@/var/lib/meriendax/build/access-deployment@/var/lib/meriendax@;s@/var/lib/meriendax/build/test-deployment@/var/lib/meriendax@' /etc/php/8.4/fpm/pool.d/meriendax.conf
php-fpm8.4 -t
systemctl reload php8.4-fpm
curl --fail --silent http://127.0.0.1/ > /dev/null
# Retirar la restricción temporal de pruebas una vez que la base real responde.
sed -i '/^    allow 127\.0\.0\.1;/d;/^    allow ::1;/d;/^    deny all;/d' /etc/nginx/sites-available/meriendax
nginx -t
systemctl reload nginx
echo 'MeriendaX activo en el puerto 80 con los datos migrados.'
