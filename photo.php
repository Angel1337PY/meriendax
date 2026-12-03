<?php
declare(strict_types=1);
require __DIR__.'/app/bootstrap.php';
if (!current_user()) { http_response_code(403); exit; }
$id = filter_var($_GET['product'] ?? null,FILTER_VALIDATE_INT);
if (!$id || $id < 1) { http_response_code(404); exit; }
$photo = query('SELECT mime_type,image FROM product_photos WHERE product_id=?',[$id])->fetch();
if (!$photo) { http_response_code(404); exit; }
header('Content-Type: '.$photo['mime_type']);
header('Content-Disposition: inline; filename="articulo-'.$id.'"');
header('Content-Length: '.strlen($photo['image']));
echo $photo['image'];
