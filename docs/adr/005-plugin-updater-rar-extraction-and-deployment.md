# ADR 005: Plugin updater, RAR extraction, and safe deployment

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The Tapper update service exposes the following contract:

`GET {base_url}/api/iiko/get-version/{service_id}`

The response is JSON containing `current_version`, `url`, `crc`, and `md5`. The URL points directly to a `.rar` archive. The update must not interrupt a running cashier process or overwrite the plugin configuration accidentally.

## Decision

1. Resolve the update API base URL with this priority:
   - `updater.api_base_url` from agent `config.json`;
   - `Tapper.json.UpdateUrl`;
   - `https://tapper-dev.ru`.
2. Use `updater.version_path`, defaulting to `/api/iiko/get-version/{service_id}`. Replace `{service_id}` with `Tapper.json.ServiceId`.
3. Compare dotted numeric versions component by component. Update when `remote > local`; allow a HostPulse `force_update` command to override the comparison.
4. Download the archive as a stream into a temporary file while calculating MD5 and IEEE CRC32. Require an exact MD5 match when the API supplies one; use CRC32 as an additional check when available.
5. Extract RAR4/RAR5 in-process with `github.com/nwaples/rardecode` v1.1.3. If extraction fails, try a bundled `unrar.exe` or `7z.exe` next to the agent executable.
6. Locate the plugin root even when the archive contains a wrapper directory such as `Resto.Front.Api.Tapper/`. Require `Resto.Front.Api.Tapper.dll` before deployment.
7. Use a staging directory, then create a timestamped backup before changing the live plugin directory. Preserve the existing `Tapper.json` by default.
8. Copy files into the live directory without terminating `iikoFront.exe`. If Windows reports a sharing violation or access denial caused by the running cashier, restore the backup, report `blocked_by_cashier`, and notify the cashier: `Доступно обновление плагина Tapper. Перезапустите iikoFront для применения.`
9. After a successful replacement, restore the preserved `Tapper.json` and verify the installed DLL PE version. On verification failure, rollback from the backup.
10. Report `update_status` values such as `up_to_date`, `update_available`, `updated`, `blocked_by_cashier`, and `failed` through HostPulse telemetry. `force_update` is accepted from the HostPulse response but does not bypass backup, checksum, staging, or rollback safeguards.

## Consequences

### Positive

- The updater is independent of WinRAR on the cashier machine in the normal path.
- A running cashier process is not killed and cannot silently lose its configuration.
- Checksums, staging, backup, post-install version verification, and rollback limit corruption risk.
- The update API contract is separated from HostPulse telemetry.

### Negative / limitations

- A locked DLL can defer an update until the cashier restarts iikoFront.
- A local `unrar.exe` or `7z.exe` is only a fallback and must be trusted as part of the deployment.
- RAR archives with unsupported encryption/passwords cannot be extracted without a configured password, which is intentionally not added here.
