$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$dataDir = Join-Path $env:APPDATA 'relai'
$distDir = Join-Path $root 'dist\relai'
$env:RELAI_TEST_NO_AUDIO = '1'
Set-Location -LiteralPath $root

function Fail([string]$Message, [int]$Code = 1) {
    [Console]::Error.WriteLine("[relai] $Message")
    exit $Code
}

function Run([string]$Exe, [string[]]$Arguments = @()) {
    & $Exe @Arguments
    $rc = $LASTEXITCODE
    if ($rc -ne 0) {
        exit $rc
    }
}

function Resolve-VcVars {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    if (Test-Path -LiteralPath $vswhere) {
        $install = & $vswhere -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath 2>$null
        if ($install) {
            $candidate = Join-Path $install.Trim() 'VC\Auxiliary\Build\vcvars64.bat'
            if (Test-Path -LiteralPath $candidate) { return $candidate }
        }
    }
    $fallback = 'C:\Program Files (x86)\Microsoft Visual Studio\2019\Community\VC\Auxiliary\Build\vcvars64.bat'
    if (Test-Path -LiteralPath $fallback) { return $fallback }
    Fail 'vcvars64.bat introuvable (Visual Studio 2019/2022 requis)'
}

function Import-VcVars {
    if ($env:VSCMD_VER) { return }
    $vc = Resolve-VcVars
    $lines = & cmd.exe /d /c "call `"$vc`" >nul && set"
    if ($LASTEXITCODE -ne 0) { Fail "vcvars64.bat a echoue : $vc" }
    foreach ($line in $lines) {
        $idx = $line.IndexOf('=')
        if ($idx -gt 0) {
            Set-Item -Path ('Env:' + $line.Substring(0, $idx)) -Value $line.Substring($idx + 1)
        }
    }
}

function Setup-GoEnv {
    foreach ($rel in @('tools\go\bin', 'tools\w64devkit\w64devkit\bin', 'tools\w64devkit\bin')) {
        $dir = Join-Path $root $rel
        if (Test-Path -LiteralPath (Join-Path $dir 'gcc.exe')) { $env:PATH = "$dir;$env:PATH" }
        elseif (Test-Path -LiteralPath (Join-Path $dir 'go.exe')) { $env:PATH = "$dir;$env:PATH" }
    }
    if (-not (Get-Command go.exe -ErrorAction SilentlyContinue)) {
        Fail 'Go introuvable : lancer scripts\fetch-deps.bat ou installer Go'
    }
    $env:CGO_ENABLED = '1'
}

function Get-Go {
    $local = Join-Path $root 'tools\go\bin\go.exe'
    if (Test-Path -LiteralPath $local) { return $local }
    $cmd = Get-Command go.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    Fail 'Go introuvable : lancer scripts\fetch-deps.bat ou installer Go'
}

function Setup-QtEnv {
    $qt = $env:QT_DIR
    if (-not $qt -or -not (Test-Path -LiteralPath (Join-Path $qt 'lib\Qt5Core.lib'))) {
        $qt = Join-Path $root 'tools\qt\5.15.2\msvc2019_64'
    }
    if (-not (Test-Path -LiteralPath (Join-Path $qt 'lib\Qt5Core.lib'))) {
        Fail "Qt 5.15.2 introuvable dans $qt"
    }
    $env:QT_DIR = $qt
    $env:PATH = (Join-Path $qt 'bin') + ';' + $env:PATH
    $env:QT_PLUGIN_PATH = Join-Path $qt 'plugins'
    $env:RELAI_LANGUAGE_CONTRACT = Join-Path $root 'docs\contracts\language-normalization.json'
}

function Get-CMake {
    $local = Join-Path $root 'tools\cmake\bin\cmake.exe'
    if (Test-Path -LiteralPath $local) { return $local }
    $cmd = Get-Command cmake.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    Fail 'CMake introuvable : lancer scripts\fetch-deps.bat'
}

function Get-CTest {
    $local = Join-Path $root 'tools\cmake\bin\ctest.exe'
    if (Test-Path -LiteralPath $local) { return $local }
    $cmd = Get-Command ctest.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    Fail 'ctest introuvable : lancer scripts\fetch-deps.bat'
}

function Get-Preset {
    if ($env:RELAI_CMAKE_PRESET) { return $env:RELAI_CMAKE_PRESET }
    return 'windows'
}

function Get-BuildDir([string]$Preset) {
    switch ($Preset) {
        'windows' { return (Join-Path $root 'build\cmake') }
        'windows-nmake' { return (Join-Path $root 'build\cmake-nmake') }
        'windows-asan' { return (Join-Path $root 'build\asan') }
        'windows-analyze' { return (Join-Path $root 'build\analyze') }
        default { return (Join-Path $root (Join-Path 'build' $Preset)) }
    }
}

function Build-Preset([string]$Preset, [string[]]$Targets = @()) {
    $cmake = Get-CMake
    $buildDir = Get-BuildDir $Preset
    if ($Preset -in @('windows-nmake', 'windows-asan', 'windows-analyze')) { Import-VcVars }
    if (-not (Test-Path -LiteralPath (Join-Path $buildDir 'CMakeCache.txt'))) {
        Run $cmake @('--preset', $Preset)
    }
    if ($Targets -and $Targets.Count -gt 0) {
        Run $cmake (@('--build', '--preset', $Preset, '--target') + $Targets)
    } else {
        Run $cmake @('--build', '--preset', $Preset)
    }
}

function Invoke-Cmake([string[]]$Targets = @()) {
    Build-Preset (Get-Preset) $Targets
}

function Invoke-Build {
    foreach ($rel in @('helper\bin\ffmpeg.exe', 'helper\bin\relai-video.dll')) {
        if (-not (Test-Path -LiteralPath (Join-Path $root $rel))) {
            Fail "$rel absent : lancer scripts\fetch-deps.bat d'abord"
        }
    }
    Write-Host '[relai] build et assemblage de dist\relai...'
    Build-Preset (Get-Preset) @('dist')
    Write-Host ("Build OK : " + (Join-Path $distDir ''))
    Write-Host 'Installer : fermer TeamSpeak 3 puis lancer dist\relai\install.bat'
}

function Invoke-TestGo {
    Setup-GoEnv
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Write-Host '[relai] go vet'
        Run $go @('vet', './internal/...', './cmd/ts3plugin')
        Write-Host '[relai] go test ./...'
        Run $go @('test', './...')
        Write-Host '[relai] go test -tags relaidev ./cmd/ts3plugin'
        Run $go @('test', '-tags', 'relaidev', './cmd/ts3plugin')
    } finally {
        Pop-Location
    }
}

function Invoke-Race {
    Setup-GoEnv
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Write-Host '[relai] go test -race -count=1 ./...'
        Run $go @('test', '-race', '-count=1', './...')
    } finally {
        Pop-Location
    }
}

function Invoke-TestC([string[]]$TestArgs = @()) {
    $script = Join-Path $PSScriptRoot 'c-coverage.ps1'
    $psArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $script) + $TestArgs
    Run 'powershell' $psArgs
    $pinScript = Join-Path $PSScriptRoot 'c-plugin-pin.ps1'
    Run 'powershell' @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $pinScript)
}

function Invoke-TestQt([string[]]$Filters = @()) {
    Setup-QtEnv
    Build-Preset (Get-Preset) @('dialog-test', 'viewer-test', 'context-test', 'i18n-test', 'toolbar-test')
    $ctest = Get-CTest
    $preset = Get-Preset
    [string[]]$ctestArgs = @('--test-dir', (Get-BuildDir $preset), '--output-on-failure')
    if ($preset -eq 'windows') { $ctestArgs += @('-C', 'Release') }
    if ($Filters -and $Filters.Count -gt 0) { $ctestArgs += @('-R', ($Filters -join '|')) }
    Run $ctest $ctestArgs
}

function Invoke-TestTS3([string[]]$Ts3Args = @()) {
    $script = Join-Path $PSScriptRoot 'ts3-e2e.ps1'
    $psArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $script) + $Ts3Args
    Run 'powershell' $psArgs
}

function Invoke-TestReal([string]$Kind = '') {
    Setup-GoEnv
    $k = $Kind.ToLowerInvariant()
    $need = ''
    $tag = 'real'
    $pkg = './internal/media'
    $pattern = '^TestReal'
    switch ($k) {
        '' {
            foreach ($rel in @('dist\relai\relai\ffmpeg.exe', 'dist\relai\relai\relai-audio.exe')) {
                if (-not (Test-Path -LiteralPath (Join-Path $root $rel))) { Invoke-Build; break }
            }
        }
        'audio' {
            $need = 'dist\relai\relai\relai-audio.exe'
            $tag = 'real_audio'; $pattern = '^TestRealAudioLoopbackSelfTest$'
        }
        'gpu' {
            $need = 'dist\relai\relai\relai-video.dll'
            $tag = 'gpu'; $pattern = '^TestRealGPU|^TestRealNativeVideoPipeline'
        }
        'ts3' {
            $need = 'dist\relai\relai.dll'
            $tag = 'ts3e2e'; $pkg = './integration'; $pattern = '^TestRealTS3PublishWatchFlow$'
        }
        default { Fail "type de test real inconnu : $Kind (attendu audio, gpu ou ts3)" }
    }
    if ($need -and -not (Test-Path -LiteralPath (Join-Path $root $need))) { Invoke-Build }
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Run $go @('test', '-tags', $tag, '-count=1', '-v', $pkg, '-run', $pattern)
    } finally {
        Pop-Location
    }
}

function Invoke-Test {
    Invoke-TestGo
    Invoke-TestC
    Invoke-TestQt
}

function Invoke-TestAsan {
    Import-VcVars
    $asanLib = Join-Path $env:VCToolsInstallDir 'lib\x64\clang_rt.asan_dynamic-x86_64.lib'
    if (-not (Test-Path -LiteralPath $asanLib)) {
        [Console]::Error.WriteLine("AddressSanitizer x64 introuvable : `"$asanLib`"")
        [Console]::Error.WriteLine('Installer le composant C++ AddressSanitizer x64 via Visual Studio Installer.')
        exit 2
    }
    Build-Preset 'windows-asan' @('relai-audio', 'dialog-test', 'viewer-test', 'context-test', 'i18n-test', 'toolbar-test')
    Setup-QtEnv
    $env:ASAN_OPTIONS = 'detect_leaks=0'
    Write-Host '[relai] relai-audio --self-test-pcm'
    & (Join-Path $root 'plugin\audio\build\relai-audio.exe') --self-test-pcm *> $null
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $ctest = Get-CTest
    Run $ctest @('--test-dir', (Join-Path $root 'build\asan'), '--output-on-failure')
    Write-Host 'Tests ASan OK'
}

