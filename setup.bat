@echo off
chcp 65001 >nul
rem Install Go modules, build and run Life Planner (needs Go 1.22+ from https://go.dev/dl/)
rem If downloads are slow or blocked, set a reachable Go proxy first, for example:
rem   set GOPROXY=https://goproxy.io,direct
where go >nul 2>nul || (echo Go is not installed. Download it from https://go.dev/dl/ & pause & exit /b 1)
go mod tidy || (echo Module download failed. Set GOPROXY to a reachable mirror and try again. & pause & exit /b 1)
go build -o lifeplanner.exe .\cmd\lifeplanner || (pause & exit /b 1)
echo Open http://127.0.0.1:5000
lifeplanner.exe
