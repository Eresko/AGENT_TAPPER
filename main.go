package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"tapper-agent/services/api_client"
	"tapper-agent/services/config"
	"tapper-agent/services/notifier"
	"tapper-agent/services/plugin_logs"
	"tapper-agent/services/plugin_updater"
	"tapper-agent/services/plugin_version"
)

const notificationCooldown = 15 * time.Minute

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Printf("[ERROR] %v", err)
		os.Exit(1)
	}
	closeLog, err := initLogger(cfg)
	if err != nil {
		log.Printf("[ERROR] initialize logger: %v", err)
		os.Exit(1)
	}
	defer closeLog()
	log.Printf("[INFO] Tapper agent started; plugin=%s", cfg.Plugin.Directory)

	client := api_client.New(10 * time.Second)
	updaterConfig := cfg.Updater
	nextUpdateCheck := time.Time{}
	inspectAndSend(cfg, client, updaterConfig, &nextUpdateCheck)

	ticker := time.NewTicker(time.Duration(cfg.Agent.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		inspectAndSend(cfg, client, updaterConfig, &nextUpdateCheck)
	}
}

func initLogger(cfg *config.Config) (func(), error) {
	directory, err := config.ExecutableDirectory()
	if err != nil {
		return func() {}, err
	}
	path := filepath.Join(directory, cfg.Agent.LogFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return func() {}, fmt.Errorf("open log %q: %w", path, err)
	}
	log.SetOutput(io.MultiWriter(os.Stdout, file))
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	return func() { _ = file.Close() }, nil
}

func inspectAndSend(cfg *config.Config, client *api_client.Client, updaterConfig config.UpdaterConfig, nextUpdateCheck *time.Time) {
	if err := cfg.ReloadPluginConfig(); err != nil {
		log.Printf("[ERROR] reload Tapper.json: %v", err)
		notifyIfEnabled(cfg, "Tapper agent: не удалось прочитать Tapper.json")
		return
	}
	payload, logStatus, localVersion, err := inspect(cfg)
	if err != nil {
		log.Printf("[ERROR] inspection failed: %v", err)
		notifyIfEnabled(cfg, "Tapper agent: ошибка проверки плагина")
		return
	}
	if cfg.PluginData.LoggingDisabled() {
		log.Printf("[WARN] plugin logging is disabled in Tapper.json")
		notifyIfEnabled(cfg, "Tapper: логирование плагина отключено в Tapper.json")
	}
	if logStatus.HasCriticalErrors {
		notifyIfEnabled(cfg, "Tapper: в последних строках лога обнаружены критические ошибки")
	}

	response, err := client.SendStatus(context.Background(), cfg.PluginData.UpdateURL, cfg.PluginData.ServiceID, payload)
	if err != nil {
		log.Printf("[WARN] status request failed: %v", err)
	} else {
		log.Printf("[INFO] status sent; send_logs_now=%t update_required=%t force_update=%t", response.SendLogsNow, response.UpdateRequired, response.ForceUpdate)
		if response.SendLogsNow && len(payload.Cashier.TailLines) == 0 {
			payload.Cashier.TailLines = logStatus.TailLines
			_, _ = client.SendStatus(context.Background(), cfg.PluginData.UpdateURL, cfg.PluginData.ServiceID, payload)
		}
	}

	if err != nil || !updaterConfig.Enabled || time.Now().Before(*nextUpdateCheck) {
		return
	}
	*nextUpdateCheck = time.Now().Add(time.Duration(updaterConfig.CheckIntervalSeconds) * time.Second)
	info, err := client.GetTapperUpdateInfo(context.Background(), cfg.PluginData.UpdateURL, cfg.PluginData.ServiceID)
	if err != nil {
		sendUpdateTelemetry(client, cfg, payload, api_client.UpdateTelemetry{Status: "failed", Error: err.Error()})
		log.Printf("[WARN] update metadata request failed: %v", err)
		return
	}
	// Never apply an archive for a different version than the status command.
	target := response.RecommendedVersion
	if target == "" {
		target = response.TargetVersion
	}
	if target != "" && target != info.Version() {
		sendUpdateTelemetry(client, cfg, payload, api_client.UpdateTelemetry{AvailableVersion: target, Status: "failed", Error: "status target and archive metadata disagree"})
		return
	}
	managerDir, err := config.ExecutableDirectory()
	if err != nil {
		sendUpdateTelemetry(client, cfg, payload, api_client.UpdateTelemetry{AvailableVersion: info.Version(), Status: "failed", Error: err.Error()})
		return
	}
	result := plugin_updater.New(updaterConfig, cfg.Plugin, managerDir).CheckAndUpdate(context.Background(), localVersion, info, response.ForceUpdate)
	update := api_client.UpdateTelemetry{AvailableVersion: result.AvailableVersion, Status: result.Status, Error: result.Error}
	log.Printf("[INFO] updater status=%s available_version=%q changed=%t error=%q", result.Status, result.AvailableVersion, result.Changed, result.Error)
	if result.Status == "blocked_by_cashier" {
		notifyIfEnabled(cfg, "Доступно обновление плагина Tapper. Перезапустите iikoFront для применения.")
	}
	sendUpdateTelemetry(client, cfg, payload, update)
}

