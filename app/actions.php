<?php
declare(strict_types=1);
foreach (['auth','accounts','orders','delivery','catalog','payments','guests'] as $module) require_once __DIR__.'/actions/'.$module.'.php';
function handle_action(?array $user): void {
    if (!isset($_POST['csrf']) || !is_string($_POST['csrf']) || !hash_equals($_SESSION['csrf'],$_POST['csrf'])) throw new RuntimeException('La sesión del formulario venció. Recargá la página.');
    $action=field('action',30);
    if (in_array($action,['login','register'],true)) handle_auth_action($action);
    if ($action==='guest_save') handle_guest_save();
    if (!$user) throw new HttpError(403,'Iniciá sesión para continuar.');
    if ($action==='logout') {
        $guest=array_intersect_key($_SESSION,array_flip(['guest_key','guest_name','guest_round']));
        $_SESSION=$guest; session_regenerate_id(true); $_SESSION['csrf']=bin2hex(random_bytes(32)); go();
    }
    $handlers=['approve_user'=>'accounts','user_role'=>'accounts','user_password'=>'accounts','delete_user'=>'accounts','receive_delivery'=>'delivery','start'=>'orders','save_order'=>'orders','cancel_order'=>'orders','delete_product'=>'catalog','venue'=>'catalog','product'=>'catalog','close'=>'payments','cancel'=>'payments','payment'=>'payments'];
    $handlers['review_guest']='guests'; $handlers['save_guest_staff']='guests';
    if (!isset($handlers[$action])) throw new RuntimeException('Acción desconocida.');
    $handler='handle_'.$handlers[$action].'_action';
    transaction(fn()=>$handler($action,$user));
    $_SESSION['flash'] = 'Cambios guardados.';
    if ($action === 'payment' && ($_POST['return_to'] ?? '') === 'collections') {
        $filter = ($_POST['collection_status'] ?? '') === 'all' ? 'all' : 'pending';
        $scope = filter_var($_POST['collection_round'] ?? 0,FILTER_VALIDATE_INT);
        $scope = $scope && $scope > 0 ? $scope : 0;
        go('index.php?page=collections&status='.$filter.($scope ? '&round='.$scope : ''));
    }
    if (in_array($action,['approve_user','user_role','user_password','delete_user'],true)) go(current_user()['is_admin'] ? page_url(['page'=>'users']) : 'index.php');
    if ($action === 'start') go('index.php?page=order&round='.(int)query('SELECT id FROM rounds WHERE collector_id=? ORDER BY id DESC LIMIT 1',[$user['id']])->fetchColumn());
    if ($action === 'save_order' && ($_POST['quantity_scope'] ?? '') === 'page' && ($_POST['save_destination'] ?? '') !== 'order') go(page_url(['page'=>'edit','round'=>integer($_POST['round_id'],1),'edit'=>integer($_POST['user_id'],1)]));
    if ($action === 'receive_delivery') go(page_url(['page'=>'delivery','round'=>integer($_POST['round_id'],1),'delivery'=>null]).'#delivery-checklist');
    $venueId = filter_var($_POST['venue_id'] ?? ($_POST['id'] ?? 0),FILTER_VALIDATE_INT) ?: 0;
    if ($action==='venue' && !$venueId) $venueId=(int)db()->lastInsertId();
    $destination = in_array($action, ['venue','product','delete_product'], true) ? page_url(['page'=>'maintenance','venue'=>$venueId,'product'=>null]) : 'index.php' . (isset($_POST['round_id']) ? '?page=order&round=' . integer($_POST['round_id'], 1) : '');
    go($destination);
}
