package config

import "testing"

func TestDefaults(t *testing.T) {
	if DefaultPluginDLL != "Resto.Front.Api.Tapper.dll" || DefaultPluginJSON != "Tapper.json" || DefaultUpdateURL != "https://tapper-dev.ru" {
		t.Fatal("unexpected zero-config defaults")
	}
	u := DefaultUpdaterConfig()
	if u.Enabled || u.CheckIntervalSeconds != 3600 || u.BackupDirectory != "backups" || !u.PreservePluginConfig {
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
