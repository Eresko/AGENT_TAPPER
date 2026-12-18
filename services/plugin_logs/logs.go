package plugin_logs

import "time"

type Status struct {
	ProcessName       string
	ProcessRunning    bool
	User              string
	LogPath           string
	LogModTime        time.Time
	FoundLogToday     bool
	HasCriticalErrors bool
	TailLines         []string
	Error             string
}
