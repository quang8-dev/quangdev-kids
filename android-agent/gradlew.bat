@echo off
rem Gradle wrapper launcher (ban gon cho QuangDev Kids Agent).
rem Can file gradle\wrapper\gradle-wrapper.jar de chay.
rem Neu thieu jar: mo project bang Android Studio (tu tai Gradle) hoac chay
rem "gradle wrapper --gradle-version 8.7" tren may da cai Gradle.

set APP_HOME=%~dp0
set WRAPPER_JAR=%APP_HOME%gradle\wrapper\gradle-wrapper.jar

if not exist "%WRAPPER_JAR%" (
    echo Thieu gradle\wrapper\gradle-wrapper.jar.
    echo Hay mo project bang Android Studio de tu tao wrapper,
    echo hoac chay: gradle wrapper --gradle-version 8.7
    exit /b 1
)

if defined JAVA_HOME (
    set JAVA_CMD=%JAVA_HOME%\bin\java.exe
) else (
    set JAVA_CMD=java.exe
)

"%JAVA_CMD%" -classpath "%WRAPPER_JAR%" org.gradle.wrapper.GradleWrapperMain %*
exit /b %ERRORLEVEL%
