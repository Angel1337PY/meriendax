<?php
declare(strict_types=1);
$url=rtrim($argv[1] ?? '', '/'); $dir=$argv[2] ?? '';
if (parse_url($url,PHP_URL_HOST)!=='127.0.0.1' || !str_contains(str_replace('\\','/',$dir),'/build/access-')) throw new RuntimeException('Solo instancia de prueba aislada.');
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=10000');
function verify(bool $value,string $message):void { if (!$value) throw new RuntimeException($message); echo "OK: $message\n"; }
if (($argv[3] ?? '')==='--restart') {
    $client=new Client();
    verify($client->post('login',['name'=>'Operador','password'=>'claveCorrecta123'])['status']===429,'El bloqueo sobrevive al reinicio del servidor y una sesión nueva');
    verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok','Integridad SQLite después de reiniciar'); exit;
}
verify((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()===0,'Base aislada vacía');
$admin=new Client(); $person=new Client(); $guest=new Client();
$admin->post('register',['name'=>'Responsable','password'=>'claveAdmin123']);
$person->post('register',['name'=>'Operador','password'=>'claveCorrecta123','is_admin'=>1,'approval_status'=>'approved']);
$angel=new Client(); $angel->post('register',['name'=>'ANGEL','password'=>'claveAngel123']);
verify((int)$db->query('SELECT SUM(is_admin) FROM users')->fetchColumn()===0,'Ningún nombre ni campo enviado concede rol de administrador');
verify((int)$db->query("SELECT COUNT(*) FROM users WHERE approval_status='pending'")->fetchColumn()===3,'Todos los registros quedan pendientes');
verify(str_contains($person->post('login',['name'=>'Operador','password'=>'claveCorrecta123'])['body'],'pendiente de aprobación'),'Una contraseña válida no da acceso a una cuenta pendiente');
verify(str_contains($person->post('start',['venue_id'=>1])['body'],'Iniciá sesión'),'Cuenta pendiente no escribe pedidos');
verify(str_contains($guest->post('approve_user',['user_id'=>2])['body'],'Iniciá sesión'),'Invitado no puede aprobar usuarios');
$db->exec("UPDATE users SET is_admin=1,approval_status='approved' WHERE id=1");
verify($admin->post('login',['name'=>'Responsable','password'=>'claveAdmin123'])['status']===302,'Administrador asignado en base sin depender del nombre');
verify(str_contains($admin->request('/?page=users')['body'],'Aprobar acceso'),'Mantenimiento muestra solicitudes de acceso');
verify(str_contains($admin->post('user_role',['user_id'=>2,'is_admin'=>1])['body'],'Aprobá la cuenta'),'No se promueve una cuenta sin aprobar');
verify($admin->post('approve_user',['user_id'=>2])['status']===302,'Administrador aprueba registro');
verify($person->post('login',['name'=>'Operador','password'=>'claveCorrecta123'])['status']===302,'Cuenta aprobada puede ingresar');
verify(str_contains($person->post('approve_user',['user_id'=>3])['body'],'Solo los administradores'),'Usuario común no aprueba otras cuentas');
verify($person->post('start',['venue_id'=>1])['status']===302,'Usuario aprobado puede organizar recepción');
foreach (['/?page=maintenance','/?page=product&venue=1','/?page=users'] as $path) verify($person->request($path)['status']===403,'Organizador sin rol administrador no accede a '.$path);
$before=$db->query('SELECT unit_price FROM products WHERE id=1')->fetchColumn();
$person->post('venue',['name'=>'Local no autorizado','active'=>1]);
$person->post('product',['id'=>1,'venue_id'=>1,'name'=>'Alterado','description'=>'','unit_price'=>1,'active'=>1]);
$person->post('delete_product',['id'=>1]);
verify($db->query('SELECT unit_price FROM products WHERE id=1')->fetchColumn()===$before && (int)$db->query("SELECT COUNT(*) FROM venues WHERE name='Local no autorizado'")->fetchColumn()===0,'POST directo de organizador no crea locales ni altera o elimina artículos');
verify($admin->post('user_role',['user_id'=>2,'is_admin'=>1])['status']===302 && $person->request('/?page=maintenance')['status']===200,'El permiso depende del rol en base y cambia en la sesión existente');
$admin->post('user_role',['user_id'=>2,'is_admin'=>0]);
verify($person->request('/?page=maintenance')['status']===403,'Revocar administración retira inmediatamente el acceso al catálogo');
foreach (['/meriendax.sqlite','/meriendax.sqlite-wal','/data/meriendax.sqlite','/app/config.php','/database.sql','/.update-key','/../meriendax.sqlite','/%2e%2e/meriendax.sqlite','/packaging/set-admin.php'] as $path) verify(in_array($guest->request($path)['status'],[400,404],true),'Base y herramientas privadas no se exponen por HTTP: '.$path);
// Sesiones nuevas, cambios de mayúsculas y cabeceras de IP falsas no eluden el contador.
for ($i=1;$i<=5;$i++) {
    $client=new Client(); $client->headers=['X-Forwarded-For: 192.0.2.'.$i];
    $result=$client->post('login',['name'=>$i%2 ? 'OPERADOR':'operador','password'=>'incorrecta123']);
    verify($result['status']===($i===5 ? 429:200),'Intento fallido '.$i.' en sesión nueva');
}
$client=new Client(); $result=$client->post('login',['name'=>'Operador','password'=>'claveCorrecta123']);
verify($result['status']===429 && str_contains(implode('\n',$result['headers']),'Retry-After:'),'Bloqueo temporal incluye Retry-After e impide eludirlo con contraseña válida');
$key='account:'.hash('sha256','operador');
foreach ([30,60,120,240,480,900,900] as $expected) {
    $db->prepare('UPDATE login_attempts SET blocked_until=0 WHERE bucket=?')->execute([$key]);
    $client=new Client(); $client->post('login',['name'=>'Operador','password'=>'incorrecta123']);
    $stmt=$db->prepare('SELECT blocked_until-last_attempt FROM login_attempts WHERE bucket=?');$stmt->execute([$key]);
    verify((int)$stmt->fetchColumn()===$expected,'Bloqueo progresivo de '.$expected.' segundos');
    $stmt->closeCursor();
}
$db->exec('DELETE FROM login_attempts');
for ($i=1;$i<=20;$i++) {
    $client=new Client(); $result=$client->post('login',['name'=>'Inexistente '.$i,'password'=>'incorrecta123']);
    verify($result['status']===($i===20 ? 429:200),'Control por IP con nombres distintos: '.$i);
}
verify((new Client())->post('login',['name'=>'Responsable','password'=>'claveAdmin123'])['status']===429,'La cuenta válida no evita un bloqueo por IP');
$db->exec('DELETE FROM login_attempts');
for ($i=0;$i<5;$i++) (new Client())->post('login',['name'=>'Operador','password'=>'incorrecta123']);
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad y relaciones conservadas');
// Verificar migración con usuarios de una versión anterior, sin cambiar su rol.
require dirname(__DIR__).'/app/security.php';
$old=new PDO('sqlite::memory:',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$old->exec("CREATE TABLE app_updates(name TEXT PRIMARY KEY); CREATE TABLE users(id INTEGER PRIMARY KEY,name TEXT,is_admin INTEGER); INSERT INTO users VALUES(1,'Administrador existente',1),(2,'Participante existente',0)");
apply_security_update($old); apply_security_update($old);
verify((int)$old->query("SELECT COUNT(*) FROM users WHERE approval_status='approved'")->fetchColumn()===2 && (int)$old->query('SELECT SUM(is_admin) FROM users')->fetchColumn()===1,'Migración repetible conserva acceso y roles de cuentas existentes');
