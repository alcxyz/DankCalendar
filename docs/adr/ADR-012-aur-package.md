# ADR-012: Publish an AUR package from the released source

**Status:** Accepted
**Date:** 2026-12-27
**Applies to:** `aur/`, `scripts/aur-package.sh`, `scripts/aur-publish.sh`, `.github/workflows/aur.yml`

## Context

Dux Shell is in the official Arch Linux repositories, but without Nix this
plugin had to be built by hand: it needs its Go helper, and the releases carry no
binaries. The release workflow, `ci.yml`, is an identical copy in every plugin
repository, also in those that have no helper to package.

## Decision

- Publish `dux-shell-plugin-dankcalendar`, with the helper in `/usr/bin` and the
  plugin in `/etc/xdg/quickshell/dms-plugins`, where Dux Shell loads system
  plugins from.
- Build it from the source of the release tag, with the same
  `scripts/package.py --release` as other installs.
- Use a separate workflow that runs after `ci.yml` passes on `main`, and leave
  `ci.yml` as it is. It builds the package in an Arch container before it
  publishes. Only the publishing job gets the AUR key.
- Always publish the latest release. A run without changes does nothing, a
  packaging change raises `pkgrel`, and an older version is not published. A run
  publishes nothing if `main` has newer packaging files than its own commit.
  Automatic runs require that their commit passed CI. A manual run does not.
- Keep the workflow, `scripts/aur-*.sh` and `tests/test_aur_publish.sh` identical
  to the [shared copies](https://github.com/alcxyz/dms-plugins/tree/main/templates/aur).
  Only the files in `aur/` are specific to this plugin.

## Alternatives considered

- **A `-bin` package:** needs release binaries, which the shared release
  workflow does not build.
- **Publishing from `ci.yml`:** adds a container build and the AUR key to the
  workflow of every plugin, also those without a package.

## Consequences

- The package is published after the GitHub release. If that fails, the release
  is complete and the AUR stays at the previous version until the workflow is
  rerun.
- Users compile the helper, which needs Go only while building.
