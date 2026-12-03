<?php
declare(strict_types=1);
$mode=$argv[1] ?? '';$dir=$argv[2] ?? '';
if(!str_contains(str_replace('\\','/',$dir),'/build/cleanup-test-'))throw new RuntimeException('Usar carpeta aislada de prueba.');
if(!is_dir($dir))mkdir($dir,0700,true);
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$db->exec('PRAGMA foreign_keys=ON');
if($mode==='prepare'){
    $db->exec(file_get_contents(dirname(__DIR__).'/database.sql'));
    $db->exec("INSERT INTO users(name,password_hash) VALUES('ANGEL','hash'),('Cliente real','hash'),('PRUEBA A','hash'),('otro prueba B','hash')");
    require dirname(__DIR__).'/app/updates.php';require dirname(__DIR__).'/app/operations.php';
    apply_management_update($db);apply_operations_update($db);
    $db->exec("INSERT INTO rounds(collector_id,venue_id,venue_name) VALUES(1,1,'Local real')");
    $db->exec('INSERT INTO orders(round_id,user_id,paid_amount) VALUES(1,2,4000),(1,3,1000),(1,4,2000)');
    $db->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Artículo real',5000,2),(2,1,'Artículo prueba',5000,1),(3,2,'Otro artículo prueba',5000,1)");
    echo "Base de prueba preparada.\n";exit;
}
function check(bool $ok,string $message):void{if(!$ok)throw new RuntimeException($message);echo "OK: $message\n";}
check((int)$db->query("SELECT COUNT(*) FROM users WHERE instr(lower(name),'prueba')>0")->fetchColumn()===0,'Elimina coincidencias sin distinguir mayúsculas');
check((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()===2,'Conserva usuarios ajenos a la eliminación');
check((int)$db->query('SELECT COUNT(*) FROM orders')->fetchColumn()===1 && (int)$db->query('SELECT paid_amount FROM orders WHERE id=1')->fetchColumn()===4000,'Conserva pedido y pago de usuario real');
check((int)$db->query('SELECT COUNT(*) FROM order_items')->fetchColumn()===1,'Elimina líneas asociadas por cascada');
check($db->query('SELECT status FROM rounds WHERE id=1')->fetchColumn()==='open','La recepción continúa abierta');
check(count(glob($dir.'/meriendax.sqlite.backup-cleanup-prueba-*'))===1,'Respaldo previo disponible e idempotencia');
check($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && !$db->query('PRAGMA foreign_key_check')->fetch(),'Integridad verificada');
