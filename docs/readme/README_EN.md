<div align="center">

# Relai

**Implementation of the TS6 screen sharing protocol (WebRTC P2P) natively in TeamSpeak 3.**

<sub>[Français](../../README.md) · English · [Español](README_ES.md) · [简体中文](README_ZH.md) · [Русский](README_RU.md)</sub>

<sub><small>[Documentation](../../docs/) - [Features](#features) - [Installation](#installation) - [Build](#build)</small></sub>

<img src="../../assets/presentation.png">

</div><br>

## Features

Relai brings all the screen sharing features and controls found in TeamSpeak 6 into TeamSpeak 3:
- **Built-in sharing**: stream a screen, monitor, window or camera from TeamSpeak 3, with no bot or extra client.
- **Smooth viewing**: watch other members' streams in an integrated player (fullscreen, audio, volume, mute, detailed video information).
- **Access control**: public or private streams, watch requests, accept or deny, viewer limit.
- **Adjustable quality**: resolution, FPS (up to 120), bitrate, codec (H.264, VP8, VP9, AV1), hardware encoding, stream name, cursor and pause/resume.
- **Complete audio**: capture system sound outside TeamSpeak or selected applications, with per-stream volume.
- **Multi-server**: multiple TeamSpeak 3 connections handled at once and a live badge in the channel tree.

## Requirements

- Windows 10 2004+ or Windows 11 (x64);
- TeamSpeak 3 client 3.6.2 build 1695203293;
- TeamSpeak 6 server, tested up to 6.0.0-beta15.1;
- To build: Go 1.27+, TS3 SDK, w64devkit (gcc), CMake 3.21+, Visual Studio 2019/2022 (or Build Tools), Qt 5.15.2 `msvc2019_64`, git, curl/PowerShell;
- `scripts\fetch-deps.bat` downloads the TS3 SDK, minimal FFmpeg, w64devkit and CMake 3.31.10; Qt is expected in `tools\qt\5.15.2\msvc2019_64` (or via `QT_DIR`).

## Installation

*Smart App Control* may prevent launch because of unsigned DLL hooks. If blocking occurs, you will need to disable *Smart App Control*.
<br>


**Manually**: download `relai.zip` from the [releases](https://github.com/damienguyot/relai/releases) page, extract the whole archive content into `%APPDATA%\TS3Client\plugins`, then restart TeamSpeak 3.

**PowerShell**:

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

**From the Windows command prompt**:

```cmd
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex"
```

## Build

The project uses CMake (preset `windows`, default Visual Studio generator, output in `build\cmake`) and a single entry point `scripts\relai.bat` (`scripts\relai.bat help` lists the commands). `scripts\relai.bat build` compiles everything and assembles `dist\relai`:

```bat
scripts\relai.bat build                  rem build everything and assemble dist\relai
scripts\relai.bat cmake relai-qt         rem specific target: relai-qt, relai-plugin, relai-audio, dialog-test, viewer-test, context-test, i18n-test, toolbar-test, perf-bench, dist
scripts\relai.bat test                   rem Go + C + Qt headless tests
scripts\relai.bat check                  rem contracts + format + lint + tests + build + real validation
cmake --preset windows                   rem manual configure (cmake in tools\cmake\bin)
cmake --build --preset windows --target relai-qt
```

Other commands:

```bat
scripts\fetch-deps.bat
scripts\relai.bat test-go
scripts\relai.bat test-c
scripts\relai.bat test-qt [filter]
scripts\relai.bat test-real [audio|gpu|ts3]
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

### License

Relai is distributed under the **GNU GPL v3.0 or later** (`GPL-3.0-or-later`), see `LICENSE`.

Relai is not affiliated with TeamSpeak Systems.
