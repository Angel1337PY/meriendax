<div class="page-heading"><div><p class="eyebrow">MIS CUENTAS</p><h1>Pedidos con saldo pendiente</h1></div><a href="index.php">Volver al inicio</a></div>
<?php if ($debts): require __DIR__.'/partials/pending.php'; else: ?><section class="card"><p>Estás al día. No tenés pedidos con saldo pendiente.</p></section><?php endif; ?>
