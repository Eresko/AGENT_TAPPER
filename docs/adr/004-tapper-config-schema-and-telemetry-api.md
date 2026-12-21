# ADR 004: Tapper configuration schema, telemetry, and cashier notifications

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

`Tapper.json` contains both operational settings and sensitive credentials used by the iiko plugin. The agent must report plugin state to Tapper backend, but it must never expose the iiko API password or cashier PIN in logs or telemetry. The service also runs in Session 0, while the cashier uses an interactive Windows session.

The known plugin fields are:

- `Port`
- `Logging`
- `UpdateUrl`
- `ServiceId`
- `IIKOServerAPILogin`
- `IIKOServerAPIPass`
- `IIKOServerAPIServer`
- `PayFormName`
- `PrintCheck`
- `CashierPin`
- `UseOnOrderChanged`
- `errorCode`
- `errorMessage`

The plugin may add fields in future releases, so unknown properties must survive parsing.

## Decision

1. Parse the known `Tapper.json` fields into `TapperPluginConfig` and retain the complete decoded object in `Raw`.
2. Before logging or sending telemetry, use `Masked()` and replace both `IIKOServerAPIPass` and `CashierPin` with `***`. The masking applies to typed fields and the corresponding entries in `Raw`.
3. Send a JSON POST to `/api/v1/tapper/status/` by default. The path is configurable through `api.status_path`.
4. Use the existing backend request convention:
   - `Content-Type: application/json`;
   - `X-Agent-Type: agent_tapper`;
   - `X-Agent-Token: <token>`;
   - request timeout from `api.request_timeout_seconds`.
5. The telemetry payload contains DLL `FileVersion`/`ProductVersion`, the masked plugin configuration, `ServiceId`, cashier process/user state, selected log metadata, and the tail only when errors exist or the backend requests logs.
6. Parse response commands `send_logs_now`, `update_required`, `target_version`, and `download_url`. The agent records these commands but does not download or replace plugin files in this stage.
7. To notify an interactive cashier from Session 0, enumerate active terminal sessions with `WTSEnumerateSessionsW` and call `WTSSendMessageW` from `wtsapi32.dll` with `bWait = false`. Suppress identical messages during a 15-minute cooldown.

## Consequences

### Positive

- Credentials and PINs are not exposed through agent logs or backend telemetry.
- Unknown plugin fields remain available for diagnostics and future behavior.
- The backend can request a log tail without making every normal status payload large.
- Session 0 services can display a non-blocking message in an active cashier session.

### Negative / limitations

- The current telemetry endpoint and response command schema must remain compatible with the backend.
- `WTSSendMessageW` availability and permission depend on the Windows terminal-services environment.
- The updater is intentionally deferred; `update_required` is only reported to the caller in this stage.
