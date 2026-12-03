#!/bin/bash
set -euo pipefail
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
source_root=${1:-$(cd -- "$(dirname -- "$0")/../.." && pwd)}
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y composer php-xml php-mbstring fonts-dejavu-core curl unzip python3
install -d -m 0755 /opt/meriendax/reporting /opt/meriendax/reporting/bin /opt/meriendax/reporting/java
install -m 0644 "$source_root/composer.json" "$source_root/composer.lock" /opt/meriendax/reporting/
COMPOSER_ALLOW_SUPERUSER=1 composer install --working-dir=/opt/meriendax/reporting --no-dev --prefer-dist --no-interaction --no-plugins --no-scripts
python3 - "$source_root/packaging/linux/jasper-runtime.json" <<'PY'
import hashlib,json,os,subprocess,sys,tarfile,tempfile
from pathlib import Path
metadata=json.loads(Path(sys.argv[1]).read_text())
root=Path('/opt/meriendax/reporting/java')
with tempfile.TemporaryDirectory(prefix='meriendax-java-') as work:
    archive=Path(work)/'java.tar.gz'
    subprocess.run(['curl','-fsSL','--connect-timeout','15','--max-time','300',metadata['java_url'],'-o',str(archive)],check=True)
    assert hashlib.sha256(archive.read_bytes()).hexdigest()==metadata['java_sha256']
    with tarfile.open(archive) as tar:
        members=tar.getmembers()
        for entry in members:
            assert not entry.name.startswith('/') and '..' not in Path(entry.name).parts
        name=members[0].name.split('/')[0]
        if not (root/name).exists():tar.extractall(root,filter='data')
    link=root/'current.next'
    link.symlink_to(root/name)
    os.replace(link,root/'current')
PY
install -m 0755 "$source_root/packaging/linux/jasperstarter" /opt/meriendax/reporting/bin/jasperstarter
pool=/etc/php/8.4/fpm/pool.d/meriendax.conf
grep -Fq 'env[MERIENDAX_JASPER_AUTOLOAD]' "$pool" || printf '\nenv[MERIENDAX_JASPER_AUTOLOAD] = /opt/meriendax/reporting/vendor/autoload.php\n' >> "$pool"
grep -Fq 'env[MERIENDAX_JASPER_BIN]' "$pool" || printf 'env[MERIENDAX_JASPER_BIN] = /opt/meriendax/reporting/bin\n' >> "$pool"
php-fpm8.4 -t
systemctl reload php8.4-fpm
/opt/meriendax/reporting/bin/jasperstarter -V
