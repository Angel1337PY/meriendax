<?php
declare(strict_types=1);
function summary_query(int $roundId, string $search=''): array {
    $sql="SELECT i.product_id,MIN(i.product_name) product_name,SUM(i.quantity) quantity,SUM(i.quantity*i.unit_price) total FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.round_id=? AND o.status='active'";
    $params=[$roundId];
    if($search!==''){$sql.=' AND search_contains(i.product_name,?)=1';$params[]=$search;}
    return [$sql.' GROUP BY i.product_id ORDER BY product_name,i.product_id',$params];
}
