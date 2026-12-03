<?php require __DIR__.'/partials/order-heading.php'; require __DIR__.'/partials/order-tabs.php'; ?>
<section class="card"><div class="section-title"><div><h1>Agregar pedido para otra persona</h1><p class="muted">Buscá una persona con cuenta aprobada y elegí los artículos que pidió. El pedido y su saldo quedarán a su nombre.</p></div><a href="?page=order&amp;round=<?= e($round['id']) ?>">Volver al pedido</a></div>
<?php $searchLabel='Buscar persona'; require __DIR__.'/partials/search.php'; ?>
<div class="table-scroll"><table><thead><tr><th>Persona</th><th>Pedido</th><th>Acción</th></tr></thead><tbody>
<?php foreach ($pager['rows'] as $person): ?>
<tr><td><strong><?= e($person['name']) ?></strong></td><td><?= $person['order_id'] ? 'Ya tiene un pedido activo' : 'Sin pedido activo' ?></td><td><a class="button secondary compact" href="?page=edit&amp;round=<?= e($round['id']) ?>&amp;edit=<?= e($person['id']) ?>"><?= $person['order_id'] ? 'Modificar pedido' : 'Agregar pedido' ?></a></td></tr>
<?php endforeach; ?></tbody></table></div>
<?php if (!$pager['rows']): ?><p class="empty muted">No se encontraron personas con cuenta aprobada.</p><?php endif; ?>
<?php pagination_links($pager); ?></section>
