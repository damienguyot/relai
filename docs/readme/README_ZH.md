<div align="center">

# Relai

**在 TeamSpeak 3 中原生实现 TS6 屏幕共享协议（WebRTC P2P）。**

<sub>[Français](../../README.md) · [English](README_EN.md) · [Español](README_ES.md) · 简体中文 · [Русский](README_RU.md)</sub>

<sub><small>[文档](../../docs/) - [功能](#功能) - [安装](#安装) - [构建](#构建)</small></sub>

<img src="../../assets/presentation.png">

</div><br>

## 功能

Relai 将 TeamSpeak 6 的屏幕共享功能与控制完整集成到 TeamSpeak 3 中：
- **内置共享**：直接从 TeamSpeak 3 直播屏幕、显示器、窗口或摄像头，无需机器人或额外客户端。
- **流畅观看**：在内置播放器中观看其他成员的直播（全屏、声音、音量、静音、详细视频信息）。
- **访问控制**：公开或私密直播、观看请求、接受或拒绝、观众上限。
- **可调画质**：分辨率、FPS（最高 120）、码率、编解码器（H.264、VP8、VP9、AV1）、硬件编码、直播名称、光标与暂停/继续。
- **完整音频**：采集 TeamSpeak 之外的系统声音或所选应用的声音，支持按直播调节音量。
- **多服务器**：同时管理多个 TeamSpeak 3 连接，并在频道树中显示直播标记。

## 前置要求

- Windows 10 2004+ 或 Windows 11 (x64)；
- TeamSpeak 3 客户端 3.6.2 build 1695203293；
- TeamSpeak 6 服务器，已测试至 6.0.0-beta15.1；
- 编译环境：Go 1.27+、TS3 SDK、w64devkit (gcc)、CMake 3.21+、Visual Studio 2019/2022（或 Build Tools）、Qt 5.15.2 `msvc2019_64`、git、curl/PowerShell；
- `scripts\fetch-deps.bat` 会下载 TS3 SDK、精简版 FFmpeg、w64devkit 和 CMake 3.31.10；Qt 需位于 `tools\qt\5.15.2\msvc2019_64`（或通过 `QT_DIR` 指定）。

## 安装

*Smart App Control* 可能因未签名的 DLL 钩子而阻止启动。如果发生阻止，您需要禁用 *Smart App Control*。
<br>


**手动安装**：从 [releases](https://github.com/damienguyot/relai/releases) 页面下载 `relai.zip`，将压缩包全部内容解压到 `%APPDATA%\TS3Client\plugins`，然后重启 TeamSpeak 3。

**PowerShell**：

```powershell
irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex
```

**在 Windows 命令提示符中**：

```cmd
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/damienguyot/relai/master/scripts/install-release.ps1 | iex"
```

## 构建

项目使用 CMake（preset `windows`，默认 Visual Studio 生成器，输出到 `build\cmake`）和统一入口 `scripts\relai.bat`（`scripts\relai.bat help` 列出所有命令）。`scripts\relai.bat build` 编译全部并组装 `dist\relai`：

```bat
scripts\relai.bat build                  rem 编译全部并组装 dist\relai
scripts\relai.bat cmake relai-qt         rem 指定目标：relai-qt、relai-plugin、relai-audio、dialog-test、viewer-test、context-test、i18n-test、toolbar-test、perf-bench、dist
scripts\relai.bat test                   rem Go + C + Qt headless 测试
scripts\relai.bat check                  rem 契约 + 格式 + lint + 测试 + 构建 + 真实校验
cmake --preset windows                   rem 手动配置（cmake 位于 tools\cmake\bin）
cmake --build --preset windows --target relai-qt
```

其他命令：

```bat
scripts\fetch-deps.bat
scripts\relai.bat test-go
scripts\relai.bat test-c
scripts\relai.bat test-qt [过滤]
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

### 许可协议

Relai 采用 **GNU GPL v3.0 或更高版本**（`GPL-3.0-or-later`）发布，详见 `LICENSE`。

Relai 与 TeamSpeak Systems 无关联。
