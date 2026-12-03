<?php
declare(strict_types=1);
require_once __DIR__.'/summary-data.php';

function summary_pdf(array $round): string {
    [$sql,$params]=summary_query((int)$round['id']);
    $entries=query($sql,$params)->fetchAll();
    $status=['open'=>'Abierto','closed'=>'Cerrado','cancelled'=>'Cancelado'][$round['status']];
    $heading='Pedido #'.(int)$round['id'].' · '.format_datetime($round['created_at']).' · '.$status;
    $rows=[];
    foreach($entries as $entry)$rows[]=['venue_name'=>$round['venue_name'],'heading'=>$heading,'product_name'=>$entry['product_name'],'quantity'=>(int)$entry['quantity'],'total'=>(int)$entry['total']];
    $json=json_encode(['rows'=>$rows],JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR);
    $template=dirname(__DIR__).'/reports/resumen-local.jrxml';
    if(!is_file($template))throw new RuntimeException('No se encontró la plantilla del reporte.');
    $base=data_directory().'/reports';
    foreach([$base,$base.'/cache',$base.'/jobs'] as $dir)if(!is_dir($dir) && !mkdir($dir,0700,true) && !is_dir($dir))throw new RuntimeException('No se pudo preparar el reporte.');
    $cache=$base.'/cache/'.hash('sha256',hash_file('sha256',$template)."\n".$heading."\n".$round['venue_name']."\n".$json).'.pdf';
    if(is_file($cache) && filesize($cache)>4)return $cache;

    $lock=null;
    for($i=0;$i<2;$i++){
        $candidate=fopen($base.'/slot-'.$i.'.lock','c');
        if($candidate && flock($candidate,LOCK_EX|LOCK_NB)){$lock=$candidate;break;}
        if($candidate)fclose($candidate);
    }
    if(!$lock){header('Retry-After: 3');throw new HttpError(429,'Hay reportes generándose. Volvé a intentar en unos segundos.');}
    $work=$base.'/jobs/'.bin2hex(random_bytes(16));
    try{
        if(is_file($cache) && filesize($cache)>4)return $cache;
        $autoload=getenv('MERIENDAX_JASPER_AUTOLOAD') ?: dirname(__DIR__).'/vendor/autoload.php';
        if(!is_file($autoload))throw new RuntimeException('El servicio de reportes no está configurado.');
        require_once $autoload;
        $bin=getenv('MERIENDAX_JASPER_BIN') ?: dirname(__DIR__).'/vendor/geekcom/phpjasper/bin/jasperstarter/bin';
        if(!is_dir($bin))throw new RuntimeException('El motor de reportes no está disponible.');
        if(!mkdir($work,0700))throw new RuntimeException('No se pudo crear el reporte.');
        if(file_put_contents($work.'/data.json',$json)===false)throw new RuntimeException('No se pudieron preparar los datos del reporte.');
        // Solo pasan al comando rutas controladas y opciones constantes. Los textos van en JSON.
        $jasper=new \PHPJasper\PHPJasper($bin);
        $jasper->process($template,$work.'/resumen',[
            'format'=>['pdf'],'locale'=>'es_PY',
            'db_connection'=>['driver'=>'json','data_file'=>escapeshellarg($work.'/data.json'),'json_query'=>'rows']
        ])->execute();
        $pdf=$work.'/resumen.pdf';
        if(!is_file($pdf) || filesize($pdf)>4*1024*1024 || file_get_contents($pdf,false,null,0,5)!=='%PDF-')throw new RuntimeException('El motor no devolvió un reporte PDF válido.');
        chmod($pdf,0600);
        if(!rename($pdf,$cache))throw new RuntimeException('No se pudo guardar el reporte.');
        return $cache;
    }catch(\PHPJasper\Exception\ErrorCommandExecutable $ex){
        error_log((string)$ex);
        throw new RuntimeException('No se pudo generar el reporte. Volvé a intentar o avisá al administrador.');
    }finally{
        if(is_dir($work)){foreach(glob($work.'/*') ?: [] as $file)if(is_file($file))unlink($file);rmdir($work);}
        flock($lock,LOCK_UN);fclose($lock);
    }
}
