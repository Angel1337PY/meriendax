<?php
require __DIR__.'/partials/order-heading.php'; require __DIR__.'/partials/order-tabs.php';
$deliveryLines=$pager['rows']; $expected=(int)$totals['expected']; $received=(int)$totals['received'];
$complete=$expected>0 && $expected===$received; $canReceive=$round['status']!=='cancelled';
?><section class="card delivery-checklist" id="delivery-checklist"><div class="section-title"><div><p class="eyebrow">CONTROL DE DELIVERY</p><h2>Artículos de la entrega</h2></div><a href="?round=<?= e($round['id']) ?>">Cerrar control</a></div>
<?php require __DIR__.'/partials/search.php'; ?><p class="muted">Verificá lo que llegó y registrá la cantidad recibida de cada artículo. Los pedidos cancelados no se incluyen.</p>
<?php if (!$deliveryLines): ?><div class="empty"><p class="muted">No hay artículos de pedidos activos para recibir.</p></div><?php else: ?>
<div class="delivery-progress" role="status"><strong><?= $complete ? 'Entrega completa' : 'Entrega pendiente' ?></strong><span><?= e($received) ?> de <?= e($expected) ?> unidades recibidas</span><progress value="<?= e($received) ?>" max="<?= e($expected) ?>" aria-label="Unidades recibidas"></progress></div>
<?php if (!$canReceive): ?><p class="alert error">La recepción está cancelada. El control se conserva como historial.</p><?php endif; ?>
<div class="table-scroll"><table><thead><tr><th>Artículo</th><th>Solicitado</th><th>Recibido</th><th>Pendiente</th><th>Control</th></tr></thead><tbody>
<?php foreach ($deliveryLines as $line): $pending = max(0,(int)$line['expected_quantity']-(int)$line['received_quantity']); ?>
<tr><td><strong><?= e($line['product_name']) ?></strong></td><td><?= e($line['expected_quantity']) ?></td><td><?= e($line['received_quantity']) ?></td><td><span class="badge <?= $pending ? 'pending' : 'closed' ?>"><?= $pending ? e($pending).' pendientes' : 'Completo' ?></span></td><td>
<?php if ($canReceive): ?><?php action_form('receive_delivery',['round_id'=>$round['id'],'product_id'=>$line['product_id'],'expected_quantity'=>$line['expected_quantity']],'delivery-line-form'); ?><label>Cantidad recibida<input type="number" name="received_quantity" min="0" max="<?= e($line['expected_quantity']) ?>" step="1" value="<?= e(min((int)$line['expected_quantity'],(int)$line['received_quantity'])) ?>" required></label><div class="toolbar"><button class="secondary compact" name="received_mode" value="quantity">Guardar cantidad</button><button class="primary compact" name="received_mode" value="all">Marcar todo recibido</button></div></form><?php endif; ?></td></tr>
<?php endforeach; ?></tbody></table></div><?php endif; ?><?php pagination_links($pager); ?></section>
