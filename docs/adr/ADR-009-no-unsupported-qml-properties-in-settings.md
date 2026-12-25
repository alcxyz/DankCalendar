# ADR-009: No unsupported QML properties in settings components

**Status:** Accepted
**Date:** 2026-04-28, updated 2026-12-25
**History:** [replaced text](archive/ADR-009-no-unsupported-qml-properties-in-settings-history.md)
**Applies to:** `CalendarSettings.qml`

## Context

The DMS plugin settings panel silently failed to render for DankCalendar. Clicking the expand arrow in Settings > Plugins showed nothing.

Root cause: `CalendarSettings.qml` set `password: true` on a `StringSetting` component. DMS's `StringSetting` (in `qs.Modules.Plugins`) does not declare a `password` property. In QML, setting an undeclared property on a loaded component causes a load-time error. Because DMS uses a `Loader` to dynamically instantiate the settings QML, the error is swallowed silently and the entire settings panel fails to render.

This was discovered by comparing DankCalculator (which has working settings) with DankCalendar and tracing through the DMS `PluginListItem.qml` Loader mechanism.

## Decision

Never use properties on DMS-provided setting components (`StringSetting`, `SliderSetting`, `ToggleSetting`, `SelectionSetting`) that are not declared in the upstream component definitions. If a feature is needed, request it upstream rather than assuming the property exists.

A value that must not be saved as a setting, such as the CalDAV password, does not use a setting component. The settings page builds its own field for it from the DMS text field, which can mask its input.

## Alternatives Considered

- **Wrap StringSetting with a custom component that adds password masking**: Rejected because DMS setting components use internal `findSettings()` parent traversal, and wrapping them would break that mechanism.
- **Fork the DMS StringSetting locally**: Rejected as too fragile; would break on DMS updates.

## Consequences

- The password field is masked and needs nothing from `StringSetting`. Its **Connect** button stores the password in the system keyring.
- `test.sh` rejects a `password` property and a `caldavPassword` setting in `CalendarSettings.qml`.
- Any future settings additions must be tested against the actual DMS component API before release.
