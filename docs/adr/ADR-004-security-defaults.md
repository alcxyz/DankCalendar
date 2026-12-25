# ADR-004: Security by default

**Status:** Accepted
**Date:** 2026-04-23, updated 2026-12-25
**History:** [replaced text](archive/ADR-004-security-defaults-history.md)
**Applies to:** entire project

## Context

CalDAV clients handle personal calendar data over the network and generate ICS content that is uploaded to remote servers. Several attack surfaces exist: URL manipulation, ICS injection, path traversal in filenames, and unencrypted transport.

## Decision

Apply defense-in-depth across all layers:

- **HTTPS-only**: Reject non-TLS CalDAV URLs. No `--insecure` flag.
- **ICS escaping**: All user-supplied text (summary, description, location) is escaped per RFC 5545 before embedding in ICS templates.
- **Filename validation**: Calendar and event filenames are validated against path traversal (`../`, null bytes).
- **URL construction**: Use `url.ResolveReference()` for all URL building — never string concatenation. This applies to `resolveHref` in `internal/caldav/discover.go` (fixed in v0.3.3; prior to v0.3.2 the function used string concatenation, producing malformed paths when `effectiveBase` contained a non-root path).
- **Config permissions**: Config files are created with `0600` permissions, and replaced only once the new content is completely written.
- **No shell expansion**: All subprocess calls use `exec.Command` with explicit argument lists, never shell interpolation.
- **No credential-forwarding redirects**: The CalDAV client checks every request and redirect before it sends anything (`do` and `safeRedirect` in `internal/caldav/client.go`). It refuses an address that a server returns without HTTPS, and any redirect that downgrades from HTTPS or changes host or port, so the `Authorization` header is never replayed to an attacker-controlled or cleartext endpoint.
- **Password never on argv**: `discover` accepts `--password-stdin`; the QML widget feeds the CalDAV password over stdin so it is not exposed in `/proc/<pid>/cmdline` or `ps`. The legacy `--password` flag remains for manual/CLI use.
- **Password not persisted in plugin data**: The settings page has its own masked field and passes the password to `discover` itself, so it never reaches DMS plugin settings. A `caldavPassword` left there by a version before 0.7.0 is deleted by the widget or the next **Connect**, and never used.
- **Password stored only after it worked**: `discover` and `setup` sign in and list the calendars before they change the keyring or the config file.
- **Passwords belong to one server**: A keyring entry is named after the username and the server URL the user signed in to, including its path, and each calendar in the config records that server. Connecting to another server with the same username therefore never changes what the first server is sent. Discovery signs in only at the scheme, host and port the user entered. It does not ask the host's `/.well-known/caldav`, and stops if the server refers to another one. The only exception is iCloud, which moves an account from `caldav.icloud.com` to another `icloud.com` host. Calendars connected before 0.7.2 have no recorded server and keep using the entry with only the username, which nothing writes any more. That entry can hold the wrong password if an older version failed to connect to another server with the same username. This cannot be detected. Connecting the account again stops the calendars it finds from using that entry, because they then get an entry of their own. `discover` and `setup` report how many other older calendars with that username they kept. A calendar in the same collection as a discovered one is removed instead, because the server no longer has it.
- **Conference links are HTTPS-only**: `X-GOOGLE-CONFERENCE`/`CONFERENCE` values from (potentially third-party) event data are only surfaced as clickable Meet links when they are `https://` URLs, both in the Go parser and at the `Qt.openUrlExternally` call site, preventing arbitrary URI schemes from reaching the browser/opener.

## Alternatives Considered

- **Allow HTTP with a warning**: Some self-hosted CalDAV servers use plain HTTP behind a reverse proxy. Rejected because the connection between client and proxy is still unencrypted on the local network.
- **Trust user input in ICS fields**: Simpler code but opens injection vectors in shared calendars.

## Consequences

- Users with HTTP-only CalDAV servers must set up TLS (even self-signed with a local CA).
- Slightly more code in ICS generation for proper escaping.
- Config file permissions may conflict with backup tools that don't preserve modes — documented in README.
