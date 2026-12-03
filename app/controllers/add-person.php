<?php
$context = order_context($user); $round = $context['round'];
if (!$context['canEditOrders']) throw new HttpError(403,'Solo el organizador o un administrador puede agregar pedidos para otras personas.');
if (!$context['open']) throw new HttpError(409,'La recepción ya no admite nuevos pedidos.');
$q = get_text('q');
$sql = "SELECT u.id,u.name,o.id order_id FROM users u LEFT JOIN orders o ON o.user_id=u.id AND o.round_id=? AND o.status='active' WHERE u.approval_status='approved'";
$params = [$round['id']];
if ($q !== '') { $sql .= ' AND search_contains(u.name,?)=1'; $params[] = $q; }
$pager = paginate($sql.' ORDER BY u.name,u.id',$params);
return $context+compact('q','pager');
