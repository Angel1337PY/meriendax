<?php
$roundId=get_id('round');
if ($roundId) {
    $round=query('SELECT * FROM rounds WHERE id=?',[$roundId])->fetch() ?: null;
    if (!$round || ($round['status']!=='open' && !guest_order($roundId))) throw new HttpError(404,'No se encontró ese pedido.');
} else {
    $round=query("SELECT * FROM rounds WHERE status='open' ORDER BY id DESC LIMIT 1")->fetch() ?: null;
    if (!$round && isset($_SESSION['guest_round'])) $round=query('SELECT * FROM rounds WHERE id=?',[(int)$_SESSION['guest_round']])->fetch() ?: null;
}
$editOrder=$round ? guest_order((int)$round['id']) : null;
$editName=$editOrder['guest_name'] ?? ($_SESSION['guest_name'] ?? '');
$items=$editOrder ? query('SELECT * FROM order_items WHERE order_id=? ORDER BY id',[$editOrder['id']])->fetchAll() : [];
$editorData=$round && $round['status']==='open' ? order_editor_data($round,$editOrder) : [];
return compact('round','editOrder','editName','items')+$editorData;
