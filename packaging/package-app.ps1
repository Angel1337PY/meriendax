function New-MeriendaXPackage {
    param([Parameter(Mandatory)][string]$AppDirectory,[Parameter(Mandatory)][string]$OutputDirectory)
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    Add-Type -AssemblyName System.IO.Compression
    $appRoot=[IO.Path]::GetFullPath($AppDirectory).TrimEnd('\','/')
    New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
    $files=[ordered]@{}
    foreach($file in (Get-ChildItem -LiteralPath $appRoot -Recurse -File)) {
        $relative=$file.FullName.Substring($appRoot.Length+1).Replace('\','/')
        if($relative -in @('router.php','meriendax-update.json')){continue}
        $files[$relative]=(Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    $names=[string[]]@($files.Keys);[Array]::Sort($names,[StringComparer]::Ordinal)
    $canonical='';foreach($name in $names){$canonical+=$name+'='+$files[$name]+"`n"}
    $sha=[Security.Cryptography.SHA256]::Create()
    try{$release=([BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($canonical)))).Replace('-','').ToLowerInvariant()}finally{$sha.Dispose()}
    $manifest=@{format=1;minimum_host_api=1;release_id=$release;created_at=[DateTime]::UtcNow.ToString('o');files=$files}|ConvertTo-Json -Depth 5
    [IO.File]::WriteAllText((Join-Path $appRoot 'meriendax-update.json'),$manifest,[Text.UTF8Encoding]::new($false))
    $output=Join-Path $OutputDirectory ('MeriendaX-Actualizacion-'+$release.Substring(0,12)+'.zip')
    if(!(Test-Path -LiteralPath $output)) {
        $zip=[IO.Compression.ZipFile]::Open($output,[IO.Compression.ZipArchiveMode]::Create)
        try{foreach($name in @($names)+@('meriendax-update.json')){[IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,(Join-Path $appRoot $name),$name,[IO.Compression.CompressionLevel]::Optimal)|Out-Null}}finally{$zip.Dispose()}
    }
    return $output
}
