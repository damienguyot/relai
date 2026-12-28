package main

const updateInstallScript = `param([int]$WaitPid,[string]$Src,[string]$Dst,[string]$Exe,[string]$Log)
$ErrorActionPreference = 'Stop'
function Write-Log([string]$Message) {
    try {
        Add-Content -LiteralPath $Log -Value ((Get-Date).ToString('o') + ' ' + $Message) -Encoding UTF8
    } catch {
    }
}
try {
    $deadline = (Get-Date).AddSeconds(10)
    while ((Get-Process -Id $WaitPid -ErrorAction SilentlyContinue) -and ((Get-Date) -lt $deadline)) {
        Start-Sleep -Milliseconds 150
    }
    if (Get-Process -Id $WaitPid -ErrorAction SilentlyContinue) {
        Stop-Process -Id $WaitPid -Force -ErrorAction SilentlyContinue
        Start-Sleep -Milliseconds 500
    }
    $copied = $false
    for ($i = 0; $i -lt 60; $i++) {
        try {
            Copy-Item -LiteralPath (Join-Path $Src 'relai.dll') -Destination (Join-Path $Dst 'relai.dll') -Force -ErrorAction Stop
            Copy-Item -LiteralPath (Join-Path $Src 'relai-qt.dll') -Destination (Join-Path $Dst 'relai-qt.dll') -Force -ErrorAction Stop
            $srcTools = Join-Path $Src 'relai'
            $dstTools = Join-Path $Dst 'relai'
            New-Item -ItemType Directory -Force -Path $dstTools | Out-Null
            foreach ($file in (Get-ChildItem -LiteralPath $srcTools -File -ErrorAction Stop)) {
                Copy-Item -LiteralPath $file.FullName -Destination (Join-Path $dstTools $file.Name) -Force -ErrorAction Stop
            }
            foreach ($name in @('install.bat', 'README.txt', 'LICENSE.txt')) {
                $candidate = Join-Path $Src $name
                if (Test-Path -LiteralPath $candidate) {
                    Copy-Item -LiteralPath $candidate -Destination (Join-Path $Dst $name) -Force -ErrorAction Stop
                }
            }
            $copied = $true
            break
        } catch {
            Write-Log ('copie tentative ' + ($i + 1) + ' : ' + $_.Exception.Message)
            Start-Sleep -Milliseconds 300
        }
    }
    if ($copied) {
        Write-Log 'mise a jour copiee'
    } else {
        Write-Log 'echec copie mise a jour'
    }
} catch {
    Write-Log ('erreur : ' + $_.Exception.Message)
} finally {
    Remove-Item -LiteralPath $Src -Recurse -Force -ErrorAction SilentlyContinue
    if (Test-Path -LiteralPath $Exe) {
        Start-Process -FilePath $Exe -WorkingDirectory (Split-Path -Parent $Exe)
    }
}
`
