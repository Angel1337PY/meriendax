<?php
declare(strict_types=1);

function apply_operations_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM app_updates WHERE name='operations-v1'")->fetchColumn()) return;
    $connection->exec('BEGIN IMMEDIATE');
    try {
        if (!$connection->query("SELECT 1 FROM app_updates WHERE name='operations-v1'")->fetchColumn()) {
            $connection->exec('ALTER TABLE users ADD COLUMN auth_token TEXT');
            $connection->exec('UPDATE users SET auth_token=lower(hex(randomblob(32)))');
            $connection->exec("CREATE TABLE delivery_received (
                round_id INTEGER NOT NULL REFERENCES rounds(id),
                product_id INTEGER NOT NULL REFERENCES products(id),
                quantity INTEGER NOT NULL CHECK(quantity BETWEEN 0 AND 1000000),
                received_by INTEGER NOT NULL REFERENCES users(id),
                updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
                PRIMARY KEY(round_id,product_id)
            )");
            $connection->exec("INSERT INTO app_updates(name) VALUES('operations-v1')");
        }
        $connection->exec('COMMIT');
    } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}

function apply_round_observation_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM app_updates WHERE name='round-observation-v1'")->fetchColumn()) return;
    $connection->exec('BEGIN IMMEDIATE');
    try {
        if (!$connection->query("SELECT 1 FROM app_updates WHERE name='round-observation-v1'")->fetchColumn()) {
            $connection->exec("ALTER TABLE rounds ADD COLUMN observation TEXT NOT NULL DEFAULT ''");
            $connection->exec("INSERT INTO app_updates(name) VALUES('round-observation-v1')");
        }
        $connection->exec('COMMIT');
    } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}

function delivery_summary(int $roundId): array {
    return query("SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) expected_quantity,
        COALESCE(MAX(d.quantity),0) received_quantity
        FROM order_items i JOIN orders o ON o.id=i.order_id
        LEFT JOIN delivery_received d ON d.round_id=o.round_id AND d.product_id=i.product_id
        WHERE o.round_id=? AND o.status='active' GROUP BY i.product_id ORDER BY product_name",[$roundId])->fetchAll();
}

function user_has_links(int $id): bool {
    return (bool)query('SELECT 1 WHERE EXISTS(SELECT 1 FROM orders WHERE user_id=?) OR EXISTS(SELECT 1 FROM rounds WHERE collector_id=?) OR EXISTS(SELECT 1 FROM orders WHERE cancelled_by=?) OR EXISTS(SELECT 1 FROM delivery_received WHERE received_by=?) OR EXISTS(SELECT 1 FROM guest_link_reviews WHERE reviewed_by=?) OR EXISTS(SELECT 1 FROM orders WHERE guest_reviewed_by=?)',[$id,$id,$id,$id,$id,$id])->fetchColumn();
}
