# ADR 002: iiko Tapper plugin inspection and update strategy

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The agent inspects `Resto.Front.Api.Tapper.dll`, the adjacent `Tapper.json`, and plugin logs on Windows machines where the agent itself runs as `SYSTEM`. The cashier process `iikoFront.exe` normally runs under an interactive user profile. The plugin version must come from Windows PE version resources, not from the filename or directory name.

## Decision

1. Read `FileVersion` and `ProductVersion` from the DLL with the native Windows `version.dll` APIs: `GetFileVersionInfoSizeW`, `GetFileVersionInfoW`, and `VerQueryValueW`.
2. Use the configured plugin directory and DLL/config filenames. The default DLL is `Resto.Front.Api.Tapper.dll`; the adjacent plugin configuration is `Tapper.json`.
3. Parse `Tapper.json` into an extensible `map[string]interface{}` so missing files, temporary read failures, malformed JSON, and future fields do not crash the agent.
4. Locate cashier logs dynamically in a later stage. First prefer the owner/profile associated with `iikoFront.exe`; if that cannot be resolved, search `C:\Users\*\AppData\Roaming\iiko\CashServer\Logs\` for the newest matching plugin log.
5. Treat locked files as normal on Windows. Read logs using sharing-compatible access where possible, retry transient failures, and never replace or delete a plugin file while it is in use. An update must use a staged temporary file, preserve `Tapper.json`, and replace the DLL only after the running process/service state permits it.

## Consequences

### Positive

- Version reporting reflects metadata embedded in the actual PE file.
- The service can inspect a user-scoped cashier installation while running as `SYSTEM`.
- Plugin configuration remains forward-compatible with fields unknown to the agent.
- File locks are handled as an operational condition rather than a fatal assumption.

### Negative / limitations

- Version extraction is Windows-specific and has a non-Windows build stub.
- Access to another user's profile and process ownership may require elevated service privileges.
- A safe updater needs retries, staging, backup, and process/service coordination; it is intentionally deferred to a later stage.
