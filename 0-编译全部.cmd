@echo off
setlocal DisableDelayedExpansion
chcp 65001 >nul
set "GOWORK=off"
set "GOFLAGS="
set "GOTOOLCHAIN=local"
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
if exist "%~dp0tmp\go\bin\go.exe" set "GOROOT=%~dp0tmp\go"
if exist "%~dp0go\bin\go.exe" set "GOROOT=%~dp0go"
if defined GOROOT set "PATH=%GOROOT%\bin;%PATH%"
go version || goto failed
cd /d "%~dp0server" || goto failed
if not exist bin mkdir bin
if not exist bin goto failed
echo [Server] Building the local 56.7.15 server...
go build -mod=readonly -trimpath -buildvcs=false -o "bin\channelprobe-v5-cn567.exe" ./cmd/channelprobe
if errorlevel 1 goto failed
echo [GM] Building GM...
go build -mod=readonly -trimpath -buildvcs=false -ldflags="-H=windowsgui" -o "..\史诗之路GM.exe" ./cmd/adminserver
if errorlevel 1 goto failed
call "%~dp01-编译登录器.cmd" --check
if errorlevel 1 goto failed
echo Done. See README.md for the output files.
if /i not "%~1"=="--check" pause
exit /b 0
:failed
echo Build failed. Check the messages above and README.md.
if /i not "%~1"=="--check" pause
exit /b 1
