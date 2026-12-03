<?php
$context = order_context($user); $round = $context['round'];
$editId = get_id('edit',(int)$user['id']);
if (!$context['open']) throw new HttpError(409,'El pedido ya no admite cambios: la recepción está '.($round['status']==='cancelled' ? 'cancelada.' : 'cerrada.'));
if ($editId !== (int)$user['id'] && !$context['canEditOrders']) throw new HttpError(403,'Solo podés modificar tu pedido.');
$editName = query("SELECT name FROM users WHERE id=? AND approval_status='approved'",[$editId])->fetchColumn();
if (!$editName) throw new HttpError(404,'Usuario inexistente.');
$editOrder = query("SELECT * FROM orders WHERE round_id=? AND user_id=? AND status='active'",[$round['id'],$editId])->fetch() ?: null;
$previousCancelled = !$editOrder && (bool)query("SELECT id FROM orders WHERE round_id=? AND user_id=? AND status='cancelled' LIMIT 1",[$round['id'],$editId])->fetch();
return $context+compact('editId','editName','editOrder','previousCancelled')+order_editor_data($round,$editOrder);
