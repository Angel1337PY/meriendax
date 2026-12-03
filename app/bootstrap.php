<?php
declare(strict_types=1);

date_default_timezone_set('America/Asuncion');
require __DIR__ . '/database.php';
require_once __DIR__ . '/billing.php';
require_once __DIR__ . '/guests.php';
$sessionDir = data_directory() . '/sessions';
if (!is_dir($sessionDir) && !mkdir($sessionDir, 0700, true) && !is_dir($sessionDir)) throw new RuntimeException('No se pudo crear la carpeta de sesiones.');
session_save_path($sessionDir);
ini_set('session.use_strict_mode', '1');
session_set_cookie_params(['httponly' => true, 'secure' => !empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off', 'samesite' => 'Lax', 'path' => '/']);
session_start();
header('X-Content-Type-Options: nosniff');
header('X-Frame-Options: DENY');
header("Content-Security-Policy: default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'");
header('Cache-Control: no-store');

function e($value): string { return htmlspecialchars((string)$value, ENT_QUOTES, 'UTF-8'); }
function money($value): string { return 'G. ' . number_format((float)$value, 0, ',', '.'); }
function format_datetime(?string $value): string {
    if (!$value) return '—';
    $date = DateTimeImmutable::createFromFormat('!Y-m-d H:i:s',$value,new DateTimeZone('America/Asuncion'));
    $errors = DateTimeImmutable::getLastErrors();
    return $date && (!$errors || (!$errors['warning_count'] && !$errors['error_count'])) ? $date->format('d/m/Y H:i:s') : '—';
}
function go(string $url = 'index.php'): void { header('Location: ' . $url); exit; }
function csrf(): string { return '<input type="hidden" name="csrf" value="' . e($_SESSION['csrf']) . '">'; }
function field(string $key, int $max, bool $required = true): string {
    $value = $_POST[$key] ?? '';
    if (!is_string($value)) throw new RuntimeException('Dato inválido.');
    $value = trim($value);
    if (($required && $value === '') || strlen($value) > $max) throw new RuntimeException('Revisá el campo ' . $key . '.');
    return $value;
}
function integer($value, int $min = 0, int $max = 1000000000): int {
    if (!is_scalar($value) || filter_var($value, FILTER_VALIDATE_INT) === false || (int)$value < $min || (int)$value > $max) throw new RuntimeException('Importe, cantidad o identificador inválido.');
    return (int)$value;
}
function current_user(): ?array {
    if (!isset($_SESSION['uid'],$_SESSION['auth_token'])) return null;
    $user = query("SELECT id,name,is_admin,auth_token FROM users WHERE id=? AND approval_status='approved'",[$_SESSION['uid']])->fetch();
    if (!$user || !is_string($_SESSION['auth_token']) || !hash_equals($user['auth_token'],$_SESSION['auth_token'])) {
        unset($_SESSION['uid'],$_SESSION['auth_token']);
        return null;
    }
    return $user;
}
function round_by_id(int $id): array {
    $round = query('SELECT * FROM rounds WHERE id=?', [$id])->fetch();
    if (!$round) throw new RuntimeException('El pedido no existe.');
    return $round;
}
function can_manage(array $user): bool {
    return (bool)$user['is_admin'];
}
function can_edit_team_orders(array $user, array $round): bool {
    return (bool)$user['is_admin'] || (int)$round['collector_id'] === (int)$user['id'];
}
function can_record_payment(array $user, array $round): bool {
    return $round['status'] !== 'cancelled' && ((bool)$user['is_admin'] || (int)$round['collector_id'] === (int)$user['id']);
}
$_SESSION['csrf'] ??= bin2hex(random_bytes(32));
