<?php
declare(strict_types=1);

function apply_guest_orders_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM app_updates WHERE name='guest-orders-v1'")->fetchColumn()) return;
    $connection->exec('VACUUM INTO '.$connection->quote(data_directory().'/meriendax.sqlite.backup-guests-'.date('Ymd-His').'-'.bin2hex(random_bytes(3))));
    $connection->exec('PRAGMA foreign_keys=OFF');
    try {
        $connection->exec('BEGIN IMMEDIATE');
        try {
            if (!$connection->query("SELECT 1 FROM app_updates WHERE name='guest-orders-v1'")->fetchColumn()) {
                $columns = 'id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by';
                $before = $connection->query("SELECT $columns FROM orders ORDER BY id")->fetchAll();
                $connection->exec("CREATE TABLE orders_guest_next (
                    id INTEGER PRIMARY KEY,
                    round_id INTEGER NOT NULL REFERENCES rounds(id),
                    user_id INTEGER REFERENCES users(id),
                    notes TEXT NOT NULL DEFAULT '',
                    paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
                    payment_method TEXT NOT NULL DEFAULT '',
                    updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
                    status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled')),
                    cancelled_at TEXT, cancelled_by INTEGER REFERENCES users(id),
                    guest_name TEXT NOT NULL DEFAULT '',
                    guest_token_hash TEXT,
                    guest_ip TEXT NOT NULL DEFAULT '',
                    guest_computer TEXT NOT NULL DEFAULT '',
                    guest_computer_source TEXT NOT NULL DEFAULT '',
                    guest_suggested_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
                    guest_link_status TEXT NOT NULL DEFAULT 'registered' CHECK(guest_link_status IN ('registered','pending','approved')),
                    guest_reviewed_by INTEGER REFERENCES users(id),
                    guest_reviewed_at TEXT,
                    guest_created_at TEXT,
                    CHECK(user_id IS NOT NULL OR (guest_token_hash IS NOT NULL AND length(guest_name)>0))
                )");
                $connection->exec("INSERT INTO orders_guest_next($columns) SELECT $columns FROM orders");
                $connection->exec('DROP TABLE orders');
                $connection->exec('ALTER TABLE orders_guest_next RENAME TO orders');
                $connection->exec('CREATE INDEX orders_by_user ON orders(user_id)');
                $connection->exec("CREATE UNIQUE INDEX one_active_order_per_person ON orders(round_id,user_id) WHERE status='active'");
                $connection->exec("CREATE UNIQUE INDEX one_active_guest_order ON orders(round_id,guest_token_hash) WHERE status='active' AND guest_token_hash IS NOT NULL");
                $connection->exec("CREATE TRIGGER orders_updated AFTER UPDATE ON orders BEGIN UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id; END");
                $connection->exec("CREATE TABLE guest_link_reviews (
                    id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
                    old_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
                    new_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
                    reviewed_by INTEGER NOT NULL REFERENCES users(id),
                    created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours'))
                )");
                $connection->exec('CREATE TABLE guest_limits(bucket TEXT PRIMARY KEY, started_at INTEGER NOT NULL, hits INTEGER NOT NULL)');
                if ($before !== $connection->query("SELECT $columns FROM orders ORDER BY id")->fetchAll() || $connection->query('PRAGMA foreign_key_check')->fetch()) throw new RuntimeException('No se pudo conservar el historial al habilitar pedidos sin sesión.');
                $connection->exec("INSERT INTO app_updates(name) VALUES('guest-orders-v1')");
                $connection->exec('PRAGMA user_version=2');
            }
            $connection->exec('COMMIT');
        } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
    } finally { $connection->exec('PRAGMA foreign_keys=ON'); }
}
