<?php
declare(strict_types=1);
function handle_accounts_action(string $action, array $user): void {
    if (in_array($action,['approve_user','user_role','user_password','delete_user'],true)) {
        if (!$user['is_admin']) throw new RuntimeException('Solo los administradores pueden mantener usuarios.');
        $targetId = integer($_POST['user_id'] ?? null,1);
        $target = query('SELECT id,name,is_admin,approval_status FROM users WHERE id=?',[$targetId])->fetch();
        if (!$target) throw new RuntimeException('El usuario no existe.');
        if ($action === 'approve_user') {
            query("UPDATE users SET approval_status='approved' WHERE id=?",[$targetId]);
        } elseif ($action === 'user_role') {
            if ($target['approval_status']!=='approved') throw new RuntimeException('Aprobá la cuenta antes de asignarle un rol.');
            $admin = integer($_POST['is_admin'] ?? null,0,1);
            if (!$admin && $target['is_admin'] && (int)query('SELECT COUNT(*) FROM users WHERE is_admin=1')->fetchColumn() <= 1) throw new RuntimeException('Debe quedar al menos un administrador.');
            query('UPDATE users SET is_admin=? WHERE id=?',[$admin,$targetId]);
        } elseif ($action === 'user_password') {
            $password = $_POST['new_password'] ?? null;
            if (!is_string($password) || strlen($password) < 8 || strlen($password) > 72) throw new RuntimeException('La nueva contraseña debe tener entre 8 y 72 bytes.');
            if ($password !== ($_POST['password_confirmation'] ?? null)) throw new RuntimeException('La confirmación de contraseña no coincide.');
            $token = bin2hex(random_bytes(32));
            query('UPDATE users SET password_hash=?,auth_token=? WHERE id=?',[password_hash($password,PASSWORD_DEFAULT),$token,$targetId]);
            if ($targetId === (int)$user['id']) $_SESSION['auth_token'] = $token;
        } else {
            if ($targetId === (int)$user['id']) throw new RuntimeException('No podés eliminar tu propia cuenta.');
            if (user_has_links($targetId)) throw new RuntimeException('No se puede eliminar: el usuario tiene pedidos o recepciones asociados.');
            if ($target['is_admin'] && (int)query('SELECT COUNT(*) FROM users WHERE is_admin=1')->fetchColumn() <= 1) throw new RuntimeException('Debe quedar al menos un administrador.');
            query('DELETE FROM users WHERE id=?',[$targetId]);
        }
    }
}
