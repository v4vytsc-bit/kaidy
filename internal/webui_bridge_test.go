package internal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/webui"
)

func TestWebUIBridgeTrackerLifecycle(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kaidy.conf")
	if err := os.WriteFile(cfgPath, []byte("StoragePath="+dir+"\nTrackingRemote=anilist\nTrackingConfigured=true\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	prevGlobal := GetGlobalConfig()
	prevGlobalPath := GlobalConfigPath
	prevALAuth := authenticateAniListWeb
	prevMALAuth := authenticateMyAnimeListWeb
	prevPrivOverride := privateTrackerOverride
	t.Cleanup(func() {
		SetGlobalConfig(prevGlobal)
		GlobalConfigPath = prevGlobalPath
		authenticateAniListWeb = prevALAuth
		authenticateMyAnimeListWeb = prevMALAuth
		privateTrackerOverride = prevPrivOverride
	})

	GlobalConfigPath = cfgPath
	cfg := &KaidyConfig{
		StoragePath:        dir,
		TrackingLocal:      true,
		TrackingRemote:     TrackingRemoteAniList,
		TrackingConfigured: true,
		WebUI:              true,
	}
	SetGlobalConfig(cfg)
	user := &User{ListSync: NewAnimeListSync(AnimeList{})}
	bridge := &webUIBridge{TUIBridge: NewTUIBridge(cfg, cfgPath, user, nil, "1.1.22")}
	t.Cleanup(bridge.Close)

	// 1. Initial status shows AniList mode needing auth.
	st := bridge.LoadTrackerStatus()
	if st.Mode != TrackingRemoteAniList || !st.NeedsAuth || st.AniListConnected {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// 2. Refresh while disconnected fails cleanly with helpful error.
	if _, err := bridge.SyncTrackers(context.Background(), "refresh"); err == nil {
		t.Fatalf("expected refresh to fail when disconnected")
	}

	// 3. Switch to local mode + persist MAL credentials without leaking secret.
	st, _, err := bridge.UpdateTrackerConfig(context.Background(), webui.TrackerConfigUpdate{
		Mode:                  "local",
		PrivateTrackingRemote: "anilist",
		UpdateMALCreds:        true,
		MALClientID:           "mal-client-123",
		MALClientSecret:       "super-secret-xyz",
	})
	if err != nil {
		t.Fatalf("UpdateTrackerConfig failed: %v", err)
	}
	if st.Mode != TrackingRemoteNone || st.NeedsAuth || st.PrivateTrackingRemote != "anilist" || !st.HasMALClientID || !st.HasMALClientSecret {
		t.Fatalf("unexpected updated status: %+v", st)
	}
	rawJSON, _ := json.Marshal(st)
	if strings.Contains(string(rawJSON), "super-secret-xyz") {
		t.Fatalf("MAL secret leaked in TrackerStatus JSON: %s", rawJSON)
	}
	savedMap, err := LoadConfigFromFile(cfgPath)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if savedMap["TrackingRemote"] != TrackingRemoteNone || savedMap["MyAnimeListClientID"] != "mal-client-123" || savedMap["PrivateTrackingRemote"] != "anilist" {
		t.Fatalf("expected config persisted to kaidy.conf, got %+v", savedMap)
	}

	// 4. Refresh in local mode succeeds.
	res, err := bridge.SyncTrackers(context.Background(), "refresh")
	if err != nil || !strings.Contains(res.Message, "Local only") {
		t.Fatalf("local refresh failed: res=%+v err=%v", res, err)
	}

	// 5. Connect & disconnect AniList and MyAnimeList with mocked non-interactive OAuth.
	authenticateAniListWeb = func(_ context.Context, tokenPath string, _ bool) (string, error) {
		tok := &AnilistToken{AccessToken: "al-tok", TokenType: "Bearer", ExpiresIn: 3600, ExpiresAt: time.Now().Add(time.Hour)}
		if err := saveToken(tokenPath, tok); err != nil {
			return "", err
		}
		return tok.AccessToken, nil
	}
	authenticateMyAnimeListWeb = func(_ context.Context, _ *KaidyConfig, tokenPath string, _ bool, _ string) (string, error) {
		tok := &OAuthToken{AccessToken: "mal-tok", RefreshToken: "mal-ref", TokenType: "Bearer", ExpiresIn: 3600, ExpiresAt: time.Now().Add(time.Hour)}
		if err := saveToken(tokenPath, tok); err != nil {
			return "", err
		}
		return tok.AccessToken, nil
	}

	st, _, err = bridge.ConnectTracker(context.Background(), webui.TrackerConnectRequest{Provider: "anilist"})
	if err != nil || !st.AniListConnected {
		t.Fatalf("connect anilist failed: st=%+v err=%v", st, err)
	}
	st, _, err = bridge.ConnectTracker(context.Background(), webui.TrackerConnectRequest{Provider: "myanimelist"})
	if err != nil || !st.MyAnimeListConnected || !st.CanCrossSync {
		t.Fatalf("connect mal failed: st=%+v err=%v", st, err)
	}

	st, _, err = bridge.DisconnectTracker(context.Background(), "anilist")
	if err != nil || st.AniListConnected || st.CanCrossSync {
		t.Fatalf("disconnect anilist failed: st=%+v err=%v", st, err)
	}
	st, _, err = bridge.DisconnectTracker(context.Background(), "myanimelist")
	if err != nil || st.MyAnimeListConnected {
		t.Fatalf("disconnect mal failed: st=%+v err=%v", st, err)
	}
}
