package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateTrackerPreferenceRememberedWithoutTouchingTrackingRemote(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kaidy.conf")
	if err := os.WriteFile(cfgPath, []byte("TrackingRemote=anilist\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	prevCfgPath := GlobalConfigPath
	prevCfg := GetGlobalConfig()
	GlobalConfigPath = cfgPath
	cfg := PopulateConfig(map[string]string{
		"StoragePath":    dir,
		"TrackingRemote": TrackingRemoteAniList,
	})
	SetGlobalConfig(&cfg)
	SetPrivateSession(true)
	t.Cleanup(func() {
		SetPrivateSession(false)
		GlobalConfigPath = prevCfgPath
		SetGlobalConfig(prevCfg)
	})

	calls := 0
	got := promptPrivateTrackerConsent(dir, func(_ *KaidyConfig, _, _, _ string) (string, bool) {
		calls++
		return TrackingRemoteMyAnimeList, true
	})
	if got != TrackingRemoteMyAnimeList {
		t.Fatalf("got %q, want %q", got, TrackingRemoteMyAnimeList)
	}
	if calls != 1 {
		t.Fatalf("expected chooser called once, got %d", calls)
	}
	if cfg.TrackingRemote != TrackingRemoteAniList {
		t.Fatalf("normal TrackingRemote mutated to %q", cfg.TrackingRemote)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(raw), "PrivateTrackingRemote=myanimelist") {
		t.Fatalf("expected PrivateTrackingRemote saved in config, got:\n%s", string(raw))
	}

	// Second call must reuse remembered preference silently without prompting again.
	SetPrivateSession(false)
	SetPrivateSession(true)
	got2 := promptPrivateTrackerConsent(dir, func(_ *KaidyConfig, _, _, _ string) (string, bool) {
		calls++
		return TrackingRemoteNone, true
	})
	if got2 != TrackingRemoteMyAnimeList {
		t.Fatalf("expected remembered preference %q, got %q", TrackingRemoteMyAnimeList, got2)
	}
	if calls != 1 {
		t.Fatalf("expected chooser NOT called on second launch, got %d calls", calls)
	}
}
