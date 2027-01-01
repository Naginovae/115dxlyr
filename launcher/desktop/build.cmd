@echo off
setlocal
cd /d "%~dp0" || exit /b 1
chcp 65001 >nul
set "FX=%SystemRoot%\Microsoft.NET\Framework64\v4.0.30319"
if not exist "%FX%\csc.exe" exit /b 2
set "DEST=..\..\史诗之路启动器.exe"
set "EXTRA="
set "KIND=winexe"
if /i "%~1"=="--check" (
  if not exist "..\..\tmp\desktop567" mkdir "..\..\tmp\desktop567"
  set "DEST=..\..\tmp\desktop567\HubChecks.exe"
  set "EXTRA=/define:CHECK Checks.cs DafChecks.cs"
  set "KIND=exe"
)
"%FX%\csc.exe" /nologo /optimize+ /platform:x64 /codepage:65001 /target:%KIND% /out:"%DEST%" /r:"%FX%\WPF\PresentationCore.dll" /r:"%FX%\WPF\PresentationFramework.dll" /r:"%FX%\WPF\WindowsBase.dll" /r:System.Xaml.dll /r:System.Web.Extensions.dll /r:System.Windows.Forms.dll /resource:Desktop.xaml,Desktop.xaml LocalEngine.cs LocalProfiles.cs Desktop.cs DafSettings.cs DafRuntimeFiles.cs DafLegacyPlan.cs DafRoleObserver.cs DafOwnedProcess.cs DafManager.cs DafSettingsDialog.cs %EXTRA%
exit /b %errorlevel%
