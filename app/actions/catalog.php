<?php
declare(strict_types=1);
function handle_catalog_action(string $action, array $user): void {
    if ($action === 'delete_product') {
        if (!can_manage($user)) throw new RuntimeException('No tenés permisos para eliminar artículos.');
        $id = integer($_POST['id'] ?? null, 1);
        if (!query('SELECT id FROM products WHERE id=?',[$id])->fetch()) throw new RuntimeException('Artículo inexistente.');
        if (query('SELECT product_id FROM product_usage WHERE product_id=?',[$id])->fetch() || query('SELECT id FROM order_items WHERE product_id=? LIMIT 1',[$id])->fetch()) throw new RuntimeException('No se puede eliminar: el artículo ya fue utilizado en un pedido. Podés desactivarlo.');
        query('DELETE FROM products WHERE id=?',[$id]);
    }
    if ($action === 'venue' || $action === 'product') {
        if (!can_manage($user)) throw new RuntimeException('El mantenimiento está disponible solo para administradores.');
        $id = integer($_POST['id'] ?? 0);
        $name = field('name', 120); $active = isset($_POST['active']) ? 1 : 0;
        if ($action === 'venue') {
            if ($id) query('UPDATE venues SET name=?,active=? WHERE id=?', [$name, $active, $id]);
            else query('INSERT INTO venues(name,active) VALUES (?,?)', [$name, $active]);
        } else {
            $venueId = integer($_POST['venue_id'] ?? null, 1);
            if (!query('SELECT id FROM venues WHERE id=?', [$venueId])->fetch()) throw new RuntimeException('Local inexistente.');
            if ($id && !query('SELECT id FROM products WHERE id=? AND venue_id=?', [$id,$venueId])->fetch()) throw new RuntimeException('Artículo inexistente en este local.');
            $args = [$name, field('description', 500, false), integer($_POST['unit_price'] ?? null, 0, 1000000), $active];
            if ($id) query('UPDATE products SET name=?,description=?,unit_price=?,active=? WHERE id=? AND venue_id=?', array_merge($args, [$id, $venueId]));
            else {
                query('INSERT INTO products(name,description,unit_price,active,venue_id) VALUES (?,?,?,?,?)', array_merge($args, [$venueId]));
                $id = (int)db()->lastInsertId();
            }
            save_product_photo($id);
        }
    }
}
