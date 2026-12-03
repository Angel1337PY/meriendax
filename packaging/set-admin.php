<?php
declare(strict_types=1);
// Herramienta local: no se incluye en las rutas web ni en los paquetes de aplicación.
if (PHP_SAPI !== 'cli') { http_response_code(404); exit; }
$options=getopt('',['data-dir:','user:']);
if (!isset($options['data-dir'],$options['user']) || !is_string($options['data-dir']) || !is_string($options['user'])) {
    fwrite(STDERR,"Uso: php set-admin.php --data-dir CARPETA --user NOMBRE\n"); exit(1);
}
$file=rtrim($options['data-dir'],'/\\').'/meriendax.sqlite';
if (!is_file($file)) throw new RuntimeException('La base debe existir y estar inicializada.');
$db=new PDO('sqlite:'.$file,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$db->exec('PRAGMA busy_timeout=10000');
$stmt=$db->prepare("UPDATE users SET is_admin=1,approval_status='approved' WHERE name=?");
$stmt->execute([$options['user']]);
if (!$stmt->rowCount()) throw new RuntimeException('No existe ese usuario. Registralo primero.');
echo "Rol de administrador y acceso aprobado guardados en la base.\n";
