#!/bin/bash
# Makes what the phone test needs: a tiny app called Wellies, in two versions, in a pretend store with a throwaway key,
# and an EDX Hub that looks there. android/test/store.sh OUT
set -euo pipefail
out=$(realpath -m "${1:?where to}"); cd "$(dirname "$0")/../.."; here=$PWD
sdk=${ANDROID_HOME:?}; tools=$(ls -d "$sdk"/build-tools/*/ | grep -E '/[0-9.]+/$' | sort -V | tail -1); platform=$(ls -d "$sdk"/platforms/android-[0-9]* | grep -E 'android-[0-9]+$' | sort -V | tail -1)
w=$(mktemp -d); trap 'kill $pid 2>/dev/null || true; rm -rf "$w"' EXIT
rm -rf "$out"; mkdir -p "$out"
for k in lasting other; do keytool -genkeypair -keystore "$w/$k.jks" -alias w -storepass wellies -keypass wellies -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Wellies $k" 2>/dev/null; done
wellies() { # version, code, key, where to
  local d; d=$(mktemp -d -p "$w"); mkdir -p "$d/src" "$d/c"
  cat > "$d/AndroidManifest.xml" <<X
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="xyz.etworks.wellies"><application android:label="Wellies"><activity android:name=".Main" android:exported="true"><intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter></activity></application></manifest>
X
  cat > "$d/src/Main.java" <<X
package xyz.etworks.wellies;
public class Main extends android.app.Activity { @Override public void onCreate(android.os.Bundle b) { super.onCreate(b); android.widget.TextView t = new android.widget.TextView(this); t.setTextSize(40); t.setPadding(40, 300, 40, 40); t.setText("Wellies $1"); setContentView(t); } }
X
  "$tools/aapt2" link -I "$platform/android.jar" --manifest "$d/AndroidManifest.xml" --min-sdk-version 26 --target-sdk-version 34 --version-code "$2" --version-name "$1" -o "$d/a.apk"
  javac -Xlint:-options -source 11 -target 11 -classpath "$platform/android.jar" -d "$d/c" "$d/src/Main.java"
  "$tools/d8" --release --min-api 26 --lib "$platform/android.jar" --output "$d" $(find "$d/c" -name '*.class')
  (cd "$d" && head -c 3000000 /dev/urandom > ballast && zip -q a.apk classes.dex ballast); "$tools/zipalign" -f -p 4 "$d/a.apk" "$d/b.apk"; mkdir -p "$(dirname "$4")"
  "$tools/apksigner" sign --ks "$w/$3.jks" --ks-key-alias w --ks-pass pass:wellies --key-pass pass:wellies --v4-signing-enabled false --out "$4" "$d/b.apk"
}
www=$w/www; repo=Edx-X11/Wellies; mkdir -p "$www/$repo"
git init -q --bare "$www/$repo"; bare() { git -C "$www/$repo" -c user.name=t -c user.email=t@example.org "$@"; }
release() { local d="$www/$repo/releases/download/v$1"; wellies "$1" "$2" lasting "$d/Wellies-$1-android.apk"; (cd "$d" && sha256sum * > SHA256SUMS); bare tag "v$1" "$(bare commit-tree -m "$1" "$(bare mktree </dev/null)")"; bare update-server-info; }
mkdir -p "$w/apps/icons" "$w/apps/shots"; cp apps/icons/baa.png "$w/apps/icons/wellies.png"; cp apps/shots/baa.webp "$w/apps/shots/wellies.webp"
cat > "$w/apps/wellies.json" <<X
{"id":"xyz.etworks.Wellies","alias":"wellies","name":"Wellies","shelf":"Everyday","summary":"Keeps your feet dry","about":["Green, or any colour"],"words":["boots"],"homepage":"https://example.org/","repo":"$repo","licence":"MIT","shot":"wellies.webp","builds":{"android/any":{"file":"Wellies-{version}-android.apk","kind":"apk","window":true}}}
X
go build -o "$w/hubsmith" ./cmd/hubsmith; "$w/hubsmith" keygen -out "$w/key" -pub "$w/pub" >/dev/null
python3 -m http.server 8911 --bind 127.0.0.1 -d "$www" >/dev/null 2>&1 & pid=$!; sleep 1
smith() { "$w/hubsmith" build -key "$w/key" -apps "$w/apps" -github http://127.0.0.1:8911 -url http://127.0.0.1:8911 -out "$www" "$@"; }
release 1.0 1; smith; cp -r "$www" "$out/one"
sleep 2; release 1.1 2; smith -prev http://127.0.0.1:8911; cp -r "$www" "$out/two"
cp -r "$www" "$out/changed"; sed -i 's/Keeps your feet dry/Keeps your feet wet/' "$out/changed/catalogue.json"
wellies 0.9 1 other "$out/wellies-from-elsewhere.apk"
STORE_URL=http://127.0.0.1:8911 STORE_KEY=$(grep -v '^#' "$w/pub") bash android/build.sh 9.9.9 "$out/hub-test.apk"
ls "$out"
