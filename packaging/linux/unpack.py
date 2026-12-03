#!/usr/bin/env python3
"""Validate a MeriendaX package before extracting any application files."""
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import zipfile

archive, destination = map(Path, sys.argv[1:3])
pattern = re.compile(r'^(?:index\.php|photo\.php|database\.sql|app/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_.-]+\.php|reports/[A-Za-z0-9_.-]+\.jrxml|assets/[A-Za-z0-9_.-]+\.(?:css|js))$')
with zipfile.ZipFile(archive) as package:
    entries = package.infolist()
    names = [entry.filename for entry in entries]
    if len(entries) > 301 or len(names) != len(set(names)) or sum(entry.file_size for entry in entries) > 20 * 1024 * 1024:
        raise ValueError('Package exceeds limits or contains duplicate entries')
    for entry in entries:
        if entry.file_size > 5 * 1024 * 1024 or (entry.filename != 'meriendax-update.json' and not pattern.fullmatch(entry.filename)):
            raise ValueError('Invalid package entry')
    manifest = json.loads(package.read('meriendax-update.json'))
    files = manifest['files']
    if manifest.get('format') != 1 or manifest.get('minimum_host_api', 2) > 1 or set(names) != set(files) | {'meriendax-update.json'}:
        raise ValueError('Invalid package manifest')
    canonical = ''.join(f'{name}={files[name]}\n' for name in sorted(files))
    release = hashlib.sha256(canonical.encode()).hexdigest()
    if release != manifest.get('release_id'):
        raise ValueError('Invalid release identifier')
    content = {name: package.read(name) for name in names}
    for name, expected in files.items():
        if hashlib.sha256(content[name]).hexdigest() != expected:
            raise ValueError(f'Invalid checksum: {name}')
    target = destination / release
    if target.exists():
        for name, data in content.items():
            if not (target / name).is_file() or (target / name).read_bytes() != data:
                raise ValueError('Existing release does not match package')
    else:
        destination.mkdir(parents=True, exist_ok=True)
        stage = Path(tempfile.mkdtemp(prefix='.stage-', dir=destination))
        stage.chmod(0o755)
        for name, data in content.items():
            path = stage / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
            path.chmod(0o644)
        os.rename(stage, target)
    print(target)
