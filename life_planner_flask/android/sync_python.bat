@echo off
chcp 65001 >nul
rem Copies the Flask site into the Android project (package "planner") before building the APK.
cd /d "%~dp0.."
set DEST=android\app\src\main\python\planner
if exist "%DEST%" rmdir /s /q "%DEST%"
mkdir "%DEST%"
copy /y app.py "%DEST%\" >nul
copy /y core.py "%DEST%\" >nul
copy /y db.py "%DEST%\" >nul
copy /y domain.py "%DEST%\" >nul
copy /y lib.py "%DEST%\" >nul
xcopy /e /i /y templates "%DEST%\templates" >nul
xcopy /e /i /y static "%DEST%\static" >nul
xcopy /e /i /y migrations "%DEST%\migrations" >nul
type nul > "%DEST%\__init__.py"
echo Copied the site into %DEST%
