<?php
if (!can_manage($user)) throw new HttpError(403,'No tenés permisos para mantener el catálogo.');
$venues = query('SELECT * FROM venues ORDER BY name,id')->fetchAll();
$venueId = get_id('venue',(int)($venues[0]['id'] ?? 0));
$venue = $venueId ? (query('SELECT * FROM venues WHERE id=?',[$venueId])->fetch() ?: null) : null;
if ($venueId && !$venue) throw new HttpError(404,'Local inexistente.');
$q = get_text('q');
$sql = 'SELECT p.*,EXISTS(SELECT 1 FROM product_photos f WHERE f.product_id=p.id) has_photo,EXISTS(SELECT 1 FROM product_usage h WHERE h.product_id=p.id) was_used FROM products p WHERE venue_id=?';
$params = [$venueId];
if ($q !== '') { $sql .= ' AND search_contains(p.name,?)=1'; $params[] = $q; }
$pager = paginate($sql.' ORDER BY p.name,p.id',$params);
return compact('venues','venue','venueId','q','pager');