function Invoke-Analyze {
    Import-VcVars
    $cmake = Get-CMake
    if (-not (Test-Path -LiteralPath (Join-Path $root 'build\analyze\CMakeCache.txt'))) {
        Run $cmake @('--preset', 'windows-analyze')
    }
    $log = Join-Path $env:TEMP ('relai-analyze-' + [Guid]::NewGuid().ToString('N') + '.log')
    $cmakeArgs = @('--build', '--preset', 'windows-analyze', '--clean-first', '--target',
        'relai-audio', 'relai-qt', 'dialog-test', 'viewer-test', 'context-test', 'i18n-test', 'toolbar-test', 'perf-bench')
    & $cmake @cmakeArgs *> $log
    $rc = $LASTEXITCODE
    Get-Content -LiteralPath $log
    if ($rc -ne 0) {
        Remove-Item -LiteralPath $log -Force -ErrorAction SilentlyContinue
        exit $rc
    }
    & powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot 'analyze-filter.ps1') $log
    $rc = $LASTEXITCODE
    Remove-Item -LiteralPath $log -Force -ErrorAction SilentlyContinue
    if ($rc -ne 0) { exit $rc }
    Write-Host 'Analyse statique MSVC OK'
}

function Invoke-Format([string[]]$FormatArgs = @()) {
    $psArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $PSScriptRoot 'format.ps1'))
    if ($FormatArgs -contains '--check') { $psArgs += '-Check' }
    Run 'powershell' $psArgs
}

