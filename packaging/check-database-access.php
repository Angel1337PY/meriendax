<?php
declare(strict_types=1);
if (PHP_SAPI!=='cli') { http_response_code(404); exit; }
$options=getopt('',['data-dir:']); $dir=$options['data-dir'] ?? null;
if (!is_string($dir) || !is_file($dir.'/meriendax.sqlite')) throw new RuntimeException('Indicar --data-dir con una base existente.');
$db=new PDO('sqlite:'.$dir.'/meriendax.sqlite',null,null,[PDO::ATTR_ERRMODE=>PDO::ERRMODE_EXCEPTION,PDO::ATTR_DEFAULT_FETCH_MODE=>PDO::FETCH_ASSOC]);
$db->exec('PRAGMA query_only=ON'); $db->exec('PRAGMA busy_timeout=10000');
$columns=$db->query('PRAGMA table_info(users)')->fetchAll(PDO::FETCH_COLUMN,1);
$hasApproval=in_array('approval_status',$columns,true);
$report=['administrators'=>$db->query('SELECT id,name FROM users WHERE is_admin=1')->fetchAll(),
    'users'=>(int)$db->query('SELECT COUNT(*) FROM users')->fetchColumn(),
    'approval_migration_applied'=>$hasApproval,
    'pending_users'=>$hasApproval ? (int)$db->query("SELECT COUNT(*) FROM users WHERE approval_status='pending'")->fetchColumn():null,
    'integrity'=>$db->query('PRAGMA integrity_check')->fetchColumn(),
    'broken_foreign_keys'=>$db->query('PRAGMA foreign_key_check')->fetchAll()];
echo json_encode($report,JSON_PRETTY_PRINT|JSON_UNESCAPED_UNICODE)."\n";
