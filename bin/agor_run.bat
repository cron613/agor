@echo off
setlocal
set "AGOR_EXE=%~dp0agor.exe"
"%AGOR_EXE%" run "%~1"
echo.
echo(--- press any key to close ---
pause >nul
