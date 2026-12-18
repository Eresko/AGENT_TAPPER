//go:build !windows

package plugin_logs

import (
	"fmt"

	"tapper-agent/services/config"
)

func Discover(logsConfig config.PluginLogsConfig) Status {
	name := logsConfig.ProcessName
	if name == "" {
		name = "iikoFront.exe"
	}
	return Status{
		ProcessName: name,
		Error:       fmt.Sprintf("plugin log discovery is unavailable on non-Windows platforms (requested %s)", name),
	}
}
