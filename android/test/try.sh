#!/bin/bash
# Uses EDX Hub on a running emulator, the way a person would: android/test/try.sh THE.apk WHAT-store.sh-MADE
set -eu # no pipefail: grep finding nothing is an answer, not a mistake
apk=$1 stuff=$2 id=xyz.etworks.edxhub; mkdir -p screens; n=0; pid=
shot() { n=$((n + 1)); sleep "${2:-1.5}"; adb exec-out screencap -p > "screens/$(printf %02d $n)-$1.png"; echo "picture: $1"; }
words() { adb shell rm -f /sdcard/ui.xml; adb shell uiautomator dump /sdcard/ui.xml >/dev/null 2>&1 || true; adb shell cat /sdcard/ui.xml 2>/dev/null || true; }
trouble() { echo "TROUBLE: $1"; shot trouble 0 || true; adb logcat -d | grep -A25 'FATAL EXCEPTION' | head -60 || true; adb logcat -d | grep -iE "PackageInstaller|InstallStart|$id" | grep -v AccessibilityNode | tail -12 | cut -c1-200 || true; words | grep -oE '(text|content-desc)="[^"]+"' | head -60; exit 1; }
alive() { if adb logcat -d | grep -A3 'FATAL EXCEPTION' | grep -q "Process: $id"; then trouble "it crashed"; fi; }
sees() { local i w; for i in $(seq "${2:-8}"); do w=$(words); case $w in *"$1"*) echo "ok: $1"; return 0 ;; esac; sleep 2; done; trouble "no '$1'"; }
hasnt() { local w; w=$(words); case $w in *"$1"*) trouble "'$1' is there" ;; esac; echo "ok: no $1"; }
spot() { local b i x y X Y; for i in 1 2 3 4 5; do b=$(words | tr '>' '\n' | grep -E "(text|content-desc)=\"$1\"" | grep -oE 'bounds="\[[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+' | grep -oE '[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+' | head -1 || true); [ -n "$b" ] && break; sleep 2; done; [ -n "$b" ] || trouble "nothing called '$1'"; IFS=',][' read -r x y _ X Y <<< "$b"; at="$(( (x + X) / 2 )) $(( (y + Y) / 2 ))"; }
tap() { spot "$1"; adb shell input tap $at; sleep 1.5; }
IFS='x ' read -r _ _ W H < <(adb shell wm size | tail -1); H=${H//[^0-9]/}; echo "screen $W by $H"
down() { adb shell input swipe $((W / 2)) $((H * 70 / 100)) $((W / 2)) $((H * 30 / 100)) 400; sleep 1; }
until_() { local i; for i in $(seq 14); do words | grep -qE "(text|content-desc)=\"$1\"" && return 0; down; done; trouble "never found '$1'"; }
serve() { [ -z "$pid" ] || { kill $pid; wait $pid 2>/dev/null || true; }; python3 -m http.server 8911 --bind 127.0.0.1 -d "$stuff/$1" >/dev/null 2>&1 & pid=$!; sleep 1; echo "the pretend store is now: $1"; }
version() { adb shell dumpsys package xyz.etworks.wellies | grep -m1 -oE 'versionName=[0-9.]+' || true; }
again() { until_ "Look for updates now"; tap "Look for updates now"; sleep 5; for i in 1 2 3 4 5 6 7 8; do adb shell input swipe $((W / 2)) $((H * 25 / 100)) $((W / 2)) $((H * 85 / 100)) 200; done; sleep 1; }
sdk=$(adb shell getprop ro.build.version.sdk | tr -d '\r')
trap '[ -z "$pid" ] || kill $pid' EXIT

adb shell settings put global hide_error_dialogs 1; adb shell svc power stayon true; adb shell input keyevent WAKEUP; adb shell wm dismiss-keyguard || true
adb shell settings put global package_verifier_user_consent -1 || true; adb shell settings put global verifier_verify_adb_installs 0 || true; adb shell cmd uimode night yes >/dev/null || true; adb reverse tcp:8911 tcp:8911

echo "== the pretend store"
serve one; adb install -r "$stuff/hub-test.apk"; adb logcat -c
adb shell am start -W -n $id/.Main >/dev/null; sees "Keeps your feet dry" 12; shot wellies 3; alive
tap "Get Wellies"; sees "Let EDX Hub put apps on"; shot ask; tap "(Next|NEXT)"; sleep 2; shot setting
t=$(words | tr '>' '\n' | grep -E 'class="android.widget.Switch"|Allow from this source' | grep -oE 'bounds="\[[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+' | grep -oE '[0-9]+,[0-9]+\]\[[0-9]+,[0-9]+' | tail -1); IFS=',][' read -r x y _ X Y <<< "$t"; adb shell input tap $(((x + X) / 2)) $(((y + Y) / 2)); sleep 2; adb shell input keyevent BACK; sleep 2
sees "Wellies"; for i in $(seq 20); do words | grep -qE 'text="(Install|INSTALL)"' && break; sleep 1; done; shot android-asks; tap "(Install|INSTALL)"
[ "$sdk" -lt 33 ] || { sees "send you notifications" 15; shot notifications; tap "Allow"; }
sees "Open Wellies" 15; [ "$(version)" = versionName=1.0 ] || trouble "the wrong version: $(version)"; shot installed; alive
tap "Open Wellies"; sees "Wellies 1.0"; adb shell input keyevent BACK; sleep 1; adb shell am start -W -n $id/.Main >/dev/null

echo "== an update"
serve two; again; sees "1 update"; shot update; tap "Update Wellies"
if [ "$sdk" -ge 31 ]; then for i in $(seq 20); do [ "$(version)" = versionName=1.1 ] && break; words | grep -qE 'text="(Update|Install)" .*packageinstaller' && trouble "Android asked about an update to something the hub put on"; sleep 1; done
else for i in $(seq 20); do words | grep -q 'package="com.*packageinstaller"' && break; sleep 1; done; shot android-asks-again; tap "(Install|INSTALL|Update|UPDATE)"; fi
sees "Open Wellies" 15; [ "$(version)" = versionName=1.1 ] || trouble "still $(version)"; hasnt "1 update"; echo "ok: updated"; alive

echo "== lists that shouldn't be believed"
serve changed; again; sees "signed with its own key"; hasnt "feet wet"; shot changed
serve one; again; sees "older list than last time"; shot older; [ "$(version)" = versionName=1.1 ] || trouble "went back"
serve two; again; hasnt "older list"; kill $pid; pid=; again; sees "reach the store, so this is the last list"; shot offline; alive

echo "== taking it off, and one from somewhere else"
serve two; again; tap "Wellies. Keeps your feet dry"; sees "You have 1.1, the newest"; shot page; tap "Remove Wellies"; sleep 1; shot remove; tap "(OK|Uninstall)"; sees "Get Wellies" 12
adb install "$stuff/wellies-from-elsewhere.apk"; adb shell input keyevent HOME; sleep 1; adb shell am start -W -n $id/.Main >/dev/null; sees "from somewhere else"; tap "Replace Wellies"; sees "came from somewhere else"; shot elsewhere; tap "(Keep it|KEEP IT)"; alive
adb shell input keyevent BACK; adb uninstall $id; adb uninstall xyz.etworks.wellies

echo "== the real store"
adb install -r "$apk"; adb logcat -c; adb shell am start -W -n $id/.Main >/dev/null; sees "Everyday" 15; shot real 8; alive
adb shell input tap $((W / 2)) 1; tap "Find an app"; adb shell input text notes; sleep 2; adb shell input keyevent BACK; sees "Quill Notes"; shot search 3; tap "Get Quill Notes"; sees "Let EDX Hub put apps on"; tap "(Not now|NOT NOW)"
adb shell am start -W -a android.intent.action.VIEW -d edxhub://app/maps >/dev/null; sees "nobody following you"; shot link 5; down; down; sees "Its seal"; shot seal
adb shell appops set $id REQUEST_INSTALL_PACKAGES allow; adb shell am start -W -a android.intent.action.VIEW -d edxhub://app/quill-notes >/dev/null; tap "Get Quill Notes"
for i in $(seq 30); do words | grep -qE 'text="(Install|INSTALL)"' && break; sleep 1; done; tap "(Install|INSTALL)"; [ "$sdk" -lt 33 ] || { sees "send you notifications" 15; tap "Allow"; }; sees "Open Quill Notes" 20; shot real-installed; alive
adb shell cmd uimode night no >/dev/null || true; sleep 2; adb shell input keyevent BACK; shot light 4; alive
echo "== turned on its side, and nothing lost"
adb shell settings put system accelerometer_rotation 0; adb shell settings put system user_rotation 1; sleep 3; shot side; adb shell settings put system user_rotation 0; sleep 2; alive
echo "== the daily look"
adb shell cmd jobscheduler run -f $id 1; sleep 6; alive; adb shell dumpsys jobscheduler | grep -q "$id/.Look" || trouble "the daily look isn't planned"
echo "All good"
