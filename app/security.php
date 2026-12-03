<?php
declare(strict_types=1);

function apply_security_update(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM app_updates WHERE name='access-security-v1'")->fetchColumn()) return;
    $connection->exec('BEGIN IMMEDIATE');
    try {
        if (!$connection->query("SELECT 1 FROM app_updates WHERE name='access-security-v1'")->fetchColumn()) {
            $connection->exec("ALTER TABLE users ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'pending' CHECK(approval_status IN ('pending','approved'))");
            // Las cuentas existentes conservan su acceso y los roles asignados en la base.
            $connection->exec("UPDATE users SET approval_status='approved'");
            $connection->exec('CREATE TABLE login_attempts (bucket TEXT PRIMARY KEY, failures INTEGER NOT NULL, last_attempt INTEGER NOT NULL, blocked_until INTEGER NOT NULL)');
            $connection->exec('CREATE INDEX login_attempts_expiry ON login_attempts(last_attempt)');
            $connection->exec("INSERT INTO app_updates(name) VALUES('access-security-v1')");
        }
        $connection->exec('COMMIT');
    } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}

function login_buckets(string $name): array {
    // No confiar en cabeceras reenviadas por el cliente.
    return ['account:'.hash('sha256',strtolower($name))=>5,
            'ip:'.hash('sha256',(string)($_SERVER['REMOTE_ADDR'] ?? 'unknown'))=>20];
}
function check_login_limit(array $buckets): void {
    $now = time(); $wait = 0;
    foreach ($buckets as $key=>$threshold) {
        $until = (int)query('SELECT blocked_until FROM login_attempts WHERE bucket=?',[$key])->fetchColumn();
        $wait = max($wait,$until-$now);
    }
    if ($wait > 0) {
        http_response_code(429); header('Retry-After: '.$wait);
        throw new RuntimeException('Demasiados intentos de acceso. Volvé a intentar en '.$wait.' segundos.');
    }
}
function record_failed_login(array $buckets): void {
    transaction(function () use ($buckets) {
        $now = time();
        query('DELETE FROM login_attempts WHERE last_attempt < ?',[$now-86400]);
        foreach ($buckets as $key=>$threshold) {
            $old = query('SELECT * FROM login_attempts WHERE bucket=?',[$key])->fetch();
            $count = $old && (int)$old['last_attempt'] >= $now-3600 ? (int)$old['failures']+1 : 1;
            $delay = $count < $threshold ? 0 : min(900,15*(2**min(6,$count-$threshold)));
            query('INSERT INTO login_attempts(bucket,failures,last_attempt,blocked_until) VALUES(?,?,?,?) ON CONFLICT(bucket) DO UPDATE SET failures=excluded.failures,last_attempt=excluded.last_attempt,blocked_until=excluded.blocked_until',[$key,$count,$now,$now+$delay]);
        }
    });
}
