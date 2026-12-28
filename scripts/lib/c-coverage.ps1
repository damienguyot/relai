param(
    [double]$MinLines = 95.0
)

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
$gcov = (Get-Command gcov.exe -ErrorAction Stop).Source
$build = Join-Path $root 'build\ctests'
New-Item -ItemType Directory -Force -Path $build | Out-Null
Get-ChildItem -LiteralPath $build -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Extension -in '.gcda', '.gcno', '.exe' } |
    Remove-Item -Force

$cases = @(
    @{
        Name = 'test_ts3parse'
        Sources = @('ctests\test_ts3parse.c', 'helper\cmd\ts3plugin\ts3parse.c')
        Includes = @('helper\cmd\ts3plugin')
        Target = 'ts3parse.c'
    },
    @{
        Name = 'test_ts3_compat'
        Sources = @('ctests\test_ts3_compat.c', 'helper\cmd\ts3plugin\ts3_compat.c')
        Includes = @('helper\cmd\ts3plugin')
        Target = 'ts3_compat.c'
    },
    @{
        Name = 'test_pointer_convert'
        Sources = @('ctests\test_pointer_convert.c', 'native\video\pointer_convert.c')
        Includes = @('native\video')
        Target = 'pointer_convert.c'
    }
)

$results = @{}
foreach ($case in $cases) {
    $exe = Join-Path $build ($case.Name + '.exe')
    $args = @('-std=c17', '-O0', '-g', '--coverage', '-Wall', '-Wextra', '-Werror')
    foreach ($inc in $case.Includes) { $args += @('-I', (Join-Path $root $inc)) }
    foreach ($src in $case.Sources) { $args += (Join-Path $root $src) }
    $args += @('-o', $exe)
    & $gcc @args
    if ($LASTEXITCODE -ne 0) { Write-Host "Echec compilation $($case.Name)"; exit 1 }
    & $exe
    if ($LASTEXITCODE -ne 0) { Write-Host "Echec execution $($case.Name)"; exit 1 }
}

Push-Location $build
try {
    foreach ($case in $cases) {
        $base = [regex]::Escape($case.Target.Replace('.c', ''))
        $files = Get-ChildItem -LiteralPath $build -File -Filter '*.gcno' |
            Where-Object { $_.Name -match ("-" + $base + "\.gcno$") }
        if (-not $files) { throw "gcno introuvable pour $($case.Name)" }
        $output = & $gcov -b -c $files[0].FullName 2>&1
        if ($LASTEXITCODE -ne 0) { throw "gcov a echoue pour $($case.Name)" }
        $current = ''
        foreach ($line in $output) {
            if ($line -match "^File '(.+)'") { $current = Split-Path -Leaf $Matches[1]; continue }
            if ($line -match '^Lines executed:([0-9.]+)% of (\d+)') {
                if ($case.Target -eq $current) {
                    $pct = [double]::Parse($Matches[1], [Globalization.CultureInfo]::InvariantCulture)
                    $lines = [int]$Matches[2]
                    $results[$current] = [pscustomobject]@{ Pct = $pct; Lines = $lines }
                }
            }
            if ($line -match '^Branches executed:([0-9.]+)% of (\d+)' -and $current -eq $case.Target) {
                $branchPct = [double]::Parse($Matches[1], [Globalization.CultureInfo]::InvariantCulture)
                $results[$current] | Add-Member -NotePropertyName BranchPct -NotePropertyValue $branchPct -Force
            }
        }
    }
} finally {
    Pop-Location
}

$failed = $false
if ($results.Count -ne $cases.Count) {
    throw "resultats de couverture incomplets : $($results.Count)/$($cases.Count) fichiers"
}
foreach ($name in $results.Keys | Sort-Object) {
    $r = $results[$name]
    $branch = if ($null -ne $r.BranchPct) { " branches {0:F1}%" -f $r.BranchPct } else { '' }
    Write-Host ("Couverture C {0} : {1:F1}% lignes ({2} lignes){3}" -f $name, $r.Pct, $r.Lines, $branch)
    if ($r.Pct -lt $MinLines) { $failed = $true }
}
if ($failed) {
    Write-Host "Seuil de couverture C non atteint (min $MinLines%)."
    exit 1
}
Write-Host "Tests C OK (seuil $MinLines% par fichier)."
exit 0
