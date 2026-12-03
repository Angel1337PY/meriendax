<?php
declare(strict_types=1);
require_once __DIR__ . '/photos.php';
require_once __DIR__ . '/pagination.php';

function data_directory(): string {
    $config = require __DIR__ . '/config.php';
    $dir = $config['data_dir'];
    if (!is_dir($dir) && !mkdir($dir, 0700, true) && !is_dir($dir)) throw new RuntimeException('No se pudo crear la carpeta de datos de MeriendaX.');
    return realpath($dir) ?: $dir;
}
function db(): PDO {
    static $pdo;
    if ($pdo) return $pdo;
    $connection = new PDO('sqlite:' . data_directory() . '/meriendax.sqlite', null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION, PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC]);
    $connection->exec('PRAGMA busy_timeout=10000');
    $connection->sqliteCreateFunction('search_key','search_key',1);
    $connection->sqliteCreateFunction('search_contains','search_contains',2);
    $connection->exec('PRAGMA foreign_keys=ON');
    $connection->exec('PRAGMA journal_mode=WAL');
    $version = (int)$connection->query('PRAGMA user_version')->fetchColumn();
    if ($version > 2) throw new RuntimeException('Esta base necesita una versión más reciente de MeriendaX.');
    if ($version === 0) {
        $connection->exec('BEGIN IMMEDIATE');
        try {
            if ((int)$connection->query('PRAGMA user_version')->fetchColumn() === 0) {
                $connection->exec(file_get_contents(dirname(__DIR__) . '/database.sql'));
                $connection->exec('PRAGMA user_version=1');
            }
            $connection->exec('COMMIT');
        } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
    }
    require_once __DIR__ . '/catalog.php';
    import_coco_loli($connection);
    ensure_product_photos($connection);
    require_once __DIR__ . '/updates.php';
    apply_management_update($connection);
    require_once __DIR__ . '/operations.php';
    apply_operations_update($connection);
    apply_round_observation_update($connection);
    require_once __DIR__ . '/repeat-orders.php';
    apply_repeat_orders_update($connection);
    require_once __DIR__ . '/client-info.php';
    apply_client_info_update($connection);
    require_once __DIR__ . '/security.php';
    apply_security_update($connection);
    require_once __DIR__ . "/guest-schema.php";
    apply_guest_orders_update($connection);
    $pdo = $connection;
    return $pdo;
}
function query(string $sql, array $params = []): PDOStatement {
    $stmt = db()->prepare($sql); $stmt->execute($params); return $stmt;
}
function transaction(callable $action): void {
    $connection = db();
    // SQLite no implementa FOR UPDATE: tomar el bloqueo antes de leer.
    $connection->exec('BEGIN IMMEDIATE');
    try { $action(); $connection->exec('COMMIT'); }
    catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}
