@echo off
chcp 65001 >nul
rem Build a clean zip of the project (no build output, no database, no secrets)
set NAME=life_planner_go
if exist dist rmdir /s /q dist
mkdir dist
powershell -NoProfile -Command "$ex='\\(instance|dist|\.git|\.gradle|build|\.idea)\\|\.exe$|\.db($|-)|secret\.key|local\.properties|\.aar$'; Get-ChildItem -Recurse -File | Where-Object { $_.FullName -notmatch $ex } | Compress-Archive -DestinationPath dist\%NAME%.zip -Force"
echo dist\%NAME%.zip created
