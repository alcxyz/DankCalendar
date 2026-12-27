# ADR-012: Publish an AUR package from the released source

**Status:** Accepted
**Date:** 2026-12-27
**Applies to:** `aur/`, `scripts/aur-package.sh`, `scripts/aur-publish.sh`, `.github/workflows/aur.yml`

## Context

Dux Shell is in the official Arch Linux repositories, but without Nix this
plugin had to be built by hand: it needs its Go helper, and the releases carry no
binaries. The release workflow, `ci.yml`, is an identical copy in every plugin
repository, so it cannot publish a package for this one alone.

## Decision

- Publish `dux-shell-plugin-dankcalendar`, with the helper in `/usr/bin` and the
  plugin in `/etc/xdg/quickshell/dms-plugins`, where Dux Shell loads system
  plugins from.
- Build it from the source of the release tag, with the same
  `scripts/package.py --release` as other installs (ADR-011).
- Use a separate workflow that runs after `ci.yml` passes on `main`, and leave
  `ci.yml` as it is. It builds the package in an Arch container before it
  publishes. Only the publishing job gets the AUR key.
- Always publish the latest release. A run without changes does nothing, a
  packaging change raises `pkgrel`, and an older version is refused. Only the
  commit that passed CI is published, and only while it is the newest on `main`.

## Alternatives considered

- **A `-bin` package:** needs release binaries, which the shared release
  workflow does not build.
- **Publishing from `ci.yml`:** changes the shared template and every plugin
  repository for one package. Reconsider it if more plugins get a package.

## Consequences

- The package is published after the GitHub release. If that fails, the release
  is complete and the AUR stays at the previous version until the workflow is
  rerun.
- Users compile the helper, which needs Go only while building.
