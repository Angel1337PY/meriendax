<?php
declare(strict_types=1);
$testDir = dirname(__DIR__).'/build/catalog-'.bin2hex(random_bytes(8));
mkdir($testDir,0700,true);
putenv('MERIENDAX_DATA_DIR='.$testDir);
require dirname(__DIR__).'/app/database.php';
function verify(bool $condition, string $message): void { if (!$condition) throw new RuntimeException($message); echo "OK: $message\n"; }

// Simular una base anterior con un local creado manualmente y pedidos existentes.
$legacy = new PDO('sqlite:'.$testDir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$legacy->exec('PRAGMA foreign_keys=ON');
$legacy->exec(file_get_contents(dirname(__DIR__).'/database.sql'));
$legacy->exec('DROP TABLE product_photos');
$legacy->exec('PRAGMA user_version=1');
$legacy->exec("INSERT INTO users(name,password_hash,is_admin) VALUES('Prueba','hash-de-prueba',1)");
$legacy->exec("INSERT INTO users(name,password_hash,is_admin) VALUES('ANGEL','hash-de-prueba',0)");
$legacy->exec("INSERT INTO rounds(collector_id,venue_id,venue_name) VALUES(1,1,'Local original')");
$legacy->exec('INSERT INTO orders(round_id,user_id,paid_amount) VALUES(1,1,5000)');
$legacy->exec("INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES(1,1,'Nombre histórico',5000,2)");
$legacy->exec("INSERT INTO venues(name) VALUES('COCO LOLI')");
$legacy->exec("INSERT INTO products(venue_id,name,description,unit_price,active) VALUES(2,'Brownie','Edición manual',6500,0)");
$db = db();
verify((int)$db->query("SELECT is_admin FROM users WHERE name='ANGEL'")->fetchColumn() === 1,'Promueve a ANGEL existente');
verify((int)$db->query("SELECT is_admin FROM users WHERE name='Prueba'")->fetchColumn() === 0,'Reemplaza la asignación anterior de administrador');
verify((int)$db->query('SELECT COUNT(*) FROM users WHERE length(auth_token)=64')->fetchColumn() === 2,'Inicializa credenciales de sesión para las cuentas existentes');
$db->exec("UPDATE users SET is_admin=1 WHERE name='Prueba'");
apply_management_update($db);
apply_operations_update($db);
verify((int)$db->query("SELECT is_admin FROM users WHERE name='Prueba'")->fetchColumn() === 1,'Las actualizaciones no revocan administradores delegados');
verify((int)$db->query("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='product_photos'")->fetchColumn() === 1,'Actualiza una base anterior para admitir fotos');
verify((int)$db->query('SELECT COUNT(*) FROM venues')->fetchColumn() === 2,'Reutiliza Coco Loli existente sin duplicar el local');
verify((int)$db->query('SELECT COUNT(*) FROM products WHERE venue_id=2')->fetchColumn() === 89,'Carga las 89 variantes del menú');
verify($db->query("SELECT description FROM products WHERE venue_id=2 AND name='Brownie'")->fetchColumn() === 'Edición manual','Conserva descripción editada');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Brownie'")->fetchColumn() === 6500,'Conserva precio editado');
verify((int)$db->query("SELECT active FROM products WHERE venue_id=2 AND name='Brownie'")->fetchColumn() === 0,'No reactiva artículos existentes');
verify((int)$db->query('SELECT SUM(unit_price) FROM products WHERE venue_id=2')->fetchColumn() === 1246500,'Suma de precios del catálogo (incluye la edición manual)');
verify((int)$db->query("SELECT COUNT(*) FROM products WHERE venue_id=2 AND name LIKE 'Açaí%' AND name LIKE '%170 ml'")->fetchColumn() === 4,'No ofrece combinaciones de 170 ml sin precio');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Batido de Banana - 500 ml'")->fetchColumn() === 20000,'Batido de 500 ml a G. 20.000');
verify((int)$db->query("SELECT unit_price FROM products WHERE venue_id=2 AND name='Helado a granel - Isopor 1 kg'")->fetchColumn() === 38000,'Helado a granel de 1 kg a G. 38.000');
import_coco_loli($db);
verify((int)$db->query('SELECT COUNT(*) FROM products WHERE venue_id=2')->fetchColumn() === 89,'Importación repetida sin duplicados');
verify((int)$db->query('SELECT COUNT(*) FROM catalog_imports')->fetchColumn() === 1,'Registra la importación una sola vez');
verify((int)$db->query('SELECT SUM(quantity*unit_price) FROM order_items')->fetchColumn() === 10000,'Conserva el total del pedido histórico');
verify((int)$db->query('SELECT paid_amount FROM orders WHERE id=1')->fetchColumn() === 5000,'Conserva el pago');
verify($db->query('SELECT status FROM rounds WHERE id=1')->fetchColumn() === 'open','No altera el levante activo');
verify((int)$db->query('PRAGMA user_version')->fetchColumn() === 1,'Mantiene compatibilidad con el ejecutable en uso');
verify($db->query('PRAGMA integrity_check')->fetchColumn() === 'ok','Integridad SQLite');
verify($db->query('PRAGMA foreign_key_check')->fetch() === false,'Claves foráneas válidas');
