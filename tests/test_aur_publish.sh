#!/usr/bin/env bash
# Tests scripts/aur-publish.sh against a local repository.
set -euo pipefail

publish=$(cd "$(dirname "$0")/../scripts" && pwd)/aur-publish.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# Ignore the caller's Git configuration, such as commit signing.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
git init -q --bare -b master "$tmp/aur.git"
failed=0

# check NAME VERSION EXTRA WANT_STATUS WANT_VERSION WANT_COMMITS
check() {
  local status=0 got want="$4 $5 $5 $6"
  rm -rf "$tmp/package"
  mkdir "$tmp/package"
  printf 'pkgver=%s\npkgrel=1\n%s\n' "$2" "$3" > "$tmp/package/PKGBUILD"
  printf 'pkgbase = x\n\tpkgver = %s\n\tpkgrel = 1\n' "$2" > "$tmp/package/.SRCINFO"
  echo "post_install() { :; }" > "$tmp/package/x.install"
  bash "$publish" "$tmp/package" "$tmp/aur.git" > "$tmp/log" 2>&1 || status=$?
  got="$status $(git -C "$tmp/aur.git" show master:PKGBUILD | sed -n 's/^pkg\(ver\|rel\)=//p' | paste -sd-)"
  got+=" $(git -C "$tmp/aur.git" show master:.SRCINFO | sed -n 's/^\tpkg\(ver\|rel\) = //p' | paste -sd-)"
  got+=" $(git -C "$tmp/aur.git" rev-list --count master)"
  if [ "$got" = "$want" ]; then
    echo "  PASS: $1"
  else
    printf '  FAIL: %s\n    got  %s\n    want %s\n' "$1" "$got" "$want"
    cat "$tmp/log"
    failed=1
  fi
}

check "first version" 0.9.0 a 0 0.9.0-1 1
check "repeated run changes nothing" 0.9.0 a 0 0.9.0-1 1
check "packaging change raises pkgrel" 0.9.0 b 0 0.9.0-2 2
check "repeated run keeps the raised pkgrel" 0.9.0 b 0 0.9.0-2 2
check "new version resets pkgrel" 0.10.0 b 0 0.10.0-1 3
check "older version is refused" 0.9.0 b 1 0.10.0-1 3
exit "$failed"
