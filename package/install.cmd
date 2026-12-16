@echo off
"%~dp0magpie-link.exe" install %*
set "result=%errorlevel%"
pause
exit /b %result%
