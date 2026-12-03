<?php
declare(strict_types=1);
$url=rtrim($argv[1] ?? '', '/');$dir=$argv[2] ?? '';
if(parse_url($url,PHP_URL_HOST)!=='127.0.0.1' || !str_contains(str_replace('\\','/',$dir),'/build/reports-'))throw new RuntimeException('Usar instancia aislada de reportes.');
require __DIR__.'/http-client.php';
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);$db->exec('PRAGMA busy_timeout=10000');
function verify(bool $value,string $message):void{if(!$value)throw new RuntimeException($message);echo "OK: $message\n";}
function pdf_text(string $file):string{
    $pipes=[];$process=proc_open(['pdftotext','-layout',$file,'-'],[1=>['pipe','w'],2=>['pipe','w']],$pipes);
    $text=stream_get_contents($pipes[1]);$error=stream_get_contents($pipes[2]);fclose($pipes[1]);fclose($pipes[2]);
    if(proc_close($process)!==0)throw new RuntimeException($error);return $text;
}
$guest=new Client();verify(!str_starts_with($guest->request('/?page=summary-report&round=1')['body'],'%PDF-'),'El reporte requiere iniciar sesión');
verify((int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn()===0,'Base aislada vacía');
$admin=new Client();$admin->timeout=35;$person=new Client();$person->timeout=35;$cancelled=new Client();
foreach([[$admin,'Reportes'],[$person,'Participante'],[$cancelled,'Cancelado']] as [$client,$name])$client->post('register',['name'=>$name,'password'=>'reporteSeguro123']);
$db->exec("UPDATE users SET approval_status='approved'; UPDATE users SET is_admin=1 WHERE id=1; UPDATE venues SET name='COCO LOLI' WHERE id=1");
verify($admin->post('login',['name'=>'Reportes','password'=>'reporteSeguro123'])['status']===302,'Administrador accede a la prueba');
$person->post('login',['name'=>'Participante','password'=>'reporteSeguro123']);
$insert=$db->prepare("INSERT INTO products(venue_id,name,description,unit_price) VALUES(1,?,'Prueba de reporte',?)");$quantities=[];$ids=[];
for($i=1;$i<=35;$i++){
    $name=$i===1 ? 'Açaí clásico con frutas' : sprintf('Producto reporte %02d',$i);
    if($i===2)$name='Producto con nombre largo: chocolate, vainilla, frutas y crema para comprobar el ajuste de líneas de la cuadrícula';
    if($i===3)$name='Texto literal $(touch '.$dir.'/injected)';
    $insert->execute([$name,1000+$i]);$id=(int)$db->lastInsertId();$ids[]=$id;$quantities[$id]=1;
}
$insert->execute(['NO_DEBE_SALIR_CANCELADO',9999]);$cancelledProduct=(int)$db->lastInsertId();
$admin->post('start',['venue_id'=>1]);
verify($admin->post('save_order',['round_id'=>1,'user_id'=>1,'quantity'=>$quantities])['status']===302,'Carga más artículos que una página del resumen');
$admin->post('save_order',['round_id'=>1,'user_id'=>2,'quantity'=>[$ids[0]=>2]]);
$admin->post('save_order',['round_id'=>1,'user_id'=>3,'quantity'=>[$cancelledProduct=>7]]);
$admin->post('cancel_order',['round_id'=>1,'order_id'=>3]);
$db->prepare('UPDATE products SET unit_price=9000 WHERE id=?')->execute([$ids[0]]);
$summary=$admin->request('/?page=summary&round=1&q=inexistente&p=5')['body'];
verify((bool)preg_match('/href="\?page=summary-report&amp;round=1" target="_blank" rel="noopener"/',$summary),'El botón abre el reporte completo en otra pestaña');
$before=hash('sha256',serialize($db->query('SELECT * FROM order_items ORDER BY id')->fetchAll()));
$pdf=$admin->request('/?page=summary-report&round=1&q=inexistente&p=5');
verify($pdf['status']===200 && str_starts_with($pdf['body'],'%PDF-'),'PHPJasper genera un PDF real');
$headers=implode("\n",$pdf['headers']);
verify(stripos($headers,'Content-Type: application/pdf')!==false && stripos($headers,'Content-Disposition: inline;')!==false && stripos($headers,'attachment')===false,'Se entrega para previsualización en el navegador');
file_put_contents($dir.'/sample.pdf',$pdf['body']);$text=pdf_text($dir.'/sample.pdf');
verify(str_contains($text,'COCO LOLI') && str_contains($text,'Pedido #1') && str_contains($text,'Açaí clásico con frutas'),'El reporte conserva local, pedido y acentos');
verify(str_contains($text,'Producto reporte 35') && !str_contains($text,'NO_DEBE_SALIR_CANCELADO'),'Incluye todas las páginas y excluye pedidos cancelados');
verify((bool)preg_match('/TOTAL\s+37\s+37[.,]632/u',$text),'Cantidades agregadas y total usan los precios históricos');
verify(!is_file($dir.'/injected'),'Los nombres se tratan como datos y no ejecutan comandos');
verify(hash('sha256',serialize($db->query('SELECT * FROM order_items ORDER BY id')->fetchAll()))===$before,'Generar el reporte no modifica pedidos');
verify($person->request('/?page=summary-report&round=1')['body']===$pdf['body'],'Una persona con acceso al resumen puede previsualizar la misma copia en caché');
$quantities[$ids[0]]=5;$admin->post('save_order',['round_id'=>1,'user_id'=>1,'quantity'=>$quantities]);
$updated=$admin->request('/?page=summary-report&round=1');
verify(str_starts_with($updated['body'],'%PDF-') && $updated['body']!==$pdf['body'],'El reporte se renueva al cambiar los pedidos');
$admin->post('close',['round_id'=>1]);$admin->post('start',['venue_id'=>1]);
$locks=[];for($i=0;$i<2;$i++){$locks[$i]=fopen($dir.'/reports/slot-'.$i.'.lock','c');flock($locks[$i],LOCK_EX);}
verify($admin->request('/?page=summary-report&round=2')['status']===429,'Se limita la generación simultánea de reportes');
foreach($locks as $lock){flock($lock,LOCK_UN);fclose($lock);}
$empty=$admin->request('/?page=summary-report&round=2');
verify($empty['status']===200 && str_starts_with($empty['body'],'%PDF-'),'Un pedido vacío también se puede previsualizar');
verify($admin->request('/?page=summary-report&round=999999')['status']===404,'Rechaza identificadores de pedido inexistentes');
verify($guest->request('/reports/resumen-local.jrxml')['status']===404,'La plantilla no se expone por HTTP');
verify(!(glob($dir.'/reports/jobs/*') ?: []),'Se eliminan los archivos temporales');
verify($db->query('PRAGMA integrity_check')->fetchColumn()==='ok' && $db->query('PRAGMA foreign_key_check')->fetch()===false,'Integridad SQLite conservada');
