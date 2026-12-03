<?php
declare(strict_types=1);

function handle_guest_save(): void {
    $roundId = integer($_POST['round_id'] ?? null,1);
    $existing = guest_order($roundId);
    guest_rate_limit(!$existing);
    $name = $existing ? $existing['guest_name'] : field('guest_name',80);
    if (preg_match('/[\x00-\x1f\x7f]/',$name)) throw new RuntimeException('Revisá el nombre.');
    // DNS puede tardar: resolver antes de tomar el bloqueo de escritura de SQLite.
    $client = $existing ? null : registration_client();
    transaction(function () use ($roundId,$name,$client) {
        $round = round_by_id($roundId);
        if ($round['status'] !== 'open') throw new HttpError(409,'La recepción ya no admite cambios.');
        $existing = guest_order($roundId);
        save_order_items($round,$existing,null,$existing ? null : ['name'=>$name,'client'=>$client,'suggested'=>guest_suggestion($client)]);
    });
    $_SESSION['guest_name']=$name;
    $_SESSION['guest_round']=$roundId;
    $_SESSION['flash']='Pedido guardado.';
    go(page_url(['page'=>'guest','round'=>$roundId,'order'=>null,'edit'=>null]));
}

function guest_staff_order(array $user, int $roundId, int $orderId): array {
    $round=round_by_id($roundId);
    if (!can_edit_team_orders($user,$round)) throw new HttpError(403,'Solo el organizador o un administrador puede revisar este pedido.');
    if ($round['status']==='cancelled') throw new HttpError(409,'La recepción está cancelada.');
    $order=query("SELECT * FROM orders WHERE id=? AND round_id=? AND guest_token_hash IS NOT NULL",[$orderId,$roundId])->fetch();
    if (!$order) throw new HttpError(404,'No se encontró ese pedido sin sesión.');
    return [$round,$order];
}

function handle_guests_action(string $action, array $user): void {
    [$round,$order]=guest_staff_order($user,integer($_POST['round_id'] ?? null,1),integer($_POST['order_id'] ?? null,1));
    if ($order['status'] !== 'active') throw new HttpError(409,'El pedido individual está cancelado.');
    if ($action==='save_guest_staff') {
        if ($round['status']!=='open') throw new HttpError(409,'La recepción ya no admite cambios.');
        save_order_items($round,$order,$order['user_id'] === null ? null : (int)$order['user_id']);
        return;
    }
    $target=integer($_POST['linked_user_id'] ?? null,0);
    if ($target && !query("SELECT id FROM users WHERE id=? AND approval_status='approved'",[$target])->fetch()) throw new RuntimeException('Elegí una cuenta aprobada.');
    if ($target && query("SELECT id FROM orders WHERE round_id=? AND user_id=? AND status='active' AND id<>?",[$round['id'],$target,$order['id']])->fetch()) throw new RuntimeException('Esa persona ya tiene un pedido activo en esta recepción. Elegí otra cuenta o dejá el pedido sin usuario.');
    query('INSERT INTO guest_link_reviews(order_id,old_user_id,new_user_id,reviewed_by) VALUES(?,?,?,?)',[$order['id'],$order['user_id'],$target ?: null,$user['id']]);
    query("UPDATE orders SET user_id=?,guest_link_status='approved',guest_reviewed_by=?,guest_reviewed_at=datetime('now','-3 hours') WHERE id=?",[$target ?: null,$user['id'],$order['id']]);
}
