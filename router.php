<?php
// Lista explícita de rutas públicas para el ejecutable y el modo PHP directo.
$path = rawurldecode(parse_url($_SERVER['REQUEST_URI'], PHP_URL_PATH) ?: '/');
if (preg_match('~^/assets/[a-zA-Z0-9_.-]+\.(css|js)$~', $path) && is_file(__DIR__ . $path)) return false;
if ($path === '/' || $path === '/index.php') { require __DIR__ . '/index.php'; return true; }
if ($path === '/photo.php') { require __DIR__ . '/photo.php'; return true; }
http_response_code(404);
echo 'No encontrado';
