@echo off
setlocal
cd /d "%~dp0"
echo Eclipse component test
echo [1] Start Sunshine host
echo [2] Start Moonlight viewer
echo [3] Exit
choice /c 123 /n /m "Choose: "
if errorlevel 3 exit /b
if errorlevel 2 goto viewer
pushd Sunshine
start "" /wait sunshine.exe eclipse-test.conf
popd
exit /b

:viewer
pushd Moonlight
start "" /wait Moonlight.exe
popd
