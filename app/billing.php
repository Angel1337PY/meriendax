<?php
declare(strict_types=1);

function billing_query(string $scope, int $userId, ?int $roundId = null, bool $pendingOnly = true): array {
    if (!in_array($scope,['collector','user','all'],true)) throw new InvalidArgumentException('Consulta de cobranzas inválida.');
    $column = $scope === 'collector' ? 'r.collector_id' : 'o.user_id';
    $params = $scope === 'all' ? [] : [$userId];
    $identity = $scope === 'all' ? '1=1' : $column.'=?';
    $filter = '';
    if ($roundId !== null) { $filter = ' AND r.id=?'; $params[] = $roundId; }
    $sql = "SELECT o.id,o.round_id,o.user_id,o.paid_amount,o.payment_method,COALESCE(u.name,NULLIF(o.guest_name,''),'Sin usuario') name,
        r.venue_name,r.created_at ordered_at,r.status round_status,
        COALESCE(SUM(i.quantity*i.unit_price),0) total
        FROM orders o JOIN rounds r ON r.id=o.round_id LEFT JOIN users u ON u.id=o.user_id
        LEFT JOIN order_items i ON i.order_id=o.id
        WHERE o.status='active' AND r.status<>'cancelled' AND $identity $filter
        GROUP BY o.id".($pendingOnly ? ' HAVING total>o.paid_amount' : '').' ORDER BY r.created_at DESC,r.id DESC,name,o.id';
    return [$sql,$params];
}
function billing_orders(string $scope, int $userId, ?int $roundId = null, bool $pendingOnly = true): array {
    [$sql,$params] = billing_query($scope,$userId,$roundId,$pendingOnly);
    return query($sql,$params)->fetchAll();
}
function billing_totals(string $scope, int $userId, ?int $roundId = null, bool $pendingOnly = false): array {
    [$sql,$params] = billing_query($scope,$userId,$roundId,$pendingOnly);
    return query('SELECT COUNT(*) count,COALESCE(SUM(total),0) total,COALESCE(SUM(paid_amount),0) paid,COALESCE(SUM(MAX(0,total-paid_amount)),0) pending FROM ('.$sql.') financial_totals',$params)->fetch();
}

function billing_items(array $orders): array {
    if (!$orders) return [];
    $ids = array_column($orders,'id');
    $placeholders = implode(',',array_fill(0,count($ids),'?'));
    $items = query("SELECT * FROM order_items WHERE order_id IN ($placeholders) ORDER BY id",$ids)->fetchAll();
    $grouped = [];
    foreach ($items as $item) $grouped[$item['order_id']][] = $item;
    return $grouped;
}

function payment_fields(array $order, array $returnFields = []): void {
    action_form('payment',array_merge(['round_id'=>$order['round_id'],'order_id'=>$order['id']],$returnFields),'payment-form');
    ?>
    <label>Estado<select name="payment_mode"><option value="amount">Importe recibido</option><option value="paid">Marcar pagado (total exacto)</option><option value="pending">Marcar pendiente (cero)</option></select></label>
    <label>Importe recibido acumulado (G.)<input type="number" name="paid_amount" value="<?= e($order['paid_amount']) ?>" min="0" max="1000000000" step="1" required></label>
    <label>Forma de pago<input name="payment_method" value="<?= e($order['payment_method']) ?>" maxlength="80" placeholder="Efectivo, transferencia…"></label>
    <button class="primary compact">Guardar pago</button></form>
    <?php
}
