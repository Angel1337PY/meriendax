<?php
[$sql,$params] = billing_query('user',(int)$user['id']);
$debtPager = paginate($sql,$params);
$debts = $debtPager['rows'];
return compact('debtPager','debts')+['debtItems'=>billing_items($debts),'pendingTotal'=>billing_totals('user',(int)$user['id'],null,true)['pending']];
