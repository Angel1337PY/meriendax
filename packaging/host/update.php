<?php
declare(strict_types=1);
header('Content-Type: application/json; charset=utf-8');header('Cache-Control: no-store');
$expected=is_file(host_data().'/.update-key') ? trim(file_get_contents(host_data().'/.update-key')) : '';
$provided=$_SERVER['HTTP_X_MERIENDAX_UPDATE_KEY'] ?? '';
if($_SERVER['REQUEST_METHOD']!=='POST' || !$expected || !is_string($provided) || !hash_equals($expected,$provided)){http_response_code(403);echo '{"error":"Acceso denegado"}';return;}
try{
    if((int)($_SERVER['CONTENT_LENGTH'] ?? 0)>4096)throw new RuntimeException('Solicitud demasiado grande.');
    $body=json_decode(file_get_contents('php://input',false,null,0,4096),true,16,JSON_THROW_ON_ERROR);
    $state=host_state();
    $target=($body['action'] ?? '')==='rollback' ? ($state['previous'] ?? throw new RuntimeException('No hay una versión anterior.')) : ($body['release'] ?? '');
    if(!is_string($target))throw new RuntimeException('Versión inválida.');
    $app=host_release_path($target);
    host_verify_release($app,$target);
    if($target===($state['current'] ?? 'bundled')){echo json_encode(['ok'=>true,'release'=>$target,'unchanged'=>true]);return;}
    $updates=host_data().'/updates';if(!is_dir($updates))mkdir($updates,0700,true);
    $validation=$updates.'/validation-'.bin2hex(random_bytes(8));mkdir($validation,0700,true);
    $backupDir=$updates.'/backups';if(!is_dir($backupDir))mkdir($backupDir,0700,true);
    $backup=$backupDir.'/before-'.gmdate('Ymd-His').'-'.bin2hex(random_bytes(4)).'.sqlite';
    $hadDatabase=host_backup($backup);
    if($hadDatabase && !copy($backup,$validation.'/meriendax.sqlite'))throw new RuntimeException('No se pudo preparar la copia de validación.');
    [$code,$message]=host_php($app,$validation);
    if($code!==0)throw new RuntimeException('La actualización no supera la prueba sobre una copia de la base: '.$message);
    // El servidor atiende una solicitud por vez: ninguna petición de aplicación se ejecuta durante este cambio.
    try {
        [$code,$message]=host_php($app,host_data());
        if($code!==0)throw new RuntimeException('No se pudo aplicar la actualización: '.$message);
        host_write_state(['current'=>$target,'previous'=>$state['current'] ?? 'bundled','activated_at'=>gmdate('c'),'backup'=>$hadDatabase?$backup:null]);
    } catch(Throwable $ex) {
        foreach(['-wal','-shm'] as $suffix)if(is_file(host_data().'/meriendax.sqlite'.$suffix) && !unlink(host_data().'/meriendax.sqlite'.$suffix))throw new RuntimeException('No se pudo restaurar SQLite. Respaldo: '.$backup,0,$ex);
        if($hadDatabase){if(!copy($backup,host_data().'/meriendax.sqlite'))throw new RuntimeException('No se pudo restaurar el respaldo: '.$backup,0,$ex);}
        elseif(is_file(host_data().'/meriendax.sqlite'))unlink(host_data().'/meriendax.sqlite');
        throw $ex;
    }
    echo json_encode(['ok'=>true,'release'=>$target,'previous'=>$state['current'] ?? 'bundled']);
}catch(Throwable $ex){error_log((string)$ex);http_response_code(400);echo json_encode(['error'=>$ex->getMessage()]);}
