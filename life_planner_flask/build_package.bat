@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

rem Name of the final zip (edit if you want)
set NAME=life_planner_flask
set STAGE=%TEMP%\%NAME%_stage

echo [1/3] Preparing clean copy (no venv, no cache, no dev db)...
if exist "%STAGE%" rmdir /s /q "%STAGE%"
mkdir "%STAGE%"
robocopy "%~dp0." "%STAGE%" /E /XD venv __pycache__ .git dist instance build .gradle .idea /XF *.pyc app.db secret.key local.properties %NAME%.zip /NFL /NDL /NJH /NJS >nul

echo [2/3] Creating zip...
if not exist dist mkdir dist
if exist "dist\%NAME%.zip" del "dist\%NAME%.zip"
powershell -NoProfile -Command "Compress-Archive -Path '%STAGE%\*' -DestinationPath 'dist\%NAME%.zip' -Force"

echo [3/3] Cleaning up...
rmdir /s /q "%STAGE%"

echo.
echo Done: dist\%NAME%.zip
pause
