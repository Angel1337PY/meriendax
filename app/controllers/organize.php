<?php
$active = query("SELECT r.*,u.name collector_name FROM rounds r JOIN users u ON u.id=r.collector_id WHERE r.status='open'")->fetch() ?: null;
$venues = query('SELECT v.* FROM venues v WHERE active=1 AND EXISTS(SELECT 1 FROM products p WHERE p.venue_id=v.id AND p.active=1) ORDER BY name,id')->fetchAll();
return compact('active','venues');
