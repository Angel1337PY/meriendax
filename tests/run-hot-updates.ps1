$ErrorActionPreference='Stop'
$project=Split-Path $PSScriptRoot -Parent
. (Join-Path $project 'packaging/package-app.ps1')
$exe=Join-Path $project 'dist/MeriendaX-Servidor.exe'
$php=Join-Path $project 'build/php/php.exe'
$extension=Join-Path $project 'build/php/ext'
$root=Join-Path $project ('build/hot-'+[Guid]::NewGuid().ToString('N').Substring(0,12))
$data=Join-Path $root 'data'
New-Item -ItemType Directory -Path $data -Force|Out-Null
$packageName=[IO.File]::ReadAllText((Join-Path $project 'dist/ultima-actualizacion.txt')).Trim()
$basePackage=Join-Path $project ('dist/'+$packageName)
$goodApp=Join-Path $root 'good-app'
Expand-Archive -LiteralPath $basePackage -DestinationPath $goodApp
$encoding=[Text.UTF8Encoding]::new($false)
$homeViewPath=Join-Path $goodApp 'app/views/home.php'
[IO.File]::AppendAllText($homeViewPath,"`n<p>VERSION-HOT-A</p>",$encoding)
[IO.File]::AppendAllText((Join-Path $goodApp 'assets/style.css'),"`n/* HOT-CSS-A */",$encoding)
$database=Join-Path $goodApp 'app/database.php'
$code=[IO.File]::ReadAllText($database).Replace('    $pdo = $connection;', '$connection->exec(''CREATE TABLE IF NOT EXISTS hot_schema_a(id INTEGER PRIMARY KEY)'');'+"`n"+'    $pdo = $connection;')
[IO.File]::WriteAllText($database,$code,$encoding)
$good=New-MeriendaXPackage -AppDirectory $goodApp -OutputDirectory (Join-Path $root 'packages')
$failApp=Join-Path $root 'fail-app'
Expand-Archive -LiteralPath $good -DestinationPath $failApp
$database=Join-Path $failApp 'app/database.php'
$failure=@'
    if (is_file(data_directory().'/fail-live.flag')) {
        $connection->exec('CREATE TABLE hot_failed_migration(id INTEGER)');
        throw new RuntimeException('Fallo de migración simulado solo en datos activos');
    }
    $pdo = $connection;
'@
$code=[IO.File]::ReadAllText($database).Replace('    $pdo = $connection;',$failure)
[IO.File]::WriteAllText($database,$code,$encoding)
$fail=New-MeriendaXPackage -AppDirectory $failApp -OutputDirectory (Join-Path $root 'packages')
$invalidApp=Join-Path $root 'invalid-app'
Expand-Archive -LiteralPath $good -DestinationPath $invalidApp
[IO.File]::WriteAllText((Join-Path $invalidApp 'app/broken.php'),'<?php function {',$encoding)
$invalid=New-MeriendaXPackage -AppDirectory $invalidApp -OutputDirectory (Join-Path $root 'packages')
$tampered=Join-Path $root 'tampered.zip'
Copy-Item -LiteralPath $good -Destination $tampered
$zip=[IO.Compression.ZipFile]::Open($tampered,[IO.Compression.ZipArchiveMode]::Update)
try{$entry=$zip.GetEntry('assets/style.css');$entry.Delete();$new=$zip.CreateEntry('assets/style.css');$writer=[IO.StreamWriter]::new($new.Open());$writer.Write('contenido alterado');$writer.Dispose()}finally{$zip.Dispose()}
$listener=[Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0);$listener.Start();$port=$listener.LocalEndpoint.Port;$listener.Stop()
$url='http://127.0.0.1:'+$port
function Start-TestServer {
    $process=Start-Process -FilePath $exe -ArgumentList @('--no-browser','--port',"$port",'--data-dir',('"'+$data+'"')) -WindowStyle Hidden -PassThru -RedirectStandardOutput "$root/server-out-$([Guid]::NewGuid().ToString('N')).log" -RedirectStandardError "$root/server-err-$([Guid]::NewGuid().ToString('N')).log"
    $ready=$false
    for($i=0;$i -lt 60;$i++){if($process.HasExited){break};try{Invoke-WebRequest -UseBasicParsing -Uri "$url/" -TimeoutSec 2|Out-Null;if(Test-Path -LiteralPath (Join-Path $data '.server.json')){$ready=$true;break};Start-Sleep -Milliseconds 100}catch{Start-Sleep -Milliseconds 100}}
    if(!$ready){if(!$process.HasExited){Stop-Process -Id $process.Id};throw "No se inició servidor: $root"}
    return $process
}
function Check-Http([string]$mode) {
    & $php -n -d "extension_dir=$extension" -d extension=pdo_sqlite "$PSScriptRoot/hot-updates.php" $mode $url $data
    if($LASTEXITCODE -ne 0){throw "Falló prueba HTTP: $mode"}
}
function Apply-TestUpdate([string]$package,[bool]$rollback,[bool]$success) {
    $id=[Guid]::NewGuid().ToString('N')
    $arguments=@('--data-dir',('"'+$data+'"'))
    if($rollback){$arguments+='--rollback'}else{$arguments+=@('--update',('"'+$package+'"'))}
    $process=Start-Process -FilePath $exe -ArgumentList $arguments -WindowStyle Hidden -Wait -PassThru -RedirectStandardOutput "$root/update-$id.out" -RedirectStandardError "$root/update-$id.err"
    $process.WaitForExit();$exitCode=$process.ExitCode;$process.Dispose()
    if(($exitCode -eq 0) -ne $success){Get-Content -LiteralPath "$root/update-$id.out","$root/update-$id.err";throw "Resultado de actualización inesperado: código=$exitCode, esperado=$success"}
    $current=Get-Process -Id $script:phpProcessId -ErrorAction Stop
    if($current.StartTime -ne $script:phpStartTime){throw 'El proceso PHP fue reemplazado'}
    Write-Output ('OK: '+$(if($success){'Actualización o regreso completado'}else{'Paquete inválido rechazado'})+' sin cambiar PID del servidor')
}
$server=Start-TestServer
try {
    $info=Get-Content -LiteralPath "$data/.server.json" -Raw|ConvertFrom-Json
    $script:phpProcessId=[int]$info.pid;$script:phpStartTime=(Get-Process -Id $script:phpProcessId).StartTime
    Check-Http 'setup'
    Apply-TestUpdate $good $false $true
    Check-Http 'after-good'
    Apply-TestUpdate $tampered $false $false
    Apply-TestUpdate $invalid $false $false
    [IO.File]::WriteAllText((Join-Path $data 'fail-live.flag'),'1')
    Apply-TestUpdate $fail $false $false
    Check-Http 'failure'
    Apply-TestUpdate '' $true $true
    Check-Http 'rollback'
    Apply-TestUpdate $good $false $true
}finally{if(!$server.HasExited){Stop-Process -Id $server.Id};$server.WaitForExit();$server.Dispose()}
$server=Start-TestServer
try{
    $response=Invoke-WebRequest -UseBasicParsing -Uri "$url/" -TimeoutSec 5
    if($response.Headers['X-MeriendaX-Release'] -eq 'bundled'){throw 'No conservó la actualización al reiniciar'}
    Check-Http 'failure'
    Write-Output 'OK: La versión instalada persiste al reiniciar manualmente.'
}finally{if(!$server.HasExited){Stop-Process -Id $server.Id};$server.WaitForExit();$server.Dispose()}
Write-Output "Pruebas de actualización en caliente verificadas: $root"
