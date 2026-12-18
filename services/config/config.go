package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const (
	DefaultPluginDir64     = `C:\Program Files\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`
	DefaultPluginDir32     = `C:\Program Files (x86)\iiko\iikoRMS\Front.Net\Plugins\Resto.Front.Api.Tapper`
	DefaultPluginDLL       = "Resto.Front.Api.Tapper.dll"
	DefaultPluginJSON      = "Tapper.json"
	DefaultPluginLogPrefix = "plugin-Resto.Front.Api.Tapper"
	DefaultUpdateURL       = "https://tapper-dev.ru"
)

type Config struct {
	Agent      AgentConfig
	Plugin     PluginConfig
	PluginData TapperPluginConfig
	PluginLogs PluginLogsConfig
	Notifier   NotifierConfig
	Updater    UpdaterConfig
}

type AgentConfig struct {
	LogFile             string
	PollIntervalSeconds int
}

type PluginConfig struct {
	Directory        string
	DLLName          string
	PluginConfigName string
}

type PluginLogsConfig struct {
	DirectoryPattern string
	FilePrefix       string
	ProcessName      string
	ReadFromEnd      bool
	MaxFileSizeMB    int
}

type NotifierConfig struct {
	Enabled bool
}

type UpdaterConfig struct {
	Enabled              bool
	CheckIntervalSeconds int
	BackupDirectory      string
	PreservePluginConfig bool
}

func DefaultUpdaterConfig() UpdaterConfig {
	return UpdaterConfig{Enabled: false, CheckIntervalSeconds: 3600, BackupDirectory: "backups", PreservePluginConfig: true}
}

func ExecutableDirectory() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Dir(executable), nil
}

func DiscoverPluginDirectory() (string, error) {
	if override := os.Getenv("TAPPER_PLUGIN_DIR"); override != "" {
		if _, err := os.Stat(override); err != nil {
			return "", fmt.Errorf("TAPPER_PLUGIN_DIR %q: %w", override, err)
		}
		return filepath.Clean(override), nil
	}
	for _, candidate := range []string{DefaultPluginDir64, DefaultPluginDir32} {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("Tapper plugin directory not found; checked %q and %q", DefaultPluginDir64, DefaultPluginDir32)
}

func Load() (*Config, error) {
	exeDir, err := ExecutableDirectory()
	if err != nil {
		return nil, err
	}
	pluginDir, err := DiscoverPluginDirectory()
	if err != nil {
		return nil, err
	}
	result := &Config{
		Agent:      AgentConfig{LogFile: "agent_tapper.log", PollIntervalSeconds: 60},
		Plugin:     PluginConfig{Directory: pluginDir, DLLName: DefaultPluginDLL, PluginConfigName: DefaultPluginJSON},
		PluginLogs: PluginLogsConfig{DirectoryPattern: `C:\Users\*\AppData\Roaming\iiko\CashServer\Logs`, FilePrefix: DefaultPluginLogPrefix, ProcessName: "iikoFront.exe", ReadFromEnd: true, MaxFileSizeMB: 50},
		Notifier:   NotifierConfig{Enabled: true},
		Updater:    DefaultUpdaterConfig(),
	}
	path := filepath.Join(pluginDir, result.Plugin.PluginConfigName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read plugin config %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &result.PluginData); err != nil {
		return nil, fmt.Errorf("parse plugin config %q: %w", path, err)
	}
	if result.PluginData.UpdateURL == "" {
		result.PluginData.UpdateURL = DefaultUpdateURL
	}
	if enabled, parseErr := strconv.ParseBool(os.Getenv("TAPPER_UPDATER_ENABLED")); parseErr == nil {
		result.Updater.Enabled = enabled
	}
	if interval, parseErr := strconv.Atoi(os.Getenv("TAPPER_UPDATE_INTERVAL_SECONDS")); parseErr == nil && interval > 0 {
		result.Updater.CheckIntervalSeconds = interval
	}
	if result.Updater.BackupDirectory == "" {
		result.Updater.BackupDirectory = filepath.Join(exeDir, "backups")
	} else if !filepath.IsAbs(result.Updater.BackupDirectory) {
		result.Updater.BackupDirectory = filepath.Join(exeDir, result.Updater.BackupDirectory)
	}
	return result, nil
}

func (c *Config) PluginDLLPath() (string, error) {
	if c == nil || c.Plugin.Directory == "" {
		return "", fmt.Errorf("plugin directory is empty")
	}
	return filepath.Join(c.Plugin.Directory, c.Plugin.DLLName), nil
}

func (c *Config) PluginConfigPath() (string, error) {
	if c == nil || c.Plugin.Directory == "" {
		return "", fmt.Errorf("plugin directory is empty")
	}
	return filepath.Join(c.Plugin.Directory, c.Plugin.PluginConfigName), nil
}

func (c *Config) ReloadPluginConfig() error {
	path, err := c.PluginConfigPath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read plugin config %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &c.PluginData); err != nil {
		return fmt.Errorf("parse plugin config %q: %w", path, err)
	}
	if c.PluginData.UpdateURL == "" {
		c.PluginData.UpdateURL = DefaultUpdateURL
	}
	return nil
}

func (c *Config) PluginConfigPathForLog() string {
	path, _ := c.PluginConfigPath()
	return path
}
