<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli')exit(1);
try {
    $app=$argv[1] ?? throw new RuntimeException('Falta aplicación.');
    $data=$argv[2] ?? throw new RuntimeException('Falta carpeta de datos.');
    putenv('MERIENDAX_DATA_DIR='.$data);
    require $app.'/app/database.php';
    $db=db();
    if($db->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $db->query('PRAGMA foreign_key_check')->fetch())throw new RuntimeException('Integridad inválida.');
    echo "OK\n";
}catch(Throwable $ex){fwrite(STDERR,$ex->getMessage()."\n");exit(1);}
