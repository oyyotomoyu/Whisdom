@echo off
rem Starts Ollama (if it isn't already running), starts the Whisdom server
rem in its own window (close that window to stop the server), then opens
rem the app in the default browser. Double-click target for the Start Menu
rem / Desktop shortcut the installer creates.
cd /d "%~dp0"

tasklist /FI "IMAGENAME eq ollama.exe" 2>NUL | find /I "ollama.exe" >NUL
if errorlevel 1 (
    echo Starting Ollama...
    where ollama >NUL 2>NUL
    if errorlevel 1 (
        if exist "%LOCALAPPDATA%\Programs\Ollama\ollama.exe" (
            start "" /min "%LOCALAPPDATA%\Programs\Ollama\ollama.exe" serve
        ) else (
            echo Ollama was not found. Install it from https://ollama.com, then run this shortcut again.
        )
    ) else (
        start "" /min ollama serve
    )
    timeout /t 2 /nobreak >NUL
)

start "Whisdom Server" "%~dp0whisdom-server.exe"
timeout /t 2 /nobreak >NUL
start "" "http://127.0.0.1:8081/"
