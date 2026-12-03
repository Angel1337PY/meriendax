<?php
$context = order_context($user); $round = $context['round'];
$sql = 'SELECT o.*,COALESCE(u.name,NULLIF(o.guest_name,''),'Sin usuario') name,COALESCE(SUM(i.quantity*i.unit_price),0) total FROM orders o LEFT JOIN users u ON u.id=o.user_id LEFT JOIN order_items i ON i.order_id=o.id WHERE o.round_id=? GROUP BY o.id,u.name';
$q = get_text('q'); $params = [$round['id']];
if ($q !== '') { $sql .= ' HAVING search_contains(COALESCE(u.name,o.guest_name),?)=1'; $params[] = $q; }
$pager = paginate($sql.' ORDER BY name,o.id',$params);
$orders = $pager['rows']; $itemsByOrder = billing_items($orders);
$totals = query("SELECT COALESCE(SUM(CASE WHEN status='active' THEN total ELSE 0 END),0) total,COALESCE(SUM(paid_amount),0) paid,COALESCE(SUM(status='active'),0) persons FROM (SELECT o.id,o.status,o.paid_amount,COALESCE(SUM(i.quantity*i.unit_price),0) total FROM orders o LEFT JOIN order_items i ON i.order_id=o.id WHERE o.round_id=? GROUP BY o.id)",[$round['id']])->fetch();
return $context+compact('q','pager','orders','itemsByOrder','totals');
