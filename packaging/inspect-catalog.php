<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') exit;
$dir = $argv[1] ?? throw new RuntimeException('Falta la carpeta de datos.');
$file = rtrim($dir,'/\\').'/meriendax.sqlite';
if (!is_file($file)) throw new RuntimeException('No se encontró la base existente.');
$pdo = new PDO('sqlite:'.$file,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$pdo->exec('PRAGMA query_only=ON');
$venues = $pdo->query('SELECT v.id,v.name,v.active,(SELECT COUNT(*) FROM products p WHERE p.venue_id=v.id) product_count FROM venues v ORDER BY id')->fetchAll();
$products = $pdo->query("SELECT p.id,p.venue_id,p.name,p.description,p.unit_price,p.active FROM products p JOIN venues v ON v.id=p.venue_id WHERE trim(v.name)='TIENDITA IPORAVE C9' COLLATE NOCASE ORDER BY p.id")->fetchAll();
echo json_encode(compact('venues','products'),JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
