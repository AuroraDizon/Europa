#!/bin/bash
# Builds Europa.apk, on Linux or in Git Bash. It needs a Java kit and the Android SDK's build tools and platform 35:
#   JAVA_HOME=... BUILD_TOOLS=.../build-tools/35.0.0 PLATFORM=.../platforms/android-35 bash android/build.sh
# Signing: put key.jks and its password in key.pass here, or say where they are with KEYS=folder. Keep them
# safe and out of the repository: updates need the same key.
set -e
cd "$(dirname "$0")"
: "${BUILD_TOOLS:?where are the build tools?}" "${PLATFORM:?where is the platform?}"
KEYS="${KEYS:-.}"; J="$PLATFORM/android.jar"; X=""; S=":"; [ -f "$BUILD_TOOLS/aapt2.exe" ] && X=.exe && S=";"
[ -n "$JAVA_HOME" ] && PATH="$( (command -v cygpath >/dev/null && cygpath -u "$JAVA_HOME") || echo "$JAVA_HOME")/bin:$PATH"
[ -f "$KEYS/key.jks" ] && [ -f "$KEYS/key.pass" ] || { echo "No key.jks and key.pass in $KEYS"; exit 1; }
rm -rf gen obj assets out; mkdir -p gen obj assets out
cp -r ../web assets/web; rm -f assets/web/europa.wsz assets/web/cd.js assets/web/edit.js assets/web/skin.js; cp jsqr/jsQR.js assets/web/
"$BUILD_TOOLS/aapt2$X" compile --dir res -o obj/res.zip
"$BUILD_TOOLS/aapt2$X" link ${TEST:+--debug-mode} -I "$J" --manifest AndroidManifest.xml -A assets --java gen -o out/unsigned.apk obj/res.zip
javac -nowarn -encoding UTF-8 --release 11 -classpath "$J" -d obj gen/app/europa/R.java src/app/europa/*.java
java -cp "$BUILD_TOOLS/lib/d8.jar" com.android.tools.r8.D8 --release --min-api 26 --lib "$J" --output out $(find obj -name '*.class')
python - <<'P'
import zipfile
a, b = zipfile.ZipFile("out/unsigned.apk"), zipfile.ZipFile("out/whole.apk", "w")
for i in a.infolist():
    if not i.is_dir(): b.writestr(zipfile.ZipInfo(i.filename, (2026, 1, 1, 0, 0, 0)), a.read(i), i.compress_type)
b.write("out/classes.dex", "classes.dex", zipfile.ZIP_DEFLATED)
b.close()
P
"$BUILD_TOOLS/zipalign$X" -f 4 out/whole.apk out/aligned.apk
java -jar "$BUILD_TOOLS/lib/apksigner.jar" sign --ks "$KEYS/key.jks" --ks-pass "file:$KEYS/key.pass" --out out/Europa.apk out/aligned.apk
java -jar "$BUILD_TOOLS/lib/apksigner.jar" verify out/Europa.apk && ls -la out/Europa.apk
