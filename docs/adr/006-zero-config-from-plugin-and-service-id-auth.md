# ADR 006: Zero-configuration runtime from Tapper.json and ServiceId authentication

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The agent does not need an independent configuration file or backend token. The plugin already contains the terminal-specific settings required by the agent. Maintaining a second `config.json` creates duplication, risks stale values, and complicates deployment.

The plugin configuration contains `ServiceId`, `UpdateUrl`, and `Logging`. The update backend identifies the terminal by `ServiceId` in the URL path. The agent must not send `X-Agent-Token`, `X-Agent-Type`, or requests to `backend endpoint`.

## Decision

1. Remove the agent-owned `config.json` completely.
2. Discover the plugin directory automatically in this order:
   - `TAPPER_PLUGIN_DIR` environment override;
   - `C:\Program Files\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`;
   - `C:\Program Files (x86)\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`.
3. Read `Tapper.json` directly from the discovered plugin directory on startup and reload it before each inspection cycle.
4. Take all terminal-specific values from `Tapper.json`:
   - `ServiceId` identifies the terminal;
   - `UpdateUrl` selects the backend, defaulting to `https://tapper-dev.ru` when empty;
   - `Logging` controls the plugin logging status.
5. Keep only operational agent defaults in code:
   - `agent_tapper.log` beside the executable;
   - inspection interval of 60 seconds;
   - update interval of 3600 seconds;
   - `backups` beside the executable;
   - log prefix `plugin-Resto.Front.Api.Tapper`.
6. Send update metadata requests to:

   `GET {UpdateUrl}/api/iiko/get-version/{ServiceId}`

7. Send status and log telemetry to:

   `POST {UpdateUrl}/api/iiko-agent/agent-status/{ServiceId}`

   with only `Content-Type: application/json`. No token or agent-type headers are used.
8. Preserve the staged updater, MD5/CRC32 checks, RAR extraction, backup, rollback, and cashier-lock handling from ADR-005.

## Consequences

### Positive

- Deployment has no agent-specific secrets or configuration file.
- The plugin remains the single source of truth for terminal identity and backend URL.
- A copied agent automatically follows the installed plugin's `ServiceId` and `UpdateUrl`.
- Requests cannot accidentally identify a different terminal through a stale token/config file.

### Negative / limitations

- The agent cannot start until the plugin directory and valid `Tapper.json` are available.
- A malformed or missing `Tapper.json` prevents normal inspection until corrected.
- Changing `UpdateUrl` in the plugin changes both update and telemetry destinations.
- Historical ADRs describe earlier design stages; this ADR supersedes their agent-config and Tapper backend-token assumptions.
