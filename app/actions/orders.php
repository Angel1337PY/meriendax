<?php
declare(strict_types=1);
function handle_orders_action(string $action, array $user): void {
    if ($action === 'start') {
        if (query("SELECT id FROM rounds WHERE status='open'")->fetch()) throw new RuntimeException('Ya hay un pedido abierto.');
        $venue = query('SELECT * FROM venues WHERE id=? AND active=1', [integer($_POST['venue_id'] ?? null, 1)])->fetch();
        if (!$venue || !query('SELECT id FROM products WHERE venue_id=? AND active=1', [$venue['id']])->fetch()) throw new RuntimeException('Elegí un local activo con artículos.');
        query('INSERT INTO rounds(collector_id,venue_id,venue_name,observation) VALUES (?,?,?,?)', [$user['id'], $venue['id'], $venue['name'],field('observation',4000,false)]);
    }
    if ($action === 'save_order') {
        $round = round_by_id(integer($_POST['round_id'] ?? null, 1));
        if ($round['status'] !== 'open') throw new RuntimeException('El pedido ya no admite cambios: la recepción está '.($round['status']==='cancelled' ? 'cancelada.' : 'cerrada.'));
        $target = integer($_POST['user_id'] ?? null, 1);
        if ($target !== (int)$user['id'] && !can_edit_team_orders($user,$round)) throw new RuntimeException('Solo podés modificar tu pedido.');
        if (!query("SELECT id FROM users WHERE id=? AND approval_status='approved'", [$target])->fetch()) throw new RuntimeException('Elegí una persona con cuenta aprobada.');
        $existing = query("SELECT * FROM orders WHERE round_id=? AND user_id=? AND status='active'", [$round['id'], $target])->fetch();
        save_order_items($round,$existing ?: null,$target);
    }
    if ($action === 'cancel_order') {
        if (!$user['is_admin']) throw new RuntimeException('Solo el administrador puede cancelar pedidos de cualquier usuario.');
        $round = round_by_id(integer($_POST['round_id'] ?? null, 1));
        $orderId = integer($_POST['order_id'] ?? null, 1);
        $order = query('SELECT id,status FROM orders WHERE id=? AND round_id=?', [$orderId,$round['id']])->fetch();
        if (!$order) throw new RuntimeException('Pedido inexistente.');
        if ($order['status'] === 'cancelled') throw new RuntimeException('El pedido ya está cancelado.');
        query("UPDATE orders SET status='cancelled',cancelled_at=datetime('now','-3 hours'),cancelled_by=? WHERE id=?", [$user['id'],$orderId]);
    }
}

function save_order_items(array $round, ?array $existing, ?int $target, ?array $guest = null): void {
        $prices = [];
        // Se conservan precios y nombres históricos aunque cambie el catálogo.
        if ($existing) foreach (query('SELECT * FROM order_items WHERE order_id=?', [$existing['id']])->fetchAll() as $item) $prices[$item['product_id']] = $item;
        $quantities = $_POST['quantity'] ?? [];
        if (!is_array($quantities)) throw new RuntimeException('Cantidades inválidas.');
        $submitted = [];
        foreach ($quantities as $productId=>$quantity) $submitted[integer($productId,1)] = integer($quantity,0,999);
        $quantities = $submitted;
        if (($_POST['quantity_scope'] ?? '') === 'page') {
            $merged = [];
            foreach ($prices as $productId=>$item) $merged[$productId] = (int)$item['quantity'];
            foreach ($quantities as $productId=>$quantity) {
                $productId = integer($productId,1);
                $merged[$productId] = integer($quantity,0,999);
            }
            $quantities = $merged;
        }
        $ids = array_keys($quantities);
        $products = $ids ? query('SELECT * FROM products WHERE venue_id=? AND id IN ('.implode(',',array_fill(0,count($ids),'?')).')',array_merge([$round['venue_id']],$ids))->fetchAll() : [];
        $found = array_fill_keys(array_column($products,'id'),true);
        foreach ($submitted as $productId=>$quantity) if (!isset($found[$productId])) throw new RuntimeException('Artículo inválido para este pedido.');
        $lines = [];
        foreach ($products as $p) {
            $qty = integer($quantities[$p['id']] ?? 0, 0, 999);
            if (!$qty) continue;
            if (!$p['active'] && !isset($prices[$p['id']])) throw new RuntimeException('Hay un artículo inactivo. Recargá la página.');
            $old = $prices[$p['id']] ?? null;
            $lines[] = [$p['id'], $old ? $old['product_name'] : $p['name'], $old ? $old['unit_price'] : $p['unit_price'], $qty];
        }
        $total = array_sum(array_map(fn($line) => $line[2] * $line[3], $lines));
        if ($total > 1000000000) throw new RuntimeException('El total supera el límite permitido.');
        if (!$lines && $existing && (int)$existing['paid_amount'] > 0) throw new RuntimeException('El receptor debe registrar la devolución antes de eliminar un pedido con pagos.');
        if (!$existing) {
            if (!$lines) throw new RuntimeException('Elegí al menos un artículo.');
            if ($guest) {
                query("INSERT INTO orders(round_id,user_id,notes,guest_name,guest_token_hash,guest_ip,guest_computer,guest_computer_source,guest_suggested_user_id,guest_link_status,guest_created_at) VALUES (?,NULL,?,?,?,?,?,?,?,'pending',datetime('now','-3 hours'))", [$round['id'],field('notes',500,false),$guest['name'],guest_token_hash(),...$guest['client'],$guest['suggested']]);
            } else query('INSERT INTO orders(round_id,user_id,notes) VALUES (?,?,?)', [$round['id'], $target, field('notes', 500, false)]);
            $id = (int)db()->lastInsertId();
        } else {
            $id = $existing['id'];
            if (!$lines) { query('DELETE FROM orders WHERE id=?', [$id]); return; }
            query('UPDATE orders SET notes=? WHERE id=?', [field('notes', 500, false), $id]);
            query('DELETE FROM order_items WHERE order_id=?', [$id]);
        }
        foreach ($lines as $line) query('INSERT INTO order_items(order_id,product_id,product_name,unit_price,quantity) VALUES (?,?,?,?,?)', array_merge([$id], $line));

}
