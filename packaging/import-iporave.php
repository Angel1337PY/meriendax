<?php
declare(strict_types=1);
if (PHP_SAPI !== 'cli') { http_response_code(404); exit; }
$dir=$argv[1] ?? throw new RuntimeException('Indicar carpeta de datos existente.');
$dryRun=in_array('--dry-run',$argv,true);
$path=rtrim($dir,'/\\').'/meriendax.sqlite';
if (!is_file($path)) throw new RuntimeException('No se encontró la base de datos existente.');
$products=require __DIR__.'/iporave-menu.php';
require_once dirname(__DIR__).'/app/pagination.php';
if(count($products)!==105) throw new RuntimeException('Cantidad inesperada de artículos del menú.');
$seen=[];
foreach($products as $product){
    $key=search_key(trim($product['name']));
    if(isset($seen[$key]) || $product['unit_price']<=0 || $product['unit_price']>1000000) throw new RuntimeException('Artículo duplicado o precio inválido.');
    $seen[$key]=true;
}
$db=new PDO('sqlite:'.$path,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=10000');$db->exec('PRAGMA foreign_keys=ON');
$venues=$db->query("SELECT id,name FROM venues WHERE trim(name)='TIENDITA IPORAVE C9' COLLATE NOCASE")->fetchAll();
if(count($venues)!==1) throw new RuntimeException('No se identificó un único local TIENDITA IPORAVE C9.');
$venue=$venues[0];
$backup=null;
if(!$dryRun){
    date_default_timezone_set('America/Asuncion');
    $backup=$path.'.backup-iporave-'.date('Ymd-His').'-'.bin2hex(random_bytes(3));
    $db->exec('VACUUM INTO '.$db->quote($backup));
    $db->exec('BEGIN IMMEDIATE');
}
try{
    $stmt=$db->prepare('SELECT id,name,unit_price FROM products WHERE venue_id=?');$stmt->execute([$venue['id']]);
    $existing=[];foreach($stmt->fetchAll() as $p)$existing[search_key(trim($p['name']))][]=$p;
    $added=[];$skipped=[];$conflicts=[];
    foreach($products as $product){
        $key=search_key(trim($product['name']));
        if(isset($existing[$key])){
            if(count($existing[$key])!==1 || (int)$existing[$key][0]['unit_price']!==$product['unit_price'])$conflicts[]=['menu'=>$product,'existing'=>$existing[$key]];
            else $skipped[]=$product['name'];
            continue;
        }
        if(!$dryRun)$db->prepare('INSERT INTO products(venue_id,name,description,unit_price,active) VALUES(?,?,?,?,1)')->execute([$venue['id'],$product['name'],$product['description'],$product['unit_price']]);
        $added[]=$product['name'];
    }
    if($conflicts && !$dryRun)throw new RuntimeException('Hay artículos existentes con precios distintos o nombres duplicados. Ejecutar --dry-run para revisarlos.');
    if(!$dryRun){
        if($db->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $db->query('PRAGMA foreign_key_check')->fetch())throw new RuntimeException('Falló la comprobación de integridad.');
        $db->exec('COMMIT');
    }
    echo json_encode(['dry_run'=>$dryRun,'venue'=>$venue,'menu_count'=>count($products),'inserted'=>count($added),'existing'=>count($skipped),'conflicts'=>$conflicts,'backup'=>$backup,'integrity'=>$db->query('PRAGMA integrity_check')->fetchColumn()],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
}catch(Throwable $ex){if(!$dryRun)$db->exec('ROLLBACK');throw $ex;}
