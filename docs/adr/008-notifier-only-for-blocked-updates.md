# 008: Show Windows notifications only for blocked plugin updates

Status: Accepted.

The Windows cashier popup is reserved for the actionable case where a plugin update was selected by the backend but replacement failed because `iikoFront.exe` keeps plugin files locked. In that case the agent asks the cashier to restart iikoFront so the update can be applied.

The agent does not show popups for missing or unreadable `Tapper.json`, plugin inspection failures, disabled plugin logging, critical log entries, failed HTTP requests, or other telemetry statuses. Those conditions remain available in the agent log and status telemetry without interrupting cashier work.

The notification is emitted only by `services/plugin_updater/updater.go` on the `blocked_by_cashier` path. Duplicate messages have a 30-minute minimum cooldown in the Windows notifier. The updater passes the same 30-minute cooldown explicitly.
