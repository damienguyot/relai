param([Parameter(Mandatory = $true)][string]$LogPath)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$projectWarnings = @()
foreach ($line in Get-Content -LiteralPath $LogPath) {
    if ($line -notmatch ':\s+(warning|error)\s+C\d+') { continue }
    if ($line -match [regex]::Escape((Join-Path $root 'tools\qt'))) { continue }
    if ($line -match [regex]::Escape((Join-Path $root 'build'))) { continue }
    if ($line -notmatch [regex]::Escape($root)) { continue }
    $projectWarnings += ($line -replace [regex]::Escape($root + '\'), '')
}
if ($projectWarnings.Count -gt 0) {
    Write-Host ("Analyse statique MSVC : {0} avertissement(s) dans les sources du projet." -f $projectWarnings.Count)
    $projectWarnings | ForEach-Object { Write-Host "  $_" }
    exit 1
}
Write-Host "Analyse statique MSVC : 0 avertissement dans les sources du projet."
exit 0
