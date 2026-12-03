<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli')exit;
$dir=$argv[1] ?? throw new RuntimeException('Falta la carpeta de datos.');
$path=rtrim($dir,'/\\').'/meriendax.sqlite';
if(!is_file($path))throw new RuntimeException('Base existente no encontrada.');
$db=new PDO('sqlite:'.$path,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=10000');$db->exec('PRAGMA foreign_keys=ON');
$users=$db->query("SELECT u.id,u.name,u.is_admin,(SELECT COUNT(*) FROM orders o WHERE o.user_id=u.id) order_count FROM users u WHERE instr(lower(u.name),'prueba')>0 ORDER BY u.id")->fetchAll();
$rounds=$db->query("SELECT r.id,r.venue_name,r.status,u.name organizer,(SELECT COUNT(*) FROM orders o JOIN users person ON person.id=o.user_id WHERE o.round_id=r.id AND instr(lower(person.name),'prueba')=0) other_orders FROM rounds r JOIN users u ON u.id=r.collector_id WHERE instr(lower(u.name),'prueba')>0 ORDER BY r.id")->fetchAll();
$references=[];
foreach($db->query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")->fetchAll(PDO::FETCH_COLUMN) as $table){
    foreach($db->query('PRAGMA foreign_key_list("'.str_replace('"','""',$table).'")')->fetchAll() as $fk)if($fk['table']==='users')$references[]=['table'=>$table,'column'=>$fk['from']];
}
$apply=in_array('--apply',$argv,true);
if(!$apply){
    echo json_encode(['matching_users'=>count($users),'matching_orders'=>array_sum(array_column($users,'order_count')),'sample'=>array_slice($users,0,5),'organized_rounds'=>$rounds,'user_references'=>$references],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
    exit;
}
if(!$users){echo json_encode(['deleted_users'=>0,'deleted_orders'=>0,'deleted_items'=>0,'remaining_matches'=>0]),PHP_EOL;exit;}
date_default_timezone_set('America/Asuncion');
$backup=$path.'.backup-cleanup-prueba-'.date('Ymd-His').'-'.bin2hex(random_bytes(4));
$db->exec('VACUUM INTO '.$db->quote($backup));
$db->exec('BEGIN IMMEDIATE');
try{
    $db->exec('CREATE TEMP TABLE cleanup_target_users(id INTEGER PRIMARY KEY)');
    $db->exec("INSERT INTO cleanup_target_users SELECT id FROM users WHERE instr(lower(name),'prueba')>0");
    $db->exec('CREATE TEMP TABLE cleanup_target_orders(id INTEGER PRIMARY KEY)');
    $db->exec('INSERT INTO cleanup_target_orders SELECT id FROM orders WHERE user_id IN (SELECT id FROM cleanup_target_users)');
    if($db->query('SELECT id FROM rounds WHERE collector_id IN (SELECT id FROM cleanup_target_users) LIMIT 1')->fetch())throw new RuntimeException('Hay usuarios objetivo que organizan recepciones; se requiere resolver esas referencias antes de eliminar. No se modificó nada.');
    if($db->query('SELECT round_id FROM delivery_received WHERE received_by IN (SELECT id FROM cleanup_target_users) LIMIT 1')->fetch())throw new RuntimeException('Hay entregas registradas por un usuario objetivo. No se modificó nada.');
    if($db->query('SELECT id FROM orders WHERE cancelled_by IN (SELECT id FROM cleanup_target_users) AND id NOT IN (SELECT id FROM cleanup_target_orders) LIMIT 1')->fetch())throw new RuntimeException('Hay cancelaciones ajenas realizadas por un usuario objetivo. No se modificó nada.');
    $otherUsers=hash('sha256',serialize($db->query('SELECT * FROM users WHERE id NOT IN (SELECT id FROM cleanup_target_users) ORDER BY id')->fetchAll()));
    $otherOrders=hash('sha256',serialize($db->query('SELECT * FROM orders WHERE id NOT IN (SELECT id FROM cleanup_target_orders) ORDER BY id')->fetchAll()));
    $otherItems=hash('sha256',serialize($db->query('SELECT * FROM order_items WHERE order_id NOT IN (SELECT id FROM cleanup_target_orders) ORDER BY id')->fetchAll()));
    $deletedItems=(int)$db->query('SELECT COUNT(*) FROM order_items WHERE order_id IN (SELECT id FROM cleanup_target_orders)')->fetchColumn();
    $deletedOrders=$db->exec('DELETE FROM orders WHERE id IN (SELECT id FROM cleanup_target_orders)');
    $deletedUsers=$db->exec('DELETE FROM users WHERE id IN (SELECT id FROM cleanup_target_users)');
    if($otherUsers!==hash('sha256',serialize($db->query('SELECT * FROM users ORDER BY id')->fetchAll())) || $otherOrders!==hash('sha256',serialize($db->query('SELECT * FROM orders ORDER BY id')->fetchAll())) || $otherItems!==hash('sha256',serialize($db->query('SELECT * FROM order_items ORDER BY id')->fetchAll())))throw new RuntimeException('La verificación detectó cambios fuera de los registros objetivo. Se revierte la eliminación.');
    $remaining=(int)$db->query("SELECT COUNT(*) FROM users WHERE instr(lower(name),'prueba')>0")->fetchColumn();
    if($remaining!==0 || $db->query('PRAGMA foreign_key_check')->fetch() || $db->query('PRAGMA integrity_check')->fetchColumn()!=='ok')throw new RuntimeException('Falló la comprobación de integridad.');
    if((int)$db->query('SELECT COUNT(*) FROM users WHERE is_admin=1')->fetchColumn()===0)throw new RuntimeException('La eliminación dejaría el sistema sin administrador.');
    $db->exec('COMMIT');
    echo json_encode(['deleted_users'=>$deletedUsers,'deleted_orders'=>$deletedOrders,'deleted_items'=>$deletedItems,'remaining_matches'=>$remaining,'other_records'=>'unchanged','integrity'=>'ok','backup'=>$backup],JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE),PHP_EOL;
}catch(Throwable $ex){$db->exec('ROLLBACK');throw $ex;}
