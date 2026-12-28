@echo off
setlocal EnableExtensions
rem Installe le plugin relai natif dans le profil TeamSpeak 3 de l'utilisateur.
rem Fermer TeamSpeak 3 avant de lancer ce script (le DLL est verrouille sinon).
set "SRC=%~dp0"
set "PLUGINS=%APPDATA%\TS3Client\plugins"
if not exist "%PLUGINS%" mkdir "%PLUGINS%"
rem Nettoie un ancien helper s'il traine encore.
taskkill /f /im ts6helper.exe >nul 2>nul
rem Nettoie les anciennes installations (ts6share/ts6qt et ts3-screenshare) avant de copier relai.
for %%F in (ts6share.dll ts6qt.dll ts3-screenshare.dll ts3-screenshare-qt.dll) do (
  if exist "%PLUGINS%\%%F" del /f /q "%PLUGINS%\%%F" >nul 2>nul
  if exist "%PLUGINS%\%%F" (
    echo Ancienne version %%F encore presente : fermez TeamSpeak 3 puis relancez install.bat.
    pause
    exit /b 1
  )
)
for %%D in (ts6share ts3-screenshare) do (
  if exist "%PLUGINS%\%%D" rd /s /q "%PLUGINS%\%%D" >nul 2>nul
  if exist "%PLUGINS%\%%D" (
    echo Ancien dossier %%D encore present : fermez TeamSpeak 3 puis relancez install.bat.
    pause
    exit /b 1
  )
)
copy /y "%SRC%relai.dll" "%PLUGINS%\relai.dll" >nul 2>nul
if errorlevel 1 (
  echo Impossible de copier relai.dll : fermez TeamSpeak 3 puis relancez install.bat.
  pause
  exit /b 1
)
copy /y "%SRC%relai-qt.dll" "%PLUGINS%\relai-qt.dll" >nul 2>nul
if errorlevel 1 (
  echo Impossible de copier relai-qt.dll : fermez TeamSpeak 3 puis relancez install.bat.
  pause
  exit /b 1
)
if not exist "%PLUGINS%\relai" mkdir "%PLUGINS%\relai"
copy /y "%SRC%relai\relai-audio.exe" "%PLUGINS%\relai\relai-audio.exe" >nul 2>nul
if errorlevel 1 goto copyfail
copy /y "%SRC%relai\*.mp3" "%PLUGINS%\relai\" >nul 2>nul
if errorlevel 1 goto copyfail
if not exist "%PLUGINS%\relai\stream-starting.mp3" goto copyfail
if not exist "%PLUGINS%\relai\stream-stopped.mp3" goto copyfail
copy /y "%SRC%relai\ffmpeg.exe" "%PLUGINS%\relai\ffmpeg.exe" >nul 2>nul
if errorlevel 1 goto copyfail
copy /y "%SRC%relai\relai-video.dll" "%PLUGINS%\relai\relai-video.dll" >nul 2>nul
if errorlevel 1 goto copyfail
rem Retire l'ancien helper devenu inutile.
if exist "%PLUGINS%\relai\ts6helper.exe" del /f /q "%PLUGINS%\relai\ts6helper.exe" >nul 2>nul
echo Installation OK dans %PLUGINS%
echo Relancez TeamSpeak 3 : le panneau Relai s'affiche a droite (menu Plugins ^> Relai v1.2.0 ^> reglages...).
pause
exit /b 0

:copyfail
echo Impossible de copier les fichiers audio/systeme : relancez install.bat.
pause
exit /b 1
