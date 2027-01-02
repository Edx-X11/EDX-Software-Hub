#!/bin/sh
# Builds edxhub, and EDX Hub with its window, for every system in their manifests, into dist/. Use: tools/build.sh VERSION
# The Android app is android/build.sh's. Needs go, python3, tar and zip.
set -eu
cd "$(dirname "$0")/.."
v=${1:?which version?}
rm -rf dist build; mkdir dist build
export COPYFILE_DISABLE=1   # or a Mac adds files of its own to the archives
systems() { python3 -c "import json, sys; print(*[b for b in json.load(open(sys.argv[1]))['builds'] if not b.startswith('android/')])" "$1"; }
make() { # what, system, processor, more linker words, where to
  CGO_ENABLED=0 GOARM=6 GOOS=$2 GOARCH=$3 go build -trimpath -ldflags "-s -w $4 -X github.com/Edx-X11/EDX-Software-Hub/internal/hub.Version=$v" -o "$5" "./cmd/$1"
}
for p in $(systems apps/edxhub.json); do
  os=${p%/*}; arch=${p#*/}; ext=; [ "$os" = windows ] && ext=.exe
  make edxhub "$os" "$arch" "" "dist/edxhub-$v-$os-$arch$ext"
  echo "edxhub $p"
done
for p in $(systems apps/hub.json); do
  os=${p%/*}; arch=${p#*/}; d=build/$os-$arch; mkdir "$d"
  case $os in
    darwin)
      a="$d/EDX Hub.app/Contents"; mkdir -p "$a/MacOS" "$a/Resources"
      make edx-hub "$os" "$arch" "" "$a/MacOS/edx-hub"
      sed "s/VERSION/$v/g" packaging/Info.plist > "$a/Info.plist"; cp packaging/icon.icns "$a/Resources/"
      # A Mac calls an app with no signature "damaged". This one says nobody at Apple knows it, which is true, and it opens.
      if command -v codesign >/dev/null; then codesign --force --deep --sign - "$d/EDX Hub.app"; codesign --verify --deep --strict "$d/EDX Hub.app"; fi
      (cd "$d" && zip -qry "../../dist/EDX-Hub-$v-mac-$arch.zip" "EDX Hub.app") ;;
    windows)
      make edx-hub "$os" "$arch" "-H windowsgui" "$d/EDX Hub.exe"
      (cd "$d" && zip -q "../../dist/EDX-Hub-$v-windows-$arch.zip" "EDX Hub.exe") ;;
    *)
      make edx-hub "$os" "$arch" "" "$d/edx-hub"
      tar -czf "dist/EDX-Hub-$v-$os-$arch.tar.gz" -C "$d" edx-hub ;;
  esac
  echo "EDX Hub $p"
done
rm -rf build
(cd dist && { sha256sum * 2>/dev/null || shasum -a 256 *; } > ../SUMS && mv ../SUMS SHA256SUMS)
