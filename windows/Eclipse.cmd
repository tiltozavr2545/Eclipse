@echo off
setlocal
cd /d "%~dp0"
set "eclipseRes=1920x1080"
set "eclipseFps=60"
set "eclipseBitrate="

:menu
echo Eclipse
echo [1] Create invitation
echo [2] Paste invitation
echo [3] Stream settings
echo [4] Start Sunshine manually
echo [5] Start Moonlight manually
echo [6] Exit
choice /c 123456 /n /m "Choose: "
if errorlevel 6 exit /b
if errorlevel 5 goto viewer
if errorlevel 4 goto host
if errorlevel 3 goto settings
if errorlevel 2 goto join
"%~dp0eclipse-direct.exe" -host -sunshine "%~dp0Sunshine\sunshine.exe" -sunshine-config eclipse.conf
pause
goto menu

:join
set "eclipsePair="
choice /c YN /n /m "First time pairing with this host? [Y/N] "
if errorlevel 2 goto joinRun
set "eclipsePair=-pair"

:joinRun
"%~dp0eclipse-direct.exe" -moonlight "%~dp0Moonlight\Moonlight.exe" %eclipsePair% -resolution "%eclipseRes%" -fps "%eclipseFps%" -bitrate "%eclipseBitrate%" -prompt-app
pause
goto menu

:settings
choice /c 1234 /n /m "Resolution [1] 720p [2] 1080p [3] 1440p [4] 2160p: "
if errorlevel 1 set "eclipseRes=1280x720"
if errorlevel 2 set "eclipseRes=1920x1080"
if errorlevel 3 set "eclipseRes=2560x1440"
if errorlevel 4 set "eclipseRes=3840x2160"
choice /c 123 /n /m "FPS [1] 30 [2] 60 [3] 120: "
if errorlevel 1 set "eclipseFps=30"
if errorlevel 2 set "eclipseFps=60"
if errorlevel 3 set "eclipseFps=120"
choice /c 1234567 /n /m "Bitrate [1] Auto [2] 5 [3] 10 [4] 20 [5] 40 [6] 60 [7] 80 Mbps: "
if errorlevel 1 set "eclipseBitrate="
if errorlevel 2 set "eclipseBitrate=5000"
if errorlevel 3 set "eclipseBitrate=10000"
if errorlevel 4 set "eclipseBitrate=20000"
if errorlevel 5 set "eclipseBitrate=40000"
if errorlevel 6 set "eclipseBitrate=60000"
if errorlevel 7 set "eclipseBitrate=80000"
goto menu

:host
pushd Sunshine
start "" /wait sunshine.exe eclipse.conf port=24060
popd
goto menu

:viewer
pushd Moonlight
start "" /wait Moonlight.exe
popd
goto menu
