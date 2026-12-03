<?php
if (!$user['is_admin']) throw new HttpError(403,'Solo los administradores pueden mantener usuarios.');
$q = get_text('q');
$sql = 'SELECT u.id,u.name,u.is_admin,u.approval_status,u.created_at,u.registration_ip,u.registration_computer,u.registration_computer_source,(SELECT COUNT(*) FROM orders o WHERE o.user_id=u.id) order_count FROM users u';
$params = [];
if ($q !== '') { $sql .= ' WHERE search_contains(u.name,?)=1'; $params[] = $q; }
$pager = paginate($sql." ORDER BY (u.approval_status='pending') DESC,u.name,u.id",$params);
return compact('q','pager');
