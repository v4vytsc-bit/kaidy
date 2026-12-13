package internal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
)

func TestSmartSourcesLatencyAndFailureRanking(t *testing.T) {
	storageDir := t.TempDir()
	InitSmartSources(storageDir)
	t.Cleanup(disableSmartSourcesForTest)

	// Record latencies: anikoto (120ms) faster than anipm (800ms), anilight fails twice, animex unmeasured.
	RecordProviderOutcome("anipm", 800*time.Millisecond, true)
	RecordProviderOutcome("anikoto", 120*time.Millisecond, true)
	RecordProviderOutcome("anilight", 50*time.Millisecond, false)
	RecordProviderOutcome("anilight", 50*time.Millisecond, false)

	got := RankProvidersSmart([]string{"anilight", "anipm", "animex", "anikoto"})
	want := []string{"anikoto", "anipm", "animex", "anilight"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RankProvidersSmart = %v, want %v", got, want)
	}

	// Re-loading from disk preserves EMA stats & failure demotion.
	InitSmartSources(storageDir)
	stats := GetProviderStatsSnapshot()
	if stats["anikoto"].AvgLatencyMs != 120 || stats["anilight"].ConsecFails != 2 {
		t.Fatalf("unexpected persisted stats: %+v", stats)
	}
	got2 := RankProvidersSmart([]string{"anilight", "anipm", "animex", "anikoto"})
	if !reflect.DeepEqual(got2, want) {
		t.Fatalf("reloaded RankProvidersSmart = %v, want %v", got2, want)
	}

	if err := ResetSmartSourceStats(); err != nil {
		t.Fatalf("ResetSmartSourceStats: %v", err)
	}
	if len(GetProviderStatsSnapshot()) != 0 {
		t.Fatalf("expected empty stats after reset")
	}
}

func TestCustomSourcesConsumetAndCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Frieren":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{"id": "frieren-1", "title": "Frieren"}},
			})
		case "/info/frieren-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"episodes": []map[string]any{{"id": "frieren-ep-3", "number": 3}},
			})
		case "/watch/frieren-ep-3":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sources": []map[string]string{{"url": "https://cdn.example.com/ep3.m3u8"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfgDir := t.TempDir()
	scriptPath := filepath.Join(cfgDir, "mock_provider.sh")
	scriptBody := `#!/bin/sh
case "$1" in
  search) printf '[{"id":"cmd-1","title":"Frieren Cmd"}]' ;;
  episodes) printf '["1","2"]' ;;
  stream) printf '["https://cmd.example.com/ep%s.mp4"]' "$3" ;;
esac
`
	if err := os.WriteFile(scriptPath, []byte(scriptBody), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	err := SaveCustomSources(cfgDir, []CustomSourceConfig{
		{Name: "myconsumet", Type: "consumet", BaseURL: srv.URL, Enabled: true},
		{Name: "myscript", Type: "command", Command: scriptPath, Enabled: true},
	})
	if err != nil {
		t.Fatalf("SaveCustomSources: %v", err)
	}
	t.Cleanup(func() {
		providers.Unregister("myconsumet")
		providers.Unregister("myscript")
	})

	pHTTP, err := providers.New("myconsumet")
	if err != nil {
		t.Fatalf("providers.New(myconsumet): %v", err)
	}
	res, err := pHTTP.SearchAnime("Frieren", "sub")
	if err != nil || len(res) != 1 || res[0].Key != "frieren-1" {
		t.Fatalf("consumet SearchAnime = %+v, err=%v", res, err)
	}
	urls, err := pHTTP.GetEpisodeURL(providers.PlaybackConfig{SubOrDub: "sub"}, "frieren-1", 3)
	if err != nil || len(urls) != 1 || urls[0] != "https://cdn.example.com/ep3.m3u8" {
		t.Fatalf("consumet GetEpisodeURL = %v, err=%v", urls, err)
	}

	pCmd, err := providers.New("myscript")
	if err != nil {
		t.Fatalf("providers.New(myscript): %v", err)
	}
	cmdRes, err := pCmd.SearchAnime("Frieren", "sub")
	if err != nil || len(cmdRes) != 1 || cmdRes[0].Key != "cmd-1" {
		t.Fatalf("command SearchAnime = %+v, err=%v", cmdRes, err)
	}
	cmdURLs, err := pCmd.GetEpisodeURL(providers.PlaybackConfig{SubOrDub: "sub"}, "cmd-1", 2)
	if err != nil || len(cmdURLs) != 1 || cmdURLs[0] != "https://cmd.example.com/ep2.mp4" {
		t.Fatalf("command GetEpisodeURL = %v, err=%v", cmdURLs, err)
	}
}

func TestApplyLocalProgressToUserListUpdatesInPlaceAndCompletes(t *testing.T) {
	entry := Entry{
		Status:   "CURRENT",
		Progress: 2,
		Media: Media{
			ID:       52991,
			Episodes: 4,
			Title:    AnimeTitle{English: "Test Show"},
		},
	}
	user := User{
		AnimeList: AnimeList{Watching: []Entry{entry}},
	}
	user.ListSync = NewAnimeListSync(user.AnimeList)

	// Completing episode 3 updates Watching progress to 3 immediately.
	ApplyLocalProgressToUserList(&user, 52991, 3, 4)
	if len(user.AnimeList.Watching) != 1 || user.AnimeList.Watching[0].Progress != 3 {
		t.Fatalf("expected Watching[0].Progress=3, got %+v", user.AnimeList.Watching)
	}
	if cur := user.ListSync.Current(); len(cur.Watching) != 1 || cur.Watching[0].Progress != 3 {
		t.Fatalf("expected ListSync updated to Progress=3, got %+v", cur.Watching)
	}

	// Completing final episode 4 moves entry into Completed automatically.
	ApplyLocalProgressToUserList(&user, 52991, 4, 4)
	if len(user.AnimeList.Watching) != 0 || len(user.AnimeList.Completed) != 1 || user.AnimeList.Completed[0].Progress != 4 {
		t.Fatalf("expected entry moved to Completed at 4/4, got %+v", user.AnimeList)
	}
}
