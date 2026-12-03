<?php
declare(strict_types=1);
$dir=$argv[1] ?? '';
if(!is_string($dir) || !str_contains(str_replace('\\','/',$dir),'/build/reprice-') || is_file($dir.'/meriendax.sqlite'))throw new RuntimeException('Usar una carpeta aislada nueva.');
putenv('MERIENDAX_DATA_DIR='.$dir);require dirname(__DIR__).'/app/database.php';$db=db();
function verify(bool $value,string $message):void{if(!$value)throw new RuntimeException($message);echo "OK: $message\n";}
function run_reprice(string $dir,int $round,string $day):array{
    $command=[PHP_BINARY,'-n','-d','extension_dir='.ini_get('extension_dir'),'-d','extension=pdo_sqlite',dirname(__DIR__).'/packaging/reprice-round.php','--data-dir',$dir,'--round',(string)$round,'--day',$day,'--apply'];
    $pipes=[];$p=proc_open($command,[1=>['pipe','w'],2=>['pipe','w']],$pipes,null,null,['bypass_shell'=>true]);
    $out=stream_get_contents($pipes[1]);$error=stream_get_contents($pipes[2]);fclose($pipes[1]);fclose($pipes[2]);$code=proc_close($p);
    return [$code,json_decode($out,true),$out.$error];
}
$db->exec("INSERT INTO users(id,name,password_hash,is_admin,auth_token,approval_status) VALUES(1,'Persona uno','hash',0,'token1','approved'),(2,'Persona dos','hash',0,'token2','approved')");
$db->exec('UPDATE products SET unit_price=15000 WHERE id IN(1,2)');
$db->exec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at) VALUES(1,1,1,'Local anterior','closed','2026-11-26 12:00:00'),(2,1,1,'Local de hoy','closed','2026-11-27 12:00:00'),(3,1,1,'Cancelado','cancelled','2026-11-27 13:00:00')");
$db->exec("INSERT INTO orders(id,round_id,user_id,status,paid_amount,payment_method) VALUES(1,1,1,'active',0,''),(2,2,1,'active',12000,'Transferencia'),(3,2,2,'cancelled',0,''),(4,3,1,'active',0,'')");
$db->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Anterior',12000,1),(2,1,'Hoy',12000,2),(3,1,'Individual cancelado',12000,3),(4,1,'Recepción cancelada',12000,1)");
[$code,$result,$raw]=run_reprice($dir,2,'2026-11-27');verify($code===0,'Se actualiza un pedido cerrado de la fecha indicada: '.$raw);
verify($result['changed_lines']===1 && $result['before_total']===24000 && $result['after_total']===30000 && $result['difference']===6000,'Recalcula según cantidades y precios del catálogo');
verify((int)$db->query('SELECT paid_amount FROM orders WHERE id=2')->fetchColumn()===12000 && $db->query('SELECT payment_method FROM orders WHERE id=2')->fetchColumn()==='Transferencia','Conserva importes y medios de pago');
verify((int)$db->query('SELECT unit_price FROM order_items WHERE order_id=1')->fetchColumn()===12000 && (int)$db->query('SELECT unit_price FROM order_items WHERE order_id=3')->fetchColumn()===12000 && (int)$db->query('SELECT unit_price FROM order_items WHERE order_id=4')->fetchColumn()===12000,'Conserva fechas anteriores, cancelaciones y otras recepciones');
verify($db->query('SELECT status FROM rounds WHERE id=2')->fetchColumn()==='closed','No reabre la recepción');
verify(is_file($result['backup']),'Crea un respaldo antes de aplicar');
[$code,$again]=run_reprice($dir,2,'2026-11-27');verify($code===0 && $again['changed_lines']===0,'La operación es idempotente');
[$code]=run_reprice($dir,2,'2026-11-26');verify($code!==0,'Rechaza una fecha que no corresponde a la recepción');
[$code]=run_reprice($dir,3,'2026-11-27');verify($code!==0,'Rechaza una recepción cancelada');
$db->exec("INSERT INTO rounds(id,collector_id,venue_id,venue_name,status,created_at) VALUES(4,1,1,'Límite','closed','2026-11-27 14:00:00'); INSERT INTO orders(id,round_id,user_id) VALUES(5,4,1); UPDATE products SET unit_price=1000000 WHERE id IN(1,2)");
$db->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(5,1,'Límite 1',1000,999),(5,2,'Límite 2',1000,999)");
[$code]=run_reprice($dir,4,'2026-11-27');verify($code!==0 && (int)$db->query('SELECT SUM(unit_price) FROM order_items WHERE order_id=5')->fetchColumn()===2000,'Revierte todas las líneas si el total excede el límite');
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad SQLite conservada');
