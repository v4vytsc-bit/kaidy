package tui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

type mockBackend struct {
	lib      LibrarySnapshot
	settings SettingsState
	saved    []SettingsState
	dlMgr    *downloader.Manager
	themeDir string
}

func (b *mockBackend) LoadLibrary() LibrarySnapshot             { return b.lib }
func (b *mockBackend) LibraryUpdates() <-chan LibrarySnapshot   { return nil }
func (b *mockBackend) LoadSettings() SettingsState              { return b.settings }
func (b *mockBackend) SaveSettings(s SettingsState) error       { b.settings = s; b.saved = append(b.saved, s); return nil }
func (b *mockBackend) DownloadManager() *downloader.Manager     { return b.dlMgr }
func (b *mockBackend) CoverRenderer() *cover.Renderer           { return nil }
func (b *mockBackend) ThemeConfigDir() string                   { return b.themeDir }
func (b *mockBackend) Version() string                          { return "1.0.0-test" }
func (b *mockBackend) ContinueLast() (*AnimeItem, int, bool)    { return nil, 0, false }
func (b *mockBackend) UpdateProgress(context.Context, AnimeItem, int) error {
	return nil
}
func (b *mockBackend) FetchDetails(_ context.Context, item AnimeItem) (AnimeItem, error) {
	item.Description = "An epic adventure."
	item.Genres = []string{"Adventure", "Fantasy"}
	return item, nil
}
func (b *mockBackend) SearchTracked(_ context.Context, query string) ([]AnimeItem, error) {
	return []AnimeItem{
		{
			ID:            "al:21",
			AnilistID:     21,
			MalID:         21,
			Title:         "One Piece",
			Format:        "TV",
			Status:        "RELEASING",
			Score:         8.8,
			TotalEpisodes: 1122,
			IsTracked:     true,
		},
	}, nil
}
func (b *mockBackend) SearchProviders(_ context.Context, query, mode string) ([]AnimeItem, error) {
	return b.SearchTracked(context.Background(), query)
}
func (b *mockBackend) FetchEpisodes(_ context.Context, item AnimeItem) ([]EpisodeItem, []EpisodeItem, string, string, error) {
	sub := []EpisodeItem{
		{Number: 1, Label: "1", Mode: "sub"},
		{Number: 12, Label: "12.5", Mode: "sub"},
		{Number: 1122, Label: "1122", Mode: "sub"},
	}
	dub := []EpisodeItem{
		{Number: 1, Label: "1", Mode: "dub"},
		{Number: 1085, Label: "1085", Mode: "dub"},
	}
	return sub, dub, "anipm::one-piece", "anipm", nil
}

func newTestMockBackend(t *testing.T) *mockBackend {
	t.Helper()
	dl := downloader.NewManager(downloader.Options{
		BaseDir: t.TempDir(),
	})
	t.Cleanup(dl.Close)
	return &mockBackend{
		lib: LibrarySnapshot{
			Watching: []AnimeItem{
				{
					ID:             "al:154587",
					AnilistID:      154587,
					Title:          "Frieren: Beyond Journey's End",
					TotalEpisodes:  28,
					Progress:       10,
					Score:          9.1,
					Format:         "TV",
					Status:         "FINISHED",
					HasNewEpisodes: true,
					IsTracked:      true,
				},
			},
			TrackerLabel:  "AniList",
			ProviderLabel: "anipm, anikoto",
		},
		settings: SettingsState{
			SubOrDub:       "sub",
			SubStyle:       "ask",
			ImageProtocol:  "ascii",
			Theme:          "kaizen",
			Provider:       "stacked",
			TrackingRemote: "AniList",
		},
		dlMgr:    dl,
		themeDir: t.TempDir(),
	}
}

