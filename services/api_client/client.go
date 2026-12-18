package api_client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tapper-agent/services/config"
	"tapper-agent/services/plugin_version"
)

type StatusPayload struct {
	Timestamp int64            `json:"timestamp"`
	Plugin    PluginTelemetry  `json:"plugin"`
	Cashier   CashierTelemetry `json:"cashier"`
	Update    UpdateTelemetry  `json:"update"`
}

type UpdateTelemetry struct {
	AvailableVersion string `json:"available_version,omitempty"`
	Status           string `json:"update_status,omitempty"`
	Error            string `json:"update_error,omitempty"`
}

type PluginTelemetry struct {
	Version        plugin_version.Version    `json:"version"`
	ServiceID      string                    `json:"service_id"`
	UpdateURL      string                    `json:"update_url"`
	Config         config.TapperPluginConfig `json:"config"`
	LoggingEnabled bool                      `json:"logging_enabled"`
	ErrorCode      int                       `json:"error_code"`
	ErrorMessage   string                    `json:"error_message"`
}

type CashierTelemetry struct {
	ProcessName       string    `json:"process_name"`
	ProcessRunning    bool      `json:"process_running"`
	User              string    `json:"user"`
	LogPath           string    `json:"log_path"`
	LogModifiedAt     time.Time `json:"log_modified_at,omitempty"`
	FoundLogToday     bool      `json:"found_log_today"`
	HasCriticalErrors bool      `json:"has_critical_errors"`
	LogError          string    `json:"log_error,omitempty"`
	TailLines         []string  `json:"tail_lines,omitempty"`
}

type Commands struct {
	RecommendedVersion string `json:"recommended_version"`
	SendLogsNow        bool   `json:"send_logs_now"`
	UpdateRequired     bool   `json:"update_required"`
	ForceUpdate        bool   `json:"force_update"`
	TargetVersion      string `json:"target_version"`
	DownloadURL        string `json:"download_url"`
}

type TapperUpdateInfo struct {
	RecommendedVersion string `json:"recommended_version"`
	CurrentVersion     string `json:"current_version"`
	URL                string `json:"url"`
	CRC                uint32 `json:"crc"`
	MD5                string `json:"md5"`
}

// Version returns the version identified by this service-specific archive.
func (i TapperUpdateInfo) Version() string {
	if v := strings.TrimSpace(i.RecommendedVersion); v != "" {
		return v
	}
	return strings.TrimSpace(i.CurrentVersion)
}

type Response struct {
	Commands
	Raw map[string]interface{} `json:"-"`
}

type Client struct{ HTTPClient *http.Client }

func New(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{HTTPClient: &http.Client{Timeout: timeout}}
}

func endpoint(baseURL, path string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("UpdateUrl is empty")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return baseURL + path, nil
}

func (c *Client) SendStatus(ctx context.Context, baseURL, serviceID string, payload StatusPayload) (Response, error) {
	if c == nil || c.HTTPClient == nil {
		return Response{}, fmt.Errorf("api client is not initialized")
	}
	if serviceID == "" {
		return Response{}, fmt.Errorf("ServiceId is empty")
	}
	url, err := endpoint(baseURL, "/api/iiko-agent/agent-status/"+serviceID)
	if err != nil {
		return Response{}, err
	}
	payload.Timestamp = time.Now().Unix()
	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, fmt.Errorf("marshal status: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Response{}, fmt.Errorf("create status request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("send status: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Response{}, fmt.Errorf("read status response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Response{}, fmt.Errorf("status endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	result := Response{Raw: make(map[string]interface{})}
	if len(bytes.TrimSpace(responseBody)) == 0 {
		return result, nil
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return Response{}, fmt.Errorf("parse status response: %w", err)
	}
	_ = json.Unmarshal(responseBody, &result.Raw)
	return result, nil
}

func (c *Client) GetTapperUpdateInfo(ctx context.Context, baseURL, serviceID string) (TapperUpdateInfo, error) {
	if c == nil || c.HTTPClient == nil {
		return TapperUpdateInfo{}, fmt.Errorf("api client is not initialized")
	}
	if serviceID == "" {
		return TapperUpdateInfo{}, fmt.Errorf("ServiceId is empty")
	}
	url, err := endpoint(baseURL, "/api/iiko/get-version/"+serviceID)
	if err != nil {
		return TapperUpdateInfo{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return TapperUpdateInfo{}, fmt.Errorf("create update request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return TapperUpdateInfo{}, fmt.Errorf("get update info: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return TapperUpdateInfo{}, fmt.Errorf("read update info: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TapperUpdateInfo{}, fmt.Errorf("update info returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var info TapperUpdateInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return TapperUpdateInfo{}, fmt.Errorf("parse update info: %w", err)
	}
	return info, nil
}