func sendUpdateTelemetry(client *api_client.Client, cfg *config.Config, payload api_client.StatusPayload, update api_client.UpdateTelemetry) {
	payload.Update = update
	if _, err := client.SendStatus(context.Background(), cfg.PluginData.UpdateURL, cfg.PluginData.ServiceID, payload); err != nil {
		log.Printf("[WARN] update telemetry failed: %v", err)
	}
}

func inspect(cfg *config.Config) (api_client.StatusPayload, plugin_logs.Status, plugin_version.Version, error) {
	var version plugin_version.Version
	dllPath, err := cfg.PluginDLLPath()
	if err != nil {
		return api_client.StatusPayload{}, plugin_logs.Status{}, version, err
	}
	version, versionErr := plugin_version.Read(dllPath)
	if versionErr != nil {
		log.Printf("[WARN] read plugin version from %s: %v", dllPath, versionErr)
	} else {
		log.Printf("[INFO] plugin version: FileVersion=%q ProductVersion=%q", version.FileVersion, version.ProductVersion)
	}

	logStatus := plugin_logs.Discover(cfg.PluginLogs)
	logTime := "n/a"
	if !logStatus.LogModTime.IsZero() {
		logTime = logStatus.LogModTime.Format(time.RFC3339)
	}
	state := "OK"
	if logStatus.HasCriticalErrors || logStatus.Error != "" || !logStatus.FoundLogToday {
		state = "найдены ошибки"
	}
	log.Printf("[INFO] cashier process=%s running=%t user=%q log=%q modified=%s found_today=%t status=%s", logStatus.ProcessName, logStatus.ProcessRunning, logStatus.User, logStatus.LogPath, logTime, logStatus.FoundLogToday, state)
	if logStatus.Error != "" {
		log.Printf("[WARN] plugin log inspection: %s", logStatus.Error)
	}

	masked := cfg.PluginData.Masked()
	encoded, err := json.Marshal(masked)
	if err != nil {
		return api_client.StatusPayload{}, logStatus, version, err
	}
	log.Printf("[INFO] parsed masked plugin config: %s", encoded)
	tail := logStatus.TailLines
	if !logStatus.HasCriticalErrors {
		tail = nil
	}
	return api_client.StatusPayload{
		Plugin:  api_client.PluginTelemetry{Version: version, ServiceID: cfg.PluginData.ServiceID, UpdateURL: cfg.PluginData.UpdateURL, Config: masked, LoggingEnabled: cfg.PluginData.Logging, ErrorCode: cfg.PluginData.ErrorCode, ErrorMessage: cfg.PluginData.ErrorMessage},
		Cashier: api_client.CashierTelemetry{ProcessName: logStatus.ProcessName, ProcessRunning: logStatus.ProcessRunning, User: logStatus.User, LogPath: logStatus.LogPath, LogModifiedAt: logStatus.LogModTime, FoundLogToday: logStatus.FoundLogToday, HasCriticalErrors: logStatus.HasCriticalErrors, LogError: logStatus.Error, TailLines: tail},
	}, logStatus, version, nil
}

func notifyIfEnabled(cfg *config.Config, message string) {
	if cfg.Notifier.Enabled {
		if err := notifier.Notify(message, notificationCooldown); err != nil {
			log.Printf("[WARN] notifier: %v", err)
		}
	}
}
