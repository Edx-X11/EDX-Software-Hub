#!/bin/sh
# Makes a whole store on this computer with a throwaway key, then puts edxhub on with the real install script,
# updates it, and takes it off again. Needs go, python3 and curl.
set -eu
cd "$(dirname "$0")/.."
t=$(mktemp -d); port=${PORT:-8911}
trap 'kill $pid 2>/dev/null || true; chmod -R u+w "$t"; rm -rf "$t"' EXIT
go build -o "$t/hubsmith" ./cmd/hubsmith
"$t/hubsmith" keygen -out "$t/key" -pub "$t/pub" >/dev/null
mkdir -p "$t/apps/icons" "$t/apps/shots" "$t/www"; cp apps/edxhub.json "$t/apps/"; cp apps/icons/edxhub.png "$t/apps/icons/"; cp apps/shots/edxhub.webp "$t/apps/shots/"
# a bare repository that plain http can serve, for the store to read tags from
git init -q --bare "$t/www/Edx-X11/EDX-Software-Hub"
bare() { git -C "$t/www/Edx-X11/EDX-Software-Hub" -c user.name=t -c user.email=t@example.org "$@"; }
rel="$t/www/Edx-X11/EDX-Software-Hub/releases"
os=$(go env GOOS); arch=$(go env GOARCH)
release() {
  mkdir -p "$rel/download/v$1" "$rel/latest"
  CGO_ENABLED=0 go build -ldflags "-X github.com/Edx-X11/EDX-Software-Hub/internal/hub.Version=$1" -o "$rel/download/v$1/edxhub-$1-$os-$arch" ./cmd/edxhub
  (cd "$rel/download/v$1" && { sha256sum edxhub-* 2>/dev/null || shasum -a 256 edxhub-*; } > SHA256SUMS)
  bare tag "v$1" "$(bare commit-tree -m "$1" "$(bare mktree </dev/null)")"; bare update-server-info
  rm -rf "$rel/latest/download"; cp -R "$rel/download/v$1" "$rel/latest/download"
}
smith() { "$t/hubsmith" build -key "$t/key" -apps "$t/apps" -github "http://127.0.0.1:$port" -url "http://127.0.0.1:$port" -out "$t/www" "$@"; }
release 0.1.0
python3 -m http.server "$port" --bind 127.0.0.1 -d "$t/www" >/dev/null 2>&1 & pid=$!
sleep 1
smith
sed "s|https://github.com/|http://127.0.0.1:$port/|; s|--proto '=https'||" "$t/www/install.sh" > "$t/install.sh"
export EDXHUB_HOME="$t/home" EDXHUB_STORE=none
"$rel/latest/download/edxhub-0.1.0-$os-$arch" store add test "http://127.0.0.1:$port" "$(grep -v '#' "$t/pub")"
sh "$t/install.sh"
hub="$EDXHUB_HOME/bin/edxhub"
"$hub" version | grep -q "edxhub 0.1.0"
release 0.1.1
smith -prev "http://127.0.0.1:$port"
"$hub" update
"$hub" version | grep -q "edxhub 0.1.1"
# the same version with different insides has to be refused, and the store keeps what it sealed
echo x >> "$rel/download/v0.1.1/edxhub-0.1.1-$os-$arch"
(cd "$rel/download/v0.1.1" && { sha256sum edxhub-* 2>/dev/null || shasum -a 256 edxhub-*; } > SHA256SUMS)
smith -prev "http://127.0.0.1:$port" | grep "changed after the store sealed it"
if "$hub" install --again edxhub; then echo "installed a changed file"; exit 1; fi
"$hub" version | grep -q "edxhub 0.1.1"
"$hub" uninstall edxhub
[ ! -e "$hub" ]
echo "All good"
