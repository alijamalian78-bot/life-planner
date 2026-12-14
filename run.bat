@echo off
chcp 65001 >nul
rem Quick start after setup.bat
if not exist lifeplanner.exe go build -o lifeplanner.exe .\cmd\lifeplanner
echo Open http://127.0.0.1:5000
lifeplanner.exe
