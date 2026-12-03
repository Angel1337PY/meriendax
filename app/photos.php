<?php
declare(strict_types=1);

function ensure_product_photos(PDO $connection): void {
    if ($connection->query("SELECT 1 FROM sqlite_master WHERE type='table' AND name='product_photos'")->fetchColumn()) return;
    $connection->exec("CREATE TABLE IF NOT EXISTS product_photos (
        product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
        mime_type TEXT NOT NULL CHECK(mime_type IN ('image/jpeg','image/png','image/webp')),
        image BLOB NOT NULL CHECK(length(image) BETWEEN 1 AND 3145728)
    )");
}

function save_product_photo(int $productId): void {
    $file = $_FILES['photo'] ?? null;
    if ($file !== null && (!is_array($file) || !isset($file['error']) || !is_int($file['error']))) throw new RuntimeException('La foto recibida no es válida.');
    if ($file !== null && $file['error'] !== UPLOAD_ERR_NO_FILE) {
        if ($file['error'] !== UPLOAD_ERR_OK) throw new RuntimeException('No se pudo adjuntar la foto. Usá una imagen JPG, PNG o WebP de hasta 3 MB.');
        if (!isset($file['tmp_name']) || !is_string($file['tmp_name']) || !is_uploaded_file($file['tmp_name'])) throw new RuntimeException('La foto recibida no es válida.');
        $size = filesize($file['tmp_name']);
        if (!$size || $size > 3 * 1024 * 1024) throw new RuntimeException('La foto debe pesar como máximo 3 MB.');
        $info = @getimagesize($file['tmp_name']);
        $types = [IMAGETYPE_JPEG=>'image/jpeg',IMAGETYPE_PNG=>'image/png',IMAGETYPE_WEBP=>'image/webp'];
        if (!$info || !isset($types[$info[2]]) || $info[0] > 10000 || $info[1] > 10000) throw new RuntimeException('Adjuntá una imagen JPG, PNG o WebP válida, de hasta 10.000 píxeles por lado.');
        $bytes = file_get_contents($file['tmp_name']);
        if ($bytes === false) throw new RuntimeException('No se pudo leer la foto.');
        $stmt = db()->prepare('INSERT INTO product_photos(product_id,mime_type,image) VALUES(?,?,?) ON CONFLICT(product_id) DO UPDATE SET mime_type=excluded.mime_type,image=excluded.image');
        $stmt->bindValue(1,$productId,PDO::PARAM_INT);
        $stmt->bindValue(2,$types[$info[2]],PDO::PARAM_STR);
        $stmt->bindValue(3,$bytes,PDO::PARAM_LOB);
        $stmt->execute();
    } elseif (isset($_POST['remove_photo'])) {
        query('DELETE FROM product_photos WHERE product_id=?',[$productId]);
    }
}

function photo_thumbnail(array $product): string {
    if (empty($product['has_photo'])) return '<span class="photo-placeholder" aria-label="Sin foto">Sin foto</span>';
    $url = 'photo.php?product='.(int)$product['id'];
    return '<button type="button" class="photo-thumbnail" data-photo-preview="'.e($url).'" data-photo-title="'.e($product['name']).'" aria-label="Ver foto de '.e($product['name']).'"><img src="'.e($url).'" alt="'.e($product['name']).'" loading="lazy" width="64" height="64"></button>';
}
