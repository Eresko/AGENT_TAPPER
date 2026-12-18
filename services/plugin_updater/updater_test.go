package plugin_updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"tapper-agent/services/api_client"
	"tapper-agent/services/config"
	"tapper-agent/services/plugin_version"
	"testing"
)

func TestServerDrivenUpdate(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	manager := New(config.DefaultUpdaterConfig(), config.PluginConfig{}, "")
	for _, tc := range []struct {
		name, recommended, legacy string
		force, download           bool
	}{
		{"upgrade", "3", "", false, true}, {"downgrade", "1", "2", false, true}, {"equal", "2", "", false, false}, {"not assigned", "", "", false, false}, {"legacy", "", "1", false, true}, {"force equal", "2", "", true, true}, {"force unnamed archive", "", "", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := manager.CheckAndUpdate(context.Background(), plugin_version.Version{ProductVersion: "2"}, api_client.TapperUpdateInfo{RecommendedVersion: tc.recommended, CurrentVersion: tc.legacy, URL: srv.URL}, tc.force)
			if tc.download {
				if r.Status != "failed" || r.Error != "download returned HTTP 404" {
					t.Fatalf("expected archive request: %+v", r)
				}
			} else if r.Status != "up_to_date" {
				t.Fatalf("unexpected download: %+v", r)
			}
		})
	}
}
