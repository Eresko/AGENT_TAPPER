package plugin_updater

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nwaples/rardecode"
	"tapper-agent/services/api_client"
	"tapper-agent/services/config"
	"tapper-agent/services/notifier"
	"tapper-agent/services/plugin_version"
)

const blockedMessage = "Доступно обновление плагина Tapper. Перезапустите iikoFront для применения."

type Result struct {
	Status           string
	AvailableVersion string
	Error            string
	Changed          bool
}

type Manager struct {
	Config     config.UpdaterConfig
	Plugin     config.PluginConfig
	Executable string
	HTTPClient *http.Client
	Notify     func(string, time.Duration) error
}

func New(cfg config.UpdaterConfig, plugin config.PluginConfig, executable string) *Manager {
	return &Manager{Config: cfg, Plugin: plugin, Executable: executable, HTTPClient: &http.Client{Timeout: 10 * time.Minute}, Notify: notifier.Notify}
}

func (m *Manager) CheckAndUpdate(ctx context.Context, local plugin_version.Version, info api_client.TapperUpdateInfo, force bool) Result {
	if !m.Config.Enabled {
		return Result{Status: "disabled"}
	}
	if info.CurrentVersion == "" || info.URL == "" {
		return Result{Status: "failed", Error: "update API returned incomplete metadata"}
	}
	result := Result{Status: "up_to_date", AvailableVersion: info.CurrentVersion}
	if !force && compareVersions(info.CurrentVersion, firstVersion(local)) <= 0 {
		return result
	}
	result.Status = "update_available"
	archive, md5sum, crc, err := m.download(ctx, info.URL)
	if err != nil {
		result.Status, result.Error = "failed", err.Error()
		return result
	}
	defer os.Remove(archive)
	if info.MD5 != "" && !strings.EqualFold(info.MD5, md5sum) {
		result.Status = "failed"
		result.Error = fmt.Sprintf("MD5 mismatch: expected %s, got %s", info.MD5, md5sum)
		return result
	}
	if info.CRC != 0 && info.CRC != crc {
		result.Status = "failed"
		result.Error = fmt.Sprintf("CRC32 mismatch: expected %d, got %d", info.CRC, crc)
		return result
	}
	staging, err := os.MkdirTemp("", "tapper-update-")
	if err != nil {
		result.Status, result.Error = "failed", err.Error()
		return result
	}
	defer os.RemoveAll(staging)
	if err = extractArchive(archive, staging, m.Executable); err != nil {
		result.Status, result.Error = "failed", err.Error()
		return result
	}
	root, err := findPluginRoot(staging, m.Plugin.DLLName)
	if err != nil {
		result.Status, result.Error = "failed", err.Error()
		return result
	}
	backup, err := m.backup()
	if err != nil {
		result.Status, result.Error = "failed", err.Error()
		return result
	}
	if err = m.replace(root); err != nil {
		_ = restoreDirectory(backup, m.Plugin.Directory)
		if isBlockedError(err) {
			result.Status, result.Error = "blocked_by_cashier", err.Error()
			if m.Notify != nil {
				_ = m.Notify(blockedMessage, 15*time.Minute)
			}
		} else {
			result.Status, result.Error = "failed", err.Error()
		}
		return result
	}
	installed, err := plugin_version.Read(filepath.Join(m.Plugin.Directory, m.Plugin.DLLName))
	if err != nil || compareVersions(firstVersion(installed), info.CurrentVersion) != 0 {
		_ = restoreDirectory(backup, m.Plugin.Directory)
		result.Status = "failed"
		if err != nil {
			result.Error = fmt.Sprintf("verify installed DLL: %v", err)
		} else {
			result.Error = fmt.Sprintf("installed version %s does not match %s", firstVersion(installed), info.CurrentVersion)
		}
		return result
	}
	result.Status, result.Changed = "updated", true
	return result
}

func firstVersion(v plugin_version.Version) string {
	if v.ProductVersion != "" {
		return v.ProductVersion
	}
	return v.FileVersion
}