func sendKey(m Model, k string) (Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func TestSearchInputDoesNotHijackSpecialKeys(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)

	// Switch to Browse tab: empty Browse auto-focuses search bar.
	m, _ = sendKey(m, "tab")
	if m.activeTab != TabBrowse {
		t.Fatalf("expected TabBrowse, got %v", m.activeTab)
	}
	if !m.isTyping() {
		t.Fatalf("expected empty Browse tab to auto-focus search input")
	}
	// Esc blurs search, and '/' re-focuses it without inserting '/'.
	m, _ = sendKey(m, "esc")
	if m.isTyping() {
		t.Fatalf("expected Esc to blur search input")
	}
	m, _ = sendKey(m, "/")
	if !m.isTyping() {
		t.Fatalf("expected '/' to re-focus search input")
	}

	// Regression test for Kaizen's bug: typing ?, !, @, #, $, %, 1..5, d, q must stay in search input.
	for _, ch := range []string{"?", "!", "@", "#", "$", "%", "1", "2", "d", "q"} {
		m, _ = sendKey(m, ch)
	}
	if m.showHelp {
		t.Fatalf("typing '?' inside search input wrongly opened help menu")
	}
	if m.browseFocus != FocusSearch {
		t.Fatalf("typing shortcut chars inside search input stole focus: %v", m.browseFocus)
	}
	if got := m.searchInput.Value(); got != "?!@#$%12dq" {
		t.Fatalf("expected search input %q, got %q", "?!@#$%12dq", got)
	}
}

func TestBrowseFourDigitAndDecimalEpisodesAndDownloadQueue(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)

	// Move to Browse tab and simulate search results + episodes loaded.
	m, _ = sendKey(m, "tab")
	items, _ := b.SearchTracked(context.Background(), "one piece")
	next, _ := m.Update(searchDoneMsg{query: "one piece", items: items})
	m = next.(Model)

	sub, dub, pid, pname, _ := b.FetchEpisodes(context.Background(), items[0])
	next, _ = m.Update(episodesLoadedMsg{
		animeID:      items[0].ID,
		sub:          sub,
		dub:          dub,
		providerID:   pid,
		providerName: pname,
	})
	m = next.(Model)

	// Jump to Sub episodes (pane 3), move down twice to Episode 1122 (regression for Kaizen's [8:12] bug!).
	m, _ = sendKey(m, "3")
	m, _ = sendKey(m, "down") // 12.5
	if m.subEpisodes[m.subCursor].Label != "12.5" {
		t.Fatalf("expected decimal episode 12.5, got %q", m.subEpisodes[m.subCursor].Label)
	}
	m, _ = sendKey(m, "down") // 1122

	// Queue Episode 1122 for download via 'd'.
	m, _ = sendKey(m, "d")
	snaps := b.dlMgr.Snapshots()
	if len(snaps) != 1 || snaps[0].EpisodeLabel != "1122" || snaps[0].Mode != "sub" {
		t.Fatalf("expected Episode 1122 sub queued in DownloadManager, got %+v", snaps)
	}

	// Press Enter to watch Episode 1122.
	m, _ = sendKey(m, "enter")
	res := m.Result()
	if res.Kind != ActionPlay || res.Playback == nil || res.Playback.Episode.Number != 1122 || res.Playback.Episode.Label != "1122" {
		t.Fatalf("expected ActionPlay for Episode 1122, got %+v", res)
	}
}

func TestLibraryWatchAndSettingsLiveThemeSave(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)

	// Library tab: Enter on Frieren (progress 10/28) should play Episode 11.
	mPlay, _ := sendKey(m, "enter")
	res := mPlay.Result()
	if res.Kind != ActionPlay || res.Playback == nil || res.Playback.Episode.Number != 11 {
		t.Fatalf("expected ActionPlay for Ep 11, got %+v", res)
	}

	// Settings tab: toggle Theme preset and verify SaveSettings was invoked.
	m, _ = sendKey(m, "tab") // Browse
	m, _ = sendKey(m, "tab") // Downloads
	m, _ = sendKey(m, "tab") // Settings
	if m.activeTab != TabSettings {
		t.Fatalf("expected TabSettings, got %v", m.activeTab)
	}
	origTheme := m.settings.Theme
	m, _ = sendKey(m, "enter")
	if m.settings.Theme == origTheme || len(b.saved) == 0 {
		t.Fatalf("expected theme to cycle and save, orig=%q now=%q saved=%d", origTheme, m.settings.Theme, len(b.saved))
	}
}

func TestResponsiveResizeNeverPanics(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)

	sizes := [][2]int{{40, 15}, {78, 22}, {100, 30}, {160, 48}, {240, 70}}
	for _, sz := range sizes {
		next, _ := m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		m = next.(Model)
		for tab := TabLibrary; tab <= TabSettings; tab++ {
			m.activeTab = tab
			if out := m.View(); out == "" {
				t.Fatalf("empty view for tab %d at %dx%d", tab, sz[0], sz[1])
			}
		}
		m.showHelp = true
		if out := m.View(); out == "" {
			t.Fatalf("empty help overlay at %dx%d", sz[0], sz[1])
		}
		m.showHelp = false
	}
}
