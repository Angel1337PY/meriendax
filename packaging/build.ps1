param([string]$VCRuntimeDirectory = "$env:WINDIR\System32", [string]$OutputName = 'MeriendaX-Servidor.exe', [switch]$UpdateOnly)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
Add-Type -AssemblyName System.IO.Compression.FileSystem
Add-Type -AssemblyName System.IO.Compression
$project = Split-Path $PSScriptRoot -Parent
$build = Join-Path $project 'build'
$dist = Join-Path $project 'dist'
$manifest = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'php-runtime.json') -Raw | ConvertFrom-Json
New-Item -ItemType Directory -Path "$build/downloads",$dist -Force | Out-Null
$archive = Join-Path "$build/downloads" $manifest.file
if (!(Test-Path -LiteralPath $archive)) { Invoke-WebRequest -UseBasicParsing -Uri $manifest.url -OutFile $archive }
if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant() -ne $manifest.sha256) { throw 'El SHA-256 de PHP no coincide con el manifiesto.' }
$php = Join-Path $build 'php'
if (!(Test-Path -LiteralPath "$php/php.exe")) { Expand-Archive -LiteralPath $archive -DestinationPath $php }
$stage = Join-Path $build ('package-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path "$stage/php/ext","$stage/app/app","$stage/app/assets","$stage/host" -Force | Out-Null
Get-ChildItem -LiteralPath "$PSScriptRoot/host" -Filter *.php | Copy-Item -Destination "$stage/host"
# Runtime mínimo: sin extensiones ni herramientas que no usa MeriendaX.
foreach ($file in @('php.exe','php8.dll','php_pdo_sqlite.dll','libsqlite3.dll','license.txt','readme-redist-bins.txt')) {
    $source = if ($file -eq 'php_pdo_sqlite.dll') { "$php/ext/$file" } else { "$php/$file" }
    $target = if ($file -eq 'php_pdo_sqlite.dll') { "$stage/php/ext/$file" } else { "$stage/php/$file" }
    Copy-Item -LiteralPath $source -Destination $target
}
foreach ($file in @('vcruntime140.dll','vcruntime140_1.dll','msvcp140.dll')) {
    $source = Join-Path $VCRuntimeDirectory $file
    if (!(Test-Path -LiteralPath $source)) { throw "Falta $source. Proporcioná los DLL x64 de Microsoft Visual C++ mediante -VCRuntimeDirectory." }
    Copy-Item -LiteralPath $source -Destination "$stage/php/$file"
}
Copy-Item -LiteralPath "$project/index.php","$project/photo.php","$project/router.php","$project/database.sql" -Destination "$stage/app"
foreach ($file in (Get-ChildItem -LiteralPath "$project/app" -Recurse -Filter *.php)) {
    $relative = $file.FullName.Substring((Join-Path $project 'app').Length + 1)
    $target = Join-Path "$stage/app/app" $relative
    New-Item -ItemType Directory -Path (Split-Path $target -Parent) -Force | Out-Null
    Copy-Item -LiteralPath $file.FullName -Destination $target
}
Get-ChildItem -LiteralPath "$project/assets" -File | Copy-Item -Destination "$stage/app/assets"
if(Test-Path -LiteralPath "$project/reports") {
    New-Item -ItemType Directory -Path "$stage/app/reports" -Force | Out-Null
    Get-ChildItem -LiteralPath "$project/reports" -Filter *.jrxml -File | Copy-Item -Destination "$stage/app/reports"
}
# Validar con el mismo PHP y extensión que viajarán en el ejecutable.
foreach ($file in (Get-ChildItem -LiteralPath "$stage/app","$stage/host" -Recurse -Filter *.php)) {
    & "$stage/php/php.exe" -n -d "extension_dir=$stage/php/ext" -d extension=pdo_sqlite -l $file.FullName
    if ($LASTEXITCODE -ne 0) { throw "PHP inválido: $($file.FullName)" }
}
. (Join-Path $PSScriptRoot 'package-app.ps1')
$updatePath=New-MeriendaXPackage -AppDirectory (Join-Path $stage 'app') -OutputDirectory $dist
[IO.File]::WriteAllText((Join-Path $dist 'ultima-actualizacion.txt'),[IO.Path]::GetFileName($updatePath),[Text.UTF8Encoding]::new($false))
Write-Output "Actualización: $updatePath"
if($UpdateOnly){return}
# Crear el ZIP fuera del directorio a comprimir y excluir datos, tests y archivos privados del equipo.
$payload = Join-Path $build ('payload-' + [Guid]::NewGuid().ToString('N') + '.zip')
$zip = [IO.Compression.ZipFile]::Open($payload, [IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($folder in @('app','php','host')) {
        $base = Join-Path $stage $folder
        foreach ($file in (Get-ChildItem -LiteralPath $base -Recurse -File)) {
            $relative = $folder + '/' + $file.FullName.Substring($base.Length + 1).Replace('\','/')
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,$file.FullName,$relative,[IO.Compression.CompressionLevel]::Optimal) | Out-Null
        }
    }
} finally { $zip.Dispose() }
$compiler = "$env:WINDIR/Microsoft.NET/Framework64/v4.0.30319/csc.exe"
if ($OutputName -notmatch '^[a-zA-Z0-9_-]+\.exe$') { throw 'Nombre de salida inválido.' }
$output = Join-Path $dist $OutputName
$launcherSource = Join-Path $PSScriptRoot 'Launcher.cs'
$updateSource=Join-Path $PSScriptRoot 'AppUpdates.cs'
& $compiler /nologo /target:exe /platform:x64 /optimize+ /reference:System.IO.Compression.dll /reference:System.IO.Compression.FileSystem.dll /reference:System.Web.Extensions.dll "/resource:$payload,payload.zip" "/out:$output" $launcherSource $updateSource
if ($LASTEXITCODE -ne 0) { throw 'No se pudo compilar MeriendaX.exe' }
$hash = (Get-FileHash -LiteralPath $output -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText("$output.sha256", "$hash  $OutputName`n")
Write-Output "Generado: $output"
