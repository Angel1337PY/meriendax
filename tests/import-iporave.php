<?php
declare(strict_types=1);
$mode=$argv[1] ?? '';$dir=$argv[2] ?? '';
if(!str_contains(str_replace('\\','/',$dir),'/build/import-test-'))throw new RuntimeException('Usar una carpeta de prueba aislada.');
if($mode==='prepare'){
    if(!is_dir($dir))mkdir($dir,0700,true);
    $db=new PDO('sqlite:'.$dir.'/meriendax.sqlite');$db->exec('PRAGMA foreign_keys=ON');
    $db->exec(file_get_contents(dirname(__DIR__).'/database.sql'));
    $db->exec("INSERT INTO venues(name) VALUES('TIENDITA IPORAVE C9')");
    $db->exec("INSERT INTO users(name,password_hash) VALUES('Cliente prueba','hash-de-prueba')");
    $db->exec("INSERT INTO rounds(collector_id,venue_id,venue_name) VALUES(1,1,'Local anterior')");
    $db->exec('INSERT INTO orders(round_id,user_id,paid_amount) VALUES(1,1,3000)');
    $db->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Empanada histórica',5000,2)");
    echo "Base aislada preparada.\n";exit;
}
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite');
function verify(bool $condition,string $message):void {if(!$condition)throw new RuntimeException($message);echo "OK: $message\n";}
verify((int)$db->query('SELECT COUNT(*) FROM products WHERE venue_id=2')->fetchColumn()===105,'105 artículos y variantes importados sin duplicar');
verify((int)$db->query('SELECT COUNT(*) FROM products WHERE venue_id=1')->fetchColumn()===3,'Otros locales conservados');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Pancitos chips'")->fetchColumn()===500,'Pancitos chips a G. 500');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Galletita integral'")->fetchColumn()===1500,'Galletita integral a G. 1.500');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Pizza de Bacon y cheddar'")->fetchColumn()===55000,'Pizza de bacon y cheddar a G. 55.000');
verify((int)$db->query("SELECT COUNT(*) FROM products WHERE venue_id=2 AND name LIKE 'Ravioles%'")->fetchColumn()===9,'Variantes de ravioles y salsas diferenciadas');
verify((int)$db->query('SELECT SUM(quantity*unit_price) FROM order_items')->fetchColumn()===10000,'Total histórico conservado');
verify((int)$db->query('SELECT paid_amount FROM orders WHERE id=1')->fetchColumn()===3000,'Pago conservado');
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok','Integridad SQLite');
$rows=require dirname(__DIR__).'/packaging/iporave-menu.php';$counts=[];foreach($rows as $row)$counts[$row['source_page']]=($counts[$row['source_page']]??0)+1;
verify($counts===[1=>30,2=>10,3=>17,4=>8,5=>12,6=>15,7=>13],'Recuento de artículos por cada página del PDF');
