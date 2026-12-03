#!/bin/bash
set -euo pipefail
umask 077
new=${1:?Falta versión validada}
[[ "$new" =~ ^/opt/meriendax/releases/[a-f0-9]{64}$ ]]
old=$(readlink -f /opt/meriendax/current)
[[ "$(basename "$old")" == ca3a69fe6186* ]]
test ! -e /run/meriendax-maintenance
nginx -T 2>&1 | grep -q 'if (-f /run/meriendax-maintenance)'
python3 - "$new" <<'PY'
import hashlib,json,sys
from pathlib import Path
p=Path(sys.argv[1]);m=json.loads((p/'meriendax-update.json').read_text())
assert m['release_id']==p.name
assert all(hashlib.sha256((p/n).read_bytes()).hexdigest()==h for n,h in m['files'].items())
PY
backup=''
migrating=0
published=0
recover() {
    code=$?
    if (( code != 0 && migrating == 1 && published == 0 )); then
        cp "$backup" /var/lib/meriendax/restore-guests.sqlite
        chown meriendax:meriendax /var/lib/meriendax/restore-guests.sqlite
        chmod 0600 /var/lib/meriendax/restore-guests.sqlite
        rm -f /var/lib/meriendax/meriendax.sqlite-wal /var/lib/meriendax/meriendax.sqlite-shm
        mv -Tf /var/lib/meriendax/restore-guests.sqlite /var/lib/meriendax/meriendax.sqlite
        ln -s "$old" /opt/meriendax/current-restore-guests
        mv -Tf /opt/meriendax/current-restore-guests /opt/meriendax/current
    fi
    rm -f /run/meriendax-maintenance
    exit "$code"
}
trap recover EXIT
touch /run/meriendax-maintenance
sleep 31
stamp=$(TZ=America/Asuncion date +%Y%m%d-%H%M%S)
temporary=/var/lib/meriendax/before-guests-$stamp.sqlite
runuser -u meriendax -- php /opt/meriendax/verification/export-database.php --data-dir /var/lib/meriendax --output "$temporary"
backup=/var/backups/meriendax/"$(basename "$temporary")"
mv "$temporary" "$backup"
chown root:root "$backup"
chmod 0600 "$backup"
test "$(readlink -f /opt/meriendax/current)" = "$old"
migrating=1
runuser -u meriendax -- php /opt/meriendax/verification/migrate-guests.php --app "$new" --data-dir /var/lib/meriendax
ln -s "$new" /opt/meriendax/current-next-guests
mv -Tf /opt/meriendax/current-next-guests /opt/meriendax/current
published=1
rm -f /run/meriendax-maintenance
curl --fail --silent http://127.0.0.1/ >/dev/null
printf 'Publicado: %s\nRespaldo: %s\n' "$new" "$backup"
