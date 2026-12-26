@echo off
setlocal EnableExtensions
rem Recupere les dependances de build epinglees (commit SDK + versions + SHA256).
cd /d "%~dp0\.."

set "SDK_REPO=https://github.com/teamspeak/ts3client-pluginsdk.git"
set "SDK_COMMIT=4aa90a53aa150cbf81e13bc97e68c0431b26499f"
set "FFMPEG_ASSET=assets\ffmpeg-9.1-relai-win64.zip"
set "FFMPEG_ASSET_SHA256=7FD143C004A7BF96C85F1DC786BBF661726B560592963B8EB0A4E59689A0CB7B"
set "FFMPEG_EXE_SHA256=FDD6583A3D838E6764FDD97D413579B29265266E7681D14385EA5F6BF3B9667D"
set "RELAI_VIDEO_DLL_SHA256=ED3F801F49F4915039844393AA8B6402F442D64758183FDC03029114C091B0E5"
set "W64_URL=https://github.com/skeeto/w64devkit/releases/download/v2.12.1/w64devkit-x64-2.12.1.7z.exe"
set "W64_SHA256=4B83A2D99084CD47A63D7845CFCF6CB21423A2B941EF59F7B17D152D82E3333A"
set "W64_GCC_SHA256=923F073994B3756C68A65462EB07DA805855A465AE66217F6DFDE462B61DD2E7"
set "CMAKE_URL=https://github.com/Kitware/CMake/releases/download/v3.31.10/cmake-3.31.10-windows-x86_64.zip"
set "CMAKE_SHA256=13D1A463D7130DF5339BAEDD63D8AE990AAF385062B2F42F372796143AE94086"

call :ensure_sdk
if errorlevel 1 exit /b 1
call :ensure_ffmpeg
if errorlevel 1 exit /b 1
call :ensure_relai_video
if errorlevel 1 exit /b 1
call :ensure_w64devkit
if errorlevel 1 exit /b 1
call :ensure_cmake
if errorlevel 1 exit /b 1
call :ensure_go
if errorlevel 1 exit /b 1

echo [deps] modules Go...
pushd helper
go mod download
if errorlevel 1 (
  popd
  exit /b 1
)
popd
echo [deps] OK
exit /b 0

:ensure_sdk
set "SDK_DIR=refs\ts3client-pluginsdk"
set "SDK_HEAD="
if exist "%SDK_DIR%\.git" (
  for /f "delims=" %%h in ('git -C "%SDK_DIR%" rev-parse HEAD 2^>nul') do set "SDK_HEAD=%%h"
)
if /i "%SDK_HEAD%"=="%SDK_COMMIT%" if exist "%SDK_DIR%\include\ts3_functions.h" (
  echo [deps] SDK TS3 deja present - commit epingle
  exit /b 0
)
echo [deps] SDK TeamSpeak 3 commit %SDK_COMMIT%...
if not exist refs mkdir refs
if not exist "%SDK_DIR%\.git" (
  if exist "%SDK_DIR%" rmdir /s /q "%SDK_DIR%"
  git clone --quiet "%SDK_REPO%" "%SDK_DIR%"
  if errorlevel 1 exit /b 1
)
git -C "%SDK_DIR%" fetch --quiet origin %SDK_COMMIT%
if errorlevel 1 (
  git -C "%SDK_DIR%" fetch --quiet origin
  if errorlevel 1 exit /b 1
)
git -C "%SDK_DIR%" checkout --detach --force --quiet %SDK_COMMIT%
if errorlevel 1 exit /b 1
set "SDK_HEAD="
for /f "delims=" %%h in ('git -C "%SDK_DIR%" rev-parse HEAD') do set "SDK_HEAD=%%h"
if /i not "%SDK_HEAD%"=="%SDK_COMMIT%" (
  echo [deps] commit SDK inattendu : %SDK_HEAD%
  exit /b 1
)
if not exist "%SDK_DIR%\include\ts3_functions.h" (
  echo [deps] ts3_functions.h introuvable apres checkout SDK
  exit /b 1
)
exit /b 0

