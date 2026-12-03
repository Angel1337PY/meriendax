<?php
declare(strict_types=1);

// Mantener los cancelados como historial y permitir un nuevo pedido activo por persona.
function apply_repeat_orders_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM app_updates WHERE name='repeat-orders-v1'")->fetchColumn()) return;
    $backup=data_directory().'/meriendax.sqlite.backup-repeat-orders-'.date('Ymd-His').'-'.bin2hex(random_bytes(3));
    $connection->exec('VACUUM INTO '.$connection->quote($backup));
    // SQLite requiere reconstruir la tabla para reemplazar UNIQUE(round_id,user_id).
    // Desactivar FK solo en esta conexión durante la copia evita cascadas al retirar la tabla anterior.
    $connection->exec('PRAGMA foreign_keys=OFF');
    try {
        $connection->exec('BEGIN IMMEDIATE');
        try {
            if (!$connection->query("SELECT 1 FROM app_updates WHERE name='repeat-orders-v1'")->fetchColumn()) {
                $connection->exec("CREATE TABLE orders_next (
                    id INTEGER PRIMARY KEY,
                    round_id INTEGER NOT NULL REFERENCES rounds(id),
                    user_id INTEGER NOT NULL REFERENCES users(id),
                    notes TEXT NOT NULL DEFAULT '',
                    paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
                    payment_method TEXT NOT NULL DEFAULT '',
                    updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
                    status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled')),
                    cancelled_at TEXT,
                    cancelled_by INTEGER REFERENCES users(id)
                )");
                $connection->exec('INSERT INTO orders_next(id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by) SELECT id,round_id,user_id,notes,paid_amount,payment_method,updated_at,status,cancelled_at,cancelled_by FROM orders');
                $connection->exec('DROP TABLE orders');
                $connection->exec('ALTER TABLE orders_next RENAME TO orders');
                $connection->exec('CREATE INDEX orders_by_user ON orders(user_id)');
                $connection->exec("CREATE UNIQUE INDEX one_active_order_per_person ON orders(round_id,user_id) WHERE status='active'");
                $connection->exec("CREATE TRIGGER orders_updated AFTER UPDATE ON orders BEGIN UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id; END");
                if ($connection->query('PRAGMA foreign_key_check')->fetch()) throw new RuntimeException('No se pudo actualizar el historial de pedidos: referencias inválidas.');
                $connection->exec("INSERT INTO app_updates(name) VALUES('repeat-orders-v1')");
            }
            $connection->exec('COMMIT');
        } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
    } finally { $connection->exec('PRAGMA foreign_keys=ON'); }
}
