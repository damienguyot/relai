# Installation et configuration

## Installation utilisateur

1. Fermer TeamSpeak 3.
2. Lancer `install.bat` depuis l'archive `relai.zip` (ou depuis `dist\relai` après un build local).
3. Relancer TeamSpeak 3.

L'installateur copie `relai.dll`, `relai-qt.dll` et le dossier `relai\` dans `%APPDATA%\TS3Client\plugins`, et retire les anciennes installations (`ts3-screenshare`, `ts6share`, `relai`).

### Installation automatique

Le script `scripts\install-release.ps1` télécharge la dernière release GitHub, vérifie son empreinte SHA256 publiée (`relai.zip.sha256`) puis installe les fichiers. Sans fichier d'empreinte ou en cas de différence, l'installation est refusée.

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

Options utiles :

- `-ExpectedSha256 <hex>` épingle l'empreinte attendue en plus de celle de la release.
- `-ZipPath <zip>` installe une archive locale, vérifiée si `-ExpectedSha256` est fourni.

### Fichiers installés

| Fichier | Rôle |
|---|---|
| `relai.dll` | Plugin TeamSpeak 3 natif : session TS3, protocole stream TS6, WebRTC, FFmpeg |
| `relai-qt.dll` | Interface Qt 5.15.2 injectée dans le panneau droit de TeamSpeak 3 |
| `relai\relai-audio.exe` | Capture audio système hors processus TeamSpeak (WASAPI) |
| `relai\ffmpeg.exe` | Encodage et décodage vidéo/audio |
| `relai\relai-video.dll` | Pipeline vidéo natif pour la publication écran avec NVENC |
| `relai\*.mp3` | Sons intégrés de démarrage et d'arrêt du stream |

`relai-qt.dll` est l'unique interface : si elle est absente, le plugin se charge mais signale l'absence d'interface dans `plugin.log`.

## Données utilisateur

Les données sont stockées dans `%APPDATA%\relai` :

| Fichier | Rôle |
|---|---|
| `config.json` | Préférences du plugin |
| `plugin.log` | Journal du plugin natif |
| `qt.log` | Journal du module Qt |

Lors du premier démarrage, les fichiers de configuration des anciennes versions (`%APPDATA%\ts3-screenshare`, puis `%APPDATA%\TS6Share`) sont copiés sans écraser l'existant.

### Configuration

Champs de `config.json` :

- `shareAudio` : partager l'audio du système par défaut.
- `excludeTeamSpeak` : exclure le son de TeamSpeak de la capture audio.
- `volume` : volume de lecture par défaut (0 à 100).
- `playStreamStartSound`, `playStreamStopSound` : activer les sons de stream (actifs par défaut).
- `streamStartSoundFile`, `streamStopSoundFile` : chemins MP3 optionnels ; vide utilise le son intégré.
- `iceServers` : serveurs STUN/TURN pour WebRTC. Par défaut, des serveurs STUN publics sont utilisés.
- `lastStream` : derniers réglages du dialogue de partage (nom, résolution, FPS, codec, débits, confidentialité, limite de spectateurs, audio, curseur).

Exemple avec un serveur TURN (redémarrer TeamSpeak 3 après modification) :

```json
{
  "shareAudio": false,
  "excludeTeamSpeak": true,
  "volume": 100,
  "iceServers": [
    { "urls": ["stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"] },
    {
      "urls": ["turn:turn.example.org:3478?transport=udp", "turn:turn.example.org:3478?transport=tcp"],
      "username": "utilisateur",
      "credential": "motdepasse"
    }
  ]
}
```

Les URLs `turn:...?transport=tcp` et `turns:` activent aussi les transports TCP dans Pion. Un TURN est nécessaire pour traverser certains NAT symétriques.

## Utilisation

- TeamSpeak 3 charge `relai.dll`, qui réutilise la session existante : aucune IP, aucun mot de passe ni second client n'est demandé.
- Le panneau droit propose les onglets `Informations` et `Stream`. L'onglet `Stream` contient la liste des flux, un lecteur par flux (vidéo, son, volume), le partage (`Commencer un stream`, `Pause`, `Arrêter`), les demandes de visionnage et `Réglages...`.
- Une pastille `LIVE` apparaît à droite du pseudo des clients qui diffusent dans l'arbre des canaux.
- Menu `Plugins > Relai` : `ouvrir la regie`, `masquer la regie`, `reglages...`.
- `ffmpeg.exe` et `relai-audio.exe` sont cherchés à côté des DLL (`plugins\relai\` ou `plugins\`), dans `%APPDATA%\relai`, puis dans le `PATH`.

## Développement

### Prérequis

- Windows x64, git, PowerShell.
- Go 1.27.5 et w64devkit (gcc pour cgo), ou `tools\go` et `tools\w64devkit`.
- SDK TeamSpeak 3, récupéré par `scripts\fetch-deps.bat` dans `refs\`.
- Qt 5.15.2 MSVC 2019 x64 dans `tools\qt\5.15.2\msvc2019_64` et Visual Studio 2019 ou Build Tools.
- CMake 3.21+ (ou `tools\cmake` fourni par `fetch-deps.bat`).

### Build et vérification

```bat
scripts\fetch-deps.bat
scripts\relai.bat build
scripts\relai.bat check
scripts\relai.bat help
```

`scripts\relai.bat build` compile le plugin, le module Qt, l'audio et assemble `dist\relai`. `scripts\relai.bat check` enchaîne contrats, formatage, lint, tests Go et C, tests Qt headless, build et validation réelle sans son.

Builds isolés :

```bat
scripts\relai.bat cmake relai-qt
scripts\relai.bat cmake relai-plugin
scripts\relai.bat cmake relai-audio
```

Outils de développement : `scripts\relai.bat dev-qt` recompile le module Qt et active son rechargement à chaud dans TeamSpeak 3 ; `scripts\relai.bat dev-reload` recompile tout et prépare la mise à jour du plugin.

### Publier une release

Après un build vert :

```bat
scripts\relai.bat package
```

Le dossier `dist\release` contient `relai.zip` et `relai.zip.sha256`, à joindre aux assets GitHub.

## Dépannage

- **Panneau absent** : vérifier `plugin.log` (`module Qt charge`, `hook installed=1`), la présence de `relai-qt.dll` dans `%APPDATA%\TS3Client\plugins`, puis relancer `Plugins > Relai > ouvrir la regie`.
- **Version TS3 non reconnue** : Relai exige TeamSpeak 3.6.2 build 1695203293.
- **Partage qui ne démarre pas** : vérifier `plugin.log` (erreur `setupstream`), la présence de `ffmpeg.exe` et que le serveur annonce `STREAM_P2P`.
- **Connexion impossible entre deux NAT symétriques** : configurer un serveur TURN dans `iceServers`.
