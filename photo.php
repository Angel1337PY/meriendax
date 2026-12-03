<?php
declare(strict_types=1);
require __DIR__.'/app/bootstrap.php';
$user=current_user();
$id = filter_var($_GET['product'] ?? null,FILTER_VALIDATE_INT);
if (!$id || $id < 1) { http_response_code(404); exit; }
if (!$user && !query("SELECT p.id FROM products p JOIN rounds r ON r.venue_id=p.venue_id WHERE p.id=? AND r.status='open' AND (p.active=1 OR EXISTS(SELECT 1 FROM order_items i JOIN orders o ON o.id=i.order_id WHERE i.product_id=p.id AND o.round_id=r.id AND o.status='active' AND o.guest_token_hash=?)) LIMIT 1",[$id,guest_token_hash()])->fetch()) { http_response_code(404); exit; }
$photo = query('SELECT mime_type,image FROM product_photos WHERE product_id=?',[$id])->fetch();
if (!$photo) { http_response_code(404); exit; }
header('Content-Type: '.$photo['mime_type']);
header('Content-Disposition: inline; filename="articulo-'.$id.'"');
header('Content-Length: '.strlen($photo['image']));
echo $photo['image'];
