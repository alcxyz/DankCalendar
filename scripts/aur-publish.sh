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

# field NAME PATTERN DIRECTORY prints a .SRCINFO value. The one on the AUR is
# external input, so anything unexpected stops the script.
field() {
  local value
  value=$(sed -n "s/^\t$1 = //p" "$3/.SRCINFO")
  if ! [[ $value =~ ^$2$ ]]; then
    echo "unexpected $1 in .SRCINFO" >&2
    return 1
  fi
  echo "$value"
}
set_pkgrel() {
  sed -i "s/^pkgrel=.*/pkgrel=$1/" "$checkout/PKGBUILD"
  sed -i "s/^\tpkgrel = .*/\tpkgrel = $1/" "$checkout/.SRCINFO"
}

git clone --quiet "$repository" "$checkout"
version=$(field pkgver '[0-9]+\.[0-9]+\.[0-9]+' "$package")
published='' pkgrel=1
if [ -f "$checkout/.SRCINFO" ]; then
  published=$(field pkgver '[0-9]+\.[0-9]+\.[0-9]+' "$checkout")
  if [ "$(printf '%s\n' "$version" "$published" | sort -V | tail -n 1)" != "$version" ]; then
    echo "The AUR already has the newer version $published; not publishing $version."
    exit
  fi
  if [ "$version" = "$published" ]; then
    pkgrel=$(field pkgrel '[1-9][0-9]{0,5}' "$checkout")
  fi
fi

find "$checkout" -mindepth 1 -maxdepth 1 ! -name .git -delete
cp -r "$package/." "$checkout/"
set_pkgrel "$pkgrel"
cd "$checkout"
git add --all
if git diff --cached --quiet; then
  echo "The AUR already has $version-$pkgrel."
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
