<?php
declare(strict_types=1);
final class Client {
    private string $cookie = '';
    private string $csrf = '';
    public array $headers=[];
    public int $timeout=10;
    public function request(string $path = '/', ?array $post = null, ?array $upload = null): array {
        global $url;
        $headers = "Connection: close\r\n" . ($this->cookie ? "Cookie: {$this->cookie}\r\n" : '').($this->headers ? implode("\r\n",$this->headers)."\r\n" : '');
        $options = ['method'=>$post === null ? 'GET' : 'POST','header'=>$headers,'ignore_errors'=>true,'follow_location'=>0,'timeout'=>$this->timeout];
        if ($post !== null && $upload === null) { $options['header'] .= "Content-Type: application/x-www-form-urlencoded\r\n"; $options['content'] = http_build_query($post); }
        elseif ($post !== null) {
            $boundary = 'MeriendaX'.bin2hex(random_bytes(12));
            $options['header'] .= "Content-Type: multipart/form-data; boundary=$boundary\r\n";
            $content = '';
            foreach ($post as $key=>$value) $content .= "--$boundary\r\nContent-Disposition: form-data; name=\"$key\"\r\n\r\n$value\r\n";
            $content .= "--$boundary\r\nContent-Disposition: form-data; name=\"photo\"; filename=\"{$upload['name']}\"\r\nContent-Type: {$upload['type']}\r\n\r\n{$upload['bytes']}\r\n--$boundary--\r\n";
            $options['content'] = $content;
        }
        $body = file_get_contents($url . $path, false, stream_context_create(['http'=>$options]));
        if ($body === false) throw new RuntimeException('No se pudo conectar al ejecutable.');
        foreach ($http_response_header as $header) if (preg_match('/^Set-Cookie: (PHPSESSID=[^;]+)/i', $header, $match)) $this->cookie = $match[1];
        if (preg_match('/name="csrf" value="([^"]+)"/', $body, $match)) $this->csrf = $match[1];
        return ['status'=>(int)substr($http_response_header[0],9,3),'body'=>$body,'headers'=>$http_response_header];
    }
    public function post(string $action, array $fields = [], ?array $upload = null): array { $this->request('/?page=login'); return $this->request('/', array_merge(['action'=>$action,'csrf'=>$this->csrf],$fields),$upload); }
}
