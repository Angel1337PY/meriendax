<nav class="section-nav" aria-label="Secciones del pedido">
<a href="?page=order&amp;round=<?= e($round['id']) ?>" <?= $screen==='order' ? 'aria-current="page"' : '' ?>>Pedidos del equipo</a>
<a href="?page=summary&amp;round=<?= e($round['id']) ?>" <?= $screen==='summary' ? 'aria-current="page"' : '' ?>>Resumen de artículos</a>
<?php if ($open): ?><a href="?page=edit&amp;round=<?= e($round['id']) ?>&amp;edit=<?= e($user['id']) ?>" <?= $screen==='edit' && $editId===(int)$user['id'] ? 'aria-current="page"' : '' ?>>Mi pedido</a><?php endif; ?>
<?php if ($canEditOrders && $open): ?><a href="?page=add-person&amp;round=<?= e($round['id']) ?>" <?= $screen==='add-person' || ($screen==='edit' && $editId!==(int)$user['id']) ? 'aria-current="page"' : '' ?>>Pedido para otra persona</a><?php endif; ?>
<?php if ($collector): ?><a href="?page=delivery&amp;round=<?= e($round['id']) ?>" <?= $screen==='delivery' ? 'aria-current="page"' : '' ?>>Entrega</a><?php endif; ?><?php if ($collector || $canRecordPayments): ?><a href="?page=collections&amp;round=<?= e($round['id']) ?>">Cobranzas</a><?php endif; ?>
</nav>
