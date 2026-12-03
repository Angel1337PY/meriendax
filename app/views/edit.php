<?php require __DIR__.'/partials/order-heading.php'; require __DIR__.'/partials/order-tabs.php'; ?>
<?php if ($previousCancelled): ?><div class="alert success" role="status">El pedido individual anterior está cancelado. La recepción sigue abierta: podés elegir artículos para un nuevo pedido. El anterior se conserva en el historial.</div><?php endif; ?>
<section class="card editor" id="order-editor"><div class="section-title"><div><h1>Pedido de <?= e($editName) ?></h1><p class="muted">Buscá artículos, indicá cantidades y guardá los cambios de esta página antes de pasar a otra.</p></div><a href="?page=order&amp;round=<?= e($round['id']) ?>">Volver al pedido</a></div>
<?php $searchLabel='Buscar por nombre de artículo'; require __DIR__.'/partials/search.php'; ?>
<?php action_form('save_order',['round_id'=>$round['id'],'user_id'=>$editId,'quantity_scope'=>'page'],'order-form'); ?>
<?php require __DIR__.'/partials/article-picker.php'; ?>
<label>Observaciones del pedido<textarea name="notes" maxlength="500" rows="2"><?= e($editOrder['notes'] ?? '') ?></textarea></label><div class="editor-save"><strong>Total del pedido: <output id="order-total"><?= money($baseTotal) ?></output></strong><div class="toolbar"><button class="secondary" name="save_destination" value="edit">Guardar cantidades</button><button class="primary" name="save_destination" value="order">Guardar y volver al pedido</button></div></div></form>
<?php pagination_links($pager); ?></section>
