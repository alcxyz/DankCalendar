# Contributing to DankCalendar

## Development setup

Prerequisites: [Dux Shell (DMS)](https://github.com/duxlabs-dev/dux-shell) >= 2.0.0, Go 1.26.1 or newer, `secret-tool` (libsecret), `notify-send` (libnotify)

```bash
git clone https://github.com/alcxyz/DankCalendar.git
cd DankCalendar
```

Build the binary:

```bash
go build -o dankcalendar ./cmd/dankcalendar
```

For development, symlink the plugin into the DMS plugins directory:

```bash
mkdir -p ~/.config/dms/plugins
ln -s "$(pwd)" ~/.config/dms/plugins/DankCalendar
cp dankcalendar ~/.local/bin/
```

Reload after changes:

```bash
dms ipc call plugins reload dankCalendar
```

## Project structure

- `plugin.json` -- plugin manifest (id, type, permissions)
- `CalendarWidget.qml` -- main widget component
- `CalendarSettings.qml` -- settings UI
- `cmd/dankcalendar/` -- CLI entry points (one file per subcommand)
- `internal/` -- Go packages (caldav, ical, keyring, config, output)

## Design boundaries

- **Single binary:** no Python, no submodules.
- **Stdlib-only:** no external Go dependencies.
- **Keyring-only:** passwords stored via `secret-tool`, never in config files.
- **Security by default:** HTTPS-only, ICS escaping, path traversal protection,
  `0600` config.
- **JSON output:** one JSON object per command on stdout, errors on stderr.
- **Timezone-aware:** events from all calendars are normalised to the
  configured timezone for correct cross-calendar sorting.
- **Recurring events:** server-side expansion via CalDAV `<expand>` with a
  client-side RRULE fallback for subscribed calendars.

See [docs/adr/](docs/adr/) for the architectural decision records.

## Making changes

1. Fork the repo and create a branch from `dev`
2. Make your changes
3. Run tests: `go test ./...`
4. Test by reloading the plugin in DMS
5. Open a pull request against `dev`

## Commit messages

Use conventional-ish prefixes to keep history scannable:

- `feat:` new feature
- `fix:` bug fix
- `docs:` documentation only
- `chore:` maintenance, CI, dependencies
- `refactor:` code changes that don't add features or fix bugs

## Releasing

Releases are automated via GitHub Actions. The `version` field in `plugin.json` is the source of truth for release tags.

Normal development and contributor PRs target `dev` and do not require a version bump. The `main` branch is protected and is used for releases.

To cut a release:

1. Make sure `dev` contains the changes to release.
2. Create a release branch from `dev`, for example `release/v0.2.3`.
3. Bump the `version` field in `plugin.json` on the release branch unless the release is documentation-only.
4. Open a pull request from the release branch to `main`.
5. Merge with a merge commit, not a squash, after review and checks pass. CI creates the git tag and GitHub release from `plugin.json.version`.
6. Merge `main` back into `dev` after the release so `dev` receives the released metadata; this merges cleanly because `main` keeps the release branch history.

### AUR package

After CI passes on `main`, the AUR workflow builds [`aur/PKGBUILD`](aur/PKGBUILD)
from the latest release and pushes it to the
[AUR](https://aur.archlinux.org/packages/dux-shell-plugin-dankcalendar). A
failed run can be rerun, also with **Run workflow** on `main`. A
packaging change reaches the AUR when it is promoted to `main`; it needs no new
plugin version, because the workflow raises `pkgrel`.

### Version numbering

Follow [semver](https://semver.org/):

- **Patch** (`v0.1.x`): bug fixes, minor tweaks
- **Minor** (`v0.x.0`): new features, non-breaking changes
- **Major** (`vx.0.0`): breaking changes

## License

By contributing, you agree that your contributions will be licensed under the MIT License.
