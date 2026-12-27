#!/usr/bin/env bash
# Write the AUR package files for a published release to a new directory.
# usage: aur-package.sh VERSION COMMIT OUTPUT
# Needs makepkg, so run it on Arch Linux as a normal user.
set -euo pipefail

version=$1 commit=$2 output=$3
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "invalid version: $version" >&2; exit 2; }
[[ $commit =~ ^[0-9a-f]{40}$ ]] || { echo "invalid commit: $commit" >&2; exit 2; }

source=$(cd "$(dirname "$0")/../aur" && pwd)
mkdir "$output"
cp "$source"/*.install "$output/"
sed "s/@VERSION@/$version/; s/@COMMIT@/$commit/" "$source/PKGBUILD" > "$output/PKGBUILD"
cd "$output"
makepkg --printsrcinfo > .SRCINFO
