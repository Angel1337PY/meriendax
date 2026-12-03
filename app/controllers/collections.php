<?php
if (!$user['is_admin'] && !query('SELECT id FROM rounds WHERE collector_id=? LIMIT 1',[$user['id']])->fetch()) throw new HttpError(403,'El control de cobranzas está disponible para el organizador de pedidos y los administradores.');
$collectionRound = get_id('round') ?: null;
if ($collectionRound && !$user['is_admin'] && !query('SELECT id FROM rounds WHERE id=? AND collector_id=?',[$collectionRound,$user['id']])->fetch()) throw new HttpError(403,'Solo podés consultar cobranzas de los pedidos que organizaste.');
if ($collectionRound && !query('SELECT id FROM rounds WHERE id=?',[$collectionRound])->fetch()) throw new HttpError(404,'Pedido inexistente.');
$billingScope = $user['is_admin'] ? 'all' : 'collector';
$showAll = get_text('status') === 'all';
[$sql,$params] = billing_query($billingScope,(int)$user['id'],$collectionRound,!$showAll);
$q = get_text('q');
$filtered = 'SELECT * FROM ('.$sql.') billing_rows';
if ($q !== '') { $filtered .= ' WHERE search_contains(name,?)=1'; $params[] = $q; }
$pager = paginate($filtered.' ORDER BY ordered_at DESC,round_id DESC,name,id',$params);
$collectionOrders = $pager['rows'];
$summary = billing_totals($billingScope,(int)$user['id'],$collectionRound);
return compact('collectionRound','showAll','q','pager','collectionOrders','summary')+['collectionItems'=>billing_items($collectionOrders)];
