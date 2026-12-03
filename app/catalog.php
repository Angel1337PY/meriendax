<?php
declare(strict_types=1);

// Transcripción del menú provisto por el usuario. Un producto por sabor y presentación.
function coco_loli_products(): array {
    $products = [];
    $add = function (string $name, string $description, int $price) use (&$products): void {
        $products[] = ['name'=>$name, 'description'=>$description, 'unit_price'=>$price];
    };
    $acai = [
        'Frutas'=>[10000,15000,20000,25000],
        'Dos leches'=>[10000,15000,20000,25000],
        'Oreo'=>[15000,20000,30000,35000],
        'Oreo y Nutella'=>[null,23000,32000,38000],
        'Oreo con frutas'=>[null,23000,32000,38000],
        'Nutella con frutas'=>[null,23000,32000,38000],
        'Nutella'=>[15000,20000,30000,35000],
    ];
    foreach ($acai as $flavor=>$prices) foreach ([170,300,400,500] as $i=>$size) {
        if ($prices[$i] !== null) $add("Açaí de $flavor - $size ml", "Açaí · $flavor · vaso de $size ml", $prices[$i]);
    }
    $sweets = [
        ['Pastafrola',3000], ['Dona de chocolate',3000], ['Dona de azúcar',3000],
        ['Rollo de canela',3000], ['Bollo de dulce de leche',3000],
        ['Torta de chocolate',3000], ['Torta de vainilla',3000],
        ['Galletita de masmelo',2000], ['Kukis con chispas de chocolate',5000],
        ['Pavé de chocolate',5000], ['Pavé de vainilla',5000], ['Pavé mixto',5000],
        ['Galletita de avena',4000], ['Brownie',6000],
        ['Torta gourmet de chocolate',10000], ['Torta gourmet de vainilla',10000], ['Torta gourmet mixta',10000],
        ['Alfajor de chocolate',4000], ['Arroz con leche',5000], ['Sagú',5000],
        ['Torta helada',10000], ['Kukis con Nutella',4000], ['Mini kuki',7000],
    ];
    foreach ($sweets as [$name,$price]) $add($name, 'Dulces · Precio por unidad del menú', $price);
    // No se inventan tamaños para las presentaciones que solo indican precio.
    foreach ([2000,3000,5000] as $price) $add('Helado soft - Cono G. '.number_format($price,0,',','.'), 'Helados soft · Cono · Tamaño no especificado en el menú', $price);
    foreach ([5000,10000] as $price) $add('Helado soft con Oreo - G. '.number_format($price,0,',','.'), 'Helados soft · Con Oreo · Tamaño no especificado en el menú', $price);
    foreach ([5000,8000] as $price) $add('Helado soft - Isopor G. '.number_format($price,0,',','.'), 'Helados soft · Isopor · Tamaño no especificado en el menú', $price);
    $add('Helado soft - Isopor 1/2', 'Helados soft · Presentación Isopor 1/2 del menú', 18000);
    $add('Helado soft - Isopor 1 kg', 'Helados soft · Isopor de 1 kg', 35000);
    foreach ([5000,8000] as $price) $add('Helado a granel - Isopor G. '.number_format($price,0,',','.'), 'Helados a granel · Isopor · Tamaño no especificado en el menú', $price);
    $add('Helado a granel - Isopor 1/2', 'Helados a granel · Presentación Isopor 1/2 del menú', 20000);
    $add('Helado a granel - Isopor 1 kg', 'Helados a granel · Isopor de 1 kg', 38000);
    foreach (['Chocolate','Café','Oreo','Fresa','Vainilla','Granizado','Banana'] as $flavor) {
        foreach ([300=>10000,400=>15000,500=>20000] as $size=>$price) $add("Batido de $flavor - $size ml", "Batidos · $flavor · $size ml", $price);
    }
    foreach (['Frutilla'=>12000,'Ciruela'=>12000,'Frutas'=>12000,'Banana'=>12000,'Brownie'=>15000,'Nutella'=>15000,'Brownie y Nutella'=>20000] as $flavor=>$price) {
        $add("Sundae de $flavor - 300 ml", "Sundae · $flavor · 300 ml", $price);
    }
    return $products;
}

function import_coco_loli(PDO $connection): void {
    $key = 'coco-loli-menu-v1';
    $exists = $connection->query("SELECT 1 FROM sqlite_master WHERE type='table' AND name='catalog_imports'")->fetchColumn();
    if ($exists) {
        $check = $connection->prepare('SELECT 1 FROM catalog_imports WHERE import_key=?');
        $check->execute([$key]);
        if ($check->fetchColumn()) return;
    }
    $connection->exec('BEGIN IMMEDIATE');
    try {
        $connection->exec("CREATE TABLE IF NOT EXISTS catalog_imports (import_key TEXT PRIMARY KEY, imported_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')))");
        $check = $connection->prepare('SELECT 1 FROM catalog_imports WHERE import_key=?');
        $check->execute([$key]);
        if (!$check->fetchColumn()) {
            $find = $connection->prepare('SELECT id FROM venues WHERE trim(name)=? COLLATE NOCASE ORDER BY id LIMIT 1');
            $find->execute(['Coco Loli']);
            $venueId = $find->fetchColumn();
            if (!$venueId) {
                $connection->prepare('INSERT INTO venues(name) VALUES (?)')->execute(['Coco Loli']);
                $venueId = (int)$connection->lastInsertId();
            }
            $insert = $connection->prepare('INSERT INTO products(venue_id,name,description,unit_price) SELECT ?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM products WHERE venue_id=? AND name=? COLLATE NOCASE)');
            foreach (coco_loli_products() as $product) $insert->execute([$venueId,$product['name'],$product['description'],$product['unit_price'],$venueId,$product['name']]);
            $connection->prepare('INSERT INTO catalog_imports(import_key) VALUES (?)')->execute([$key]);
        }
        $connection->exec('COMMIT');
    } catch (Throwable $ex) { $connection->exec('ROLLBACK'); throw $ex; }
}
