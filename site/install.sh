#!/bin/sh
# Puts edxhub on this computer, in your own folders. Nothing here needs sudo.
# It downloads edxhub, checks it against the release's checksums, and lets it install itself from the signed store.
set -eu
main() {
  repo=https://github.com/Edx-X11/EDX-Software-Hub/releases/latest/download
  die() { echo "edxhub: $*" >&2; exit 1; }
  case "$(uname -s)" in
    Linux) os=linux ;; Darwin) os=darwin ;; FreeBSD) os=freebsd ;; OpenBSD) os=openbsd ;; NetBSD) os=netbsd ;; SunOS) os=illumos ;;
    *) die "there's no edxhub for $(uname -s) yet" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64 | i86pc) arch=amd64 ;; aarch64 | arm64) arch=arm64 ;; armv7* | armv6* | armhf) arch=arm ;; i?86) arch=386 ;; riscv64) arch=riscv64 ;;
    *) die "there's no edxhub for $(uname -m) yet" ;;
  esac
  # A 64-bit chip can be running a 32-bit system, as on many Raspberry Pis.
  if [ "$os" = linux ] && [ "$(getconf LONG_BIT 2>/dev/null || echo 64)" = 32 ]; then
    case "$arch" in arm64) arch=arm ;; amd64) arch=386 ;; esac
  fi
  if command -v curl >/dev/null 2>&1; then get() { curl -fsSL --proto '=https' -o "$2" "$1"; }
  elif command -v wget >/dev/null 2>&1; then get() { wget -q -O "$2" "$1"; }
  elif command -v fetch >/dev/null 2>&1; then get() { fetch -q -o "$2" "$1"; }
  else die "it needs curl, wget or fetch"; fi
  if command -v sha256sum >/dev/null 2>&1; then sum() { sha256sum "$1" | cut -d' ' -f1; }
  elif command -v shasum >/dev/null 2>&1; then sum() { shasum -a 256 "$1" | cut -d' ' -f1; }
  elif command -v sha256 >/dev/null 2>&1; then sum() { sha256 -q "$1"; }
  else die "it needs sha256sum, shasum or sha256"; fi
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' INT TERM
  get "$repo/SHA256SUMS" "$tmp/sums" || die "couldn't reach the download page"
  file=$(sed -n "s/^[0-9a-f]* [ *]\(edxhub-[0-9][0-9A-Za-z.]*-$os-$arch\)\$/\1/p" "$tmp/sums" | head -n 1)
  [ -n "$file" ] || die "there's no edxhub for $os on $arch yet"
  want=$(grep " [ *]$file\$" "$tmp/sums" | cut -d' ' -f1)
  echo "Getting $file"
  get "$repo/$file" "$tmp/edxhub" || die "the download didn't finish"
  [ "$(sum "$tmp/edxhub")" = "$want" ] || die "the download isn't the file that was released, so it was thrown away"
  chmod +x "$tmp/edxhub"
  "$tmp/edxhub" install edxhub
  "$tmp/edxhub" doctor
}
main
