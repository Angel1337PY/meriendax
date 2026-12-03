$ErrorActionPreference='Stop'
$project=Split-Path $PSScriptRoot -Parent
$exe=Join-Path $project 'dist/MeriendaX-Servidor.exe'
$php=Join-Path $project 'build/php/php.exe'
$extension=Join-Path $project 'build/php/ext'
$data=Join-Path $project ('build/security-'+[Guid]::NewGuid().ToString('N').Substring(0,12))
New-Item -ItemType Directory -Path $data -Force|Out-Null
$listener=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0);$listener.Start();$port=$listener.LocalEndpoint.Port;$listener.Stop()
$url='http://127.0.0.1:'+$port
$server=Start-Process -FilePath $exe -ArgumentList @('--host','127.0.0.1','--no-browser','--port',"$port",'--data-dir',('"'+$data+'"')) -WindowStyle Hidden -PassThru -RedirectStandardOutput "$data/server.out" -RedirectStandardError "$data/server.err"
try{
    $ready=$false
    for($i=0;$i -lt 60;$i++){if($server.HasExited){break};try{Invoke-WebRequest -UseBasicParsing -Uri "$url/" -TimeoutSec 2|Out-Null;$ready=$true;break}catch{Start-Sleep -Milliseconds 100}}
    if(!$ready){throw "No se pudo iniciar la instancia aislada: $data"}
    & $php -n -d "extension_dir=$extension" -d extension=pdo_sqlite "$PSScriptRoot/security-review.php" $url $data
    if($LASTEXITCODE -ne 0){throw "La verificación no terminó: $data"}
}finally{if(!$server.HasExited){Stop-Process -Id $server.Id};$server.WaitForExit();$server.Dispose()}
