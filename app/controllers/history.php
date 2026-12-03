<?php
$q = get_text('q'); $status = get_text('status');
$sql = 'SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE 1=1'; $params = [];
if ($q !== '') { $sql .= ' AND (search_contains(r.venue_name,?)=1 OR search_contains(u.name,?)=1)'; $params = [$q,$q]; }
if (in_array($status,['open','closed','cancelled'],true)) { $sql .= ' AND r.status=?'; $params[] = $status; }
$pager = paginate($sql.' ORDER BY r.id DESC',$params);
return compact('q','status','pager');
