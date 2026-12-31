@echo off
setlocal DisableDelayedExpansion
chcp 65001 >nul
set "GOWORK=off"
set "GOFLAGS="
set "GOTOOLCHAIN=local"
set "GOPROXY=off"
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
if exist "%~dp0tmp\go\bin\go.exe" set "GOROOT=%~dp0tmp\go"
if exist "%~dp0go\bin\go.exe" set "GOROOT=%~dp0go"
if defined GOROOT set "PATH=%GOROOT%\bin;%PATH%"
go version || goto failed
cd /d "%~dp0launcher" || goto failed
if not exist bin mkdir bin
if not exist bin goto failed
echo [1/3] Building the login console...
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "bin\dnf-launcher-v0-console.exe" ./cmd/launcher
if errorlevel 1 goto failed
echo [2/3] Building the login GUI...
go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o "bin\dnf-launcher-v0.exe" ./cmd/launcher
if errorlevel 1 goto failed
echo [3/3] Building the desktop launcher...
cd /d "%~dp0launcher\desktop" || goto failed
call build.cmd
if errorlevel 1 goto failed
if not exist "%~dp0史诗之路启动器.exe" goto failed
echo Done. See README.md for the output files.
if /i not "%~1"=="--check" pause
exit /b 0
:failed
echo Build failed. Check the messages above and README.md.
if /i not "%~1"=="--check" pause
exit /b 1
