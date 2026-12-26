package mui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

type mockBackend struct {
	lib      tui.LibrarySnapshot
	recs     []tui.AnimeItem
	settings tui.SettingsState
	saved    []tui.SettingsState
	dm       *downloader.Manager
	private  bool
}

func newMockBackend(t *testing.T) *mockBackend {
	t.Helper()
	return &mockBackend{
		lib: tui.LibrarySnapshot{
			Watching: []tui.AnimeItem{
				{
					Title:          "Frieren: Beyond Journey's End",
					EnglishTitle:   "Frieren: Beyond Journey's End",
					RomajiTitle:    "Sousou no Frieren",
					AnilistID:      154587,
					Progress:       18,
					TotalEpisodes:  28,
					CommunityScore: 9.0,
					Format:         "TV",
					Year:           2023,
					HasNewEpisodes: true,
					Genres:         []string{"Adventure", "Drama", "Fantasy"},
					Description:    "After the ten-year quest to defeat the Demon King concludes, elven mage Frieren embarks on a quiet journey.",
				},
			},
		},
		recs: []tui.AnimeItem{
			{
				Title:          "Frieren: Beyond Journey's End",
				EnglishTitle:   "Frieren: Beyond Journey's End",
				RomajiTitle:    "Sousou no Frieren",
				AnilistID:      154587,
				TotalEpisodes:  28,
				CommunityScore: 9.0,
				Format:         "TV",
				Year:           2023,
				Genres:         []string{"Adventure", "Drama", "Fantasy"},
				Description:    "After the ten-year quest to defeat the Demon King concludes.",
			},
			{
				Title:          "Dan Da Dan",
				EnglishTitle:   "Dan Da Dan",
				AnilistID:      171018,
				TotalEpisodes:  12,
				CommunityScore: 8.6,
				Format:         "TV",
				Year:           2024,
				Genres:         []string{"Action", "Comedy", "Sci-Fi"},
			},
		},
		settings: tui.SettingsState{
			Theme:         "kaizen",
			StreamQuality: "best",
			SubOrDub:      "sub",
			Player:        "mpv",
			DefaultMode:   "mui",
			ImageProtocol: "off",
			DownloadDir:   "$HOME/Videos/kaidy",
		},
		dm: downloader.NewManager(downloader.Options{BaseDir: t.TempDir()}),
	}
}

func (b *mockBackend) LoadLibrary() tui.LibrarySnapshot                     { return b.lib }
func (b *mockBackend) LibraryUpdates() <-chan tui.LibrarySnapshot           { return nil }
func (b *mockBackend) SearchTracked(context.Context, string) ([]tui.AnimeItem, error) {
	return b.recs, nil
}
func (b *mockBackend) SearchProviders(context.Context, string, string) ([]tui.AnimeItem, error) {
	return b.recs, nil
}
func (b *mockBackend) Recommendations(context.Context) (string, []tui.AnimeItem) {
	return "AniList Trending", b.recs
}
func (b *mockBackend) FetchEpisodes(context.Context, tui.AnimeItem) ([]tui.EpisodeItem, []tui.EpisodeItem, string, string, error) {
	sub := []tui.EpisodeItem{
		{Number: 1, Label: "1", Mode: "sub"},
		{Number: 2, Label: "2", Mode: "sub"},
		{Number: 3, Label: "3", Mode: "sub"},
	}
	dub := []tui.EpisodeItem{
		{Number: 1, Label: "1", Mode: "dub"},
	}
	return sub, dub, "anikoto:frieren", "anikoto", nil
}
func (b *mockBackend) FetchDetails(_ context.Context, item tui.AnimeItem) (tui.AnimeItem, error) {
	item.Related = []tui.RelatedAnime{{Title: "Frieren Season 2", RelationType: "SEQUEL", Format: "TV"}}
	return item, nil
}
func (b *mockBackend) UpdateProgress(context.Context, tui.AnimeItem, int) error       { return nil }
func (b *mockBackend) SaveTrackerEntry(context.Context, tui.TrackerEntryUpdate) error { return nil }
func (b *mockBackend) OpenInBrowser(tui.AnimeItem) error                              { return nil }
func (b *mockBackend) ContinueLast() (*tui.AnimeItem, int, bool)                      { return nil, 0, false }
func (b *mockBackend) StartTab() string                                               { return "watch" }
func (b *mockBackend) LoadSettings() tui.SettingsState                                { return b.settings }
func (b *mockBackend) SaveSettings(s tui.SettingsState) error {
	b.settings = s
	b.saved = append(b.saved, s)
	return nil
}
func (b *mockBackend) LoadSources() tui.SourcesState                         { return tui.SourcesState{} }
func (b *mockBackend) SaveSources(tui.SourcesState) error                    { return nil }
func (b *mockBackend) ResetSourceStats() error                               { return nil }
func (b *mockBackend) ProbeWebSource(context.Context, string) tui.WebProbeResult {
	return tui.WebProbeResult{}
}
func (b *mockBackend) DownloadManager() *downloader.Manager { return b.dm }
func (b *mockBackend) CoverRenderer() *cover.Renderer       { return nil }
func (b *mockBackend) ThemeConfigDir() string               { return "" }
func (b *mockBackend) Version() string                      { return "1.1.22" }
func (b *mockBackend) AvailableUpdate() string              { return "" }
func (b *mockBackend) UpdateNotices() <-chan string         { return nil }
func (b *mockBackend) PrivateMode() bool                    { return b.private }

