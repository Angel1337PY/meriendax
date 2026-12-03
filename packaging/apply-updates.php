<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') { http_response_code(404); exit; }
$dataDir = $argv[1] ?? throw new RuntimeException('Falta la carpeta de datos.');
$path = rtrim($dataDir,'/\\').'/meriendax.sqlite';
if (!is_file($path)) throw new RuntimeException('Base existente no encontrada.');
$connection = new PDO('sqlite:'.$path,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$connection->exec('PRAGMA busy_timeout=10000');
$backup = $path.'.backup-'.date('Ymd-His').'-'.bin2hex(random_bytes(3));
$connection->exec('VACUUM INTO '.$connection->quote($backup));
$connection = null;
putenv('MERIENDAX_DATA_DIR='.$dataDir);
require dirname(__DIR__).'/app/database.php';
$db = db();
echo json_encode(['backup'=>$backup,'administrators'=>$db->query('SELECT id,name FROM users WHERE is_admin=1')->fetchAll(),'integrity'=>$db->query('PRAGMA integrity_check')->fetchColumn()], JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
