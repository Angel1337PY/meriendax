<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;
$dir=$argv[1] ?? throw new RuntimeException('Falta la carpeta de datos.');
$path=rtrim($dir,'/\\').'/meriendax.sqlite';
if(!is_file($path))throw new RuntimeException('Base existente no encontrada.');
$db=new PDO('sqlite:'.$path,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA query_only=ON');
$active=$db->query("SELECT r.id,r.venue_name,r.status,u.name organizer FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.status='open'")->fetchAll();
$history=$db->query('SELECT id,venue_name,status,created_at FROM rounds ORDER BY id DESC LIMIT 8')->fetchAll();
$orders=$db->query("SELECT o.id,o.round_id,u.name,o.status,o.paid_amount FROM orders o JOIN users u ON u.id=o.user_id JOIN rounds r ON r.id=o.round_id WHERE r.status='open' ORDER BY o.id")->fetchAll();
echo json_encode(compact('active','history','orders'),JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
