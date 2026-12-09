package internal

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

func TestPrivateSessionBlocksHistoryTrackerAndLogs(t *testing.T) {
	SetPrivateSession(true)
	t.Cleanup(func() {
		SetPrivateSession(false)
		CleanupPrivateSession()
	})

	tmpDir := t.TempDir()
	dbFile := filepath.Join(tmpDir, "kaidy_history.txt")
	logPath := filepath.Join(tmpDir, "debug.log")
	SetGlobalLogFile(logPath)

	// Local history, kaidy_id, and debug.log must remain untouched.
	LocalAddAnime(dbFile, 123, "prov-1", 2, 10, 24, "Test Anime")
	if err := LocalUpdateAnime(dbFile, 123, "prov-1", 3, 20, 24, "Test Anime", "anipm"); err != nil {
		t.Fatalf("LocalUpdateAnime returned error in private mode: %v", err)
	}
	if err := LocalRemapAnimeProvider(dbFile, 123, "anipm", "prov-2", "Test Anime", 3, 0, 24); err != nil {
		t.Fatalf("LocalRemapAnimeProvider returned error in private mode: %v", err)
	}
	LocalDeleteAnime(dbFile, 123, "prov-1")
	writeLastPlayedAnimeID(tmpDir, 123)
	_ = Log("should not be written")

	for _, p := range []string{dbFile, logPath, filepath.Join(tmpDir, "kaidy_id")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to exist during private session, stat err=%v", p, err)
		}
	}

	// Remote tracker writes & Discord RPC must short-circuit cleanly without network.
	if err := UpdateAnimeProgress("fake-token", 123, 5); err != nil {
		t.Fatalf("UpdateAnimeProgress failed in private mode: %v", err)
	}
	if err := UpdateAnimeProgressOrdered("fake-token", 123, 5, time.Second); err != nil {
		t.Fatalf("UpdateAnimeProgressOrdered failed in private mode: %v", err)
	}
	if err := UpdateAnimeStatus("fake-token", 123, "CURRENT"); err != nil {
		t.Fatalf("UpdateAnimeStatus failed in private mode: %v", err)
	}
	if err := UpdateAniListAnimeProgress("fake-token", 123, 5); err != nil {
		t.Fatalf("UpdateAniListAnimeProgress failed in private mode: %v", err)
	}
	if err := SaveAniListAnimeListEntry("fake-token", 123, nil, nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("SaveAniListAnimeListEntry failed in private mode: %v", err)
	}
	if err := DeleteAniListListEntry("fake-token", 123); err != nil {
		t.Fatalf("DeleteAniListListEntry failed in private mode: %v", err)
	}
	if err := DiscordPresenceWithForce(Anime{}, false, 0, 0, "fake", true); err != nil {
		t.Fatalf("DiscordPresenceWithForce failed in private mode: %v", err)
	}

	// Bridge must expose PrivateMode and refuse remote progress mutations.
	cfg := PopulateConfig(map[string]string{"StoragePath": tmpDir})
	bridge := NewTUIBridge(&cfg, "", &User{Token: "tok"}, nil, "test")
	t.Cleanup(bridge.Close)
	if !bridge.PrivateMode() {
		t.Fatal("expected bridge.PrivateMode() to be true")
	}
	if err := bridge.UpdateProgress(context.Background(), tui.AnimeItem{AnilistID: 123}, 5); err == nil {
		t.Fatal("expected UpdateProgress refusal in private mode")
	}
	if err := bridge.SaveTrackerEntry(context.Background(), tui.TrackerEntryUpdate{AnilistID: 123, Progress: 5}); err == nil {
		t.Fatal("expected SaveTrackerEntry refusal in private mode")
	}
	if err := bridge.UpdateMangaProgress(context.Background(), tui.MangaItem{AnilistID: 456}, 10); err == nil {
		t.Fatal("expected UpdateMangaProgress refusal in private mode")
	}

	// Ephemeral session dir must exist while active and disappear on cleanup.
	privDir := PrivateSessionDir()
	marker := filepath.Join(privDir, "chapter_tmp")
	if err := os.WriteFile(marker, []byte("tmp"), 0o600); err != nil {
		t.Fatal(err)
	}
	CleanupPrivateSession()
	if _, err := os.Stat(privDir); !os.IsNotExist(err) {
		t.Fatalf("expected private dir %s cleaned up, stat err=%v", privDir, err)
	}
}