:ensure_ffmpeg
if exist "helper\bin\ffmpeg.exe" (
  call :verify_sha256 "helper\bin\ffmpeg.exe" "%FFMPEG_EXE_SHA256%"
  if not errorlevel 1 (
    echo [deps] ffmpeg 9.1 minimal deja present
    exit /b 0
  )
  echo [deps] ffmpeg existant non conforme : remplacement
  del /f /q "helper\bin\ffmpeg.exe"
)
echo [deps] extraction de FFmpeg 9.1 minimal...
if not exist "%FFMPEG_ASSET%" (
  echo [deps] archive absente : %FFMPEG_ASSET%
  exit /b 1
)
call :verify_sha256 "%FFMPEG_ASSET%" "%FFMPEG_ASSET_SHA256%"
if errorlevel 1 exit /b 1
if not exist helper\bin mkdir helper\bin
if exist "helper\bin\fftmp" rmdir /s /q "helper\bin\fftmp"
powershell -NoProfile -Command "Expand-Archive -LiteralPath '%FFMPEG_ASSET%' -DestinationPath 'helper\bin\fftmp' -Force"
if errorlevel 1 exit /b 1
if not exist "helper\bin\fftmp\ffmpeg.exe" (
  echo [deps] ffmpeg.exe introuvable dans l'archive
  exit /b 1
)
copy /y "helper\bin\fftmp\ffmpeg.exe" "helper\bin\ffmpeg.exe" >nul
if exist "helper\bin\fftmp\relai-video.dll" copy /y "helper\bin\fftmp\relai-video.dll" "helper\bin\relai-video.dll" >nul
rmdir /s /q "helper\bin\fftmp"
call :verify_sha256 "helper\bin\ffmpeg.exe" "%FFMPEG_EXE_SHA256%"
if errorlevel 1 exit /b 1
exit /b 0

:ensure_relai_video
if exist "helper\bin\relai-video.dll" (
  call :verify_sha256 "helper\bin\relai-video.dll" "%RELAI_VIDEO_DLL_SHA256%"
  if not errorlevel 1 (
    echo [deps] relai-video.dll deja present
    exit /b 0
  )
  echo [deps] relai-video.dll existant non conforme : remplacement
  del /f /q "helper\bin\relai-video.dll"
)
if not exist "%FFMPEG_ASSET%" (
  echo [deps] archive absente : %FFMPEG_ASSET%
  exit /b 1
)
call :verify_sha256 "%FFMPEG_ASSET%" "%FFMPEG_ASSET_SHA256%"
if errorlevel 1 exit /b 1
if not exist helper\bin mkdir helper\bin
echo [deps] extraction de relai-video.dll...
if exist "helper\bin\fftmp" rmdir /s /q "helper\bin\fftmp"
powershell -NoProfile -Command "Expand-Archive -LiteralPath '%FFMPEG_ASSET%' -DestinationPath 'helper\bin\fftmp' -Force"
if errorlevel 1 exit /b 1
if not exist "helper\bin\fftmp\relai-video.dll" (
  echo [deps] relai-video.dll introuvable dans l'archive
  exit /b 1
)
copy /y "helper\bin\fftmp\relai-video.dll" "helper\bin\relai-video.dll" >nul
rmdir /s /q "helper\bin\fftmp"
call :verify_sha256 "helper\bin\relai-video.dll" "%RELAI_VIDEO_DLL_SHA256%"
if errorlevel 1 exit /b 1
exit /b 0

