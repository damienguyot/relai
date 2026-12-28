$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$gccDirs = @(
    (Join-Path $root 'tools\w64devkit\w64devkit\bin'),
    (Join-Path $root 'tools\w64devkit\bin')
)
foreach ($d in $gccDirs) {
    if (Test-Path -LiteralPath (Join-Path $d 'gcc.exe')) { $env:PATH = "$d;$env:PATH" }
}
$gcc = (Get-Command gcc.exe -ErrorAction Stop).Source
$build = Join-Path $root 'build\ctests'
New-Item -ItemType Directory -Force -Path $build | Out-Null
$fixture = Join-Path $build 'plugin_pin_fixture.dll'
$harness = Join-Path $build 'test_plugin_pin.exe'

$dllArgs = @(
    '-std=c17', '-O0', '-g', '-Wall', '-Wextra', '-Werror', '-shared',
    '-I', (Join-Path $root 'helper\cmd\ts3plugin'),
    '-I', (Join-Path $root 'refs\ts3client-pluginsdk\include'),
    (Join-Path $root 'ctests\plugin_pin_stub.c'),
    (Join-Path $root 'helper\cmd\ts3plugin\plugin.c'),
    (Join-Path $root 'helper\cmd\ts3plugin\ts3parse.c'),
    (Join-Path $root 'helper\cmd\ts3plugin\ts3_compat.c'),
    '-o', $fixture,
    '-luser32', '-lshell32'
)
& $gcc @dllArgs
if ($LASTEXITCODE -ne 0) { Write-Host 'Echec compilation fixture plugin_pin'; exit 1 }

$exeArgs = @(
    '-std=c17', '-O0', '-g', '-Wall', '-Wextra', '-Werror',
    '-I', (Join-Path $root 'refs\ts3client-pluginsdk\include'),
    (Join-Path $root 'ctests\test_plugin_pin.c'),
    '-o', $harness
)
& $gcc @exeArgs
if ($LASTEXITCODE -ne 0) { Write-Host 'Echec compilation test_plugin_pin'; exit 1 }

& $harness $fixture
if ($LASTEXITCODE -ne 0) { Write-Host 'Echec test_plugin_pin'; exit 1 }
Write-Host 'Test plugin pin OK.'
exit 0
