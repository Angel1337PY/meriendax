<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
require dirname(__DIR__).'/app/catalog.php';
$options=getopt('',['data-dir:','apply']);$dir=$options['data-dir'] ?? '';
if(!is_string($dir) || !is_file($dir.'/meriendax.sqlite'))throw new RuntimeException('Indicar una base existente con --data-dir.');
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=15000');$db->exec('PRAGMA foreign_keys=ON');
$venues=$db->prepare('SELECT id FROM venues WHERE trim(name)=? COLLATE NOCASE');$venues->execute(['Coco Loli']);$venues=$venues->fetchAll();
if(count($venues)!==1)throw new RuntimeException('No se encontró un único local Coco Loli.');
$find=$db->prepare('SELECT id,name,unit_price FROM products WHERE venue_id=? AND name=? COLLATE NOCASE');$plan=[];
foreach(coco_loli_products() as $p){
    if(!str_starts_with($p['name'],'Açaí de '))continue;
    $find->execute([$venues[0]['id'],$p['name']]);$matches=$find->fetchAll();
    if(count($matches)!==1)throw new RuntimeException('Artículo ausente o duplicado: '.$p['name']);
    $row=$matches[0];$plan[]=['id'=>(int)$row['id'],'name'=>$row['name'],'old'=>(int)$row['unit_price'],'new'=>$p['unit_price']];
}
if(count($plan)!==25)throw new RuntimeException('Se esperaban 25 presentaciones de açaí.');
if(!isset($options['apply'])){echo json_encode($plan,JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";exit;}
$backup=$dir.'/before-acai-prices-'.date('Ymd-His').'-'.bin2hex(random_bytes(4)).'.sqlite';
$db->exec('VACUUM INTO '.$db->quote($backup));
function fingerprint(PDO $db,string $sql,array $params=[]):string{
    $hash=hash_init('sha256');$s=$db->prepare($sql);$s->execute($params);
    while($row=$s->fetch())hash_update($hash,serialize($row));
    return hash_final($hash);
}
$ids=array_column($plan,'id');$otherSql='SELECT * FROM products WHERE id NOT IN ('.implode(',',array_fill(0,count($ids),'?')).') ORDER BY id';
$db->exec('BEGIN IMMEDIATE');
try{
    $history=fingerprint($db,'SELECT * FROM order_items ORDER BY id');
    $other=fingerprint($db,$otherSql,$ids);
    $update=$db->prepare('UPDATE products SET unit_price=? WHERE id=? AND name=? AND unit_price=?');$changed=0;
    foreach($plan as $p){$update->execute([$p['new'],$p['id'],$p['name'],$p['old']]);if($update->rowCount()!==1)throw new RuntimeException('El catálogo cambió durante la actualización.');if($p['new']!==$p['old'])$changed++;}
    if($history!==fingerprint($db,'SELECT * FROM order_items ORDER BY id') || $other!==fingerprint($db,$otherSql,$ids))throw new RuntimeException('Se detectaron cambios fuera de los precios de açaí.');
    if($db->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $db->query('PRAGMA foreign_key_check')->fetch())throw new RuntimeException('Integridad inválida.');
    $db->exec('COMMIT');
    echo json_encode(['products'=>count($plan),'changed'=>$changed,'historical_order_items'=>'unchanged','other_products'=>'unchanged','integrity'=>'ok','backup'=>$backup],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";
}catch(Throwable $ex){$db->exec('ROLLBACK');throw $ex;}
