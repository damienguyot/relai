param(
    [double]$MinTotal = 0.0,
    [double]$MinCritical = 0.0,
    [string[]]$Critical = @('relai/helper/internal/config', 'relai/helper/internal/appdirs')
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$go = Join-Path $root 'tools\go\bin\go.exe'
if (-not (Test-Path -LiteralPath $go)) { $go = 'go' }
if (Test-Path -LiteralPath (Join-Path $root 'tools\go\bin')) {
    $env:PATH = (Join-Path $root 'tools\go\bin') + ';' + $env:PATH
}
if (Test-Path -LiteralPath (Join-Path $root 'tools\w64devkit\w64devkit\bin')) {
    $env:PATH = (Join-Path $root 'tools\w64devkit\w64devkit\bin') + ';' + $env:PATH
}
if (Test-Path -LiteralPath (Join-Path $root 'tools\w64devkit\bin')) {
    $env:PATH = (Join-Path $root 'tools\w64devkit\bin') + ';' + $env:PATH
}
$env:CGO_ENABLED = '1'
$profilePath = Join-Path ([System.IO.Path]::GetTempPath()) ('relai-coverage-' + [Guid]::NewGuid().ToString('N') + '.out')
Push-Location (Join-Path $root 'helper')
try {
    & $go test ./... "-coverprofile=$profilePath" -count=1
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $func = & $go tool cover "-func=$profilePath"
    $totalLine = ($func | Where-Object { $_ -match '^total:' } | Select-Object -Last 1)
    if (-not $totalLine -or $totalLine -notmatch '([0-9]+\.[0-9]+)%') {
        throw 'couverture totale illisible'
    }
    $total = [double]$matches[1]
    if ($MinTotal -gt 0) {
        Write-Host ("Couverture totale : {0:F1}% (seuil {1:F1}%)" -f $total, $MinTotal)
    } else {
        Write-Host ("Couverture totale : {0:F1}%" -f $total)
    }

    $failed = $MinTotal -gt 0 -and $total -lt $MinTotal
    foreach ($pkg in $Critical) {
        $short = $pkg
        if ($short.StartsWith('relai/helper/')) { $short = './' + $short.Substring('relai/helper/'.Length) }
        $line = (& $go test $short -cover -count=1 2>&1 | Where-Object { $_ -match 'coverage: ([0-9]+\.[0-9]+)%' } | Select-Object -Last 1)
        if (-not $line -or $line -notmatch 'coverage: ([0-9]+\.[0-9]+)%') {
            throw "couverture illisible pour $pkg"
        }
        $cov = [double]$matches[1]
        if ($MinCritical -gt 0) {
            Write-Host ("Critique {0} : {1:F1}% (seuil {2:F1}%)" -f $pkg, $cov, $MinCritical)
            if ($cov -lt $MinCritical) { $failed = $true }
        } else {
            Write-Host ("Critique {0} : {1:F1}%" -f $pkg, $cov)
        }
    }
    if ($failed) {
        Write-Host "Seuils de couverture non atteints."
        exit 1
    }
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $profilePath) { Remove-Item -LiteralPath $profilePath -Force -ErrorAction SilentlyContinue }
}