function Install-GolangciLint {
    $out = Join-Path $root 'tools\golangci-lint'
    $exe = Join-Path $out 'golangci-lint.exe'
    if (Test-Path -LiteralPath $exe) { return }
    $ver = '2.16.0'
    $sha = '56481ABA18CD0C47D93598C85E369090375E83C0EE1DA0B4E08F381D6CEC8219'
    $zip = Join-Path $env:TEMP "golangci-lint-$ver.zip"
    $unzip = Join-Path $env:TEMP ('golangci-unzip-' + [Guid]::NewGuid().ToString('N'))
    Write-Host "[relai] telechargement de golangci-lint v$ver..."
    Run 'curl.exe' @('-fsSL', '-o', $zip, "https://github.com/golangci/golangci-lint/releases/download/v$ver/golangci-lint-$ver-windows-amd64.zip")
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    if ($hash -ne $sha) {
        Remove-Item -LiteralPath $zip -Force -ErrorAction SilentlyContinue
        Fail 'sha256 invalide pour golangci-lint'
    }
    Expand-Archive -LiteralPath $zip -DestinationPath $unzip -Force
    $found = Get-ChildItem -LiteralPath $unzip -Recurse -Filter 'golangci-lint.exe' | Select-Object -First 1
    if (-not $found) {
        Remove-Item -LiteralPath $unzip -Recurse -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $zip -Force -ErrorAction SilentlyContinue
        Fail 'golangci-lint.exe introuvable apres extraction'
    }
    New-Item -ItemType Directory -Force -Path $out | Out-Null
    Copy-Item -LiteralPath $found.FullName -Destination $exe -Force
    Remove-Item -LiteralPath $unzip -Recurse -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $zip -Force -ErrorAction SilentlyContinue
}

