<a class="back-link" href="?page=history">Historial de pedidos</a>
<?php require __DIR__.'/partials/order-heading.php'; require __DIR__.'/partials/order-tabs.php'; ?>
<?php if ($canEditOrders && $open): ?><div class="toolbar"><a class="button primary" href="?page=add-person&amp;round=<?= e($round['id']) ?>">Agregar pedido para otra persona</a></div><?php endif; ?>
<div class="stats"><div><span>Total del pedido</span><strong><?= money($totals['total']) ?></strong></div><div><span>Cobrado</span><strong><?= money($totals['paid']) ?></strong></div><div><span>Saldo neto</span><strong><?= money($totals['total']-$totals['paid']) ?></strong></div><div><span>Personas</span><strong><?= e($totals['persons']) ?></strong></div></div>
<section class="card"><?php $searchLabel='Buscar persona'; require __DIR__.'/partials/search.php'; ?></section>
<?php require __DIR__.'/partials/order-list.php'; ?>
