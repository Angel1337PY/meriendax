<?php
$context=order_context($user);
[$round,$editOrder]=guest_staff_order($user,(int)$context['round']['id'],get_id('order'));
if ($round['status']!=='open' || $editOrder['status']!=='active') throw new HttpError(409,'El pedido ya no admite cambios.');
$editName=$editOrder['guest_name'];
return $context+compact('editOrder','editName')+order_editor_data($round,$editOrder);
