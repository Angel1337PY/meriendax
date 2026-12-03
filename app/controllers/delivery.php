<?php
$context = order_context($user);
if (!$context['collector']) throw new HttpError(403,'Solo el receptor puede controlar esta entrega.');
$q = get_text('q');
$sql = "SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) expected_quantity,COALESCE(MAX(d.quantity),0) received_quantity FROM order_items i JOIN orders o ON o.id=i.order_id LEFT JOIN delivery_received d ON d.round_id=o.round_id AND d.product_id=i.product_id WHERE o.round_id=? AND o.status='active' GROUP BY i.product_id";
$totals = query('SELECT COALESCE(SUM(expected_quantity),0) expected,COALESCE(SUM(MIN(expected_quantity,received_quantity)),0) received FROM ('.$sql.')',[$context['round']['id']])->fetch();
$filter = $q !== '' ? ' WHERE search_contains(product_name,?)=1' : '';
$params = [$context['round']['id']]; if ($q !== '') $params[] = $q;
$pager = paginate('SELECT * FROM ('.$sql.') delivery_lines'.$filter.' ORDER BY product_name,product_id',$params);
return $context+compact('q','pager','totals');
