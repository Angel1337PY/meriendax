$ErrorActionPreference='Stop'
$project=Split-Path $PSScriptRoot -Parent
$exe=Join-Path $project 'dist/MeriendaX-Seguridad.exe'
$php=Join-Path $project 'build/php/php.exe'
$data=Join-Path $project ('build/access-'+[Guid]::NewGuid().ToString('N').Substring(0,12))
New-Item -ItemType Directory -Path $data | Out-Null
$listener=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0); $listener.Start(); $port=$listener.LocalEndpoint.Port; $listener.Stop()
$url='http://127.0.0.1:'+$port
for($run=0;$run -lt 2;$run++) {
    $server=Start-Process -FilePath $exe -ArgumentList @('--host','127.0.0.1','--no-browser','--port',"$port",'--data-dir',('"'+$data+'"')) -WindowStyle Hidden -PassThru -RedirectStandardOutput "$data/server-$run.out" -RedirectStandardError "$data/server-$run.err"
    try {
        $ready=$false
        for($i=0;$i -lt 60;$i++){if($server.HasExited){break};try{Invoke-WebRequest -UseBasicParsing -Uri "$url/" -TimeoutSec 2 | Out-Null; $ready=$true;break}catch{Start-Sleep -Milliseconds 100}}
        if(!$ready){throw "No se pudo iniciar: $data"}
        $testArgs=@('-n','-d',"extension_dir=$project/build/php/ext",'-d','extension=pdo_sqlite',"$PSScriptRoot/access-security.php",$url,$data)
        if($run -eq 1){$testArgs+='--restart'}
        & $php @testArgs
        if($LASTEXITCODE -ne 0){throw "Falló verificación: $data"}
    } finally {if(!$server.HasExited){Stop-Process -Id $server.Id};$server.WaitForExit();$server.Dispose()}
}
Write-Output "Seguridad verificada en: $data"
