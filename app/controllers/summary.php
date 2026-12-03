<?php
$context = order_context($user); $q = get_text('q');
require_once dirname(__DIR__).'/summary-data.php';
[$sql,$params]=summary_query((int)$context['round']['id'],$q);
$pager = paginate($sql,$params);
return $context+compact('q','pager');
