<?php
declare(strict_types=1);
[$script,$mode,$url,$dir]=$argv;
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
function check(bool $ok,string $message):void{if(!$ok)throw new RuntimeException($message);echo "OK: $message\n";}
$admin=new Client();
if($mode==='setup'){
    check($admin->post('register',['name'=>'ANGEL','password'=>'claveAdmin123','computer_name'=>'PC-ADMIN'])['status']===302,'Registro con nombre de equipo declarado');
    $client=new Client();$client->headers=['X-Forwarded-For: 203.0.113.99','X-Computer-Name: EQUIPO-FALSO'];
    check($client->post('register',['name'=>'Cliente','password'=>'claveCliente123','computer_name'=>'PC-CLIENTE'])['status']===302,'Registro de segundo equipo');
    $row=$db->query("SELECT * FROM users WHERE name='Cliente'")->fetch();
    check($row['registration_ip']==='127.0.0.1' && $row['registration_computer']==='PC-CLIENTE' && $row['registration_computer_source']==='declared','IP de conexión y nombre se guardan sin confiar en cabeceras falsas');
    $auto=new Client();check($auto->post('register',['name'=>'Detección local','password'=>'claveLocal123'])['status']===302,'Registro sin nombre opcional');
    $autoRow=$db->query("SELECT * FROM users WHERE name='Detección local'")->fetch();
    check($autoRow['registration_ip']==='127.0.0.1' && $autoRow['registration_computer']!=='' && in_array($autoRow['registration_computer_source'],['local_host','reverse_dns'],true),'Detecta el equipo local cuando está disponible');
    check(str_contains($admin->request('/?page=users')['body'],'PC-CLIENTE'),'Administrador ve el equipo de registro');
    check($client->request('/?page=users')['status']===403 && $client->request('/?page=system')['status']===403,'Datos de equipos y sistema restringidos al administrador');
    check($admin->post('start',['venue_id'=>1])['status']===302,'Organiza pedido antes de actualizar');
    check($admin->post('save_order',['round_id'=>1,'user_id'=>1,'quantity'=>[1=>2],'notes'=>'Pedido conservado'])['status']===302,'Guarda pedido antes de actualizar');
    check($admin->post('payment',['round_id'=>1,'order_id'=>1,'payment_mode'=>'amount','paid_amount'=>3000,'payment_method'=>'Efectivo'])['status']===302,'Guarda cobro antes de actualizar');
    $denied=$admin->request('/__meriendax/update',['action'=>'rollback']);check($denied['status']===403,'La sesión administradora no reemplaza la clave local de actualización');
}else{
    check($admin->post('login',['name'=>'ANGEL','password'=>'claveAdmin123'])['status']===302,'La cuenta y contraseña sobreviven a las actualizaciones');
    check((int)$db->query('SELECT paid_amount FROM orders WHERE id=1')->fetchColumn()===3000,'Conserva cobro previo');
    check((int)$db->query('SELECT quantity FROM order_items WHERE order_id=1')->fetchColumn()===2,'Conserva cantidades previas');
    if($mode==='after-good'){
        check(str_contains($admin->request()['body'],'VERSION-HOT-A'),'La siguiente solicitud ejecuta el PHP actualizado');
        check(str_contains($admin->request('/assets/style.css')['body'],'HOT-CSS-A'),'Los recursos cambian sin reiniciar');
        check((int)$db->query("SELECT COUNT(*) FROM sqlite_master WHERE name='hot_schema_a'")->fetchColumn()===1,'Aplica migración validada');
        $client=new Client();$client->post('login',['name'=>'Cliente','password'=>'claveCliente123']);
        check($client->post('save_order',['round_id'=>1,'user_id'=>2,'quantity'=>[1=>1],'notes'=>'Creado después de actualizar'])['status']===302,'Admite pedidos nuevos después de actualizar');
        $admin->post('payment',['round_id'=>1,'order_id'=>2,'payment_mode'=>'amount','paid_amount'=>1000,'payment_method'=>'Transferencia']);
    }
    if($mode==='rollback')check(!str_contains($admin->request()['body'],'VERSION-HOT-A'),'Vuelve al código anterior');
    if($mode==='failure'){
        check(str_contains($admin->request()['body'],'VERSION-HOT-A'),'Una actualización fallida mantiene la versión activa');
        check((int)$db->query("SELECT COUNT(*) FROM sqlite_master WHERE name='hot_failed_migration'")->fetchColumn()===0,'Revierte cambios parciales de una migración fallida');
    }
    if($mode!=='after-good'){
        check((int)$db->query('SELECT COUNT(*) FROM orders')->fetchColumn()===2 && (int)$db->query('SELECT SUM(paid_amount) FROM orders')->fetchColumn()===4000,'Volver de versión conserva pedidos y pagos creados después de actualizar');
    }
    check($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad después de actualizar o volver atrás');
}
