<?php
declare(strict_types=1);
$url=rtrim($argv[1] ?? '', '/');$dir=$argv[2] ?? '';
if(parse_url($url,PHP_URL_HOST)!=='127.0.0.1' || !str_contains(str_replace('\\','/',$dir),'/build/search-'))throw new RuntimeException('Solo instancia aislada de búsqueda.');
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=10000');
function verify(bool $value,string $message):void {if(!$value)throw new RuntimeException($message);echo "OK: $message\n";}
$admin=new Client();
verify((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()===0,'Base de prueba vacía');
$admin->post('register',['name'=>'Encargado','password'=>'busquedaSegura123']);
$db->exec("UPDATE users SET is_admin=1,approval_status='approved' WHERE id=1");
$admin->post('login',['name'=>'Encargado','password'=>'busquedaSegura123']);
foreach(['Jo el Pérez',"O'Connor %_ [.*]",'ΔΟΚΙΜΗ'] as $name){$client=new Client();$client->post('register',['name'=>$name,'password'=>'busquedaSegura123']);}
$db->exec("UPDATE users SET approval_status='approved'");
$db->exec("UPDATE venues SET name='Coco Loli C9' WHERE id=1");
$stmt=$db->prepare('INSERT INTO products(venue_id,name,description,unit_price) VALUES(1,?,?,5000)');
$stmt->execute(['Açaí con frutas','Producto de prueba']);$acai=(int)$db->lastInsertId();
$stmt->execute(['Açaí de fruta','Producto de prueba adicional']);$acaiDe=(int)$db->lastInsertId();
$stmt->execute(["Helado O'Connor %_ [.*]",'Caracteres literales']);
$image=base64_decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a4x8AAAAASUVORK5CYII=');
$photo=$db->prepare("INSERT INTO product_photos(product_id,mime_type,image) VALUES(?,'image/png',?)");$photo->bindValue(1,$acai,PDO::PARAM_INT);$photo->bindValue(2,$image,PDO::PARAM_LOB);$photo->execute();
$admin->post('start',['venue_id'=>1]);
verify($admin->post('save_order',['round_id'=>1,'user_id'=>2,'quantity'=>[$acai=>2],'notes'=>'Búsqueda de prueba'])['status']===302,'Pedido para comprobar todas las pantallas');
$routes=[
    ['page=users','J O EL P E RE Z','Jo el Pérez'],
    ['page=add-person&round=1','j O e L p É r E z','Jo el Pérez'],
    ['page=order&round=1','joelperez','Jo el Pérez'],
    ['page=collections&round=1','j o e l p e r e z','Jo el Pérez'],
    ['page=history','CO CO LO LI C9','Coco Loli C9'],
    ['page=edit&round=1&edit=2','AC AI CON FRU TAS','Açaí con frutas'],
    ['page=maintenance&venue=1','a c a i c o n f r u t a s','Açaí con frutas'],
    ['page=summary&round=1',"A\u{00A0}C A I CON FRUTAS",'Açaí con frutas'],
    ['page=delivery&round=1'," A\tC A I CON FRUTAS ",'Açaí con frutas'],
];
foreach($routes as [$route,$q,$expected]){
    $response=$admin->request('/?'.$route.'&q='.urlencode($q));
    verify($response['status']===200 && str_contains($response['body'],$expected),'Ignora espacios, mayúsculas y tildes: '.$route);
}
foreach($routes as [$route,$q,$expected]){
    $pattern=str_contains($route,'history') ? '%COCO%C9%' : (str_contains($expected,'frutas') ? '%a C a I%F R U T A%' : '%jo%rez%');
    $response=$admin->request('/?'.$route.'&q='.urlencode($pattern));
    verify($response['status']===200 && str_contains($response['body'],$expected),'Fragmentos en orden con separación variable: '.$route);
}
foreach(['acai%fruta','%acai%fruta%','%%ACAI%%%FRUTA%%'] as $pattern){
    $response=$admin->request('/?page=edit&round=1&edit=2&q='.urlencode($pattern));
    verify(str_contains($response['body'],'data-product-id="'.$acai.'"') && str_contains($response['body'],'data-product-id="'.$acaiDe.'"'),'Coinciden conectores diferentes y porcentajes repetidos: '.$pattern);
}
verify(!str_contains($admin->request('/?page=edit&round=1&edit=2&q='.urlencode('fruta%acai'))['body'],'data-product-id="'),'Los fragmentos deben aparecer en el orden solicitado');
verify(str_contains($admin->request('/?page=users&q='.urlencode('%ΔΟ%κι%μη%'))['body'],'ΔΟΚΙΜΗ'),'Los offsets respetan caracteres Unicode multibyte');
verify(str_contains($admin->request('/?page=users&q='.urlencode('%%%'))['body'],'<strong>Jo el Pérez'),'Un patrón compuesto solo por porcentajes conserva el listado paginado');
$all=$admin->request('/?page=edit&round=1&edit=2&q='.urlencode('%%%'))['body'];
preg_match_all('/data-product-id="(\d+)"/',$all,$matches);
foreach($matches[1] as $productId)verify((int)$db->query('SELECT venue_id FROM products WHERE id='.(int)$productId)->fetchColumn()===1,'Los porcentajes no eluden el filtro del local');
verify(str_contains($admin->request('/?page=users&q='.urlencode('δοκιμη'))['body'],'ΔΟΚΙΜΗ'),'Comparación Unicode sin depender de extensiones opcionales');
$literal=$admin->request('/?page=users&q='.urlencode("%_ [.*]"));
verify(str_contains($literal['body'],'O&#039;Connor %_ [.*]') && !str_contains($literal['body'],'<strong>Jo el Pérez'),'El resto de metacaracteres se busca como texto literal');
$before=[];foreach(['users','orders','order_items','products'] as $table)$before[$table]=(int)$db->query('SELECT COUNT(*) FROM '.$table)->fetchColumn();
foreach(["' OR 1=1 --","%'; DROP TABLE users; --%",'%[.*](a+)+$%',"'); DROP TABLE users; --",'<img src=x onerror=alert(1)>','[.*](a+)+$','\\'] as $attack){
    foreach(['page=users','page=edit&round=1&edit=2','page=history'] as $route){
        $response=$admin->request('/?'.$route.'&q='.urlencode($attack));
        verify($response['status']===200 && !str_contains($response['body'],'data-product-id="') && !str_contains($response['body'],'<img src=x onerror=alert(1)>'),'Entrada especial no ejecuta SQL, HTML ni regex: '.$route.' / '.$attack);
    }
}
$literalHtml=$admin->request('/?page=users&q='.urlencode('<img src=x onerror=alert(1)>'))['body'];
verify(str_contains($literalHtml,'&lt;img src=x onerror=alert(1)&gt;'),'La búsqueda reflejada se escapa en HTML');
foreach(['q%5B%5D=abc','q='.str_repeat('A',301)] as $invalid)verify($admin->request('/?page=users&'.$invalid)['status']===200,'Entrada no escalar o demasiado larga no rompe la consulta');
foreach($before as $table=>$count)verify((int)$db->query('SELECT COUNT(*) FROM '.$table)->fetchColumn()===$count,'Buscar no modifica '.$table);
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad SQLite conservada');
