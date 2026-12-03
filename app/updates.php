<?php
declare(strict_types=1);

function apply_management_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM sqlite_master WHERE type='table' AND name='app_updates'")->fetchColumn()) {
        if ($connection->query("SELECT 1 FROM app_updates WHERE name='management-v1'")->fetchColumn()) return;
    }
    $connection->exec('BEGIN IMMEDIATE');
    try {
        $connection->exec('CREATE TABLE IF NOT EXISTS app_updates(name TEXT PRIMARY KEY)');
        if (!$connection->query("SELECT 1 FROM app_updates WHERE name='management-v1'")->fetchColumn()) {
            $connection->exec("ALTER TABLE orders ADD COLUMN status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled'))");
            $connection->exec('ALTER TABLE orders ADD COLUMN cancelled_at TEXT');
            $connection->exec('ALTER TABLE orders ADD COLUMN cancelled_by INTEGER REFERENCES users(id)');
            $connection->exec('CREATE TABLE product_usage(product_id INTEGER PRIMARY KEY REFERENCES products(id))');
            $connection->exec('INSERT INTO product_usage(product_id) SELECT DISTINCT product_id FROM order_items');
            $connection->exec('CREATE TRIGGER remember_product_usage AFTER INSERT ON order_items BEGIN INSERT OR IGNORE INTO product_usage(product_id) VALUES(NEW.product_id); END');
            $connection->exec("INSERT INTO app_updates(name) VALUES('management-v1')");
        }
        $connection->exec('COMMIT');
    } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}