:ensure_w64devkit
set "W64_GCC="
if exist "tools\w64devkit\w64devkit\bin\gcc.exe" set "W64_GCC=tools\w64devkit\w64devkit\bin\gcc.exe"
if not defined W64_GCC if exist "tools\w64devkit\bin\gcc.exe" set "W64_GCC=tools\w64devkit\bin\gcc.exe"
if defined W64_GCC (
  call :verify_sha256 "%W64_GCC%" "%W64_GCC_SHA256%"
  if not errorlevel 1 (
    echo [deps] w64devkit 2.12.1 deja present
    exit /b 0
  )
  echo [deps] w64devkit existant non conforme : remplacement
  rmdir /s /q "tools\w64devkit"
)
echo [deps] telechargement de w64devkit 2.12.1...
if not exist tools\w64devkit_dl mkdir tools\w64devkit_dl
if not exist "tools\w64devkit_dl\w64devkit.exe" curl.exe -L --fail --silent --show-error -o "tools\w64devkit_dl\w64devkit.exe" "%W64_URL%"
if errorlevel 1 exit /b 1
call :verify_sha256 "tools\w64devkit_dl\w64devkit.exe" "%W64_SHA256%"
if errorlevel 1 (
  del /f /q "tools\w64devkit_dl\w64devkit.exe"
  exit /b 1
)
if not exist tools\w64devkit mkdir tools\w64devkit
tools\w64devkit_dl\w64devkit.exe -y -o"%CD%\tools\w64devkit" >nul
if errorlevel 1 (
  echo [deps] extraction w64devkit en erreur
  exit /b 1
)
if not exist "tools\w64devkit\w64devkit\bin\gcc.exe" if not exist "tools\w64devkit\bin\gcc.exe" (
  echo [deps] gcc introuvable apres extraction de w64devkit
  exit /b 1
)
exit /b 0

:ensure_cmake
if exist "tools\cmake\bin\cmake.exe" (
  echo [deps] CMake 3.31.10 deja present
  exit /b 0
)
echo [deps] telechargement de CMake 3.31.10...
if not exist tools mkdir tools
if not exist "tools\cmake_dl" mkdir "tools\cmake_dl"
if not exist "tools\cmake_dl\cmake.zip" curl.exe -L --fail --silent --show-error -o "tools\cmake_dl\cmake.zip" "%CMAKE_URL%"
if errorlevel 1 exit /b 1
call :verify_sha256 "tools\cmake_dl\cmake.zip" "%CMAKE_SHA256%"
if errorlevel 1 (
  del /f /q "tools\cmake_dl\cmake.zip"
  exit /b 1
)
if exist "tools\cmake_tmp" rmdir /s /q "tools\cmake_tmp"
powershell -NoProfile -Command "Expand-Archive -Path 'tools\cmake_dl\cmake.zip' -DestinationPath 'tools\cmake_tmp' -Force"
if errorlevel 1 exit /b 1
set "CMAKE_EXTRACTED="
for /d %%d in ("tools\cmake_tmp\cmake-*") do if not defined CMAKE_EXTRACTED set "CMAKE_EXTRACTED=%%~fd"
if not defined CMAKE_EXTRACTED (
  echo [deps] dossier CMake extrait introuvable
  exit /b 1
)
if exist "tools\cmake" rmdir /s /q "tools\cmake"
move "%CMAKE_EXTRACTED%" "tools\cmake" >nul
if errorlevel 1 exit /b 1
rmdir /s /q "tools\cmake_tmp"
del /q "tools\cmake_dl\cmake.zip"
if not exist "tools\cmake\bin\cmake.exe" (
  echo [deps] cmake.exe introuvable apres extraction
  exit /b 1
)
exit /b 0

:ensure_go
if exist "tools\go\bin\go.exe" set "PATH=%CD%\tools\go\bin;%PATH%"
where go >nul 2>nul
if errorlevel 1 (
  echo [deps] Go introuvable. Installer Go 1.27.5 ou extraire le zip officiel dans tools\go.
  exit /b 1
)
exit /b 0

:verify_sha256
set "VF_PATH=%~1"
set "VF_WANT=%~2"
set "VF_GOT="
for /f "usebackq delims=" %%h in (`powershell -NoProfile -Command "(Get-FileHash -LiteralPath $env:VF_PATH -Algorithm SHA256).Hash"`) do set "VF_GOT=%%h"
if /i not "%VF_GOT%"=="%VF_WANT%" (
  echo [deps] sha256 invalide pour %~1
  echo [deps] attendu %VF_WANT%, obtenu %VF_GOT%
  exit /b 1
)
exit /b 0
