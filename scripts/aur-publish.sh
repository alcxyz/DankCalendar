#!/usr/bin/env bash
# Push the files that aur-package.sh wrote to the AUR package repository.
# usage: aur-publish.sh PACKAGE_DIRECTORY REPOSITORY
# Can be repeated: it pushes only changes, and raises pkgrel when the packaging
# of an already published version changed.
set -euo pipefail

package=$(cd "$1" && pwd)
repository=$2
checkout=$(mktemp -d)
trap 'rm -rf "$checkout"' EXIT

field() { sed -n "s/^$1=//p" "$2"; }
set_pkgrel() {
  sed -i "s/^pkgrel=.*/pkgrel=$1/" "$checkout/PKGBUILD"
  sed -i "s/^\tpkgrel = .*/\tpkgrel = $1/" "$checkout/.SRCINFO"
}

git clone --quiet "$repository" "$checkout"
version=$(field pkgver "$package/PKGBUILD")
published='' pkgrel=1
if [ -f "$checkout/PKGBUILD" ]; then
  published=$(field pkgver "$checkout/PKGBUILD")
  if [ "$(printf '%s\n' "$version" "$published" | sort -V | tail -n 1)" != "$version" ]; then
    echo "AUR already has the newer version $published; not publishing $version." >&2
    exit 1
  fi
  if [ "$version" = "$published" ]; then
    pkgrel=$(field pkgrel "$checkout/PKGBUILD")
  fi
fi

cp "$package/PKGBUILD" "$package/.SRCINFO" "$package"/*.install "$checkout/"
set_pkgrel "$pkgrel"
cd "$checkout"
git add --all
if git diff --cached --quiet; then
  echo "AUR already has $version-$pkgrel."
  exit
fi
if [ "$version" = "$published" ]; then
  pkgrel=$((pkgrel + 1))
  set_pkgrel "$pkgrel"
  git add --all
fi
git -c user.name='github-actions[bot]' \
  -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
  commit --quiet -m "Update to $version-$pkgrel"
git push --quiet origin HEAD:master
echo "Published $version-$pkgrel."
