# 007: Server-driven plugin version and downgrade support

Status: Accepted. Supersedes the newer-only update policy.

A faulty rollout may require restoring an older plugin without visiting each terminal. The backend selects the archive and recommended version for each ServiceId; the agent does not choose the highest version.

At each scheduled check, compare the target version string to the DLL product version (file version if unavailable). Install on any difference. Prefer `recommended_version` in archive metadata; older backends expose their selection as `current_version`. An explicit status recommendation must agree with the archive metadata. Skip an empty or unchanged target unless `force_update` requests reinstall. A forced install still requires an archive URL and a readable installed DLL. Verify the resulting version whenever a target is known.

The same checksum checks, backups, config preservation and locked-DLL handling apply in both directions. A bad recommendation can affect every assigned terminal, so operators can opt out with `TAPPER_UPDATER_ENABLED=false` or `0`. The updater is enabled when unset. Reinstalling the agent itself is separate: the installer always fetches the agent release binary.
