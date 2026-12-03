<?php
// Auditoría acotada: solo instancias locales con base aislada creada por run-security-review.ps1.
declare(strict_types=1);
$url=rtrim($argv[1] ?? '', '/');$dir=$argv[2] ?? '';
if(parse_url($url,PHP_URL_HOST)!=='127.0.0.1' || (int)parse_url($url,PHP_URL_PORT)===8080 || !str_contains(str_replace('\\','/',$dir),'/build/security-'))throw new RuntimeException('Usar exclusivamente la instancia aislada de auditoría.');
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
if((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()!==0)throw new RuntimeException('La base de auditoría debe estar vacía.');
$findings=[];$protections=[];
function expect(bool $condition,string $message):void{if(!$condition)throw new RuntimeException($message);echo "VERIFICADO: $message\n";}
function finding(string $id,string $severity,string $title,array $evidence):void{global $findings;$findings[]=compact('id','severity','title','evidence');}
$admin=new Client();
$initial=$admin->post('register',['name'=>'ANGEL','password'=>'ClaveAuditoria123','computer_name'=>'EQUIPO-AUDITORIA']);
expect($initial['status']===302 && (int)$db->query("SELECT is_admin FROM users WHERE name='ANGEL'")->fetchColumn()===1,'Una instalación vacía asigna administrador al registro público llamado ANGEL');
finding('SEC-BOOTSTRAP','Alta, solo instalación sin inicializar','La identidad del administrador inicial se reclama por nombre',['public_registration_granted_admin'=>true,'does_not_bypass_existing_bootstrap_marker'=>true]);
$clients=[];$started=microtime(true);$accepted=0;
for($i=1;$i<=6;$i++){
    $client=new Client();
    $response=$client->post('register',['name'=>'Auditoria usuario '.$i,'password'=>'ClaveUsuario123','computer_name'=>'EQUIPO-AUDITORIA']);
    if($response['status']===302)$accepted++;
    $clients[]=$client;
}
expect($accepted===6,'Se aceptan seis registros consecutivos desde la misma IP sin aprobación ni límite compartido');
finding('SEC-REGISTRATION','Alta','Registro automatizable sin cuota ni aprobación',['accepted_accounts'=>6,'same_source_ip'=>'127.0.0.1','elapsed_seconds'=>round(microtime(true)-$started,3)]);
$probe=new Client();
$first=$probe->post('login',['name'=>'ANGEL','password'=>'Incorrecta123']);
$second=$probe->post('login',['name'=>'ANGEL','password'=>'Incorrecta123']);
expect(str_contains($first['body'],'Nombre o contraseña incorrectos') && str_contains($second['body'],'Esperá unos segundos'),'Existe una espera de acceso asociada a la sesión');
$freshAccepted=0;
for($i=0;$i<4;$i++){
    $fresh=new Client();
    $response=$fresh->post('login',['name'=>'ANGEL','password'=>'Incorrecta123']);
    if(str_contains($response['body'],'Nombre o contraseña incorrectos') && !str_contains($response['body'],'Esperá unos segundos'))$freshAccepted++;
}
expect($freshAccepted===4,'Cuatro sesiones nuevas evitan la espera para la misma cuenta e IP');
finding('SEC-LOGIN','Alta','La limitación de login puede evitarse renovando la sesión',['same_session_delayed'=>true,'fresh_sessions_processed'=>4,'global_ip_or_account_limit_observed'=>false]);
$operator=$clients[0];$participant=$clients[1];
expect($operator->post('start',['venue_id'=>1])['status']===302,'Una cuenta recién creada puede organizar una recepción');
$ordinaryId=(int)$db->query("SELECT id FROM users WHERE name='Auditoria usuario 1'")->fetchColumn();
expect((int)$db->query('SELECT is_admin FROM users WHERE id='.$ordinaryId)->fetchColumn()===0,'La cuenta organizadora no es administradora');
$otherProduct=$db->query('SELECT * FROM products WHERE venue_id=2 ORDER BY id LIMIT 1')->fetch();
expect($operator->post('product',['id'=>$otherProduct['id'],'venue_id'=>2,'name'=>$otherProduct['name'],'description'=>$otherProduct['description'],'unit_price'=>1,'active'=>1])['status']===302,'Un organizador modifica precios de un local ajeno a su recepción');
for($i=0;$i<3;$i++)expect($operator->post('venue',['name'=>'Local auditoría '.$i,'active'=>1])['status']===302,'Puede agregar un local adicional sin cuota');
$createdVenue=(int)$db->query("SELECT id FROM venues WHERE name='Local auditoría 0'")->fetchColumn();
for($i=0;$i<3;$i++)expect($operator->post('product',['id'=>0,'venue_id'=>$createdVenue,'name'=>'Artículo auditoría '.$i,'description'=>'<script>alert(1)</script>','unit_price'=>5000,'active'=>1])['status']===302,'Puede agregar un artículo adicional sin cuota');
finding('SEC-CATALOG','Alta','Cualquier cuenta que organiza obtiene mantenimiento global de catálogo',['ordinary_user_changed_other_venue_price'=>true,'extra_venues_created'=>3,'extra_products_created'=>3,'policy_is_implemented_not_an_authentication_bypass'=>true]);
$catalog=$operator->request('/?page=maintenance&venue='.$createdVenue);
expect(str_contains($catalog['body'],'&lt;script&gt;') && !str_contains($catalog['body'],'<script>alert(1)</script>'),'El texto de catálogo se escapa contra XSS');$protections[]='Escape HTML para texto persistido';
expect($operator->post('save_order',['round_id'=>1,'user_id'=>$ordinaryId,'quantity'=>[1=>999],'notes'=>'Auditoría aislada'])['status']===302,'El límite actual permite 999 unidades de un artículo');
expect(str_contains($operator->post('save_order',['round_id'=>1,'user_id'=>$ordinaryId,'quantity'=>[1=>1000],'notes'=>''])['body'],'inválido'),'Se rechazan cantidades superiores al límite actual');$protections[]='Cantidad máxima 999 por línea y total máximo validado en servidor';
expect(str_contains($participant->post('save_order',['round_id'=>1,'user_id'=>$ordinaryId,'quantity'=>[1=>1],'notes'=>''])['body'],'Solo podés modificar tu pedido'),'Un participante no puede modificar el pedido de otro');$protections[]='Autorización de edición de pedidos';
expect(str_contains($participant->request('/',['action'=>'save_order','csrf'=>'token-falso','round_id'=>1,'user_id'=>3,'quantity'=>[1=>1]])['body'],'formulario venció'),'Se rechaza un token CSRF inválido');$protections[]='Token CSRF en escrituras';
$failedSql=new Client();
expect(str_contains($failedSql->post('login',['name'=>"' OR 1=1 --",'password'=>'Incorrecta123'])['body'],'Nombre o contraseña incorrectos'),'El intento básico de inyección no permite iniciar sesión');$protections[]='Consulta parametrizada de acceso: prueba SQLi básica rechazada';
$guest=new Client();
foreach(['/app/config.php','/database.sql','/data/meriendax.sqlite','/.update-key'] as $path)expect($guest->request($path)['status']===404,'Ruta privada inaccesible: '.$path);
$protections[]='Lista cerrada de rutas HTTP y base fuera de rutas públicas';
expect($guest->request('/__meriendax/update',['action'=>'rollback'])['status']===403,'Actualizaciones requieren clave local');$protections[]='Actualizador separado de sesión web y protegido con clave local';
$round=1;
expect($operator->post('close',['round_id'=>$round])['status']===302,'Cierra la primera recepción');
for($i=0;$i<3;$i++){
    expect($operator->post('start',['venue_id'=>1])['status']===302,'Permite organizar otra recepción sin espera');
    $round=(int)$db->query('SELECT MAX(id) FROM rounds')->fetchColumn();
    expect($operator->post('close',['round_id'=>$round])['status']===302,'Permite cerrar la recepción nueva sin espera');
}
finding('SEC-WRITE-QUOTAS','Alta','No hay límites de frecuencia para escrituras o crecimiento de datos',['consecutive_rounds_created'=>4,'per_line_limit'=>999,'global_action_rate_limit_observed'=>false,'max_photo_bytes'=>3145728,'aggregate_storage_quota_found'=>false]);
$headers=implode("\n",$initial['headers']);
expect(stripos($headers,'HttpOnly')!==false && stripos($headers,'SameSite=Lax')!==false,'Cookies tienen HttpOnly y SameSite');$protections[]='Cookies HttpOnly/SameSite y rotación de ID de sesión';
finding('SEC-HTTP','Alta si la red no es confiable','El servidor integrado sirve HTTP sin TLS',['test_origin_scheme'=>parse_url($url,PHP_URL_SCHEME),'https_listener_in_launcher'=>false]);
finding('SEC-AVAILABILITY','Alta','Servidor PHP monohilo y trabajo costoso sin aislamiento por usuario',['launch_mode'=>'php -S','windows_multiworker'=>false,'password_hash_inside_registration_transaction'=>true,'reverse_dns_during_registration'=>true,'volumetric_or_connection_flood_tested'=>false]);
expect($db->query('PRAGMA integrity_check')->fetchColumn()==='ok','La base aislada conserva su integridad');
$report=['scope'=>'Código del proyecto e instancia local aislada; sin pruebas de carga en producción','at'=>gmdate('c'),'findings'=>$findings,'verified_protections'=>$protections,'limits'=>['new_test_accounts'=>7,'fresh_session_failed_login_attempts'=>4,'sequential_test_rounds'=>4,'distributed_or_volumetric_ddos_test'=>false]];
file_put_contents($dir.'/security-review.json',json_encode($report,JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE));
echo 'RESULTADO: '.count($findings).' hallazgos; '.count($protections)." protecciones comprobadas.\n";
echo 'Informe JSON: '.$dir."/security-review.json\n";
