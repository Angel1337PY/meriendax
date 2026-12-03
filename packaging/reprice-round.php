<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
date_default_timezone_set('America/Asuncion');
$options=getopt('',['data-dir:','round:','day:','apply']);
$dir=$options['data-dir'] ?? '';$roundId=filter_var($options['round'] ?? null,FILTER_VALIDATE_INT);$day=$options['day'] ?? '';
if(!is_string($dir) || !is_file($dir.'/meriendax.sqlite') || !$roundId || $roundId<1 || !is_string($day) || !preg_match('/^\d{4}-\d{2}-\d{2}$/D',$day))throw new RuntimeException('Indicar --data-dir, --round y --day YYYY-MM-DD.');
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=15000');$db->exec('PRAGMA foreign_keys=ON');
$s=$db->prepare("SELECT * FROM rounds WHERE id=? AND substr(created_at,1,10)=? AND status<>'cancelled'");$s->execute([$roundId,$day]);
$round=$s->fetch();$s->closeCursor();if(!$round)throw new RuntimeException('El pedido no corresponde a la fecha indicada o está cancelado.');
function price_plan(PDO $db,int $roundId):array{
    $s=$db->prepare("SELECT i.id,i.order_id,i.product_id,i.product_name,i.quantity,i.unit_price old_price,p.unit_price new_price FROM order_items i JOIN orders o ON o.id=i.order_id JOIN products p ON p.id=i.product_id JOIN rounds r ON r.id=o.round_id WHERE o.round_id=? AND o.status='active' AND p.venue_id=r.venue_id AND i.unit_price<>p.unit_price ORDER BY i.id");
    $s->execute([$roundId]);return $s->fetchAll();
}
function fingerprint_rows(PDO $db,string $sql,array $params=[]):string{
    $hash=hash_init('sha256');$s=$db->prepare($sql);$s->execute($params);while($row=$s->fetch())hash_update($hash,serialize($row));return hash_final($hash);
}
function active_total(PDO $db,int $roundId):int{
    $s=$db->prepare("SELECT COALESCE(SUM(i.quantity*i.unit_price),0) FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.round_id=? AND o.status='active'");$s->execute([$roundId]);return (int)$s->fetchColumn();
}
$plan=price_plan($db,$roundId);
if(!isset($options['apply'])){echo json_encode(['round'=>$roundId,'day'=>$day,'changes'=>$plan],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";exit;}
if(!$plan){echo json_encode(['round'=>$roundId,'changed_lines'=>0,'message'=>'Los precios ya coinciden con el catálogo.'])."\n";exit;}
$backup=$dir.'/before-reprice-round-'.$roundId.'-'.date('Ymd-His').'-'.bin2hex(random_bytes(4)).'.sqlite';$db->exec('VACUUM INTO '.$db->quote($backup));
$db->exec('BEGIN IMMEDIATE');
try{
    $current=$db->prepare('SELECT * FROM rounds WHERE id=?');$current->execute([$roundId]);
    if($current->fetch()!==$round || price_plan($db,$roundId)!==$plan)throw new RuntimeException('El pedido o el catálogo cambiaron; volver a revisar antes de aplicar.');
    $current->closeCursor();
    $protected=[];
    foreach($db->query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT IN ('orders','order_items') ORDER BY name")->fetchAll(PDO::FETCH_COLUMN) as $table){
        $sql='SELECT * FROM "'.str_replace('"','""',$table).'" ORDER BY rowid';$protected[$sql]=fingerprint_rows($db,$sql);
    }
    $ids=array_column($plan,'id');$otherSql='SELECT * FROM order_items WHERE id NOT IN ('.implode(',',array_fill(0,count($ids),'?')).') ORDER BY id';
    $other=fingerprint_rows($db,$otherSql,$ids);$orders=$db->query('SELECT * FROM orders ORDER BY id')->fetchAll();
    $before=active_total($db,$roundId);$delta=0;$affected=[];
    $update=$db->prepare('UPDATE order_items SET unit_price=? WHERE id=? AND unit_price=?');
    foreach($plan as $line){$update->execute([$line['new_price'],$line['id'],$line['old_price']]);if($update->rowCount()!==1)throw new RuntimeException('No se actualizó una de las líneas.');$delta+=($line['new_price']-$line['old_price'])*$line['quantity'];$affected[(int)$line['order_id']]=true;}
    $stamp=$db->prepare("UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=?");
    foreach(array_keys($affected) as $id){
        $s=$db->prepare('SELECT COALESCE(SUM(quantity*unit_price),0) FROM order_items WHERE order_id=?');$s->execute([$id]);
        if((int)$s->fetchColumn()>1000000000)throw new RuntimeException('El total de un pedido supera el límite de la aplicación.');$s->closeCursor();$stamp->execute([$id]);
    }
    $after=active_total($db,$roundId);
    if($after!==$before+$delta || fingerprint_rows($db,$otherSql,$ids)!==$other)throw new RuntimeException('La comprobación de totales o de otras líneas falló.');
    foreach($protected as $sql=>$hash)if(fingerprint_rows($db,$sql)!==$hash)throw new RuntimeException('Cambió una tabla fuera de las líneas del pedido.');
    $afterOrders=$db->query('SELECT * FROM orders ORDER BY id')->fetchAll();
    foreach($afterOrders as $i=>&$order)if(isset($affected[(int)$order['id']]))$order['updated_at']=$orders[$i]['updated_at'];unset($order);
    if($orders!==$afterOrders)throw new RuntimeException('Los pagos u otros datos de pedidos cambiaron.');
    if($db->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $db->query('PRAGMA foreign_key_check')->fetch())throw new RuntimeException('Integridad inválida.');
    $db->exec('COMMIT');
    echo json_encode(['round'=>$roundId,'day'=>$day,'changed_lines'=>count($plan),'affected_orders'=>count($affected),'before_total'=>$before,'after_total'=>$after,'difference'=>$delta,'payments'=>'unchanged','other_records'=>'unchanged','integrity'=>'ok','backup'=>$backup,'changes'=>$plan],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";
}catch(Throwable $ex){$db->exec('ROLLBACK');throw $ex;}
