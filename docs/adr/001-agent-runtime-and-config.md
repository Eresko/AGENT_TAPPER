# ADR 001: Runtime, service hosting, and configuration location

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The Tapper agent must run on Windows 7 / Windows Server 2008 R2 and later as a background Windows service. A service can be started with `System32` as its current working directory, so relative paths are not reliable. The reference agent is built with Go 1.20 and is installed as an NSSM-managed service.

## Decision

1. Build the agent with Go 1.20 for compatibility with the supported legacy Windows systems.
2. Run the executable as a Windows service managed by `nssm.exe`.
3. Resolve the executable directory from `os.Executable()` and use it as the anchor for the agent `config.json` and the agent log file configured by `agent.log_file`.
4. Do not use the process current working directory to locate agent-owned files.
5. Keep configuration in JSON and load it into typed agent settings, while allowing the plugin configuration to remain an extensible JSON object.

## Consequences

### Positive

- Service startup from `System32` does not change the location of configuration or logs.
- The deployment directory is self-contained and predictable.
- Go 1.20 keeps the target compatible with the legacy Windows baseline and the existing build pipeline.

### Negative / limitations

- The executable directory must be writable by the service account for file logging.
- Moving the executable without moving `config.json` changes the effective configuration location.
- Go 1.20 limits the standard-library APIs that can be used by the implementation.