func compareVersions(a, b string) int {
	pa, pb := splitVersion(a), splitVersion(b)
	for len(pa) < len(pb) {
		pa = append(pa, 0)
	}
	for len(pb) < len(pa) {
		pb = append(pb, 0)
	}
	for i := range pa {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func splitVersion(s string) []int {
	parts := strings.Split(strings.TrimSpace(s), ".")
	result := make([]int, len(parts))
	for i, part := range parts {
		var n int
		_, _ = fmt.Sscanf(part, "%d", &n)
		result[i] = n
	}
	return result
}

func (m *Manager) download(ctx context.Context, url string) (string, string, uint32, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", 0, err
	}
	resp, err := m.HTTPClient.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", 0, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	file, err := os.CreateTemp("", "tapper-plugin-*.rar")
	if err != nil {
		return "", "", 0, err
	}
	path := file.Name()
	defer file.Close()
	hash := md5.New()
	crc := crc32.NewIEEE()
	_, err = io.Copy(io.MultiWriter(file, hash, crc), resp.Body)
	if err != nil {
		os.Remove(path)
		return "", "", 0, err
	}
	return path, hex.EncodeToString(hash.Sum(nil)), crc.Sum32(), nil
}

func extractArchive(archive, destination, executable string) error {
	r, err := rardecode.OpenReader(archive, "")
	if err == nil {
		defer r.Close()
		for {
			header, nextErr := r.Next()
			if nextErr == io.EOF {
				break
			}
			if nextErr != nil {
				err = nextErr
				break
			}
			target := filepath.Join(destination, filepath.FromSlash(header.Name))
			if !safePath(destination, target) {
				return fmt.Errorf("unsafe archive path %q", header.Name)
			}
			if header.IsDir {
				if err = os.MkdirAll(target, 0755); err != nil {
					return err
				}
				continue
			}
			if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			out, createErr := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if createErr != nil {
				return createErr
			}
			_, copyErr := io.Copy(out, r)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
		if err == nil {
			return nil
		}
	}
	for _, name := range []string{"unrar.exe", "7z.exe"} {
		tool := filepath.Join(filepath.Dir(executable), name)
		if _, statErr := os.Stat(tool); statErr != nil {
			continue
		}
		if name == "unrar.exe" {
			cmd := exec.Command(tool, "x", "-y", archive, destination)
			if output, runErr := cmd.CombinedOutput(); runErr == nil {
				return nil
			} else {
				err = fmt.Errorf("%s: %v: %s", name, runErr, strings.TrimSpace(string(output)))
			}
		} else {
			cmd := exec.Command(tool, "x", "-y", archive, "-o"+destination)
			if output, runErr := cmd.CombinedOutput(); runErr == nil {
				return nil
			} else {
				err = fmt.Errorf("%s: %v: %s", name, runErr, strings.TrimSpace(string(output)))
			}
		}
	}
	return fmt.Errorf("extract RAR: %w", err)
}

func safePath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func findPluginRoot(staging, dllName string) (string, error) {
	var candidates []string
	_ = filepath.Walk(staging, func(path string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() && strings.EqualFold(info.Name(), dllName) {
			candidates = append(candidates, filepath.Dir(path))
		}
		return nil
	})
	if len(candidates) == 0 {
		return "", fmt.Errorf("%s not found in extracted archive", dllName)
	}
	sort.Strings(candidates)
	return candidates[0], nil
}

func (m *Manager) backup() (string, error) {
	if _, err := os.Stat(m.Plugin.Directory); err != nil {
		return "", fmt.Errorf("plugin directory: %w", err)
	}
	root := m.Config.BackupDirectory
	if !filepath.IsAbs(root) {
		root = filepath.Join(m.Executable, root)
	}
	backup := filepath.Join(root, time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(backup, 0755); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}
	if err := copyDir(m.Plugin.Directory, backup); err != nil {
		return "", err
	}
	return backup, nil
}

func (m *Manager) replace(source string) error {
	if err := os.MkdirAll(m.Plugin.Directory, 0755); err != nil {
		return err
	}
	var preserved []byte
	configPath := filepath.Join(m.Plugin.Directory, m.Plugin.PluginConfigName)
	if m.Config.PreservePluginConfig {
		preserved, _ = os.ReadFile(configPath)
	}
	if err := copyDirContents(source, m.Plugin.Directory); err != nil {
		return err
	}
	if m.Config.PreservePluginConfig && preserved != nil {
		return os.WriteFile(configPath, preserved, 0644)
	}
	return nil
}

func copyDirContents(source, destination string) error {
	return filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(source, path)
		if rel == "." {
			return nil
		}
		target := filepath.Join(destination, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return copyFile(path, target)
	})
}
func copyDir(source, destination string) error { return copyDirContents(source, destination) }
func copyFile(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
func restoreDirectory(source, destination string) error { return copyDirContents(source, destination) }
func isBlockedError(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "sharing violation") || strings.Contains(text, "access is denied") || strings.Contains(text, "permission denied") || strings.Contains(text, "used by another process")
}
