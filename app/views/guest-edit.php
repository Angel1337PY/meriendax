<?php require __DIR__.'/partials/order-heading.php'; require __DIR__.'/partials/order-tabs.php'; ?>
<section class="card editor" id="order-editor"><h1>Pedido de <?= e($editName) ?></h1>
<?php $searchLabel='Buscar por nombre de artículo'; require __DIR__.'/partials/search.php'; ?>
<?php action_form('save_guest_staff',['round_id'=>$round['id'],'order_id'=>$editOrder['id'],'quantity_scope'=>'page'],'order-form'); ?>
<?php require __DIR__.'/partials/article-picker.php'; ?>
<label>Observaciones del pedido<textarea name="notes" maxlength="500" rows="2"><?= e($editOrder['notes']) ?></textarea></label><div class="editor-save"><strong>Total: <output id="order-total"><?= money($baseTotal) ?></output></strong><button class="primary">Guardar pedido</button></div></form><?php pagination_links($pager); ?></section>
