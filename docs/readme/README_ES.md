<div align="center">

# Relai

**Implementación del protocolo de compartición de pantalla TS6 (WebRTC P2P) directamente en TeamSpeak 3.**

<sub>[Français](../../README.md) · [English](README_EN.md) · Español · [简体中文](README_ZH.md) · [Русский](README_RU.md)</sub>

<sub><small>[Documentación](../../docs/) - [Características](#características) - [Instalación](#instalación) - [Compilación](#compilación)</small></sub>

<img src="../../assets/presentation.png">

</div><br>

## Características

Relai integra todas las funciones y controles de compartición de pantalla de TeamSpeak 6 en TeamSpeak 3:
- **Compartición integrada**: transmite una pantalla, un monitor, una ventana o una cámara desde TeamSpeak 3, sin bot ni cliente adicional.
- **Visualización fluida**: mira los streams de otros miembros en un reproductor integrado (pantalla completa, sonido, volumen, silencio, información detallada del vídeo).
- **Control de acceso**: streams públicos o privados, solicitudes para ver, aceptación o rechazo, límite de espectadores.
- **Calidad ajustable**: resolución, FPS (hasta 120), bitrate, códec (H.264, VP8, VP9, AV1), codificación por hardware, nombre del stream, cursor y pausa/reanudación.
- **Audio completo**: captura del sonido del sistema fuera de TeamSpeak o de aplicaciones seleccionadas, con volumen por stream.
- **Multiservidor**: varias conexiones de TeamSpeak 3 gestionadas a la vez e insignia de directo en el árbol de canales.

## Requisitos

- Windows 10 2004+ o Windows 11 (x64);
- Cliente TeamSpeak 3 3.6.2 build 1695203293;
- Servidor TeamSpeak 6, probado hasta 6.0.0-beta15.1;
- Para compilar: Go 1.27+, SDK de TS3, w64devkit (gcc), CMake 3.21+, Visual Studio 2019/2022 (o Build Tools), Qt 5.15.2 `msvc2019_64`, git, curl/PowerShell;
- `scripts\fetch-deps.bat` descarga el SDK de TS3, FFmpeg mínimo, w64devkit y CMake 3.31.10; Qt se espera en `tools\qt\5.15.2\msvc2019_64` (o mediante `QT_DIR`).

## Instalación

*Smart App Control* puede impedir el inicio debido a ganchos DLL sin firmar. Si se produce el bloqueo, deberá desactivar *Smart App Control*.
<br>


**Manualmente**: descarga `relai.zip` desde la página de [releases](https://github.com/damienguyot/relai/releases), extrae todo el contenido del archivo en `%APPDATA%\TS3Client\plugins` y reinicia TeamSpeak 3.

**PowerShell**:

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

**Desde el símbolo del sistema de Windows**:

```cmd
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex"
```

## Compilación

El proyecto usa CMake (preset `windows`, generador de Visual Studio por defecto, salida en `build\cmake`) y un punto de entrada único `scripts\relai.bat` (`scripts\relai.bat help` lista los comandos). `scripts\relai.bat build` compila todo y ensambla `dist\relai`:

```bat
scripts\relai.bat build                  rem compila todo y ensambla dist\relai
scripts\relai.bat cmake relai-qt         rem objetivo concreto: relai-qt, relai-plugin, relai-audio, dialog-test, viewer-test, context-test, i18n-test, toolbar-test, perf-bench, dist
scripts\relai.bat test                   rem pruebas Go + C + Qt headless
scripts\relai.bat check                  rem contratos + formato + lint + pruebas + build + validación real
cmake --preset windows                   rem configuración manual (cmake en tools\cmake\bin)
cmake --build --preset windows --target relai-qt
```

Otras órdenes:

```bat
scripts\fetch-deps.bat
scripts\relai.bat test-go
scripts\relai.bat test-c
scripts\relai.bat test-qt [filtro]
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

### Licencia

Relai se distribuye bajo la licencia **GNU GPL v3.0 o posterior** (`GPL-3.0-or-later`), consulte `LICENSE`.

Relai no está afiliado a TeamSpeak Systems.
