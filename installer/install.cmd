@echo off
rem Starts install.ps1 with a double-click. It allows scripts only for this one window and changes no setting of Windows.
setlocal
rem A window of PowerShell 7 passes on a module path that Windows PowerShell cannot use.
set "PSModulePath="
set "SURRWERK_INSTALLER=%~dp0install.ps1"
set "SHELL51=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"
"%SHELL51%" -NoProfile -ExecutionPolicy RemoteSigned -Command "Unblock-File -LiteralPath $env:SURRWERK_INSTALLER"
if "%~1"=="" (
  "%SHELL51%" -NoProfile -ExecutionPolicy RemoteSigned -File "%SURRWERK_INSTALLER%" -KeepOpen
) else (
  "%SHELL51%" -NoProfile -ExecutionPolicy RemoteSigned -File "%SURRWERK_INSTALLER%" %*
)
exit /b %ERRORLEVEL%
