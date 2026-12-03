<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') { http_response_code(404); exit; }
$dataDir = $argv[1] ?? throw new RuntimeException('Indicar la carpeta de datos de MeriendaX.');
$database = rtrim($dataDir,'/\\').'/meriendax.sqlite';
if (!is_file($database)) throw new RuntimeException('No se encontró la base existente; no se modificó nada.');
$existing = new PDO('sqlite:'.$database,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$existing->exec('PRAGMA busy_timeout=10000');
$backup = $database.'.backup-'.date('Ymd-His').'-'.bin2hex(random_bytes(3));
$existing->exec('VACUUM INTO '.$existing->quote($backup));
$existing = null;
putenv('MERIENDAX_DATA_DIR='.$dataDir);
require dirname(__DIR__).'/app/database.php';
$db = db();
$query = $db->query("SELECT v.id,v.name,COUNT(p.id) products FROM venues v LEFT JOIN products p ON p.venue_id=v.id WHERE trim(v.name)='Coco Loli' COLLATE NOCASE GROUP BY v.id");
echo json_encode(['backup'=>$backup,'venues'=>$query->fetchAll(),'integrity'=>$db->query('PRAGMA integrity_check')->fetchColumn()], JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
