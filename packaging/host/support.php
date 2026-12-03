<?php
declare(strict_types=1);
function host_data():string { return rtrim(getenv('MERIENDAX_DATA_DIR') ?: throw new RuntimeException('Falta carpeta de datos.'),'/\\'); }
function host_state():array {
    $file=host_data().'/updates/active.json';
    if(!is_file($file))return ['current'=>'bundled','previous'=>null];
    $state=json_decode(file_get_contents($file),true,32,JSON_THROW_ON_ERROR);
    if(!is_array($state))throw new RuntimeException('Estado de actualización inválido.');
    return $state;
}
function host_release_path(string $id):string {
    if($id==='bundled')return getenv('MERIENDAX_BUNDLED_APP') ?: throw new RuntimeException('Falta aplicación inicial.');
    if(!preg_match('/^[a-f0-9]{64}$/D',$id))throw new RuntimeException('Versión inválida.');
    $path=host_data().'/updates/releases/'.$id;
    if(!is_file($path.'/index.php') || !is_file($path.'/meriendax-update.json'))throw new RuntimeException('Versión incompleta.');
    return $path;
}
function host_verify_release(string $app,string $id):void {
    $manifest=json_decode(file_get_contents($app.'/meriendax-update.json'),true,16,JSON_THROW_ON_ERROR);
    if(($manifest['format'] ?? null)!==1 || ($manifest['minimum_host_api'] ?? 2)>1 || !is_array($manifest['files'] ?? null))throw new RuntimeException('Manifiesto no compatible.');
    $files=$manifest['files'];ksort($files,SORT_STRING);$canonical='';
    foreach($files as $name=>$hash){
        if(!is_string($name) || !is_string($hash) || !preg_match('/^[a-f0-9]{64}$/D',$hash) || str_contains($name,'..') || str_contains($name,'\\') || !preg_match('~^(?:index\.php|photo\.php|database\.sql|app/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_.-]+\.php|reports/[A-Za-z0-9_.-]+\.jrxml|assets/[A-Za-z0-9_.-]+\.(?:css|js))$~D',$name))throw new RuntimeException('Archivo de versión inválido.');
        if(!is_file($app.'/'.$name) || !hash_equals($hash,hash_file('sha256',$app.'/'.$name)))throw new RuntimeException('La versión está incompleta o modificada: '.$name);
        $canonical.=$name.'='.$hash."\n";
    }
    $release=hash('sha256',$canonical);
    if(($manifest['release_id'] ?? '')!==$release || ($id!=='bundled' && $id!==$release))throw new RuntimeException('La versión no coincide con el manifiesto.');
}
function host_php(string $app,string $data):array {
    $command=[PHP_BINARY,'-n','-d','extension_dir='.getenv('MERIENDAX_PHP_EXT'),'-d','extension=pdo_sqlite',__DIR__.'/preflight.php',$app,$data];
    $pipes=[];$process=proc_open($command,[1=>['pipe','w'],2=>['pipe','w']],$pipes,null,null,['bypass_shell'=>true]);
    if(!is_resource($process))throw new RuntimeException('No se pudo validar la aplicación.');
    stream_set_blocking($pipes[1],false);stream_set_blocking($pipes[2],false);
    $output='';$deadline=microtime(true)+30;$status=[];
    do {
        $output=substr($output.stream_get_contents($pipes[1]).stream_get_contents($pipes[2]),-65536);
        $status=proc_get_status($process);
        if(!$status['running'])break;
        if(microtime(true)>$deadline){proc_terminate($process);fclose($pipes[1]);fclose($pipes[2]);proc_close($process);return [1,'La validación excedió los 30 segundos.'];}
        usleep(20000);
    }while(true);
    $output.=stream_get_contents($pipes[1]).stream_get_contents($pipes[2]);fclose($pipes[1]);fclose($pipes[2]);
    $code=proc_close($process);
    return [$code===-1 ? (int)$status['exitcode'] : $code,$output];
}
function host_backup(string $target):bool {
    $source=host_data().'/meriendax.sqlite';
    if(!is_file($source))return false;
    $db=new PDO('sqlite:'.$source,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
    $db->exec('PRAGMA busy_timeout=15000');$db->exec('VACUUM INTO '.$db->quote($target));$db=null;
    return true;
}
function host_write_state(array $state):void {
    $file=host_data().'/updates/active.json';$temporary=$file.'.'.bin2hex(random_bytes(6)).'.tmp';
    if(file_put_contents($temporary,json_encode($state,JSON_UNESCAPED_SLASHES|JSON_THROW_ON_ERROR))===false || !rename($temporary,$file))throw new RuntimeException('No se pudo activar la versión.');
}
