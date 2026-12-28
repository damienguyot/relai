<div align="center">

# Relai

**Implémentation du protocole de partage d'écran TS6 (WebRTC P2P) nativement dans TeamSpeak 3.**

<sub>Français · [English](docs/readme/README_EN.md) · [Español](docs/readme/README_ES.md) · [简体中文](docs/readme/README_ZH.md) · [Русский](docs/readme/README_RU.md)</sub>

<sub><small>[Documentation](docs/) - [Features](#features) - [Installation](#installation) - [Build](#build)</small></sub>

<img src="assets/presentation.png">

</div><br>

## Features

Relai permet d'intégrer toutes les fonctions et contrôles liés aux partages d'écran présent dans TeamSpeak 6, dans TeamSpeak 3:
- **Partage intégré** : diffusez un écran, un moniteur, une fenêtre ou une caméra depuis TeamSpeak 3, sans bot ni client supplémentaire.
- **Visionnage fluide** : regardez les streams des autres membres dans un lecteur intégré (plein écran, son, volume, muet, informations vidéo détaillées).
- **Contrôle des accès** : streams publics ou privés, demandes pour regarder, acceptation ou refus, limite de spectateurs.
- **Qualité réglable** : résolution, FPS (jusqu'a 120), débit, codec (H.264, VP8, VP9, AV1), encodage matériel, nom du stream, curseur et pause/reprise.
- **Audio complet** : capture du son système hors TeamSpeak ou des applications choisies, avec volume par flux.
- **Multi-serveurs** : plusieurs connexions TeamSpeak 3 gérées simultanément et pastille de direct dans l'arbre des canaux.

## Prérequis

- Windows 10 2004+ ou Windows 11 (x64) ;
- Client TeamSpeak 3 3.6.2 build 1695203293 ;
- Serveur TeamSpeak 6, testé jusqu'à 6.0.0-beta15.1 ;
- Pour compiler : Go 1.27+, SDK TS3, w64devkit (gcc), CMake 3.21+, Visual Studio 2019/2022 (ou Build Tools), Qt 5.15.2 `msvc2019_64`, git, curl/PowerShell ;
- `scripts\fetch-deps.bat` récupère le SDK TS3, FFmpeg minimal, w64devkit et CMake 3.31.10 ; Qt est attendu dans `tools\qt\5.15.2\msvc2019_64` (ou via `QT_DIR`).

## Installation

*Smart App Control* peut empêcher le lancement en raison des hooks DLL non signés. Si le blocage survient, vous devrez désactiver *Smart App Control*.
<br>


**Manuellement** : télécharger `relai.zip` depuis la page des [releases](https://github.com/damienguyot/relai/releases), extraire tout le contenu de l'archive dans `%APPDATA%\TS3Client\plugins`  , puis relancer TeamSpeak 3.

**PowerShell** :

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

**Depuis l'invite de commandes Windows** : 

```cmd
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex"
```

## Build

Le projet utilise CMake (preset `windows`, générateur Visual Studio par défaut, sortie dans `build\cmake`) et un point d'entrée unique `scripts\relai.bat` (`scripts\relai.bat help` liste les commandes). `scripts\relai.bat build` compile tout et assemble `dist\relai` :

```bat
scripts\relai.bat build                  rem compile tout et assemble dist\relai
scripts\relai.bat cmake relai-qt         rem cible ciblée : relai-qt, relai-plugin, relai-audio, dialog-test, viewer-test, context-test, i18n-test, toolbar-test, perf-bench, dist
scripts\relai.bat test                   rem tests Go + C + Qt headless
scripts\relai.bat check                  rem contrats + format + lint + tests + build + validation réelle
cmake --preset windows                   rem configure manuel (cmake dans tools\cmake\bin)
cmake --build --preset windows --target relai-qt
```

Autres commandes :

```bat
scripts\fetch-deps.bat
scripts\relai.bat test-go
scripts\relai.bat test-c
scripts\relai.bat test-qt [filtre]
scripts\relai.bat test-real [audio|gpu|ts3]
scripts\relai.bat test-ts3 [setup|check|run]
scripts\relai.bat test-asan
scripts\relai.bat analyze
scripts\relai.bat format [--check]
scripts\relai.bat lint
scripts\relai.bat contracts [--check]
scripts\relai.bat coverage
scripts\relai.bat bench
scripts\relai.bat bench-cpp
scripts\relai.bat perf-tail
scripts\relai.bat package
scripts\relai.bat dev-qt
scripts\relai.bat dev-reload
scripts\relai.bat build-video
```

### Licence

Relai est un projet indépendant, non affilié à TeamSpeak Systems. Le protocole de partage d'écran TeamSpeak 6 n'étant pas documenté publiquement, Relai l'implémente à des fins d'interopérabilité à partir de bibliothèques open source et du comportement observé des clients et serveurs. Aucun code, binaire ou élément propriétaire TeamSpeak n'est distribué dans ce dépôt.

Relai est distribue sous licence **GNU GPL v3.0 ou ulterieure** (`GPL-3.0-or-later`), voir `LICENSE`.