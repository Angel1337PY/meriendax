<?php
declare(strict_types=1);

final class HttpError extends RuntimeException {
    public function __construct(public int $status, string $message) { parent::__construct($message); }
}
function action_form(string $action, array $fields = [], string $class = ''): void {
    echo '<form method="post"'.($action === 'product' ? ' enctype="multipart/form-data"' : '').' class="'.e($class).'">'.csrf().'<input type="hidden" name="action" value="'.e($action).'">';
    foreach ($fields as $key=>$value) echo '<input type="hidden" name="'.e($key).'" value="'.e($value).'">';
}
function load_screen(string $file, ?array $user): array { return (static function () use ($file,$user) { return require $file; })(); }
function screen_for_request(): string {
    $page = get_text('page');
    if ($page !== '') return $page;
    if (get_id('round')) return get_id('edit') ? 'edit' : (get_text('delivery') === '1' ? 'delivery' : 'order');
    return 'home';
}
function screen_for_failed_action(string $screen): string {
    $action = $_POST['action'] ?? '';
    if ($action === 'login' || $action === 'register') return 'login';
    if ($action === 'guest_save') { $_GET['round'] = $_POST['round_id'] ?? 0; return 'guest'; }
    if ($action === 'review_guest') { $_GET['round']=$_POST['round_id'] ?? 0; $_GET['order']=$_POST['order_id'] ?? 0; return 'guest-review'; }
    if ($action === 'save_guest_staff') { $_GET['round']=$_POST['round_id'] ?? 0; $_GET['order']=$_POST['order_id'] ?? 0; return 'guest-edit'; }
    if ($action === 'start') return 'organize';
    if ($action === 'save_order') { $_GET['round'] = $_POST['round_id'] ?? 0; $_GET['edit'] = $_POST['user_id'] ?? 0; return 'edit'; }
    if (in_array($action,['approve_user','user_role','user_password','delete_user'],true)) return 'users';
    if (in_array($action,['venue','product','delete_product'],true)) {
        $_GET['venue'] = $_POST['venue_id'] ?? ($_GET['venue'] ?? 0);
        if ($action==='product') { $_GET['product']=$_POST['id'] ?? 0; return 'product'; }
        return 'maintenance';
    }
    if ($action === 'receive_delivery') { $_GET['round'] = $_POST['round_id'] ?? 0; return 'delivery'; }
    if (isset($_POST['round_id'])) { $_GET['round'] = $_POST['round_id']; return ($_POST['return_to'] ?? '') === 'collections' ? 'collections' : 'order'; }
    return $screen;
}
function order_context(array $user): array {
    $id = get_id('round');
    $round = query('SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.id=?',[$id])->fetch();
    if (!$round) throw new HttpError(404,'No se encontró ese pedido.');
    return ['round'=>$round,'collector'=>(int)$round['collector_id']===(int)$user['id'],'canEditOrders'=>can_edit_team_orders($user,$round),'canRecordPayments'=>can_record_payment($user,$round),'open'=>$round['status']==='open','labels'=>['open'=>'Abierto','closed'=>'Cerrado','cancelled'=>'Cancelado']];
}