function Invoke-Lint {
    Setup-GoEnv
    $exe = Join-Path $root 'tools\golangci-lint\golangci-lint.exe'
    Install-GolangciLint
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Run $exe @('run', '--config', (Join-Path $root '.golangci.yml'), './...')
    } finally {
        Pop-Location
    }
}

function Invoke-Contracts([string[]]$ContractArgs = @()) {
    Setup-GoEnv
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Run $go (@('run', './cmd/qt-contract-gen', '-root', $root) + $ContractArgs)
    } finally {
        Pop-Location
    }
}

function Invoke-Coverage([string[]]$CoverageArgs = @()) {
    $psArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $PSScriptRoot 'coverage.ps1')) + $CoverageArgs
    Run 'powershell' $psArgs
}

function Invoke-Bench {
    Setup-GoEnv
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Write-Host '[relai] budgets d''allocations'
        Run $go @('test', '-run', 'TestPerfBudget', '-count=1', './internal/media', './internal/native', './cmd/ts3plugin')
        Write-Host '[relai] benchmarks media'
        Run $go @('test', '-run', '^$', '-bench', 'Benchmark(ReadFrameBMP|ReadIVF|ReadH264|ReadOrdered|H264Depacketizer|IVFAssembler|ViewPipeWrites|ApplyGain|Ogg)', '-benchmem', '-benchtime=1s', '-count=3', './internal/media')
        Write-Host '[relai] benchmarks native'
        Run $go @('test', '-run', '^$', '-bench', 'Benchmark(ParseLine|SplitLines|BuildCommand|OnPacket)', '-benchmem', '-benchtime=1s', '-count=3', './internal/native')
        Write-Host '[relai] benchmarks config (demarrage)'
        Run $go @('test', '-run', '^$', '-bench', 'Benchmark(StartupLoad|Save)', '-benchmem', '-benchtime=1s', '-count=3', './internal/config')
        Write-Host '[relai] benchmarks Qt bridge et demarrage'
        Run $go @('test', '-run', '^$', '-bench', 'Benchmark(QtState|StartupRouter|OnPacketBatchedClientEnter)', '-benchmem', '-benchtime=1s', '-count=3', './cmd/ts3plugin')
    } finally {
        Pop-Location
    }
}

function Invoke-BenchCpp {
    Setup-QtEnv
    Build-Preset (Get-Preset) @('perf-bench')
    Run (Join-Path $root 'qt\build\perf_bench.exe') @()
}

function Invoke-PerfTail {
    Setup-GoEnv
    $go = Get-Go
    Push-Location -LiteralPath (Join-Path $root 'helper')
    try {
        Write-Host '[relai] mesures Go P50/P95/P99'
        Run $go @('test', '-run', 'TestPerfTail', '-v', '-count=1', './internal/media', './internal/native', './cmd/ts3plugin')
    } finally {
        Pop-Location
    }
    Write-Host '[relai] mesures C++ frame vers QImage'
    Invoke-BenchCpp
}

