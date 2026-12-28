param(
    [string]$Repo = 'damienguyot/relai',
    [string]$Destination = '',
    [string]$ZipPath = '',
    [string]$ExpectedSha256 = ''
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

function Resolve-PluginDirectory {
    if ($Destination) {
        return [System.IO.Path]::GetFullPath($Destination)
    }
    if (-not $env:APPDATA) {
        throw 'APPDATA introuvable : impossible de localiser le dossier plugins TeamSpeak 3.'
    }
    return [System.IO.Path]::GetFullPath((Join-Path (Join-Path $env:APPDATA 'TS3Client') 'plugins'))
}

function Assert-TeamSpeakClosed {
    $running = @(Get-Process -Name 'ts3client_win64', 'ts3client_win32' -ErrorAction SilentlyContinue)
    if ($running.Count -gt 0) {
        throw 'TeamSpeak 3 est encore ouvert : fermez-le puis relancez cette commande.'
    }
}

function Resolve-Sha256 {
    param([string]$Value)
    $clean = ($Value -replace '\s', '')
    if ($clean -notmatch '^[0-9A-Fa-f]{64}$') {
        throw 'Empreinte SHA256 invalide : 64 caracteres hexadecimaux attendus.'
    }
    return $clean.ToLowerInvariant()
}

function Get-FileSha256 {
    param([string]$Path)
    return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

function Read-ChecksumHex {
    param([string]$Text)
    if ($Text -and $Text -match '(?i)\b([0-9a-f]{64})\b') {
        return $Matches[1].ToLowerInvariant()
    }
    throw 'Fichier de checksum invalide : empreinte SHA256 introuvable.'
}

function Assert-ArchiveSha256 {
    param([string]$Path, [string]$Expected, [string]$Label)
    $actual = Get-FileSha256 $Path
    if ($actual -ne $Expected) {
        throw "Empreinte SHA256 incorrecte pour $Label : attendu $Expected, obtenu $actual."
    }
    Write-Host "SHA256 verifie ($Label) : $actual"
}

try {
    $pluginDir = Resolve-PluginDirectory
    $defaultDir = ''
    if ($env:APPDATA) {
        $defaultDir = [System.IO.Path]::GetFullPath((Join-Path (Join-Path $env:APPDATA 'TS3Client') 'plugins'))
    }
    if ($defaultDir -and ($pluginDir -ieq $defaultDir)) {
        Assert-TeamSpeakClosed
    }

    $pinnedHash = ''
    if ($ExpectedSha256) {
        $pinnedHash = Resolve-Sha256 $ExpectedSha256
    }

    $downloadedZip = $false
    $tmpZip = ''
    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ('relai-install-' + [Guid]::NewGuid().ToString('N'))
    try {
        if ($ZipPath) {
            $archive = [System.IO.Path]::GetFullPath($ZipPath)
            if (-not (Test-Path -LiteralPath $archive)) {
                throw "Archive introuvable : $archive"
            }
            if ($pinnedHash) {
                Assert-ArchiveSha256 -Path $archive -Expected $pinnedHash -Label 'archive locale'
            } else {
                Write-Warning 'Archive locale sans -ExpectedSha256 : empreinte non verifiee.'
            }
            $label = 'archive locale'
        } else {
            $headers = @{ 'User-Agent' = 'relai-installer' }
            $release = Invoke-RestMethod -Headers $headers -Uri "https://api.github.com/repos/$Repo/releases/latest"
            $asset = $release.assets | Where-Object { $_.name -eq 'relai.zip' } | Select-Object -First 1
            if (-not $asset) {
                $asset = $release.assets | Where-Object { $_.name -like '*.zip' } | Select-Object -First 1
            }
            if (-not $asset) {
                throw "Aucune archive zip trouvee dans la derniere release de $Repo."
            }
            $checksumName = $asset.name + '.sha256'
            $checksumAsset = $release.assets | Where-Object { $_.name -eq $checksumName } | Select-Object -First 1
            if (-not $checksumAsset) {
                throw "Asset $checksumName introuvable dans la release $($release.tag_name) : installation refusee sans empreinte SHA256."
            }
            $label = $release.tag_name
            $checksumResponse = Invoke-WebRequest -UseBasicParsing -Headers $headers -Uri $checksumAsset.browser_download_url
            $checksumContent = $checksumResponse.Content
            if ($checksumContent -is [byte[]]) {
                $checksumText = [System.Text.Encoding]::UTF8.GetString($checksumContent)
            } else {
                $checksumText = [string]$checksumContent
            }
            $releaseHash = Read-ChecksumHex $checksumText
            if ($pinnedHash -and ($pinnedHash -ne $releaseHash)) {
                throw "Empreinte -ExpectedSha256 ($pinnedHash) differente de celle publiee dans $checksumName ($releaseHash)."
            }
            $expectedHash = $releaseHash
            if ($pinnedHash) {
                $expectedHash = $pinnedHash
            }
            $tmpZip = Join-Path ([System.IO.Path]::GetTempPath()) ('relai-download-' + [Guid]::NewGuid().ToString('N') + '.zip')
            Write-Host "Telechargement de Relai $label..."
            Invoke-WebRequest -UseBasicParsing -Headers $headers -Uri $asset.browser_download_url -OutFile $tmpZip
            Assert-ArchiveSha256 -Path $tmpZip -Expected $expectedHash -Label "archive $($asset.name)"
            $archive = $tmpZip
            $downloadedZip = $true
        }

        if ($tmpDir -and (Test-Path -LiteralPath $tmpDir)) {
            Remove-Item -LiteralPath $tmpDir -Recurse -Force
        }
        Expand-Archive -LiteralPath $archive -DestinationPath $tmpDir -Force

        $coreDll = Get-ChildItem -LiteralPath $tmpDir -Recurse -Filter 'relai.dll' -File | Select-Object -First 1
        if (-not $coreDll) {
            throw 'relai.dll introuvable dans l archive de release.'
        }
        $sourceRoot = $coreDll.DirectoryName
        foreach ($name in @('relai.dll', 'relai-qt.dll')) {
            $file = Join-Path $sourceRoot $name
            if (-not (Test-Path -LiteralPath $file)) {
                throw "Fichier manquant dans la release : $name"
            }
        }
        $sourceTools = Join-Path $sourceRoot 'relai'
        if (-not (Test-Path -LiteralPath $sourceTools)) {
            throw 'Dossier relai manquant dans l archive de release.'
        }
        foreach ($name in @('relai-audio.exe', 'ffmpeg.exe', 'relai-video.dll')) {
            if (-not (Test-Path -LiteralPath (Join-Path $sourceTools $name))) {
                throw "Fichier manquant dans la release : relai\\$name"
            }
        }

        New-Item -ItemType Directory -Force -Path $pluginDir | Out-Null
        $oldItems = @(
            'ts6share.dll', 'ts6qt.dll', 'ts6share',
            'ts3-screenshare.dll', 'ts3-screenshare-qt.dll', 'ts3-screenshare',
            'relai.dll', 'relai-qt.dll', 'relai'
        )
        foreach ($name in $oldItems) {
            $target = Join-Path $pluginDir $name
            if (Test-Path -LiteralPath $target) {
                Remove-Item -LiteralPath $target -Recurse -Force
            }
        }

        Copy-Item -LiteralPath (Join-Path $sourceRoot 'relai.dll') -Destination (Join-Path $pluginDir 'relai.dll') -Force
        Copy-Item -LiteralPath (Join-Path $sourceRoot 'relai-qt.dll') -Destination (Join-Path $pluginDir 'relai-qt.dll') -Force
        $destTools = Join-Path $pluginDir 'relai'
        New-Item -ItemType Directory -Force -Path $destTools | Out-Null
        Get-ChildItem -LiteralPath $sourceTools -Force | ForEach-Object {
            Copy-Item -LiteralPath $_.FullName -Destination $destTools -Recurse -Force
        }
        Write-Host "Relai $label installe dans $pluginDir."
        Write-Host 'Relancez TeamSpeak 3 : le panneau Relai s''affiche dans le panneau droit.'
    } finally {
        if ($downloadedZip -and $tmpZip -and (Test-Path -LiteralPath $tmpZip)) {
            Remove-Item -LiteralPath $tmpZip -Force -ErrorAction SilentlyContinue
        }
        if ($tmpDir -and (Test-Path -LiteralPath $tmpDir)) {
            Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
} catch {
    throw ('Installation Relai impossible : ' + $_.Exception.Message)
}
