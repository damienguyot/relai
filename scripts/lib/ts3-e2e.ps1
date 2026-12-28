$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$runtimeRoot = Join-Path $root 'runtime'
$ts3RuntimeDir = Join-Path $runtimeRoot 'ts3-e2e'
$profileDefault = Join-Path $ts3RuntimeDir 'profile'
$serverRoot = Join-Path $runtimeRoot 'ts6-server-e2e'
$serverDir = Join-Path $serverRoot 'server'
$serverLogsDir = Join-Path $serverRoot 'logs'
$serverDownloadDir = Join-Path $serverRoot 'download'
$serverPidFile = Join-Path $serverRoot 'server.pid'

$ts3ClientVersion = '3.6.2'
$ts3ClientUrl = 'https://files.teamspeak-services.com/releases/client/3.6.2/TeamSpeak3-Client-win64-3.6.2.exe'
$ts3ClientSha256 = 'EAB9E0C1A7134643E5F7116B7E0E58FAFFB20D6DB528F8B333D2C2B5D1AB68AE'
$ts6ServerVersion = '6.0.0-beta15.1'
$ts6ServerUrl = 'https://github.com/teamspeak/teamspeak6-server/releases/download/v6.0.0-beta15.1/teamspeak6-server-win-x64.zip'
$ts6ServerSha256 = 'D41405D50A00EBF574AD809C793264AD2D709DF4D904483AD01E9EBB36C2C190'

$script:Action = 'check'
$script:AcceptTs6License = $false
$script:DownloadTs3Client = $false
if ($args.Count -gt 0) {
    $first = [string]$args[0]
    if (-not $first.StartsWith('-')) {
        $script:Action = $first.ToLowerInvariant()
    }
}
foreach ($arg in $args) {
    switch ([string]$arg) {
        '--accept-ts6-license' { $script:AcceptTs6License = $true }
        '--download-ts3-client' { $script:DownloadTs3Client = $true }
    }
}
if ($env:TS6_ACCEPT_LICENSE -eq '1') { $script:AcceptTs6License = $true }

function Fail([string]$Message, [int]$Code = 1) {
    [Console]::Error.WriteLine("[ts3-e2e] $Message")
    exit $Code
}

function Info([string]$Message) {
    Write-Host "[ts3-e2e] $Message"
}

function Load-DotEnv([string]$Path) {
    if (-not (Test-Path -LiteralPath $Path)) { return }
    foreach ($raw in Get-Content -LiteralPath $Path) {
        $line = $raw.Trim()
        if (-not $line -or $line.StartsWith('#')) { continue }
        $idx = $line.IndexOf('=')
        if ($idx -le 0) { continue }
        $key = $line.Substring(0, $idx).Trim()
        $value = $line.Substring($idx + 1).Trim()
        if (($value.StartsWith('"') -and $value.EndsWith('"')) -or ($value.StartsWith("'") -and $value.EndsWith("'"))) {
            if ($value.Length -ge 2) { $value = $value.Substring(1, $value.Length - 2) }
        }
        $existing = [Environment]::GetEnvironmentVariable($key, 'Process')
        if (-not $existing) {
            [Environment]::SetEnvironmentVariable($key, $value, 'Process')
        }
    }
}

function Find-Go {
    $local = Join-Path $root 'tools\go\bin\go.exe'
    if (Test-Path -LiteralPath $local) { return $local }
    $cmd = Get-Command go.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    Fail 'go.exe introuvable (installer Go ou ajouter tools\go\bin au PATH)'
}

function Get-ExpectedTs3Exe {
    $dir = $env:TS3_INSTALL_DIR
    if (-not $dir) { return '' }
    return (Join-Path $dir 'ts3client_win64.exe')
}

function Assert-Ts3Client {
    $exe = Get-ExpectedTs3Exe
    if (-not $exe -or -not (Test-Path -LiteralPath $exe)) {
        Fail 'TS3_INSTALL_DIR ne contient pas ts3client_win64.exe (ou lancer test-ts3 setup --download-ts3-client)'
    }
    $ver = (Get-Item -LiteralPath $exe).VersionInfo.FileVersion
    if (-not ($ver -match '^\s*3[.,]\s*6[.,]\s*2\b')) {
        Fail "version TS3 client non supportee : $ver (attendu $ts3ClientVersion)"
    }
    return (Resolve-Path -LiteralPath $exe).Path
}

