<?php
declare(strict_types=1);
if(PHP_SAPI!=='cli')exit(1);
$options=getopt('',['data-dir:','output:']);
$dir=$options['data-dir'] ?? ''; $target=$options['output'] ?? '';
if(!is_string($dir) || !is_string($target) || !is_file($dir.'/meriendax.sqlite') || !$target || file_exists($target))throw new RuntimeException('Indicar --data-dir existente y --output nuevo.');
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
$db->exec('PRAGMA busy_timeout=15000');
$db->exec('VACUUM INTO '.$db->quote($target));
$copy=new PDO('sqlite:'.$target,null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION]);
if($copy->query('PRAGMA integrity_check')->fetchColumn()!=='ok' || $copy->query('PRAGMA foreign_key_check')->fetch())throw new RuntimeException('Respaldo inválido.');
$counts=[];
foreach(['users','venues','products','rounds','orders','order_items','product_photos'] as $table)$counts[$table]=(int)$copy->query('SELECT COUNT(*) FROM '.$table)->fetchColumn();
echo json_encode(['sha256'=>hash_file('sha256',$target),'counts'=>$counts,'integrity'=>'ok'],JSON_PRETTY_PRINT)."\n";
