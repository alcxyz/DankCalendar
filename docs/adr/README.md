# Architecture Decision Records

| ADR | Title | Area |
|---|---|---|
| [ADR-001](ADR-001-single-go-binary.md) | Single Go binary replaces Go+Python stack | architecture |
| [ADR-002](ADR-002-stdlib-only.md) | Stdlib-only Go, no external dependencies | dependencies |
| [ADR-003](ADR-003-keyring-only-credentials.md) | Keyring-only credentials via secret-tool | security |
| [ADR-004](ADR-004-security-defaults.md) | Security by default | security |
| [ADR-005](ADR-005-json-ipc.md) | JSON-over-stdout IPC with QML | integration |
| [ADR-006](ADR-006-branch-protection.md) | Protected main branch with dev workflow | process |
| [ADR-007](ADR-007-standalone-dms-plugin.md) | DankCalendar bundles its own DMS plugin layer | architecture |
| [ADR-008](ADR-008-timezone-normalization-and-recurrence-expansion.md) | Timezone normalization and server-side recurrence expansion | data |
| [ADR-009](ADR-009-no-unsupported-qml-properties-in-settings.md) | No unsupported QML properties in settings components | integration |
| [ADR-010](ADR-010-provider-auth-and-google-calendar-discovery.md) | Provider auth and Google Calendar discovery | architecture |

- [ADR-011](ADR-011-packaged-build-identity.md): Package a matching development identity for plugin and helper.
- [ADR-012](ADR-012-aur-package.md): Publish an AUR package from the released source.
