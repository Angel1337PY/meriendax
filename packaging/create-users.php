<?php
declare(strict_types=1);
// Administración local: recibir la contraseña por stdin, nunca por argumentos ni logs.
if(PHP_SAPI!=='cli'){http_response_code(404);exit;}
$options=getopt('',['data-dir:']);$dir=$options['data-dir'] ?? '';
if(!is_string($dir) || !is_file($dir.'/meriendax.sqlite'))throw new RuntimeException('Indicar una base existente con --data-dir.');
$input=json_decode(stream_get_contents(STDIN),true,8,JSON_THROW_ON_ERROR);
$names=$input['users'] ?? null;$password=$input['password'] ?? null;
if(!is_array($names) || !$names || count($names)>20 || !is_string($password) || strlen($password)<8 || strlen($password)>72)throw new RuntimeException('Usuarios o contraseña inválidos.');
$prepared=[];
foreach($names as $name){
    if(!is_string($name) || trim($name)==='' || strlen($name)>80 || preg_match('/[\x00-\x1f\x7f]/',$name) || !preg_match('//u',$name))throw new RuntimeException('Nombre inválido.');
    $name=trim($name);$prepared[$name]=[password_hash($password,PASSWORD_DEFAULT),bin2hex(random_bytes(32))];
}
unset($password,$input);
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA busy_timeout=15000');$db->exec('BEGIN IMMEDIATE');$result=[];
try{
    $find=$db->prepare('SELECT id,name FROM users WHERE name=?');
    $insert=$db->prepare("INSERT INTO users(name,password_hash,is_admin,auth_token,approval_status) VALUES(?,?,0,?,'approved')");
    foreach($prepared as $name=>[$hash,$token]){
        $find->execute([$name]);$existing=$find->fetch();$find->closeCursor();
        if($existing){$result[]=['name'=>$existing['name'],'status'=>'existing_unchanged'];continue;}
        $insert->execute([$name,$hash,$token]);$result[]=['name'=>$name,'status'=>'created','role'=>'user','approval'=>'approved'];
    }
    $db->exec('COMMIT');
}catch(Throwable $ex){$db->exec('ROLLBACK');throw $ex;}
echo json_encode($result,JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";
