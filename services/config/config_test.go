package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	if DefaultPluginDLL != "Resto.Front.Api.Tapper.dll" || DefaultPluginJSON != "Tapper.json" || DefaultUpdateURL != "https://tapper-dev.ru" {
		t.Fatal("unexpected zero-config defaults")
	}
	u := DefaultUpdaterConfig()
	if !u.Enabled || u.CheckIntervalSeconds != 3600 || u.BackupDirectory != "backups" || !u.PreservePluginConfig {
		t.Fatalf("unexpected updater defaults: %+v", u)
	}
}

func TestTapperMasked(t *testing.T) {
	original := TapperPluginConfig{IIKOServerAPIPass: "secret", CashierPin: "1234", Raw: map[string]interface{}{"IIKOServerAPIPass": "secret", "CashierPin": "1234", "other": "value"}}
	masked := original.Masked()
	if masked.IIKOServerAPIPass != "***" || masked.CashierPin != "***" || masked.Raw["IIKOServerAPIPass"] != "***" || masked.Raw["CashierPin"] != "***" {
		t.Fatalf("secrets were not masked: %+v", masked)
	}
	if original.IIKOServerAPIPass != "secret" || original.Raw["other"] != "value" {
		t.Fatal("Masked mutated original configuration")
	}
}

func TestUpdaterEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TAPPER_PLUGIN_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, DefaultPluginJSON), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", true}, {"false", false}, {"0", false}, {"true", true}} {
		t.Setenv("TAPPER_UPDATER_ENABLED", tc.value)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Updater.Enabled != tc.want {
			t.Errorf("env %q: got %v", tc.value, cfg.Updater.Enabled)
		}
	}
}
