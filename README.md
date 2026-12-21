# Tapper Agent

Zero-config Windows service for the iiko `Resto.Front.Api.Tapper` plugin.

The agent does **not** use an agent-owned `config.json`, HostPulse token, `X-Agent-Token`, `X-Agent-Type`, or `hostpulse.link`. The installed plugin's `Tapper.json` is the single source of terminal settings.

## Runtime behavior

At startup and before each inspection cycle the agent discovers the plugin directory in this order:

1. `TAPPER_PLUGIN_DIR` environment variable;
2. `C:\Program Files\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`;
3. `C:\Program Files (x86)\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`.

It reads:

```text
<Tapper plugin directory>\Tapper.json
```

The plugin configuration supplies:

- `ServiceId` — terminal identifier in every backend URL;
- `UpdateUrl` — backend base URL, defaulting to `https://tapper-dev.ru` when empty;
- `Logging` — plugin logging status;
- all other plugin settings and unknown fields.

Agent-only defaults are compiled into the binary:

```text
agent log:              agent_tapper.log beside tapper-agent.exe
inspection interval:   60 seconds
update interval:       3600 seconds
backup directory:      backups beside tapper-agent.exe
plugin log prefix:     plugin-Resto.Front.Api.Tapper
iikoFront process:     iikoFront.exe
```

`IIKOServerAPIPass` and `CashierPin` are masked as `***` before logging or sending telemetry.

## Backend requests

Version check:

```text
GET {UpdateUrl}/api/iiko/get-version/{ServiceId}
```

Status and log telemetry:

```text
POST {UpdateUrl}/api/iiko-agent/agent-status/{ServiceId}
Content-Type: application/json
```

No authentication headers are sent. The terminal is identified exclusively by `ServiceId` in the URL path.

The update metadata response is:

```json
{
  "current_version": "1.0.1.1",
  "url": "https://tapper-dev.ru/api/distribution/Resto.Front.Api.Tapper_1_0_1_1.rar",
  "crc": 348820633,
  "md5": "fe2e90d5fa32d89106f77f2deb2c51f8"
}
```

Status payload contains the DLL version, masked `Tapper.json`, `ServiceId`, `UpdateUrl`, `Logging`, cashier process/user state, selected log metadata, error classification, and log tail when errors are found or requested by the backend.

## Update mechanism

Plugin updates are enabled by default. Set `TAPPER_UPDATER_ENABLED=false` or `0` in the service environment to disable them. The optional `TAPPER_UPDATE_INTERVAL_SECONDS` overrides the 3600-second default. When enabled, it:

1. installs the service-specific `recommended_version` (legacy metadata: `current_version`) whenever it differs from the installed version, including downgrades; `force_update` requests reinstallation even without a version change;
2. downloads the `.rar` to a temporary file;
3. calculates and validates MD5 and optional IEEE CRC32;
4. extracts with `github.com/nwaples/rardecode` v1.1.3 (RAR4/RAR5 support);
5. falls back to a trusted `unrar.exe` or `7z.exe` next to the agent if needed;
6. finds `Resto.Front.Api.Tapper.dll` even inside a wrapper directory;
7. creates a timestamped backup;
8. preserves `Tapper.json`;
9. replaces plugin files without killing `iikoFront.exe`;
10. rolls back and reports `blocked_by_cashier` if the DLL is locked;
11. verifies the installed PE version after replacement.

A locked update displays:

```text
Доступно обновление плагина Tapper. Перезапустите iikoFront для применения.
```

## Build

```bash
go mod tidy
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -ldflags="-s -w" -o tapper-agent.exe .
```

The Windows build uses Go 1.20, `GOOS=windows`, `GOARCH=amd64`, and the console subsystem so NSSM can capture stdout/stderr.

## Installation

Run the installer with network access. You may place `nssm.exe` alongside it:

```text
nssm.exe
install.ps1
```

Run PowerShell as Administrator:

```powershell
Set-ExecutionPolicy Bypass -Scope Process -Force
.\install.ps1
```

Run `install.ps1` again to update the agent; there is no need to delete the installed EXE. The installer stops `TapperAgent` before replacing the binary. It always downloads the agent from the latest GitHub release (or `-AgentBinaryUrl`), even if an EXE is present beside the script.

The installer uses TLS 1.2, installs to:

```text
C:\Program Files\TapperAgent
```

and registers the auto-start service:

```text
TapperAgent
```

There is no `config.json` to create or preserve. To use a non-standard plugin location, set the service environment variable before starting it. The same mechanism can disable updates:

```powershell
[Environment]::SetEnvironmentVariable("TAPPER_PLUGIN_DIR", "D:\\iiko\\Tapper", "Machine")
[Environment]::SetEnvironmentVariable("TAPPER_UPDATER_ENABLED", "false", "Machine")
Restart-Service TapperAgent
```

To register without starting:

```powershell
.\install.ps1 -SkipStart
```

Override the agent download URL:

```powershell
.\install.ps1 -AgentBinaryUrl "https://example.invalid/tapper-agent.exe"
```

## Project structure

```text
main.go
services/config/          zero-config discovery and Tapper.json parsing
services/plugin_version/  PE FileVersion/ProductVersion via version.dll
services/plugin_logs/     iikoFront owner and shared log-tail discovery
services/api_client/      ServiceId URL API requests
services/plugin_updater/  RAR download, checksum, staging, backup, rollback
services/notifier/        active-session WTSSendMessageW notifications
docs/adr/                 architecture decisions
```

## ADRs

- `001-agent-runtime-and-config.md`
- `002-iiko-plugin-inspection-and-update-strategy.md`
- `003-dynamic-cashier-log-discovery.md`
- `004-tapper-config-schema-and-telemetry-api.md`
- `005-plugin-updater-rar-extraction-and-deployment.md`
- `006-zero-config-from-plugin-and-service-id-auth.md`
- `007-server-driven-version-and-downgrade-support.md`
- `008-notifier-only-for-blocked-updates.md`
