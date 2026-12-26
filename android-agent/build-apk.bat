@echo off
rem QuangDev Kids Agent v0.5 - build APK ban thu (debug) tren Windows.
rem Yeu cau: JDK 17 + Android SDK (cai qua Android Studio la de nhat).
setlocal
cd /d "%~dp0"

echo == QuangDev Kids Agent: build APK ban thu ==

rem 1. Kiem tra Java
if defined JAVA_HOME (
    if exist "%JAVA_HOME%\bin\java.exe" (
        set JAVA_CMD=%JAVA_HOME%\bin\java.exe
    )
)
if not defined JAVA_CMD (
    where java >nul 2>nul
    if errorlevel 1 (
        echo LOI: Chua tim thay Java. Hay cai Android Studio ^(kem JDK 17^)
        echo hoac cai JDK 17 roi dat bien JAVA_HOME. Xem README.md.
        exit /b 1
    )
    set JAVA_CMD=java
)
"%JAVA_CMD%" -version

rem 2. Kiem tra Android SDK
set SDK_DIR=%ANDROID_HOME%
if "%SDK_DIR%"=="" set SDK_DIR=%ANDROID_SDK_ROOT%
if "%SDK_DIR%"=="" if exist "%LOCALAPPDATA%\Android\Sdk" set SDK_DIR=%LOCALAPPDATA%\Android\Sdk
if "%SDK_DIR%"=="" (
    echo LOI: Chua tim thay Android SDK.
    echo Hay cai Android Studio, mo SDK Manager cai Android 14 ^(API 34^),
    echo roi dat ANDROID_HOME hoac tao local.properties voi dong sdk.dir=...
    echo Xem huong dan chi tiet trong README.md.
    exit /b 1
)
echo Android SDK: %SDK_DIR%
set ANDROID_HOME=%SDK_DIR%
if not exist local.properties (
    echo sdk.dir=%SDK_DIR:\=\\%> local.properties
    echo Da tao local.properties tro toi SDK.
)

rem 3. Dam bao co Gradle wrapper jar
if not exist gradle\wrapper\gradle-wrapper.jar (
    where gradle >nul 2>nul
    if errorlevel 1 (
        echo LOI: Thieu gradle\wrapper\gradle-wrapper.jar va may chua co Gradle.
        echo Cach de nhat: mo thu muc nay bang Android Studio, cho dong bo xong
        echo roi chay lai script nay ^(Android Studio se tu tai Gradle 8.7^).
        exit /b 1
    )
    echo Thieu wrapper jar, dang tao bang Gradle he thong...
    call gradle wrapper --gradle-version 8.7
    if errorlevel 1 exit /b 1
)

rem 4. Build
call gradlew.bat assembleDebug
if errorlevel 1 (
    echo Build that bai. Xem loi o tren.
    exit /b 1
)

rem 5. Copy APK ra dist\
if not exist dist mkdir dist
copy /Y app\build\outputs\apk\debug\app-debug.apk dist\QuangDevKids-Agent-v0.5-debug.apk >nul
echo.
echo XONG! APK ban thu: dist\QuangDevKids-Agent-v0.5-debug.apk
echo Copy file nay sang dien thoai/TV Android cua be de cai ^(xem README.md^).
endlocal
