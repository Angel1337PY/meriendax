<?php
declare(strict_types=1);
function handle_auth_action(string $action): void {
    if ($action === 'login' || $action === 'register') {
        $name = field('name', 80); $password = $_POST['password'] ?? '';
        if ($action === 'register') {
            if (!is_string($password) || strlen($password) < 8 || strlen($password) > 72) throw new RuntimeException('La contraseña debe tener entre 8 y 72 bytes.');
            $registration=registration_client();
            $hash=password_hash($password,PASSWORD_DEFAULT);
            transaction(function () use ($name, $hash, $registration) {
                if (query('SELECT id FROM users WHERE name=?', [$name])->fetch()) throw new RuntimeException('Ese nombre ya está registrado.');
                $token = bin2hex(random_bytes(32));
                query("INSERT INTO users(name,password_hash,is_admin,approval_status,auth_token,registration_ip,registration_computer,registration_computer_source) VALUES (?,?,0,'pending',?,?,?,?)", array_merge([$name,$hash,$token],$registration));
            });
            $_SESSION['flash']='Registro recibido. Un administrador debe aprobar tu cuenta antes de que puedas ingresar.';
            go();
        } else {
            $buckets=login_buckets($name);
            check_login_limit($buckets);
            $found = query('SELECT * FROM users WHERE name=?', [$name])->fetch();
            $hash=$found['password_hash'] ?? '$2y$12$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2uheWG/igi.';
            $valid=is_string($password) && strlen($password)<=72 && password_verify($password,$hash);
            if (!$found || !$valid) {
                record_failed_login($buckets);
                check_login_limit($buckets);
                throw new RuntimeException('Nombre o contraseña incorrectos.');
            }
            if ($found['approval_status']!=='approved') throw new RuntimeException('Tu cuenta está pendiente de aprobación por un administrador.');
            // Una cuenta válida no debe borrar el contador compartido de la IP.
            query('DELETE FROM login_attempts WHERE bucket=?',[array_key_first($buckets)]);
            $_SESSION['uid'] = (int)$found['id'];
            $_SESSION['auth_token'] = $found['auth_token'];
        }
        session_regenerate_id(true); $_SESSION['csrf'] = bin2hex(random_bytes(32)); go();
    }

}
