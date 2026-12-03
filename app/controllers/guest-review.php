<?php
$context=order_context($user);
[$round,$guestOrder]=guest_staff_order($user,(int)$context['round']['id'],get_id('order'));
$suggestedName=$guestOrder['guest_suggested_user_id'] ? query('SELECT name FROM users WHERE id=?',[$guestOrder['guest_suggested_user_id']])->fetchColumn() : null;
$linkedName=$guestOrder['user_id'] ? query('SELECT name FROM users WHERE id=?',[$guestOrder['user_id']])->fetchColumn() : null;
$q=get_text('q');
$sql="SELECT id,name FROM users WHERE approval_status='approved'";
$params=[];
if ($q!=='') { $sql.=' AND search_contains(name,?)=1'; $params[]=$q; }
$pager=paginate($sql.' ORDER BY name,id',$params);
$reviewHistory=query('SELECT h.*,u.name reviewer,n.name assigned_name FROM guest_link_reviews h JOIN users u ON u.id=h.reviewed_by LEFT JOIN users n ON n.id=h.new_user_id WHERE h.order_id=? ORDER BY h.id DESC LIMIT 10',[$guestOrder['id']])->fetchAll();
return $context+compact('guestOrder','suggestedName','linkedName','q','pager','reviewHistory');