function Resolve-TestProfile {
    if ($env:TS3_TEST_PROFILE) {
        if (-not (Test-Path -LiteralPath $env:TS3_TEST_PROFILE)) {
            Fail "TS3_TEST_PROFILE introuvable : $($env:TS3_TEST_PROFILE)"
        }
        return (Resolve-Path -LiteralPath $env:TS3_TEST_PROFILE).Path
    }
    if (-not (Test-Path -LiteralPath $profileDefault)) {
        New-Item -ItemType Directory -Force -Path $profileDefault | Out-Null
    }
    $settings = Join-Path $profileDefault 'settings.db'
    if (-not (Test-Path -LiteralPath $settings)) {
        $userProfile = Join-Path (Join-Path $env:APPDATA 'TS3Client') 'settings.db'
        if (Test-Path -LiteralPath $userProfile) {
            Info "initialisation du profil TS3 de test depuis $userProfile"
            foreach ($name in @('settings.db', 'urls.db', 'addons.ini')) {
                $src = Join-Path (Split-Path -Parent $userProfile) $name
                if (Test-Path -LiteralPath $src) {
                    Copy-Item -LiteralPath $src -Destination (Join-Path $profileDefault $name) -Force
                }
            }
        } else {
            Info "profil TS3 vide : lancer TeamSpeak 3 une fois (ou definir TS3_TEST_PROFILE) pour initialiser settings.db"
        }
    }
    return (Resolve-Path -LiteralPath $profileDefault).Path
}

function Verify-Sha256([string]$Path, [string]$Expected) {
    $actual = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToUpperInvariant()
    if ($actual -ne $Expected.ToUpperInvariant()) {
        Fail "SHA256 invalide pour $Path : attendu $Expected, obtenu $actual"
    }
}

function Download-Verified([string]$Url, [string]$Dest, [string]$Sha256) {
    $dir = Split-Path -Parent $Dest
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    if (Test-Path -LiteralPath $Dest) {
        $actual = (Get-FileHash -LiteralPath $Dest -Algorithm SHA256).Hash.ToUpperInvariant()
        if ($actual -eq $Sha256.ToUpperInvariant()) {
            Info "archive deja presente et verifiee : $Dest"
            return
        }
        Remove-Item -LiteralPath $Dest -Force
    }
    Info "telechargement de $Url"
    & curl.exe -fsSL -o $Dest $Url
    if ($LASTEXITCODE -ne 0) { Fail "telechargement echoue : $Url" }
    Verify-Sha256 -Path $Dest -Expected $Sha256
    Info "SHA256 verifie : $Dest"
}

function Setup-Ts3Client {
    $exe = Get-ExpectedTs3Exe
    if ($exe -and (Test-Path -LiteralPath $exe)) {
        $null = Assert-Ts3Client
        Info "client TS3 officiel $ts3ClientVersion deja installe : $exe"
        return
    }
    if (-not $script:DownloadTs3Client) {
        Fail 'TS3_INSTALL_DIR absent ou invalide. Installer TeamSpeak 3 3.6.2 puis renseigner .env, ou lancer test-ts3 setup --download-ts3-client.'
    }
    $installer = Join-Path $ts3RuntimeDir 'download\TeamSpeak3-Client-win64-3.6.2.exe'
    Download-Verified -Url $ts3ClientUrl -Dest $installer -Sha256 $ts3ClientSha256
    Info "lancement de l'installateur officiel TS3 (accepter la licence TeamSpeak) : $installer"
    Start-Process -FilePath $installer -Wait
    Info 'installation terminee : renseigner TS3_INSTALL_DIR dans .env puis relancer test-ts3 setup'
}

function Find-Python {
    $python = Get-Command python.exe -ErrorAction SilentlyContinue
    if (-not $python) {
        $python = Get-Command py.exe -ErrorAction SilentlyContinue
    }
    if (-not $python) {
        Fail 'python requis pour preparer les profils et bases SQLite de test'
    }
    return $python.Source
}

function Mute-Ts3Profile([string]$ProfileDir) {
    $db = Join-Path $ProfileDir 'settings.db'
    if (-not (Test-Path -LiteralPath $db)) { return }
    $python = Find-Python
    $script = Join-Path $PSScriptRoot 'mute_ts3_profile.py'
    & $python -X utf8 $script $db
    if ($LASTEXITCODE -ne 0) { Fail "mute du profil TS3 echoue : $db" }
    Info "profil TS3 muet (soundpack desactive, volume 0) : $ProfileDir"
}

