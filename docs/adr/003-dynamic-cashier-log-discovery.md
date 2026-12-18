# ADR 003: Dynamic cashier log discovery

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The agent runs as a Windows service under `SYSTEM`, while `iikoFront.exe` normally runs under the interactive cashier user. Therefore `%APPDATA%` and other profile-relative paths resolved by the agent point to the `SYSTEM` profile and do not identify the cashier logs. The plugin log files are stored below the cashier user's profile and are prefixed with `plugin-Resto.Front.Api.Tapper`.

The cashier may keep writing to the current log while the agent inspects it. A normal exclusive file open is therefore unsafe and can fail or interfere with the cashier process.

## Decision

1. Enumerate processes with native `kernel32.dll` Toolhelp APIs:
   - `CreateToolhelp32Snapshot`;
   - `Process32FirstW`;
   - `Process32NextW`.
2. Match `iikoFront.exe` case-insensitively. For the matching process, open its token with `OpenProcessToken` from `advapi32.dll`, obtain `TokenUser` with `GetTokenInformation`, and resolve the account through `LookupAccountSidW`.
3. Build the primary log directory as:

   `C:\Users\<User>\AppData\Roaming\iiko\CashServer\Logs\`

4. Select the newest file whose name starts with `plugin-Resto.Front.Api.Tapper` in the process owner's directory.
5. If `iikoFront.exe` is not running, the owner cannot be resolved, or the owner directory contains no matching file, fall back to scanning matching directories under `C:\Users\*\AppData\Roaming\iiko\CashServer\Logs\` and select the file with the newest modification time.
6. Open a log with `CreateFileW` using `FILE_SHARE_READ | FILE_SHARE_WRITE`, so the cashier can continue appending while the agent reads.
7. Read only a bounded tail of the file by seeking backwards in chunks and retaining the final N lines. The initial status uses 100 lines, configurable in the implementation constant for now.
8. Report whether the cashier process is running, which user was found, which log was selected, its modification time, whether it was modified on the current date, and whether the tail contains `Exception`, `FATAL`, or `ERROR`.

## Consequences

### Positive

- Running as `SYSTEM` no longer causes the agent to inspect the wrong profile.
- Log discovery still works when the cashier process is stopped.
- Shared-read/shared-write access avoids competing with the active cashier log writer.
- Tail reads have bounded memory use and do not load an entire historical log.

### Negative / limitations

- Process-token and cross-profile access may require service privileges and can fail on hardened systems.
- A newest-file fallback can select a stale user's log if several cashier profiles exist and no process owner is available.
- The current error classification is intentionally conservative and substring-based; richer event parsing is deferred.
