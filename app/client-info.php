<?php
declare(strict_types=1);
function apply_client_info_update(PDO $connection):void {
    if($connection->query("SELECT 1 FROM app_updates WHERE name='registration-client-v1'")->fetchColumn())return;
    $connection->exec('BEGIN IMMEDIATE');
    try{
        if(!$connection->query("SELECT 1 FROM app_updates WHERE name='registration-client-v1'")->fetchColumn()){
            foreach(['registration_ip','registration_computer','registration_computer_source'] as $column)$connection->exec("ALTER TABLE users ADD COLUMN $column TEXT NOT NULL DEFAULT ''");
            $connection->exec("INSERT INTO app_updates(name) VALUES('registration-client-v1')");
        }
        $connection->exec('COMMIT');
    }catch(Throwable $ex){$connection->exec('ROLLBACK');throw $ex;}
}
function registration_client():array {
    $ip=$_SERVER['REMOTE_ADDR'] ?? '';
    $ip=is_string($ip) && filter_var($ip,FILTER_VALIDATE_IP) ? $ip : '';
    // Solo usar la dirección de conexión y datos deducidos por el servidor.
    if($ip==='127.0.0.1' || $ip==='::1'){
        $local=getenv('COMPUTERNAME') ?: '';
        if($local!=='')return [$ip,substr($local,0,253),'local_host'];
    }
    $resolved=$ip!=='' ? @gethostbyaddr($ip) : false;
    if(is_string($resolved) && $resolved!==$ip && strlen($resolved)<=253 && !preg_match('/[\x00-\x20\x7f]/',$resolved))return [$ip,$resolved,'reverse_dns'];
    return [$ip,$ip,$ip!=='' ? 'ip' : ''];
}
