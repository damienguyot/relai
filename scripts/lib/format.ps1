param([switch]$Check)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)

function Find-Tool([string]$name, [string[]]$candidates) {
    foreach ($c in $candidates) {
        if ($c -and (Test-Path -LiteralPath $c)) { return (Resolve-Path -LiteralPath $c).Path }
    }
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    return $null
}

$gofmt = Find-Tool 'gofmt' @(
    (Join-Path $root 'tools\go\bin\gofmt.exe')
)
if (-not $gofmt) { throw 'gofmt introuvable (installer Go ou tools\go)' }
$goFiles = Get-ChildItem -LiteralPath (Join-Path $root 'helper') -Recurse -Filter '*.go' -File |
    Where-Object { $_.FullName -notmatch '\\vendor\\' } | ForEach-Object { $_.FullName }
if ($goFiles.Count -gt 0) {
    if ($Check) {
        $dirty = & $gofmt -l @goFiles
        if ($dirty) {
            Write-Host 'Fichiers Go non formates :'
            $dirty | ForEach-Object { Write-Host "  $_" }
            exit 1
        }
    } else {
        & $gofmt -w @goFiles
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
}

$clangFormat = Find-Tool 'clang-format' @(
    (Join-Path $root 'tools\clang-format.exe')
)
if (-not $clangFormat) {
    $vsRoots = @(
        'C:\Program Files\Microsoft Visual Studio\2022',
        'C:\Program Files (x86)\Microsoft Visual Studio\2019'
    )
    foreach ($vsRoot in $vsRoots) {
        if (Test-Path -LiteralPath $vsRoot) {
            $found = Get-ChildItem -LiteralPath $vsRoot -Recurse -Filter 'clang-format.exe' -File -ErrorAction SilentlyContinue |
                Select-Object -First 1
            if ($found) { $clangFormat = $found.FullName; break }
        }
    }
}
if (-not $clangFormat) { throw 'clang-format introuvable (pip install clang-format ou LLVM)' }

$cppFiles = @()
$cppFiles += Get-ChildItem -LiteralPath (Join-Path $root 'qt') -Recurse -File |
    Where-Object { $_.FullName -notmatch '\\build\\' -and ($_.Extension -eq '.cpp' -or $_.Extension -eq '.h') } |
    ForEach-Object { $_.FullName }
$cppFiles += Get-ChildItem -LiteralPath (Join-Path $root 'plugin\audio') -Recurse -File |
    Where-Object { $_.FullName -notmatch '\\build\\' -and ($_.Extension -eq '.cpp' -or $_.Extension -eq '.h') } |
    ForEach-Object { $_.FullName }
$pluginC = Join-Path $root 'helper\cmd\ts3plugin\plugin.c'
if (Test-Path -LiteralPath $pluginC) { $cppFiles += $pluginC }
if ($cppFiles.Count -gt 0) {
    if ($Check) {
        & $clangFormat --dry-run --Werror --style=file @cppFiles
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } else {
        & $clangFormat -i --style=file @cppFiles
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
}
Write-Host 'Formatage OK.'
