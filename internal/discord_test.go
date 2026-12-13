package internal

import (
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

func TestShouldBroadcastDiscordPresenceAndAdultSuppress(t *testing.T) {
	prevCfg := GetGlobalConfig()
	prevPrivate := IsPrivateSession()
	t.Cleanup(func() {
		SetGlobalConfig(prevCfg)
		SetPrivateSession(prevPrivate)
	})
	SetPrivateSession(false)

	safeAnime := Anime{
		Title:     AnimeTitle{English: "Frieren"},
		AgeRating: "PG-13",
		Genres:    []string{"Adventure", "Fantasy"},
	}
	adultFlagAnime := Anime{
		Title:   AnimeTitle{English: "Adult Flagged"},
		IsAdult: true,
	}
	adultRatingAnime := Anime{
		Title:     AnimeTitle{English: "Rated 18+"},
		AgeRating: "18+",
	}
	adultGenreAnime := Anime{
		Title:  AnimeTitle{English: "Explicit Genre"},
		Genres: []string{"Action", "Hentai"},
	}

	// DRP disabled globally.
	cfgOff := &KaidyConfig{DiscordPresence: false, DiscordDisableAdult: false}
	if ShouldBroadcastDiscordPresence(cfgOff, safeAnime) {
		t.Fatal("expected ShouldBroadcastDiscordPresence=false when DiscordPresence is false")
	}
	SetGlobalConfig(cfgOff)
	if err := DiscordPresenceWithForce(safeAnime, false, 10, 100, "fake-client", true); err != nil {
		t.Fatalf("expected DiscordPresenceWithForce to short-circuit cleanly when DRP disabled: %v", err)
	}

	// DRP enabled with 18+ suppression ON: suppresses IsAdult, 18+ rating, and explicit genres.
	cfgHide18 := &KaidyConfig{DiscordPresence: true, DiscordDisableAdult: true}
	SetGlobalConfig(cfgHide18)
	for _, tc := range []struct {
		name  string
		anime Anime
	}{
		{"IsAdult", adultFlagAnime},
		{"AgeRating18+", adultRatingAnime},
		{"HentaiGenre", adultGenreAnime},
	} {
		if ShouldBroadcastDiscordPresence(cfgHide18, tc.anime) {
			t.Fatalf("expected %s anime to suppress DRP when DiscordDisableAdult=true", tc.name)
		}
		if err := DiscordPresenceWithForce(tc.anime, false, 10, 100, "fake-client", true); err != nil {
			t.Fatalf("expected DiscordPresenceWithForce to short-circuit cleanly for %s: %v", tc.name, err)
		}
	}

	// Normal PG-13 show still broadcasts when DiscordDisableAdult=true.
	if !ShouldBroadcastDiscordPresence(cfgHide18, safeAnime) {
		t.Fatal("expected PG-13 anime to allow DRP when DiscordDisableAdult=true")
	}

	// DRP enabled with 18+ suppression OFF: allows IsAdult anime.
	cfgAll := &KaidyConfig{DiscordPresence: true, DiscordDisableAdult: false}
	if !ShouldBroadcastDiscordPresence(cfgAll, adultFlagAnime) {
		t.Fatal("expected 18+ anime to allow DRP when DiscordDisableAdult=false")
	}

	// Private session (-nh) overrides everything to false.
	SetPrivateSession(true)
	if ShouldBroadcastDiscordPresence(cfgAll, safeAnime) {
		t.Fatal("expected ShouldBroadcastDiscordPresence=false during private session")
	}
}

func TestBuildDiscordActivityPresetsTemplatesAndPrivacy(t *testing.T) {
	prevPrivate := IsPrivateSession()
	t.Cleanup(func() { SetPrivateSession(prevPrivate) })
	SetPrivateSession(false)

	cfg := &KaidyConfig{
		DiscordPresence:     true,
		DiscordDisableAdult: true,
		SubOrDub:            "sub",
		StreamQuality:       "1080p",
	}
	anime := Anime{
		Title:         AnimeTitle{English: "Frieren: Beyond Journey's End"},
		Ep:            Episode{Number: 10},
		TotalEpisodes: 28,
		AnilistId:     154587,
		MalId:         52991,
		CoverImage:    "https://example.com/frieren.jpg",
	}
	now := time.Unix(1700000000, 0)

	// 1. Custom templates, session timer, and custom button validation.
	rpc := tui.DefaultDiscordRPCConfig()
	rpc.Line1 = "custom"
	rpc.Line1Template = "{title} · {mode} {quality}"
	rpc.Line2 = "custom"
	rpc.Line2Template = "Ep {ep}/{total}"
	rpc.Timestamps = "session"
	rpc.Button1 = "custom"
	rpc.CustomButton1 = tui.DiscordCustomButton{Label: "My Tracker", URL: "https://anilist.co"}
	rpc.Button2 = "app"
	act, ok := BuildDiscordActivity(cfg, rpc, anime, false, 120, 1420, now)
	if !ok || act == nil {
		t.Fatal("expected active Discord activity")
	}
	if act.Details != "Frieren: Beyond Journey's End · SUB 1080p" {
		t.Fatalf("unexpected custom Details: %q", act.Details)
	}
	if act.State != "Ep 10/28" {
		t.Fatalf("unexpected custom State: %q", act.State)
	}
	if act.Timestamps == nil || act.Timestamps.Start == nil || act.Timestamps.End != nil {
		t.Fatalf("expected session timestamp with Start only, got %+v", act.Timestamps)
	}
	if len(act.Buttons) != 2 || act.Buttons[0].Label != "My Tracker" || act.Buttons[1].Label != "Get Kaidy" {
		t.Fatalf("unexpected buttons: %+v", act.Buttons)
	}

	// 2. ShowPaused=false returns ok=false when paused.
	rpcNoPause := tui.DefaultDiscordRPCConfig()
	rpcNoPause.ShowPaused = false
	if actPaused, okPaused := BuildDiscordActivity(cfg, rpcNoPause, anime, true, 120, 1420, now); okPaused || actPaused != nil {
		t.Fatalf("expected ShowPaused=false to suppress activity when paused")
	}

	// 3. Minimal preset omits artwork, timestamps, and buttons.
	minRPC := tui.DiscordPresetDefaults("minimal")
	actMin, ok := BuildDiscordActivity(cfg, minRPC, anime, false, 120, 1420, now)
	if !ok || actMin.LargeImage != "" || actMin.Timestamps != nil || len(actMin.Buttons) != 0 {
		t.Fatalf("expected minimal preset without artwork/timestamps/buttons, got %+v", actMin)
	}

	// 4. Private preset and PrivateTitles hide anime details cleanly.
	privRPC := tui.DiscordPresetDefaults("private")
	actPriv, ok := BuildDiscordActivity(cfg, privRPC, anime, false, 120, 1420, now)
	if !ok || actPriv.Details != "Watching Anime" || actPriv.LargeImage != "" || len(actPriv.Buttons) != 0 {
		t.Fatalf("expected private preset to mask details, got %+v", actPriv)
	}

	titleFilterRPC := tui.DefaultDiscordRPCConfig()
	titleFilterRPC.PrivateTitles = "other show, frieren"
	actMasked, ok := BuildDiscordActivity(cfg, titleFilterRPC, anime, false, 120, 1420, now)
	if !ok || actMasked.Details != "Watching Anime" {
		t.Fatalf("expected PrivateTitles match to mask anime title, got %+v", actMasked)
	}

	// 5. Save and Load DiscordRPCConfig round-trip in temp directory.
	dir := t.TempDir()
	if err := tui.SaveDiscordRPCConfig(dir, rpc); err != nil {
		t.Fatalf("SaveDiscordRPCConfig failed: %v", err)
	}
	loaded := tui.LoadDiscordRPCConfig(dir)
	if loaded.Line1Template != rpc.Line1Template || loaded.CustomButton1.Label != "My Tracker" {
		t.Fatalf("DiscordRPCConfig round-trip mismatch: %+v", loaded)
	}
}
