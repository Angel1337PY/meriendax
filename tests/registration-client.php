<?php
declare(strict_types=1);
$url=rtrim($argv[1] ?? '', '/');$dir=$argv[2] ?? '';
if(parse_url($url,PHP_URL_HOST)!=='127.0.0.1' || !str_contains(str_replace('\\','/',$dir),'/build/registration-'))throw new RuntimeException('Usar una instancia aislada de registro.');
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=10000');
function verify(bool $value,string $message):void{if(!$value)throw new RuntimeException($message);echo "OK: $message\n";}
verify((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()===0,'Base aislada vacía');
$insert=$db->prepare("INSERT INTO users(name,password_hash,auth_token,approval_status,registration_ip,registration_computer,registration_computer_source) VALUES(?,?,?,'approved','192.0.2.40','EQUIPO-HISTORICO','declared')");
$insert->execute(['Histórico',password_hash('registroSeguro123',PASSWORD_DEFAULT),bin2hex(random_bytes(32))]);
$legacy=$db->query('SELECT * FROM users WHERE id=1')->fetch();
$client=new Client();$page=$client->request()['body'];
verify(!str_contains($page,'name="computer_name"') && !str_contains($page,'Nombre del equipo'),'El registro ya no solicita nombre del equipo');
$client->headers=['X-Forwarded-For: 203.0.113.99','X-Computer-Name: EQUIPO-FALSO'];
verify($client->post('register',['name'=>'Captura automática','password'=>'registroSeguro123','computer_name'=>'EQUIPO-FORJADO'])['status']===302,'El registro funciona sin confiar en un nombre declarado');
$row=$db->query('SELECT * FROM users WHERE id=2')->fetch();
verify($row['registration_ip']==='127.0.0.1' && $row['registration_computer']!=='' && !in_array($row['registration_computer'],['EQUIPO-FORJADO','EQUIPO-FALSO','203.0.113.99'],true),'Guarda la IP real y un equipo deducido o la IP como respaldo');
verify(in_array($row['registration_computer_source'],['local_host','reverse_dns','ip'],true),'La procedencia registrada es automática');
verify($row['approval_status']==='pending' && !(int)$row['is_admin'],'Se conserva la aprobación administrativa del registro');
$other=new Client();
verify($other->post('register',['name'=>'Sin campo manual','password'=>'registroSeguro123','computer_name'=>['dato'=>'ignorado']])['status']===302,'Un campo manual agregado a la solicitud no interviene en el registro');
verify($db->query('SELECT * FROM users WHERE id=1')->fetch()===$legacy,'Los datos históricos de usuarios existentes se conservan');
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad SQLite conservada');
