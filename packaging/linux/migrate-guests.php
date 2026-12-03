<?php
declare(strict_types=1);
if (PHP_SAPI!=='cli') exit(1);
$options=getopt('',['app:','data-dir:']);
$app=$options['app'] ?? ''; $dir=$options['data-dir'] ?? '';
if (!is_file($app.'/app/database.php') || !is_file($dir.'/meriendax.sqlite')) throw new RuntimeException('Indicar aplicación y datos existentes.');
putenv('MERIENDAX_DATA_DIR='.$dir);
$before=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$snapshots=[];
foreach (['users','venues','products','rounds','orders','order_items','product_photos','delivery_received'] as $table) {
    $columns=array_column($before->query('PRAGMA table_info('.$table.')')->fetchAll(),'name');
    $select='SELECT '.implode(',',$columns).' FROM '.$table.' ORDER BY '.implode(',',$columns);
    $snapshots[$table]=[$select,hash('sha256',serialize($before->query($select)->fetchAll()))];
}
$before=null;
require $app.'/app/database.php';
$after=db();
foreach ($snapshots as $table=>[$select,$digest]) if (!hash_equals($digest,hash('sha256',serialize($after->query($select)->fetchAll())))) throw new RuntimeException('Cambió el historial de '.$table);
if ((int)$after->query('PRAGMA user_version')->fetchColumn()!==2 || $after->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $after->query('PRAGMA foreign_key_check')->fetch()) throw new RuntimeException('Falló la verificación de la migración.');
echo json_encode(['schema'=>2,'history_preserved'=>array_keys($snapshots),'integrity'=>'ok'],JSON_PRETTY_PRINT)."\n";
