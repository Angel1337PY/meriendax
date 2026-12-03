<?php
// Este cargador permanece estable mientras las versiones de la aplicación cambian.
declare(strict_types=1);
require_once __DIR__.'/support.php';
$path=rawurldecode(parse_url($_SERVER['REQUEST_URI'],PHP_URL_PATH) ?: '/');
if($path==='/__meriendax/update') { require __DIR__.'/update.php'; return true; }
try {
    $state=host_state();
    $release=$state['current'] ?? 'bundled';
    $app=host_release_path($release);
    putenv('MERIENDAX_ACTIVE_RELEASE='.$release);
    header('X-MeriendaX-Release: '.$release);
    if(preg_match('~^/assets/[a-zA-Z0-9_.-]+\.(css|js)$~',$path) && is_file($app.$path)) {
        header('Content-Type: '.(str_ends_with($path,'.css')?'text/css':'application/javascript').'; charset=utf-8');
        header('Cache-Control: no-cache');header('X-Content-Type-Options: nosniff');
        readfile($app.$path);return true;
    }
    if($path==='/' || $path==='/index.php') { require $app.'/index.php'; return true; }
    if($path==='/photo.php') { require $app.'/photo.php'; return true; }
    http_response_code(404);echo 'No encontrado';
} catch(Throwable $ex) { error_log((string)$ex);http_response_code(503);echo 'No se pudo cargar MeriendaX. Revisá el registro del servidor.'; }
return true;
