@echo off
setlocal
cd /d "%~dp0"
echo Eclipse component test
echo [1] Start Sunshine host
echo [2] Start Moonlight viewer
echo [3] Create invitation on this LAN
echo [4] Join invitation and open Desktop
echo [5] Join invitation to pair
echo [6] Exit
choice /c 123456 /n /m "Choose: "
if errorlevel 6 exit /b
if errorlevel 5 goto invitepair
if errorlevel 4 goto invitejoin
if errorlevel 3 goto invitehost
if errorlevel 2 goto viewer
pushd Sunshine
start "" /wait sunshine.exe eclipse-test.conf
popd
exit /b

:viewer
pushd Moonlight
start "" /wait Moonlight.exe
popd
exit /b

:invitehost
"%~dp0eclipse-invite.exe" host -local
pause
exit /b

:invitejoin
"%~dp0eclipse-invite.exe" join -lan -moonlight "%~dp0Moonlight\Moonlight.exe"
pause
exit /b

:invitepair
"%~dp0eclipse-invite.exe" join -lan -pair -moonlight "%~dp0Moonlight\Moonlight.exe"
pause
exit /b