function Ensure-Ts3Profile {
    $profile = Resolve-TestProfile
    $defaultFull = [System.IO.Path]::GetFullPath($profileDefault)
    if ($profile -ieq $defaultFull) {
        Mute-Ts3Profile $profile
    }
    Info "profil TS3 de test : $profile"
}

function Prepare-MutedRunProfile([string]$SourceProfile) {
    $target = Join-Path $ts3RuntimeDir 'profile-muted'
    if (Test-Path -LiteralPath $target) { Remove-Item -LiteralPath $target -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $target | Out-Null
    foreach ($name in @('settings.db', 'urls.db', 'addons.ini')) {
        $src = Join-Path $SourceProfile $name
        if (Test-Path -LiteralPath $src) {
            Copy-Item -LiteralPath $src -Destination (Join-Path $target $name) -Force
        }
    }
    if (-not (Test-Path -LiteralPath (Join-Path $target 'settings.db'))) {
        Fail "profil TS3 sans settings.db : $SourceProfile"
    }
    Mute-Ts3Profile $target
    return (Resolve-Path -LiteralPath $target).Path
}

function Expand-Ts6Server([string]$Archive, [string]$Dest) {
    $tmp = Join-Path $serverRoot 'extract-tmp'
    if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $tmp | Out-Null
    Expand-Archive -LiteralPath $Archive -DestinationPath $tmp -Force
    $found = Get-ChildItem -LiteralPath $tmp -Recurse -Filter 'tsserver.exe' -File | Select-Object -First 1
    if (-not $found) {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
        Fail 'tsserver.exe introuvable dans l archive TS6'
    }
    $srcRoot = $found.DirectoryName
    if (Test-Path -LiteralPath $Dest) { Remove-Item -LiteralPath $Dest -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $Dest | Out-Null
    Get-ChildItem -LiteralPath $srcRoot -Force | ForEach-Object {
        Copy-Item -LiteralPath $_.FullName -Destination $Dest -Recurse -Force
    }
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
}

function Setup-Ts6Server {
    if ($script:AcceptTs6License) {
        New-Item -ItemType Directory -Force -Path $serverRoot | Out-Null
        $marker = Join-Path $serverRoot 'license.accepted'
        Set-Content -LiteralPath $marker -Value "TS6 server $ts6ServerVersion accepted on $(Get-Date -Format o)" -Encoding ASCII
        Info 'licence Beta TeamSpeak 6 Server acceptee explicitement (marqueur local runtime/ts6-server-e2e/license.accepted)'
    }
    $archive = Join-Path $serverDownloadDir 'teamspeak6-server-win-x64.zip'
    $serverExe = Join-Path $serverDir 'tsserver.exe'
    if (-not (Test-Path -LiteralPath $serverExe)) {
        Download-Verified -Url $ts6ServerUrl -Dest $archive -Sha256 $ts6ServerSha256
        Info "extraction du serveur TS6 $ts6ServerVersion dans $serverDir"
        Expand-Ts6Server -Archive $archive -Dest $serverDir
    } else {
        Info "serveur TS6 deja extrait : $serverExe"
    }
    if (-not (Test-Path -LiteralPath $serverExe)) { Fail 'tsserver.exe absent apres extraction' }
    New-Item -ItemType Directory -Force -Path $serverLogsDir | Out-Null
    $marker = Join-Path $serverRoot 'license.accepted'
    if (-not (Test-Path -LiteralPath $marker)) {
        Info 'licence TS6 non acceptee : relancer setup avec --accept-ts6-license'
    }
}

function Assert-DistReady {
    foreach ($rel in @('relai.dll', 'relai-qt.dll', 'relai\ffmpeg.exe', 'relai\relai-audio.exe')) {
        $p = Join-Path (Join-Path $root 'dist\relai') $rel
        if (-not (Test-Path -LiteralPath $p)) {
            Fail "binaire absent : dist\relai\$rel (lancer scripts\relai.bat build)"
        }
    }
}

function Get-ServerAddr {
    $hostValue = $env:TS3_TEST_SERVER
    if (-not $hostValue) { $hostValue = '127.0.0.1' }
    if ($hostValue.Contains(':')) { return $hostValue }
    $port = $env:TS3_TEST_PORT
    if (-not $port) { $port = '9987' }
    return "${hostValue}:${port}"
}

function Stop-LocalServer {
    if (-not (Test-Path -LiteralPath $serverPidFile)) { return }
    $pidText = (Get-Content -LiteralPath $serverPidFile -ErrorAction SilentlyContinue | Select-Object -First 1).Trim()
    if ($pidText -match '^\d+$') {
        $proc = Get-Process -Id ([int]$pidText) -ErrorAction SilentlyContinue
        if ($proc) {
            Info "arret du serveur TS6 local (pid $pidText)"
            & taskkill.exe /F /T /PID $pidText *> $null
        }
    }
    Remove-Item -LiteralPath $serverPidFile -Force -ErrorAction SilentlyContinue
}

function Start-LocalServer {
    $serverExe = Join-Path $serverDir 'tsserver.exe'
    if (-not (Test-Path -LiteralPath $serverExe)) {
        Fail "serveur TS6 local absent : lancer test-ts3 setup --accept-ts6-license"
    }
    $marker = Join-Path $serverRoot 'license.accepted'
    if (-not (Test-Path -LiteralPath $marker)) {
        Fail 'licence TS6 non acceptee : lancer test-ts3 setup --accept-ts6-license'
    }
    Stop-LocalServer
    New-Item -ItemType Directory -Force -Path $serverLogsDir | Out-Null
    $dbFiles = Get-ChildItem -LiteralPath $serverDir -File -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -like 'tsserver.sqlitedb*' -or $_.Name -like 'ts3server.sqlitedb*' }
    foreach ($db in $dbFiles) {
        Remove-Item -LiteralPath $db.FullName -Force -ErrorAction SilentlyContinue
    }
    $port = if ($env:TS3_TEST_PORT) { $env:TS3_TEST_PORT } else { '9987' }
    $filetransferPort = if ($env:TS3_TEST_FILETRANSFER_PORT) { $env:TS3_TEST_FILETRANSFER_PORT } else { '30033' }
    $outLog = Join-Path $serverLogsDir 'server.out.log'
    $errLog = Join-Path $serverLogsDir 'server.err.log'
    $serverArgs = @(
        '--accept-license',
        '--default-voice-port', $port,
        '--voice-ip', '127.0.0.1',
        '--filetransfer-port', $filetransferPort,
        '--filetransfer-ip', '127.0.0.1',
        '--log-path', $serverLogsDir
    )
    Initialize-LocalServerDatabase $serverExe $serverArgs $outLog $errLog
    Info "demarrage du serveur TS6 local sur 127.0.0.1:$port"
    $proc = Start-Process -FilePath $serverExe -ArgumentList $serverArgs -WorkingDirectory $serverDir -WindowStyle Hidden -RedirectStandardOutput $outLog -RedirectStandardError $errLog -PassThru
    Set-Content -LiteralPath $serverPidFile -Value $proc.Id -Encoding ASCII
    Start-Sleep -Milliseconds 500
    if ($proc.HasExited) {
        $err = Get-Content -LiteralPath $errLog -ErrorAction SilentlyContinue | Select-Object -Last 20
        Fail "serveur TS6 local arrete au demarrage : $err"
    }
}

function Initialize-LocalServerDatabase([string]$ServerExe, [string[]]$ServerArgs, [string]$OutLog, [string]$ErrLog) {
    $db = Join-Path $serverDir 'tsserver.sqlitedb'
    $startedAt = Get-Date
    $proc = Start-Process -FilePath $ServerExe -ArgumentList $ServerArgs -WorkingDirectory $serverDir -WindowStyle Hidden -RedirectStandardOutput $OutLog -RedirectStandardError $ErrLog -PassThru
    try {
        $deadline = (Get-Date).AddSeconds(20)
        while ((Get-Date) -lt $deadline -and -not $proc.HasExited) {
            if (Test-Path -LiteralPath $db) {
                $listening = Get-ChildItem -LiteralPath $serverLogsDir -Filter 'tsserver_*.log' -File -ErrorAction SilentlyContinue |
                    Where-Object { $_.LastWriteTime -ge $startedAt } |
                    Where-Object { (Get-Content -LiteralPath $_.FullName -ErrorAction SilentlyContinue) -match 'listening on' }
                if ($listening) { break }
            }
            Start-Sleep -Milliseconds 100
        }
        if ($proc.HasExited) {
            $err = Get-Content -LiteralPath $ErrLog -ErrorAction SilentlyContinue | Select-Object -Last 20
            Fail "initialisation de la base TS6 echouee : $err"
        }
        if (-not (Test-Path -LiteralPath $db)) {
            Fail 'base TS6 non creee au demarrage initial'
        }
    } finally {
        if (-not $proc.HasExited) {
            & taskkill.exe /F /T /PID $proc.Id *> $null
            try { [void]$proc.WaitForExit(5000) } catch { }
        }
    }
    $python = Find-Python
    $script = Join-Path $PSScriptRoot 'prepare_ts6_server_db.py'
    & $python -X utf8 $script $db
    if ($LASTEXITCODE -ne 0) { Fail "preparation de la base TS6 echouee : $db" }
    Info 'base TS6 initialisee (sans cle de privilege automatique, anti-flood local releve)'
}

function Invoke-GoTest([string]$RunPattern) {
    $go = Find-Go
    $helperDir = Join-Path $root 'helper'
    Push-Location -LiteralPath $helperDir
    try {
        & $go test -tags ts3e2e -count=1 -v ./integration -run $RunPattern
        $rc = $LASTEXITCODE
        if ($rc -ne 0) { exit $rc }
    } finally {
        Pop-Location
    }
}

Load-DotEnv (Join-Path $root '.env')

switch ($script:Action) {
    'setup' {
        Setup-Ts3Client
        Ensure-Ts3Profile
        Setup-Ts6Server
        Info 'setup termine'
    }
    'check' {
        $exe = Assert-Ts3Client
        $profile = Resolve-TestProfile
        Assert-DistReady
        $mode = if ($env:TS6_SERVER_MODE) { $env:TS6_SERVER_MODE.ToLowerInvariant() } else { 'local' }
        if ($mode -eq 'local') {
            if (-not (Test-Path -LiteralPath (Join-Path $serverDir 'tsserver.exe'))) {
                Fail 'serveur TS6 local absent : lancer test-ts3 setup --accept-ts6-license'
            }
            if (-not (Test-Path -LiteralPath (Join-Path $serverRoot 'license.accepted'))) {
                Fail 'licence TS6 non acceptee : lancer test-ts3 setup --accept-ts6-license'
            }
        }
        Info "TS3=$exe profil=$profile serveur=$(Get-ServerAddr) mode=$mode"
        Info 'check OK'
    }
    'run' {
        $exe = Assert-Ts3Client
        $profile = Resolve-TestProfile
        Assert-DistReady
        $mode = if ($env:TS6_SERVER_MODE) { $env:TS6_SERVER_MODE.ToLowerInvariant() } else { 'local' }
        if ($script:AcceptTs6License) {
            New-Item -ItemType Directory -Force -Path $serverRoot | Out-Null
            Set-Content -LiteralPath (Join-Path $serverRoot 'license.accepted') -Value "TS6 server $ts6ServerVersion accepted on $(Get-Date -Format o)" -Encoding ASCII
        }
        $startedLocal = $false
        try {
            if ($mode -eq 'local') {
                Start-LocalServer
                $startedLocal = $true
            }
            $mutedProfile = Prepare-MutedRunProfile $profile
            $env:RELAI_TEST_TS3_EXE = $exe
            $env:RELAI_TEST_TS3_PROFILE = $mutedProfile
            $env:RELAI_TEST_SERVER = Get-ServerAddr
            $env:RELAI_TEST_TS3_URI = ''
            $env:RELAI_TEST_NO_AUDIO = '1'
            $artifacts = Join-Path $ts3RuntimeDir ('artifacts\' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
            New-Item -ItemType Directory -Force -Path $artifacts | Out-Null
            $env:RELAI_TEST_ARTIFACTS_DIR = $artifacts
            Info "artefacts : $artifacts"
            $runPattern = 'TestTS6ServerReady|TestRealTS3'
            if ($env:RELAI_TEST_TS3_RUN) { $runPattern = $env:RELAI_TEST_TS3_RUN }
            Invoke-GoTest $runPattern
        } finally {
            if ($startedLocal) { Stop-LocalServer }
        }
    }
    default {
        Fail "action inconnue : $($script:Action) (attendu setup, check ou run)"
    }
}
