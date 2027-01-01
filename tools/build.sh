#!/bin/sh
# Builds rbihub for every system listed in apps/rbihub.json, into dist/. Use: tools/build.sh VERSION
set -eu
cd "$(dirname "$0")/.."
v=${1:?which version?}
rm -rf dist; mkdir dist
for p in $(python3 -c "import json; print(*json.load(open('apps/rbihub.json'))['builds'])"); do
  os=${p%/*}; arch=${p#*/}; ext=; [ "$os" = windows ] && ext=.exe
  CGO_ENABLED=0 GOARM=6 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X github.com/Edx-X11/EDX-Software-Hub/internal/hub.Version=$v" -o "dist/rbihub-$v-$os-$arch$ext" ./cmd/rbihub
  echo "$p"
done
(cd dist && sha256sum * > SHA256SUMS)
