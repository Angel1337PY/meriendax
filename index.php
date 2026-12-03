<?php
// Punto de entrada: autenticación, acciones y selección de pantalla.
declare(strict_types=1);
require __DIR__.'/app/bootstrap.php';
require __DIR__.'/app/http.php';
require __DIR__.'/app/actions.php';
$routes = require __DIR__.'/app/routes.php';
$error = null; $user = null; $ready = false;
$screen = screen_for_request();
try {
    $user = current_user(); db(); $ready = true;
    if ($_SERVER['REQUEST_METHOD'] === 'POST') handle_action($user);
} catch (Throwable $ex) {
    if ($ex instanceof HttpError) http_response_code($ex->status);
    if ($ex instanceof PDOException) { error_log((string)$ex); $error = 'No se pudo acceder a SQLite. Revisá la carpeta de datos.'; }
    else $error = $ex instanceof RuntimeException ? $ex->getMessage() : 'No se pudo completar la operación.';
    $screen = screen_for_failed_action($screen);
}
$flash = $_SESSION['flash'] ?? null; unset($_SESSION['flash']);
$canViewCollections = $ready && $user && ($user['is_admin'] || (bool)query('SELECT id FROM rounds WHERE collector_id=? LIMIT 1',[$user['id']])->fetch());
$title = 'MeriendaX'; $data = [];
if (!$ready) $template = 'setup';
else {
    try {
        if (!$user) {
            if ($screen === 'home') $screen = 'guest';
            if (!in_array($screen,['guest','login'],true)) throw new HttpError(403,'Iniciá sesión para acceder a esta pantalla.');
        } elseif ($screen === 'login') $screen = 'home';
        if (!isset($routes[$screen])) throw new HttpError(404,'No se encontró esa pantalla.');
        [$title,$template] = $routes[$screen];
        $data = load_screen(__DIR__.'/app/controllers/'.$template.'.php',$user);
    } catch (Throwable $ex) {
        http_response_code($ex instanceof HttpError ? $ex->status : 500);
        if ($ex instanceof HttpError) $error ??= $ex->getMessage();
        else { error_log((string)$ex); $error ??= 'No se pudo abrir la pantalla.'; }
        $template = 'message';
    }
}
extract($data,EXTR_SKIP);
$view = __DIR__.'/app/views/'.$template.'.php';
require __DIR__.'/app/views/layout.php';
