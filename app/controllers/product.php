<?php
if (!can_manage($user)) throw new HttpError(403,'No tenés permisos para mantener el catálogo.');
$id = get_id('product'); $venueId = get_id('venue');
$product = $id ? query('SELECT p.*,EXISTS(SELECT 1 FROM product_photos f WHERE f.product_id=p.id) has_photo FROM products p WHERE p.id=?',[$id])->fetch() : ['id'=>0,'venue_id'=>$venueId,'name'=>'','description'=>'','unit_price'=>0,'active'=>1,'has_photo'=>0];
if (!$product) throw new HttpError(404,'Artículo inexistente.');
$venue = query('SELECT * FROM venues WHERE id=?',[$product['venue_id']])->fetch();
if (!$venue) throw new HttpError(404,'Elegí un local antes de agregar un artículo.');
return compact('product','venue');
