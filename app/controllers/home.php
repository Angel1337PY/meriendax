<?php
$active = query("SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.status='open'")->fetch() ?: null;
[$sql,$params] = billing_query('user',(int)$user['id']);
$debtPager = paginate($sql,$params,5,'debts_p');
$debts = $debtPager['rows'];
return compact('active','debtPager','debts')+['debtItems'=>billing_items($debts),'pendingTotal'=>billing_totals('user',(int)$user['id'],null,true)['pending']];
