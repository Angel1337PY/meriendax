<?php
declare(strict_types=1);
$dir=dirname(__DIR__).'/build/repeat-migration-'.bin2hex(random_bytes(8));mkdir($dir,0700,true);
putenv('MERIENDAX_DATA_DIR='.$dir);
require dirname(__DIR__).'/app/updates.php';require dirname(__DIR__).'/app/operations.php';
$legacy=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$legacy->exec('PRAGMA foreign_keys=ON');
$legacy->exec(file_get_contents(dirname(__DIR__).'/database.sql'));
$legacy->exec('PRAGMA user_version=1');
$legacy->exec("INSERT INTO users(name,password_hash) VALUES('ANGEL','hash-prueba'),('Cliente','hash-prueba')");
apply_management_update($legacy);apply_operations_update($legacy);apply_round_observation_update($legacy);
$legacy->exec("INSERT INTO rounds(collector_id,venue_id,venue_name) VALUES(1,1,'Recepción abierta')");
$legacy->exec("INSERT INTO orders(round_id,user_id,paid_amount,status,cancelled_by,cancelled_at) VALUES(1,1,3000,'cancelled',1,'2026-11-20 10:39:08')");
$legacy->exec("INSERT INTO orders(round_id,user_id,paid_amount) VALUES(1,2,5000)");
$legacy->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Artículo histórico',5000,2),(2,2,'Pedido ajeno',5000,1)");
$before=$legacy->query('SELECT * FROM orders ORDER BY id')->fetchAll();$items=$legacy->query('SELECT * FROM order_items ORDER BY id')->fetchAll();
require dirname(__DIR__).'/app/database.php';
$db=db();
function verify(bool $value,string $message):void{if(!$value)throw new RuntimeException($message);echo "OK: $message\n";}
verify($before===$db->query('SELECT * FROM orders ORDER BY id')->fetchAll(),'Migración conserva todos los datos de pedidos activos y cancelados');
verify($items===$db->query('SELECT * FROM order_items ORDER BY id')->fetchAll(),'Migración no elimina líneas por cascada');
verify((int)$db->query('PRAGMA foreign_keys')->fetchColumn()===1,'Claves foráneas quedan habilitadas');
$db->exec('INSERT INTO orders(round_id,user_id) VALUES(1,1)');
verify((int)$db->query('SELECT COUNT(*) FROM orders WHERE round_id=1 AND user_id=1')->fetchColumn()===2,'Admite pedido nuevo sin sobrescribir el cancelado');
$blocked=false;try{$db->exec('INSERT INTO orders(round_id,user_id) VALUES(1,1)');}catch(PDOException $ex){$blocked=str_contains($ex->getMessage(),'UNIQUE');}
verify($blocked,'Índice impide dos pedidos activos de la misma persona');
apply_repeat_orders_update($db);
verify((int)$db->query('SELECT COUNT(*) FROM orders')->fetchColumn()===3,'Migración repetida no altera el historial');
verify(count(glob($dir.'/meriendax.sqlite.backup-repeat-orders-*'))===1,'Crea una copia de respaldo antes de migrar');
verify($db->query('PRAGMA foreign_key_check')->fetch()===false && $db->query('PRAGMA integrity_check')->fetchColumn()==='ok','Integridad de la base migrada');
