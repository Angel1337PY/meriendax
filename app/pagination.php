<?php
declare(strict_types=1);

function search_key(string $value): string {
    $value = preg_replace('/[\s\p{Z}]+/u', '', $value) ?? '';
    return strtolower(strtr($value, ['Á'=>'a','À'=>'a','Ä'=>'a','Â'=>'a','á'=>'a','à'=>'a','ä'=>'a','â'=>'a','É'=>'e','È'=>'e','Ë'=>'e','Ê'=>'e','é'=>'e','è'=>'e','ë'=>'e','ê'=>'e','Í'=>'i','Ì'=>'i','Ï'=>'i','Î'=>'i','í'=>'i','ì'=>'i','ï'=>'i','î'=>'i','Ó'=>'o','Ò'=>'o','Ö'=>'o','Ô'=>'o','ó'=>'o','ò'=>'o','ö'=>'o','ô'=>'o','Ú'=>'u','Ù'=>'u','Ü'=>'u','Û'=>'u','ú'=>'u','ù'=>'u','ü'=>'u','û'=>'u','Ñ'=>'n','ñ'=>'n','Ç'=>'c','ç'=>'c','Ã'=>'a','ã'=>'a','Õ'=>'o','õ'=>'o']));
}
function search_contains(?string $value, ?string $query): int {
    $value = search_key($value ?? '');
    $offset = 0;
    // Buscar fragmentos literales en orden evita patrones con retroceso costoso.
    foreach (explode('%', search_key($query ?? '')) as $part) {
        if ($part === '') continue;
        if (preg_match('~'.preg_quote($part, '~').'~iu', $value, $match, PREG_OFFSET_CAPTURE, $offset) !== 1) return 0;
        $offset = $match[0][1] + strlen($match[0][0]);
    }
    return 1;
}
function get_text(string $key, string $default = ''): string {
    $value = $_GET[$key] ?? $default;
    return is_string($value) && strlen($value) <= 300 ? trim($value) : $default;
}
function get_id(string $key, int $default = 0): int {
    $value = filter_var($_GET[$key] ?? $default,FILTER_VALIDATE_INT);
    return $value !== false && $value >= 0 ? (int)$value : $default;
}
function paginate(string $sql, array $params = [], int $size = 15, string $key = 'p'): array {
    $total = (int)query('SELECT COUNT(*) FROM ('.$sql.') counted_rows',$params)->fetchColumn();
    $pages = max(1,(int)ceil($total/$size));
    $number = min(max(1,get_id($key,1)),$pages);
    $rows = query($sql.' LIMIT '.$size.' OFFSET '.(($number-1)*$size),$params)->fetchAll();
    return ['rows'=>$rows,'total'=>$total,'pages'=>$pages,'number'=>$number,'key'=>$key,'size'=>$size];
}
function page_url(array $changes = []): string {
    $params = [];
    foreach (['page','round','edit','order','delivery','q','venue','product','status','p','debts_p'] as $key) if (isset($_GET[$key]) && is_scalar($_GET[$key])) $params[$key] = (string)$_GET[$key];
    foreach ($changes as $key=>$value) { if ($value === null || $value === '') unset($params[$key]); else $params[$key] = $value; }
    return 'index.php'.($params ? '?'.http_build_query($params) : '');
}
function pagination_links(array $pager): void {
    if ($pager['total'] === 0) return;
    echo '<nav class="pagination" aria-label="Paginación"><span>'.e($pager['total']).' resultados · Página '.e($pager['number']).' de '.e($pager['pages']).'</span><div>';
    if ($pager['number'] > 1) echo '<a class="button secondary compact" href="'.e(page_url([$pager['key']=>$pager['number']-1])).'">Anterior</a>';
    if ($pager['number'] < $pager['pages']) echo '<a class="button secondary compact" href="'.e(page_url([$pager['key']=>$pager['number']+1])).'">Siguiente</a>';
    echo '</div></nav>';
}
