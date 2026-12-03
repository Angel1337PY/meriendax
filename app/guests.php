<?php
declare(strict_types=1);

// La dirección de conexión permite sugerir una cuenta; nunca acredita identidad.
function guest_token_hash(): string {
    $_SESSION['guest_key'] ??= bin2hex(random_bytes(32));
    return hash('sha256', $_SESSION['guest_key']);
}
function guest_order(int $roundId): ?array {
    return query("SELECT * FROM orders WHERE round_id=? AND guest_token_hash=? AND status='active'",[$roundId,guest_token_hash()])->fetch() ?: null;
}
function guest_suggestion(array $client): ?int {
    [$ip,$computer,$source] = $client;
    $hasHost = $computer !== '' && $computer !== $ip && in_array($source,['reverse_dns','local_host'],true);
    if ($ip === '' && !$hasHost) return null;
    $scores = [];
    $rows = query("SELECT u.id,u.registration_ip ip,u.registration_computer computer,u.registration_computer_source source
        FROM users u WHERE u.approval_status='approved'
        UNION ALL SELECT u.id,o.guest_ip,o.guest_computer,o.guest_computer_source FROM orders o JOIN users u ON u.id=o.user_id
        WHERE o.guest_link_status='approved' AND u.approval_status='approved'")->fetchAll();
    foreach ($rows as $row) {
        $sameIp = $ip !== '' && $row['ip'] === $ip;
        $sameHost = $hasHost && in_array($row['source'],['reverse_dns','local_host'],true) && strcasecmp($row['computer'],$computer) === 0;
        $score = ($sameHost ? 2 : 0) + ($sameIp ? 1 : 0);
        if ($score) $scores[$row['id']] = max($score,$scores[$row['id']] ?? 0);
    }
    if (!$scores) return null;
    $best = array_keys($scores,max($scores),true);
    return count($best) === 1 ? (int)$best[0] : null;
}
function guest_rate_limit(bool $newOrder): void {
    $ip = (string)($_SERVER['REMOTE_ADDR'] ?? 'unknown');
    $buckets = ['session:'.guest_token_hash()=>[60,30], 'ip:'.hash('sha256',$ip)=>[60,120]];
    if ($newOrder) $buckets['new:'.hash('sha256',$ip)] = [600,60];
    $blocked = false;
    transaction(function () use ($buckets,&$blocked) {
        $now=time();
        query('DELETE FROM guest_limits WHERE started_at<?',[$now-3600]);
        foreach ($buckets as $bucket=>[$window,$maximum]) {
            $old=query('SELECT * FROM guest_limits WHERE bucket=?',[$bucket])->fetch();
            $start=$old && (int)$old['started_at']>$now-$window ? (int)$old['started_at'] : $now;
            $hits=$start===$now ? 1 : (int)$old['hits']+1;
            // No reiniciar el contador si varios intentos llegan en el mismo segundo.
            if ($old && (int)$old['started_at']>$now-$window) $hits=(int)$old['hits']+1;
            query('INSERT INTO guest_limits VALUES(?,?,?) ON CONFLICT(bucket) DO UPDATE SET started_at=excluded.started_at,hits=excluded.hits',[$bucket,$start,$hits]);
            if ($hits>$maximum) $blocked=true;
        }
    });
    if ($blocked) { http_response_code(429); header('Retry-After: 60'); throw new RuntimeException('Demasiados cambios seguidos. Volvé a intentar en un minuto.'); }
}
function order_editor_data(array $round, ?array $editOrder): array {
    $q = get_text('q');
    $sql = 'SELECT p.*,EXISTS(SELECT 1 FROM product_photos f WHERE f.product_id=p.id) has_photo,COALESCE(oi.quantity,0) saved_quantity,COALESCE(oi.unit_price,p.unit_price) order_price,COALESCE(oi.product_name,p.name) display_name FROM products p LEFT JOIN order_items oi ON oi.product_id=p.id AND oi.order_id=? WHERE p.venue_id=? AND (p.active=1 OR oi.id IS NOT NULL)';
    $params = [$editOrder['id'] ?? 0,$round['venue_id']];
    if ($q !== '') { $sql .= ' AND search_contains(COALESCE(oi.product_name,p.name),?)=1'; $params[] = $q; }
    $pager = paginate($sql.' ORDER BY p.name,p.id',$params);
    $baseTotal = $editOrder ? (int)query('SELECT COALESCE(SUM(quantity*unit_price),0) FROM order_items WHERE order_id=?',[$editOrder['id']])->fetchColumn() : 0;
    return compact('q','pager','baseTotal');
}