func sendKey(m Model, key string) (Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	upd, cmd := m.Update(msg)
	return upd.(Model), cmd
}

func TestHomeSpotlightGridWatchAndThemeSwitch(t *testing.T) {
	b := newMockBackend(t)
	defer b.dm.Close()

	m := NewModel(b)
	upd, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 38})
	m = upd.(Model)
	upd, _ = m.Update(recsLoadedMsg{source: "AniList Trending", items: b.recs})
	m = upd.(Model)

	homeView := m.View()
	for _, want := range []string{"KAIDY", "MUI", "#1 SPOTLIGHT", "Frieren: Beyond Journey's End", "Trending Now", "Top Airing"} {
		if !strings.Contains(homeView, want) {
			t.Fatalf("expected Home view to contain %q, got:\n%s", want, homeView)
		}
	}

	// Auto-rotate Spotlight on tick when idle, and live-update Spotlight when moving in Grid!
	upd, _ = m.Update(spotlightTickMsg{})
	m = upd.(Model)
	if m.spotlightIdx != 1 || !strings.Contains(m.View(), "#2 SPOTLIGHT") || !strings.Contains(m.View(), "Dan Da Dan") {
		t.Fatalf("expected spotlight tick to advance to #2 Dan Da Dan, got idx=%d", m.spotlightIdx)
	}
	m, _ = sendKey(m, "right") // move in Grid to Dan Da Dan (#02)
	if !strings.Contains(m.View(), "#02 TRENDING") {
		t.Fatalf("expected moving in Grid to live-update Hero banner to #02 TRENDING")
	}
	m, _ = sendKey(m, "left") // back to Frieren (#01) before opening Watch page

	// Press Enter on selected grid card -> opens Anikoto Watch / Episode Grid page.
	m, _ = sendKey(m, "enter")
	if m.page != PageWatch {
		t.Fatalf("expected PageWatch after Enter on card, got %v", m.page)
	}
	sub, dub, pid, pname, _ := b.FetchEpisodes(context.Background(), m.watchAnime)
	det, _ := b.FetchDetails(context.Background(), m.watchAnime)
	det.ProviderID = pid
	det.ProviderName = pname
	upd, _ = m.Update(watchLoadedMsg{
		animeID:      animeKey(m.watchAnime),
		details:      det,
		sub:          sub,
		dub:          dub,
		providerID:   pid,
		providerName: pname,
	})
	m = upd.(Model)

	watchView := m.View()
	if !strings.Contains(watchView, "SUB (3)") || !strings.Contains(watchView, "DUB (1)") || !strings.Contains(watchView, "Source: anikoto") {
		t.Fatalf("expected Watch episode grid with SUB/DUB and source badge, got:\n%s", watchView)
	}

	// Move right across episode tiles and press Enter -> returns ActionPlay for Ep 2.
	m, _ = sendKey(m, "right")
	m, _ = sendKey(m, "enter")
	res := m.Result()
	if res.Kind != tui.ActionPlay || res.Playback == nil || res.Playback.Episode.Number != 2 {
		t.Fatalf("expected ActionPlay Ep 2, got %+v", res)
	}

	// Live theme cycling with 'c' updates and persists theme.
	prevTheme := m.settings.Theme
	m.page = PageHome
	m, _ = sendKey(m, "c")
	if m.settings.Theme == prevTheme || len(b.saved) == 0 {
		t.Fatalf("expected 'c' to cycle and persist theme, stayed %q", m.settings.Theme)
	}

	// Settings studio renders all 18 themes & preferences cleanly (including -web in CLI hint).
	m, _ = sendKey(m, "4")
	sView := m.View()
	if !strings.Contains(sView, "18 Built-in Themes") || !strings.Contains(sView, "Default Launch Mode") || !strings.Contains(sView, "-web") {
		t.Fatalf("expected Settings studio view with -web, got:\n%s", sView)
	}

	// Kitty/Konsole clear emits both wildcard d=a/d=A AND explicit per-ID slot deletes (42, 100.., 200..).
	m.proto = cover.ProtocolKitty
	m.page = PageSettings
	sv := m.View()
	if !strings.HasPrefix(sv, cover.ClearKitty(0)) || !strings.Contains(sv, cover.ClearKitty(42)) || !strings.Contains(sv, cover.ClearKitty(100)) || !strings.Contains(sv, cover.ClearKitty(200)) {
		t.Fatalf("expected Settings view to emit per-slot Kitty clear sequences for Konsole compatibility")
	}

	// Synopsis HTML tag cleanup removes <br><br> cleanly.
	if got := cleanSynopsis("Hello<br><br><i>World</i> &amp; more"); got != "Hello World & more" {
		t.Fatalf("cleanSynopsis failed: got %q", got)
	}

	// Action menu ('m') and Tracker Edit modal ('e') open and close cleanly.
	m.page = PageHome
	m, _ = sendKey(m, "m")
	if !m.showActionMenu || !strings.Contains(m.View(), "Edit Tracker") {
		t.Fatalf("expected Action Menu open on 'm'")
	}
	m, _ = sendKey(m, "esc")
	m, _ = sendKey(m, "e")
	if m.editModal == nil || !strings.Contains(m.View(), "Edit Tracker") {
		t.Fatalf("expected Tracker Edit modal open on 'e'")
	}
	m, _ = sendKey(m, "esc")

	// Quick download ('d') from Home queues episode directly.
	m, _ = sendKey(m, "d")
	if len(b.dm.Snapshots()) == 0 {
		t.Fatalf("expected 'd' on Home card to queue a download")
	}
}
