<div align="center">

# Relai

**Реализация протокола демонстрации экрана TS6 (WebRTC P2P) непосредственно в TeamSpeak 3.**

<sub>[Français](../../README.md) · [English](README_EN.md) · [Español](README_ES.md) · [简体中文](README_ZH.md) · Русский</sub>

<sub><small>[Документация](../../docs/) - [Возможности](#возможности) - [Установка](#установка) - [Сборка](#сборка)</small></sub>

<img src="../../assets/presentation.png">

</div><br>

## Возможности

Relai переносит все функции и элементы управления демонстрацией экрана из TeamSpeak 6 в TeamSpeak 3:
- **Встроенная демонстрация**: транслируйте экран, монитор, окно или камеру прямо из TeamSpeak 3, без бота и дополнительного клиента.
- **Плавный просмотр**: смотрите стримы других участников во встроенном плеере (полноэкранный режим, звук, громкость, беззвучный режим, подробная информация о видео).
- **Контроль доступа**: публичные и приватные стримы, запросы на просмотр, принятие или отклонение, лимит зрителей.
- **Настраиваемое качество**: разрешение, FPS (до 120), битрейт, кодек (H.264, VP8, VP9, AV1), аппаратное кодирование, название стрима, курсор и пауза/возобновление.
- **Полноценный звук**: захват системного звука вне TeamSpeak или звука выбранных приложений с отдельной громкостью для каждого стрима.
- **Мультисервер**: одновременная работа с несколькими подключениями TeamSpeak 3 и метка эфира в дереве каналов.

## Требования

- Windows 10 2004+ или Windows 11 (x64);
- Клиент TeamSpeak 3 3.6.2 build 1695203293;
- Сервер TeamSpeak 6, проверено до 6.0.0-beta15.1;
- Для сборки: Go 1.27+, TS3 SDK, w64devkit (gcc), CMake 3.21+, Visual Studio 2019/2022 (или Build Tools), Qt 5.15.2 `msvc2019_64`, git, curl/PowerShell;
- `scripts\fetch-deps.bat` загружает TS3 SDK, минимальный FFmpeg, w64devkit и CMake 3.31.10; Qt должен находиться в `tools\qt\5.15.2\msvc2019_64` (или задаваться через `QT_DIR`).

## Установка

*Smart App Control* может блокировать запуск из-за неподписанных DLL-хуков. Если блокировка возникла, потребуется отключить *Smart App Control*.
<br>


**Вручную**: скачайте `relai.zip` со страницы [releases](https://github.com/damienguyot/relai/releases), распакуйте всё содержимое архива в `%APPDATA%\TS3Client\plugins`, затем перезапустите TeamSpeak 3.

**PowerShell**:

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

**Из командной строки Windows**:

```cmd
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex"
```

## Сборка

Проект использует CMake (preset `windows`, генератор Visual Studio по умолчанию, вывод в `build\cmake`) и единую точку входа `scripts\relai.bat` (`scripts\relai.bat help` выводит список команд). `scripts\relai.bat build` собирает всё и формирует `dist\relai`:

```bat
scripts\relai.bat build                  rem собрать всё и сформировать dist\relai
scripts\relai.bat cmake relai-qt         rem конкретная цель: relai-qt, relai-plugin, relai-audio, dialog-test, viewer-test, context-test, i18n-test, toolbar-test, perf-bench, dist
scripts\relai.bat test                   rem тесты Go + C + Qt headless
scripts\relai.bat check                  rem контракты + формат + lint + тесты + сборка + реальная проверка
cmake --preset windows                   rem ручная настройка (cmake в tools\cmake\bin)
cmake --build --preset windows --target relai-qt
```

Другие команды:

```bat
scripts\fetch-deps.bat
scripts\relai.bat test-go
scripts\relai.bat test-c
scripts\relai.bat test-qt [фильтр]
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

### Лицензия

Relai распространяется по лицензии **GNU GPL v3.0 или более поздней** (`GPL-3.0-or-later`), см. `LICENSE`.

Relai не аффилирован с TeamSpeak Systems.
