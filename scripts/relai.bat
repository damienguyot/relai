@echo off
setlocal EnableExtensions
rem Point d'entree unique : scripts\lib\relai.ps1 (voir scripts\relai.bat help).
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0lib\relai.ps1" %*
exit /b %errorlevel%
