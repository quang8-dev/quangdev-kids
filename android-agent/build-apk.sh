#!/bin/sh
# QuangDev Kids Agent v0.5 - build APK ban thu (debug) tren Linux/macOS.
# Yeu cau: JDK 17 + Android SDK (cai qua Android Studio la de nhat).
set -e
cd "$(dirname "$0")"

echo "== QuangDev Kids Agent: build APK ban thu =="

# 1. Kiem tra Java
if [ -n "$JAVA_HOME" ] && [ -x "$JAVA_HOME/bin/java" ]; then
    JAVA_CMD="$JAVA_HOME/bin/java"
elif command -v java >/dev/null 2>&1; then
    JAVA_CMD="java"
else
    echo "LOI: Chua tim thay Java. Hay cai Android Studio (kem JDK 17)" >&2
    echo "hoac cai JDK 17 roi dat bien JAVA_HOME. Xem README.md." >&2
    exit 1
fi
echo "Java: $("$JAVA_CMD" -version 2>&1 | head -n 1)"

# 2. Kiem tra Android SDK
SDK_DIR="${ANDROID_HOME:-$ANDROID_SDK_ROOT}"
if [ -z "$SDK_DIR" ] && [ -f local.properties ]; then
    SDK_DIR=$(grep '^sdk.dir=' local.properties | cut -d= -f2- | tr -d '\r')
fi
if [ -z "$SDK_DIR" ]; then
    for candidate in "$HOME/Android/Sdk" "$HOME/Library/Android/sdk" "/opt/android-sdk"; do
        if [ -d "$candidate" ]; then SDK_DIR="$candidate"; break; fi
    done
fi
if [ -z "$SDK_DIR" ] || [ ! -d "$SDK_DIR" ]; then
    echo "LOI: Chua tim thay Android SDK." >&2
    echo "Hay cai Android Studio, mo SDK Manager cai Android 14 (API 34)," >&2
    echo "roi dat ANDROID_HOME hoac tao local.properties voi dong sdk.dir=..." >&2
    echo "Xem huong dan chi tiet trong README.md." >&2
    exit 1
fi
echo "Android SDK: $SDK_DIR"
export ANDROID_HOME="$SDK_DIR"
if [ ! -f local.properties ]; then
    echo "sdk.dir=$SDK_DIR" > local.properties
    echo "Da tao local.properties tro toi SDK."
fi

# 3. Dam bao co Gradle wrapper jar
if [ ! -f gradle/wrapper/gradle-wrapper.jar ]; then
    if command -v gradle >/dev/null 2>&1; then
        echo "Thieu wrapper jar, dang tao bang Gradle he thong..."
        gradle wrapper --gradle-version 8.7
    else
        echo "LOI: Thieu gradle/wrapper/gradle-wrapper.jar va may chua co Gradle." >&2
        echo "Cach de nhat: mo thu muc nay bang Android Studio, cho dong bo xong" >&2
        echo "roi chay lai script nay (Android Studio se tu tai Gradle 8.7)." >&2
        exit 1
    fi
fi

# 4. Build
chmod +x ./gradlew
./gradlew assembleDebug

# 5. Copy APK ra dist/
mkdir -p dist
APK_SRC="app/build/outputs/apk/debug/app-debug.apk"
APK_DST="dist/QuangDevKids-Agent-v0.5-debug.apk"
cp "$APK_SRC" "$APK_DST"
echo ""
echo "XONG! APK ban thu: $APK_DST"
echo "Copy file nay sang dien thoai/TV Android cua be de cai (xem README.md)."
