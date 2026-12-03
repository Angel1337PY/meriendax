<?php
declare(strict_types=1);
function handle_payments_action(string $action, array $user): void {
    if (in_array($action, ['close','cancel','payment'], true)) {
        $round = round_by_id(integer($_POST['round_id'] ?? null, 1));
        if ($action === 'payment') {
            if ($round['status'] === 'cancelled') throw new RuntimeException('El pedido está cancelado.');
            if (!can_record_payment($user,$round)) throw new RuntimeException('Solo el receptor de este pedido o un administrador puede registrar pagos.');
            if (query("SELECT id FROM orders WHERE id=? AND round_id=? AND status='cancelled'", [integer($_POST['order_id'] ?? null,1),$round['id']])->fetch()) throw new RuntimeException('No se pueden registrar pagos en un pedido cancelado.');
            $order = query('SELECT o.id,COALESCE(SUM(i.quantity*i.unit_price),0) total FROM orders o LEFT JOIN order_items i ON i.order_id=o.id WHERE o.id=? AND o.round_id=? GROUP BY o.id', [integer($_POST['order_id'] ?? null, 1), $round['id']])->fetch();
            if (!$order) throw new RuntimeException('Pedido inexistente.');
            $mode = field('payment_mode', 20);
            if (!in_array($mode, ['paid','pending','amount'], true)) throw new RuntimeException('Estado de pago inválido.');
            $amount = $mode === 'paid' ? (int)$order['total'] : ($mode === 'pending' ? 0 : integer($_POST['paid_amount'] ?? null));
            query('UPDATE orders SET paid_amount=?,payment_method=? WHERE id=?', [$amount, field('payment_method', 80, false), $order['id']]);
        } else {
            if ((int)$round['collector_id'] !== (int)$user['id'] && !($action === 'cancel' && $user['is_admin'])) throw new RuntimeException('Solo el receptor de este pedido puede realizar esta acción.');
            if ($round['status'] !== 'open' && !($action === 'cancel' && $user['is_admin'] && $round['status'] === 'closed')) throw new RuntimeException('Este pedido ya terminó.');
            query("UPDATE rounds SET status=?,ended_at=datetime('now','-3 hours') WHERE id=?", [$action === 'close' ? 'closed' : 'cancelled', $round['id']]);
        }
    }
}
