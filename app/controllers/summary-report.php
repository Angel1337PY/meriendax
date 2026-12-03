<?php
$context=order_context($user);
require_once dirname(__DIR__).'/reports.php';
session_write_close();
$file=summary_pdf($context['round']);
header('Content-Type: application/pdf');
header('Content-Disposition: inline; filename="resumen-local-'.(int)$context['round']['id'].'.pdf"');
header('Content-Length: '.filesize($file));
readfile($file);
exit;
