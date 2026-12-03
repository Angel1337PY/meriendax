<?php
declare(strict_types=1);
function handle_delivery_action(string $action, array $user): void {
    if ($action === 'receive_delivery') {
        $round = round_by_id(integer($_POST['round_id'] ?? null,1));
        if ((int)$round['collector_id'] !== (int)$user['id']) throw new RuntimeException('Solo el receptor puede controlar esta entrega.');
        if ($round['status'] === 'cancelled') throw new RuntimeException('No se puede recibir una entrega cancelada.');
        $productId = integer($_POST['product_id'] ?? null,1);
        $line = null;
        foreach (delivery_summary((int)$round['id']) as $row) if ((int)$row['product_id'] === $productId) $line = $row;
        if (!$line) throw new RuntimeException('Este artículo ya no está en los pedidos activos.');
        if (integer($_POST['expected_quantity'] ?? null,1,1000000) !== (int)$line['expected_quantity']) throw new RuntimeException('Los pedidos cambiaron. Revisá las cantidades y volvé a marcar la entrega.');
        $mode = field('received_mode',20);
        if (!in_array($mode,['all','quantity'],true)) throw new RuntimeException('Acción de recepción inválida.');
        $quantity = $mode === 'all' ? (int)$line['expected_quantity'] : integer($_POST['received_quantity'] ?? null,0,(int)$line['expected_quantity']);
        query("INSERT INTO delivery_received(round_id,product_id,quantity,received_by) VALUES(?,?,?,?) ON CONFLICT(round_id,product_id) DO UPDATE SET quantity=excluded.quantity,received_by=excluded.received_by,updated_at=datetime('now','-3 hours')",[$round['id'],$productId,$quantity,$user['id']]);
    }
}