function Invoke-Package {
    foreach ($file in @('relai.dll', 'relai-qt.dll')) {
        if (-not (Test-Path -LiteralPath (Join-Path $distDir $file))) {
            Fail "dist\relai\$file absent : lancer scripts\relai.bat build d'abord"
        }
    }
    $release = Join-Path $root 'dist\release'
    if (Test-Path -LiteralPath $release) { Remove-Item -LiteralPath $release -Recurse -Force }
    New-Item -ItemType Directory -Path $release | Out-Null
    $zip = Join-Path $release 'relai.zip'
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $base = (Resolve-Path -LiteralPath $distDir).Path
    if ($base.EndsWith('\')) { $base = $base.Substring(0, $base.Length - 1) }
    $archive = [System.IO.Compression.ZipFile]::Open($zip, [System.IO.Compression.ZipArchiveMode]::Create)
    try {
        Get-ChildItem -LiteralPath $distDir -Recurse -File | Sort-Object FullName | ForEach-Object {
            $rel = $_.FullName.Substring($base.Length + 1).Replace('\', '/')
            [void][System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
                $archive, $_.FullName, $rel, [System.IO.Compression.CompressionLevel]::Optimal)
        }
    } finally {
        $archive.Dispose()
    }
    $verify = [System.IO.Compression.ZipFile]::OpenRead($zip)
    try {
        foreach ($entry in $verify.Entries) {
            if ($entry.FullName.Contains('\')) { Fail "Chemin d'entree zip non portable : $($entry.FullName)" }
        }
    } finally {
        $verify.Dispose()
    }
    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
    Set-Content -LiteralPath (Join-Path $release 'relai.zip.sha256') -Value ($hash + '  relai.zip') -Encoding ASCII
    Write-Host 'Release : dist\release\relai.zip et dist\release\relai.zip.sha256'
}

function Write-DevMarker([string]$Marker = '') {
    New-Item -ItemType Directory -Force -Path $dataDir | Out-Null
    [System.IO.File]::WriteAllText((Join-Path $dataDir 'dev_dir'), $distDir)
    if ($Marker) {
        [System.IO.File]::WriteAllText((Join-Path $dataDir $Marker), '')
    }
}

function Invoke-DevQt {
    Build-Preset (Get-Preset) @('relai-qt')
    New-Item -ItemType Directory -Force -Path $distDir | Out-Null
    Copy-Item -LiteralPath (Join-Path $root 'qt\build\relai-qt.dll') -Destination (Join-Path $distDir 'relai-qt.dll') -Force
    Write-DevMarker 'dev_qt_reload'
    Write-Host 'Rechargement Qt demande (marqueur dev_qt_reload pose).'
}

function Invoke-DevReload {
    Invoke-Build
    Write-DevMarker 'dev_update'
    Write-Host 'Mise a jour demandee (marqueur dev_update pose) : TS3 va redemarrer automatiquement.'
}

function Invoke-BuildVideo {
    $gcc = Join-Path $root 'tools\w64devkit\w64devkit\bin\gcc.exe'
    if (-not (Test-Path -LiteralPath $gcc)) { Fail "gcc introuvable : $gcc" }
    $ffSrc = $env:RELAI_FFMPEG_SRC
    if (-not $ffSrc) { $ffSrc = Join-Path $env:USERPROFILE 'ffbuild\ffmpeg' }
    $ffPrefix = $env:RELAI_FFMPEG_PREFIX
    if (-not $ffPrefix) { $ffPrefix = Join-Path $env:USERPROFILE 'ffbuild\prefix' }
    if (-not (Test-Path -LiteralPath (Join-Path $ffSrc 'libavcodec\libavcodec.a'))) {
        Fail "Bibliotheques FFmpeg introuvables dans $ffSrc"
    }
    $outDir = Join-Path $root 'helper\bin'
    New-Item -ItemType Directory -Force -Path $outDir | Out-Null
    $out = Join-Path $outDir 'relai-video.dll'
    $gccArgs = @(
        '-O2', '-std=c17', '-Wall', '-Wextra', '-Werror', '-Wno-unused-parameter',
        "-I$root\native\video", "-I$ffSrc", "-I$ffPrefix\include",
        '-o', $out, '-shared',
        "$root\native\video\pipeline.c", "$root\native\video\capture_dxgi.c",
        "$root\native\video\encoder_nvenc.c", "$root\native\video\pointer_convert.c",
        '-Wl,--start-group',
        "-L$ffSrc\libavcodec", '-lavcodec',
        "-L$ffSrc\libswscale", '-lswscale',
        "-L$ffSrc\libswresample", '-lswresample',
        "-L$ffSrc\libavutil", '-lavutil',
        '-Wl,--end-group',
        "-L$ffPrefix\lib", '-lvpx', '-ldav1d', '-laom', '-lopus', '-lx264',
        '-ld3d11', '-ldxgi', '-ldxguid', '-luuid', '-lole32', '-luser32', '-lbcrypt', '-lwinmm', '-lm', '-latomic'
    )
    Run $gcc $gccArgs
    $strip = Join-Path $root 'tools\w64devkit\w64devkit\bin\strip.exe'
    if (Test-Path -LiteralPath $strip) { Run $strip @('-s', $out) }
    Write-Host "relai-video compile : $out"
}

function Invoke-Check {
    Invoke-Contracts @('--check')
    Invoke-Format @('--check')
    Invoke-Lint
    Invoke-TestGo
    Invoke-TestC
    Invoke-Race
    Invoke-TestQt
    Invoke-Build
    Invoke-TestReal
}

function Show-Usage {
    @'
Usage : scripts\relai.bat <commande> [options]

Commandes :
  build                 compile tout et assemble dist\relai
  cmake [cibles...]     configure si besoin puis compile des cibles CMake
  test                  tests Go + C + Qt headless
  test-go               go vet + go test ./... + variante relaidev
  test-c [options]      tests unitaires C + gcov
  test-qt [filtre...]   compile et execute les tests Qt via CTest
  test-real [type]      validation reelle (type : audio, gpu ou ts3)
  test-ts3 [action]     environnement E2E TS3/TS6 (setup, check ou run)
  test-asan             tests Qt et relai-audio sous AddressSanitizer
  race                  go test -race -count=1 ./...
  check                 contrats + format + lint + tests + build + test-real
  format [--check]      formate Go + C/C++ (ou verifie)
  lint                  golangci-lint
  contracts [--check]   genere ou verifie les contrats Go/Qt
  coverage              couverture Go
  bench                 budgets et benchmarks Go
  bench-cpp             microbenchmark C++ frame vers QImage
  perf-tail             mesures de latence P50/P95/P99
  analyze               analyse statique MSVC /analyze
  package               cree dist\release\relai.zip et son SHA256
  dev-qt                recompile relai-qt et demande son rechargement TS3
  dev-reload            build complet puis redemarrage TS3 via marqueur dev_update
  build-video           compile native\video\relai-video.dll
  fetch-deps            raccourci vers scripts\fetch-deps.bat
  help                  affiche cette aide
'@ | Write-Host
}

$cmd = ''
if ($args.Count -gt 0) { $cmd = $args[0].ToLowerInvariant() }
$rest = @()
if ($args.Count -gt 1) { $rest = @($args[1..($args.Count - 1)]) }

switch ($cmd) {
    'help' { Show-Usage; exit 0 }
    '' { Show-Usage; exit 1 }
    'build' { Invoke-Build }
    'cmake' { Invoke-Cmake -Targets $rest }
    'test' { Invoke-Test }
    'test-go' { Invoke-TestGo }
    'test-c' { Invoke-TestC -TestArgs $rest }
    'test-qt' { Invoke-TestQt -Filters $rest }
    'test-real' {
        if ($rest.Count -gt 0) { Invoke-TestReal -Kind ([string]$rest[0]) } else { Invoke-TestReal }
    }
    'test-ts3' { Invoke-TestTS3 -Ts3Args $rest }
    'test-asan' { Invoke-TestAsan }
    'race' { Invoke-Race }
    'check' { Invoke-Check }
    'format' { Invoke-Format -FormatArgs $rest }
    'lint' { Invoke-Lint }
    'contracts' { Invoke-Contracts -ContractArgs $rest }
    'coverage' { Invoke-Coverage -CoverageArgs $rest }
    'bench' { Invoke-Bench }
    'bench-cpp' { Invoke-BenchCpp }
    'perf-tail' { Invoke-PerfTail }
    'analyze' { Invoke-Analyze }
    'package' { Invoke-Package }
    'dev-qt' { Invoke-DevQt }
    'dev-reload' { Invoke-DevReload }
    'build-video' { Invoke-BuildVideo }
    'fetch-deps' { Run 'cmd.exe' @('/c', (Join-Path $root 'scripts\fetch-deps.bat')) }
    default { [Console]::Error.WriteLine("[relai] commande inconnue : $cmd"); Show-Usage; exit 1 }
}
