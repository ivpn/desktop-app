@ECHO OFF
setlocal
set SCRIPTDIR=%~dp0

rem Builds 'ivpn-update-verify.exe'.
rem %1 - target architecture (x86_64 or arm64). Default: host arch.
if "%~1" == "" (
    if /I "%PROCESSOR_ARCHITECTURE%" == "ARM64" ( set "_ARCH=arm64" ) else ( set "_ARCH=x86_64" )
) else (
    set "_ARCH=%~1"
)

echo ==================================================
echo ======== BUILDING ivpn-update-verify =============
echo ==================================================
echo ARCH  : %_ARCH%

call :build || goto :error
goto :success

:build
	cd /d "%SCRIPTDIR%..\.." || exit /b 1

	set "OUT_FILE=bin\%_ARCH%\ivpn-update-verify.exe"
	if exist "%OUT_FILE%" del "%OUT_FILE%" || exit /b 1

	set "GOOS=windows"
	if /I "%_ARCH%" == "arm64" (
		set "GOARCH=arm64"
	) else (
		set "GOARCH=amd64"
	)
	rem The tool needs no native code
	set "CGO_ENABLED=0"

	go build -o "%OUT_FILE%" -trimpath -ldflags "-s -w" || exit /b 1

	goto :eof

:success
	echo [*] Success.
	exit /b 0

:error
	echo [!] ivpn-update-verify build script FAILED with error #%errorlevel%.
	exit /b %errorlevel%
