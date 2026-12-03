param([string]$ExecutableName = 'MeriendaX.exe')
$ErrorActionPreference = 'Stop'
$project = Split-Path $PSScriptRoot -Parent
$exe = Join-Path (Join-Path $project 'dist') $ExecutableName
$php = Join-Path $project 'build/php/php.exe'
if (!(Test-Path -LiteralPath $exe)) { throw 'Ejecutar packaging/build.ps1 primero.' }
$testData = Join-Path $project ('build/test-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $testData | Out-Null
# Elegir un puerto local libre sin modificar el firewall.
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
$listener.Start()
$port = $listener.LocalEndpoint.Port
$listener.Stop()
$url = 'http://127.0.0.1:' + $port
for ($run = 0; $run -lt 2; $run++) {
    $proc = Start-Process -FilePath $exe -ArgumentList @('--no-browser','--port',"$port",'--data-dir',('"'+$testData+'"')) -WindowStyle Hidden -PassThru -RedirectStandardOutput "$testData/launcher-$run.log" -RedirectStandardError "$testData/server-$run.log"
    try {
        $ready = $false
        for ($i = 0; $i -lt 40; $i++) {
            if ($proc.HasExited) { break }
            try { Invoke-WebRequest -UseBasicParsing -Uri "$url/" -TimeoutSec 2 | Out-Null; $ready = $true; break }
            catch { Start-Sleep -Milliseconds 200 }
        }
        if (!$ready) { throw "No se pudo iniciar el ejecutable. Revisar $testData" }
        $testArgs = @('-n','-d',"extension_dir=$project/build/php/ext",'-d','extension=pdo_sqlite',"$PSScriptRoot/integration.php",$url,$testData)
        if ($run -eq 1) { $testArgs += '--verify-persistence' }
        & $php @testArgs
        if ($LASTEXITCODE -ne 0) { throw "Fallaron las pruebas. Revisar $testData" }
        if ($run -eq 1) {
            & $php -n -d "extension_dir=$project/build/php/ext" -d extension=pdo_sqlite "$PSScriptRoot/pagination.php" $url $testData
            if ($LASTEXITCODE -ne 0) { throw "Falló la paginación. Revisar $testData" }
            & $php -n -d "extension_dir=$project/build/php/ext" -d extension=pdo_sqlite "$PSScriptRoot/repeat-orders.php" $url $testData
            if ($LASTEXITCODE -ne 0) { throw "Falló la prueba de pedidos cancelados. Revisar $testData" }
        }
    } finally {
        if (!$proc.HasExited) { Stop-Process -Id $proc.Id }
        $proc.WaitForExit()
        $proc.Dispose()
    }
}
Write-Output "Ejecutable verificado. Datos aislados de prueba: $testData"
