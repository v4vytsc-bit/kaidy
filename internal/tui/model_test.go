package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

type mockBackend struct {
	lib             LibrarySnapshot
	settings        SettingsState
	saved           []SettingsState
	sources         SourcesState
	savedSources    []SourcesState
	resetStatsCalls int
	savedEnts       []TrackerEntryUpdate
	openedURL       []AnimeItem
	fetchEpCalls    int
	privateMode     bool
	updateAvailable string
	updateCh        chan string
	probeFn         func(string) WebProbeResult
	recSource       string
	recItems        []AnimeItem
	dlMgr           *downloader.Manager
	themeDir        string
}

func (b *mockBackend) LoadLibrary() LibrarySnapshot             { return b.lib }
func (b *mockBackend) LibraryUpdates() <-chan LibrarySnapshot   { return nil }
func (b *mockBackend) LoadSettings() SettingsState              { return b.settings }
func (b *mockBackend) SaveSettings(s SettingsState) error       { b.settings = s; b.saved = append(b.saved, s); return nil }
func (b *mockBackend) LoadSources() SourcesState                { return b.sources }
func (b *mockBackend) SaveSources(s SourcesState) error {
	b.sources = s
	b.savedSources = append(b.savedSources, s)
	return nil
}
func (b *mockBackend) ResetSourceStats() error {
	b.resetStatsCalls++
	return nil
}
func (b *mockBackend) ProbeWebSource(_ context.Context, rawURL string) WebProbeResult {
	if b.probeFn != nil {
		return b.probeFn(rawURL)
	}
	return WebProbeResult{OK: false, URL: rawURL, Reason: "no mock probe configured"}
}
func (b *mockBackend) DownloadManager() *downloader.Manager     { return b.dlMgr }
func (b *mockBackend) CoverRenderer() *cover.Renderer           { return nil }
func (b *mockBackend) ThemeConfigDir() string                   { return b.themeDir }
func (b *mockBackend) Version() string                          { return "1.1.0-test" }
func (b *mockBackend) AvailableUpdate() string                  { return b.updateAvailable }
func (b *mockBackend) UpdateNotices() <-chan string             { return b.updateCh }
func (b *mockBackend) PrivateMode() bool                        { return b.privateMode }
func (b *mockBackend) StartTab() string                         { return "" }
func (b *mockBackend) Recommendations(_ context.Context) (string, []AnimeItem) {
	return b.recSource, b.recItems
}
func (b *mockBackend) ContinueLast() (*AnimeItem, int, bool)    { return nil, 0, false }
func (b *mockBackend) UpdateProgress(context.Context, AnimeItem, int) error {
	return nil
}
func (b *mockBackend) SaveTrackerEntry(_ context.Context, upd TrackerEntryUpdate) error {
	b.savedEnts = append(b.savedEnts, upd)
	return nil
}
func (b *mockBackend) OpenInBrowser(item AnimeItem) error {
	b.openedURL = append(b.openedURL, item)
	return nil
}
func (b *mockBackend) FetchDetails(_ context.Context, item AnimeItem) (AnimeItem, error) {
	item.Description = "An epic adventure."
	item.Genres = []string{"Adventure", "Fantasy"}
	item.CommunityScore = 8.9
	item.MetaSource = "AniList"
	item.Rating = "PG-13"
	item.Studios = []string{"Madhouse"}
	item.Season = "FALL"
	item.Year = 2023
	item.DetailsLoaded = true
	item.Related = []RelatedAnime{
		{
			RelationType:  "SEQUEL",
			AnilistID:     182255,
			MalID:         59978,
			Title:         "Frieren Season 2",
			EnglishTitle:  "Frieren Season 2",
			RomajiTitle:   "Sousou no Frieren 2",
			Format:        "TV",
			TotalEpisodes: 24,
			Year:          2026,
			Score:         8.8,
		},
		{
			RelationType:  "SIDE STORY",
			AnilistID:     999001,
			Title:         "Frieren Special",
			EnglishTitle:  "Frieren Special",
			RomajiTitle:   "Sousou no Frieren Special",
			Format:        "SPECIAL",
			TotalEpisodes: 1,
			Year:          2024,
			Score:         7.9,
		},
	}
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
	b.fetchEpCalls++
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
					EnglishTitle:   "Frieren: Beyond Journey's End",
					RomajiTitle:    "Sousou no Frieren",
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
			Theme:             "kaizen",
			Provider:          "stacked",
			TrackingRemote:    "AniList",
			HideMatureContent:        true,
			PercentageToMarkComplete: 85,
			MpvPlaybackStartTimeout:  20,
			ProviderOrderMode:        "auto",
			DownloadDir:              "$HOME/Videos/kaidy",
		},
		sources: SourcesState{
			OrderMode: "auto",
			Sources: []SourceEntry{
				{Name: "anipm", Enabled: true, AvgLatencyMs: 240, Successes: 5, SuccessRate: 100, Healthy: true},
				{Name: "anikoto", Enabled: true, AvgLatencyMs: 520, Successes: 3, SuccessRate: 100, Healthy: true},
			},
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

	// Launching with a populated library starts on Browse with search bar focused so library isn't exposed.
	if m.activeTab != TabBrowse {
		t.Fatalf("expected initial activeTab TabBrowse, got %v", m.activeTab)
	}
	if !m.isTyping() {
		t.Fatalf("expected Browse startup homepage to auto-focus search input")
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

	// Starts on Browse tab; simulate search results + episodes loaded.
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

	// Switch from Browse homepage to Library tab.
	m, _ = sendKey(m, "tab")
	if m.activeTab != TabLibrary {
		t.Fatalf("expected TabLibrary, got %v", m.activeTab)
	}

	// Library tab: Enter on Frieren (progress 10/28) opens Action Menu; option 1 plays Ep 11.
	mModal, _ := sendKey(m, "enter")
	if mModal.actionModal == nil {
		t.Fatalf("expected Enter on library anime to open actionModal")
	}
	mPlay, _ := sendKey(mModal, "1")
	res := mPlay.Result()
	if res.Kind != ActionPlay || res.Playback == nil || res.Playback.Episode.Number != 11 {
		t.Fatalf("expected ActionPlay for Ep 11 from action menu, got %+v", res)
	}

	// Quick 'w' still launches Watch immediately.
	mQuick, _ := sendKey(m, "w")
	if mQuick.Result().Kind != ActionPlay || mQuick.Result().Playback.Episode.Number != 11 {
		t.Fatalf("expected 'w' quick-watch for Ep 11, got %+v", mQuick.Result())
	}

	// Settings tab: toggle Theme preset and verify SaveSettings was invoked.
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
		for tab := TabBrowse; tab <= TabSettings; tab++ {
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

func TestActionModalAndFullEntryEditor(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m, _ = sendKey(m, "tab") // Library

	// Open action modal via Enter, choose 3 (Edit Entry).
	m, _ = sendKey(m, "enter")
	if m.actionModal == nil {
		t.Fatalf("expected actionModal open")
	}
	m, _ = sendKey(m, "3")
	if m.editModal == nil {
		t.Fatalf("expected editModal open after choosing Edit Entry")
	}

	// Field 1 is Episodes Watched (starts at 10). Step +2 -> 12, then -1 -> 11.
	m, _ = sendKey(m, "+")
	m, _ = sendKey(m, "+")
	m, _ = sendKey(m, "-")
	if m.editModal.progress != 11 {
		t.Fatalf("expected progress 11, got %d", m.editModal.progress)
	}

	// Move up to Field 0 (Status), cycle CURRENT -> PLANNING -> COMPLETED.
	m, _ = sendKey(m, "up")
	m, _ = sendKey(m, "+") // PLANNING
	m, _ = sendKey(m, "+") // COMPLETED
	if m.editModal.status != "COMPLETED" {
		t.Fatalf("expected status COMPLETED, got %s", m.editModal.status)
	}

	// Move to Field 2 (Score, starts at 9.1), add +0.5 -> 9.5.
	m, _ = sendKey(m, "down")
	m, _ = sendKey(m, "down")
	m, _ = sendKey(m, "+")
	if m.editModal.score != 9.5 {
		t.Fatalf("expected score 9.5, got %v", m.editModal.score)
	}

	// Move to Field 3 (Rewatches, starts at 0), add +1 -> 1.
	m, _ = sendKey(m, "down")
	m, _ = sendKey(m, "+")
	if m.editModal.repeat != 1 {
		t.Fatalf("expected repeat 1, got %d", m.editModal.repeat)
	}

	// Move to Field 4 (Start Date), set today via 't'.
	m, _ = sendKey(m, "down")
	m, _ = sendKey(m, "t")
	if m.editModal.startedAt.IsZero() {
		t.Fatalf("expected Start Date set to today")
	}

	// Press 's' to save & execute returned Cmd.
	var cmd tea.Cmd
	m, cmd = sendKey(m, "s")
	if m.editModal != nil {
		t.Fatalf("expected editModal closed on save")
	}
	if cmd == nil {
		t.Fatalf("expected save command to be returned")
	}
	// Run command (in batch, execute and feed result if entrySavedMsg).
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c != nil {
				if r := c(); r != nil {
					next, _ := m.Update(r)
					m = next.(Model)
				}
			}
		}
	}

	if len(b.savedEnts) != 1 {
		t.Fatalf("expected 1 SaveTrackerEntry call, got %d", len(b.savedEnts))
	}
	saved := b.savedEnts[0]
	if saved.Progress != 11 || saved.Status != "COMPLETED" || saved.Score != 9.5 || saved.Repeat != 1 || saved.StartedAt.IsZero() {
		t.Fatalf("unexpected saved TrackerEntryUpdate: %+v", saved)
	}
}

func TestMouseClickOpensAnimeActionMenu(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m, _ = sendKey(m, "tab") // Library

	// Clicking row Y=6 (first library row, already selected at libCursor=0) opens Action Menu.
	next, _ := m.Update(tea.MouseMsg{
		X:      10,
		Y:      6,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	m = next.(Model)
	if m.actionModal == nil {
		t.Fatalf("expected clicking selected anime row to open actionModal")
	}
	if out := m.View(); out == "" {
		t.Fatalf("expected non-empty actionModal render")
	}
}

func TestLibrarySynopsisAndCommunityScoreLoaded(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	m = next.(Model)

	// Switch from Browse homepage to Library tab; onTabEntered loads cover/details lazily.
	var cmd tea.Cmd
	m, cmd = sendKey(m, "tab")
	if m.activeTab != TabLibrary {
		t.Fatalf("expected TabLibrary, got %v", m.activeTab)
	}
	if cmd == nil {
		t.Fatalf("expected switching to TabLibrary to return async cover/details commands")
	}

	// Execute returned batch and feed messages into Model.
	runBatch := func(c tea.Cmd) {
		if c == nil {
			return
		}
		msg := c()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					if res := sub(); res != nil {
						upd, _ := m.Update(res)
						m = upd.(Model)
					}
				}
			}
		} else if msg != nil {
			upd, _ := m.Update(msg)
			m = upd.(Model)
		}
	}
	runBatch(cmd)

	view := m.libInfo.View(cover.ProtocolASCII)
	for _, want := range []string{"8.9 (AL)", "Madhouse", "Yours: 9.1/10", "An epic adventure.", "Synopsis (AniList)"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in Library InfoBox view:\n%s", want, view)
		}
	}

	// Verify Settings cycles Synopsis & Score Source (auto -> anilist -> myanimelist).
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Synopsis & Score Source")
	m, _ = sendKey(m, "enter")
	if m.settings.MetadataSource != "anilist" {
		t.Fatalf("expected MetadataSource 'anilist', got %q", m.settings.MetadataSource)
	}
	m, _ = sendKey(m, "enter")
	if m.settings.MetadataSource != "myanimelist" {
		t.Fatalf("expected MetadataSource 'myanimelist', got %q", m.settings.MetadataSource)
	}
}

func TestRelatedAnimeInfoBoxAndJump(t *testing.T) {
	b := newTestMockBackend(t)
	// Put a tracked copy of Frieren Season 2 in Planning so jumping preserves progress/status.
	b.lib.Planning = []AnimeItem{
		{
			ID:           "al:182255",
			AnilistID:    182255,
			MalID:        59978,
			Title:        "Frieren Season 2",
			ListStatus:   "PLANNING",
			ListCategory: "Planning",
			Progress:     3,
			Score:        8.5,
			IsTracked:    true,
		},
	}

	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 42})
	m = next.(Model)

	// Switch from Browse to Library tab and load initial details for Library selection (tea.Batch may unwrap single command).
	var cmd tea.Cmd
	m, cmd = sendKey(m, "tab")
	if cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					if res := sub(); res != nil {
						upd, _ := m.Update(res)
						m = upd.(Model)
					}
				}
			}
		} else if msg != nil {
			upd, _ := m.Update(msg)
			m = upd.(Model)
		}
	}

	view := m.libInfo.View(cover.ProtocolASCII)
	for _, want := range []string{"Related Anime (2)", "[SEQUEL] Frieren Season 2", "press R to open"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in InfoBox view:\n%s", want, view)
		}
	}

	// Open Related Anime modal via 'R'.
	m, _ = sendKey(m, "R")
	if m.relatedModal == nil || len(m.relatedModal.items) != 2 {
		t.Fatalf("expected relatedModal with 2 items, got %+v", m.relatedModal)
	}
	if out := m.View(); !strings.Contains(out, "Frieren Season 2") {
		t.Fatalf("expected Frieren Season 2 in relatedModal view")
	}

	// Select first related item (Sequel) and confirm with Enter -> jumps to Browse and keeps Planning progress.
	m, browseCmd := sendKey(m, "enter")
	if m.relatedModal != nil {
		t.Fatalf("expected relatedModal closed after selection")
	}
	if m.activeTab != TabBrowse || m.selectedAnime == nil {
		t.Fatalf("expected activeTab=TabBrowse and selectedAnime set")
	}
	if m.selectedAnime.AnilistID != 182255 || m.selectedAnime.Progress != 3 || m.selectedAnime.Score != 8.5 {
		t.Fatalf("expected tracked Planning entry inherited, got %+v", *m.selectedAnime)
	}
	if browseCmd == nil {
		t.Fatalf("expected Browse episode/details load command")
	}
}

func TestAgeRatingAndPlayerSettingsFlow(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 42})
	m = next.(Model)

	// Verify age rating renders in Library InfoBox when loaded.
	if res := m.loadLibrarySelectionCmd()(); res != nil {
		if bmsg, ok := res.(tea.BatchMsg); ok {
			for _, sub := range bmsg {
				if sub != nil {
					if r := sub(); r != nil {
						upd, _ := m.Update(r)
						m = upd.(Model)
					}
				}
			}
		} else {
			upd, _ := m.Update(res)
			m = upd.(Model)
		}
	}
	if !strings.Contains(m.libInfo.View(cover.ProtocolASCII), "PG-13") {
		t.Fatalf("expected PG-13 rating in InfoBox")
	}

	// Verify Video Player setting toggles cleanly.
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Video Player")
	m, _ = sendKey(m, "enter")
	if m.settings.Player != "vlc" {
		t.Fatalf("expected Player 'vlc', got %q", m.settings.Player)
	}

	// Verify Settings tab scrolls cleanly on short terminals so bottom rows remain visible.
	m.activeTab = TabSettings
	nextSz, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 18})
	m = nextSz.(Model)
	m.settingsCursor = len(settingsRows) - 1
	if sView := m.renderSettingsTab(); !strings.Contains(sView, settingsRows[len(settingsRows)-1].label) {
		t.Fatalf("expected last setting %q visible when scrolled on compact height:\n%s",
			settingsRows[len(settingsRows)-1].label, sView)
	}
}

func TestLibraryFrontPageHidesMatureContentByDefault(t *testing.T) {
	b := newTestMockBackend(t)
	b.lib.Watching = append(b.lib.Watching,
		AnimeItem{ID: "al:990", AnilistID: 990, Title: "Mature Adult Title", IsAdult: true, Rating: "18+"},
		AnimeItem{ID: "al:991", AnilistID: 991, Title: "Genre Tagged Title", Genres: []string{"Action", "Hentai"}},
	)
	m := NewModel(b)

	// Startup homepage must open on Browse and never expose personal library titles upfront.
	if m.activeTab != TabBrowse {
		t.Fatalf("expected startup homepage TabBrowse, got %v", m.activeTab)
	}
	homeView := m.View()
	for _, hidden := range []string{"Frieren: Beyond Journey's End", "Mature Adult Title", "Genre Tagged Title"} {
		if strings.Contains(homeView, hidden) {
			t.Fatalf("expected startup Browse homepage not to expose library entry %q", hidden)
		}
	}

	// Default HideMatureContent=true hides both mature items from the Library view & pill counts.
	items := m.filteredLibraryItems()
	if len(items) != 1 || items[0].Title != "Frieren: Beyond Journey's End" {
		t.Fatalf("expected only non-mature entry visible, got %+v", items)
	}
	libView := m.renderLibraryTab()
	if strings.Contains(libView, "Mature Adult Title") || strings.Contains(libView, "Genre Tagged Title") {
		t.Fatalf("expected mature titles hidden in Library front page view")
	}
	if !strings.Contains(libView, "Watching (1)") {
		t.Fatalf("expected visible Watching count = 1 in pill bar, got:\n%s", libView)
	}

	// Toggling Hide Mature Content OFF in Settings reveals them live.
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Hide Mature Content")
	m, _ = sendKey(m, "enter")
	if m.settings.HideMatureContent {
		t.Fatal("expected HideMatureContent toggled to false")
	}
	if got := len(m.filteredLibraryItems()); got != 3 {
		t.Fatalf("expected all 3 items visible when HideMatureContent=false, got %d", got)
	}
}

func TestAnimeTitleLanguageToggleUpdatesRelatedAnimeLive(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 42})
	m = next.(Model)

	if m.settings.AnimeNameLanguage != "english" {
		t.Fatalf("expected default AnimeNameLanguage 'english', got %q", m.settings.AnimeNameLanguage)
	}

	// Switch to Library tab and load details (cover + related anime).
	var cmd tea.Cmd
	m, cmd = sendKey(m, "tab")
	if cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					if res := sub(); res != nil {
						upd, _ := m.Update(res)
						m = upd.(Model)
					}
				}
			}
		} else if msg != nil {
			upd, _ := m.Update(msg)
			m = upd.(Model)
		}
	}
	if !strings.Contains(m.libInfo.View(cover.ProtocolASCII), "[SEQUEL] Frieren Season 2") {
		t.Fatalf("expected English related title in InfoBox initially")
	}

	// Toggle Anime Title Language from english -> romaji.
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Anime Title Language")
	m, _ = sendKey(m, "enter")
	if m.settings.AnimeNameLanguage != "romaji" {
		t.Fatalf("expected AnimeNameLanguage 'romaji', got %q", m.settings.AnimeNameLanguage)
	}
	if len(b.saved) == 0 || b.saved[len(b.saved)-1].AnimeNameLanguage != "romaji" {
		t.Fatalf("expected SaveSettings called with AnimeNameLanguage='romaji'")
	}

	// Library list, InfoBox Related Anime, and Related Modal must now display Romaji titles live.
	m.activeTab = TabLibrary
	libView := m.renderLibraryTab()
	if !strings.Contains(libView, "Sousou no Frieren") {
		t.Fatalf("expected Romaji title in Library table after toggle:\n%s", libView)
	}
	infoView := m.libInfo.View(cover.ProtocolASCII)
	if !strings.Contains(infoView, "[SEQUEL] Sousou no Frieren 2") || !strings.Contains(infoView, "[SIDE STORY] Sousou no Frieren Special") {
		t.Fatalf("expected Romaji related titles in InfoBox after toggle:\n%s", infoView)
	}
	m, _ = sendKey(m, "R")
	if m.relatedModal == nil {
		t.Fatalf("expected relatedModal opened")
	}
	if modalOut := m.View(); !strings.Contains(modalOut, "Sousou no Frieren 2") {
		t.Fatalf("expected Romaji related title in relatedModal:\n%s", modalOut)
	}
}

func TestUpcomingRelatedAnimeBadgeAndSkipsEpisodeScrape(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 130, Height: 42})
	m = next.(Model)

	m.activeTab = TabLibrary
	item := b.lib.Watching[0]
	item.DetailsLoaded = true
	item.Description = "Main story synopsis."
	item.Related = []RelatedAnime{
		{
			RelationType: "SEQUEL",
			AnilistID:    990001,
			Title:        "Future Sequel",
			EnglishTitle: "Future Sequel",
			Format:       "TV",
			Status:       "NOT_YET_RELEASED",
			Year:         2028,
		},
	}
	m.library.Watching[0] = item
	m.syncLibrarySelection()

	if info := m.libInfo.View(cover.ProtocolASCII); !strings.Contains(info, "Upcoming") {
		t.Fatalf("expected Upcoming badge in InfoBox Related Anime, got:\n%s", info)
	}

	m, _ = sendKey(m, "R")
	if m.relatedModal == nil {
		t.Fatalf("expected relatedModal opened")
	}
	if modalOut := m.View(); !strings.Contains(modalOut, "Upcoming") {
		t.Fatalf("expected Upcoming badge in relatedModal, got:\n%s", modalOut)
	}

	b.fetchEpCalls = 0
	m, browseCmd := sendKey(m, "enter")
	if m.activeTab != TabBrowse {
		t.Fatalf("expected TabBrowse after selecting upcoming related anime, got %v", m.activeTab)
	}
	if m.browseFocus != FocusInfoBox {
		t.Fatalf("expected FocusInfoBox for upcoming anime, got %v", m.browseFocus)
	}
	if !strings.Contains(m.statusMsg, "Upcoming") {
		t.Fatalf("expected Upcoming status notice, got %q", m.statusMsg)
	}
	if browseCmd != nil {
		msg := browseCmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub != nil {
					if r := sub(); r != nil {
						upd, _ := m.Update(r)
						m = upd.(Model)
					}
				}
			}
		} else if msg != nil {
			upd, _ := m.Update(msg)
			m = upd.(Model)
		}
	}
	if b.fetchEpCalls != 0 {
		t.Fatalf("expected FetchEpisodes not called for NOT_YET_RELEASED anime, got %d calls", b.fetchEpCalls)
	}
}

func TestActionModalExpandedOptionsAndBorderAlignment(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m, _ = sendKey(m, "tab") // Library

	// Open Action Menu on Frieren (default SubOrDub="sub").
	m, _ = sendKey(m, "enter")
	if m.actionModal == nil {
		t.Fatalf("expected actionModal open")
	}
	if len(m.actionModal.options) < 9 {
		t.Fatalf("expected expanded action options (>=9), got %d", len(m.actionModal.options))
	}
	modalView := m.actionModal.render(m.styles, 100, 30)
	if strings.Contains(modalView, "Move to Planning") || strings.Contains(modalView, "CURRENT") {
		t.Fatalf("did not expect Move to Planning or CURRENT in ActionModal:\n%s", modalView)
	}
	if !strings.Contains(modalView, "Continue Ep") || !strings.Contains(modalView, "WATCHING") {
		t.Fatalf("expected Continue Ep and WATCHING in ActionModal:\n%s", modalView)
	}

	// Verify exact uniform width across every rendered line (zero border disruption) at 80 and 120 cols.
	for _, w := range []int{80, 120} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		m = next.(Model)
		out := m.View()
		for i, line := range strings.Split(out, "\n") {
			if lw := lipgloss.Width(line); lw != w {
				t.Fatalf("width=%d line %d width mismatch: got %d want %d (%q)", w, i, lw, w, line)
			}
		}
	}

	// Option 4 ('4') launches Watch Alternate Audio (dub when default is sub).
	mAlt, _ := sendKey(m, "4")
	res := mAlt.Result()
	if res.Kind != ActionPlay || res.Playback == nil || res.Playback.Episode.Mode != "dub" {
		t.Fatalf("expected option 4 to launch alternate 'dub' audio playback, got %+v", res)
	}

	// Option 5 ('5') triggers tracker progress increment (+1) directly from the open modal.
	mInc, incCmd := sendKey(m, "5")
	if incCmd == nil || !strings.Contains(mInc.loadMsg, "Updating") {
		t.Fatalf("expected option 5 to trigger progress increment, loadMsg=%q", mInc.loadMsg)
	}
}

func TestTopNavTabsOrder(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	hdr := m.renderHeader()
	if !strings.Contains(hdr, "Watch") || !strings.Contains(hdr, "Library") || !strings.Contains(hdr, "Downloads") || !strings.Contains(hdr, "Settings") {
		t.Fatalf("expected Watch / Library / Downloads / Settings tabs in header, got %q", hdr)
	}
	if strings.Contains(hdr, "Watchlist") {
		t.Fatalf("did not expect Watchlist in header, got %q", hdr)
	}
	m, _ = sendKey(m, "tab") // Library
	if m.activeTab != TabLibrary {
		t.Fatalf("expected TabLibrary, got %v", m.activeTab)
	}
	m, _ = sendKey(m, "tab") // Downloads
	if m.activeTab != TabDownloads {
		t.Fatalf("expected TabDownloads, got %v", m.activeTab)
	}
	m, _ = sendKey(m, "tab") // Settings
	if m.activeTab != TabSettings {
		t.Fatalf("expected TabSettings, got %v", m.activeTab)
	}
	m, _ = sendKey(m, "tab") // Watch
	if m.activeTab != TabBrowse {
		t.Fatalf("expected TabBrowse after cycling 4 tabs, got %v", m.activeTab)
	}
}

func TestUIScaleLiveSwitchAndRowStride(t *testing.T) {
	b := newTestMockBackend(t)
	b.settings.UIScale = "normal"
	m := NewModel(b)
	if m.listRowStride() != 1 {
		t.Fatalf("expected normal listRowStride=1, got %d", m.listRowStride())
	}

	// Navigate to Settings and toggle UI Scale row (index 1).
	m.activeTab = TabSettings
	m.searchInput.Blur()
	m, _ = sendKey(m, "down") // UI Scale row
	m, _ = sendKey(m, "enter")
	if m.settings.UIScale != "large" || m.listRowStride() != 2 {
		t.Fatalf("expected UI Scale -> large (stride=2), got scale=%q stride=%d", m.settings.UIScale, m.listRowStride())
	}
	if len(b.saved) == 0 || b.saved[len(b.saved)-1].UIScale != "large" {
		t.Fatalf("expected UIScale=large saved to backend, got %+v", b.saved)
	}

	m, _ = sendKey(m, "enter")
	if m.settings.UIScale != "compact" || m.listRowStride() != 1 {
		t.Fatalf("expected UI Scale -> compact (stride=1), got scale=%q stride=%d", m.settings.UIScale, m.listRowStride())
	}
}

func settingRowIndex(t *testing.T, label string) int {
	t.Helper()
	for i, r := range settingsRows {
		if r.label == label {
			return i
		}
	}
	t.Fatalf("setting row %q not found", label)
	return 0
}

func TestSetupWizardModelNavigationAndSave(t *testing.T) {
	sm := NewSetupModel(SetupWizardOptions{
		Player:               "mpv",
		SubOrDub:             "sub",
		StreamQuality:        "best",
		AnimeNameLanguage:    "english",
		Theme:                "kaizen",
		UIScale:              "normal",
		HideMatureContent:    true,
		HideRestrictedCovers: true,
		DiscordPresence:      true,
		DiscordDisableAdult:  true,
		StartMenuIcon:        false,
	})
	if sm.Result().TrackingRemote != "anilist+myanimelist" {
		t.Fatalf("expected default TrackingRemote='anilist+myanimelist', got %q", sm.Result().TrackingRemote)
	}
	if !sm.Result().DiscordPresence || !sm.Result().DiscordDisableAdult {
		t.Fatalf("expected DiscordPresence=true and DiscordDisableAdult=true seeded, got %+v", sm.Result())
	}
	if sm.Result().StartMenuIcon {
		t.Fatalf("expected StartMenuIcon default false")
	}

	// Row 0: Tracker Account walkthrough mentions AniList & MyAnimeList.
	trackerView := sm.View()
	if !strings.Contains(trackerView, "AniList + MyAnimeList") || !strings.Contains(trackerView, "MyAnimeList") {
		t.Fatalf("expected dual tracker & MyAnimeList walkthrough in Setup Wizard:\n%s", trackerView)
	}
	if strings.Contains(trackerView, "Stream Quality") || strings.Contains(trackerView, "Content Mode") {
		t.Fatalf("expected Stream Quality and Content Mode hidden from Setup Wizard:\n%s", trackerView)
	}

	// Move down 5 rows to UI Scale (row 5) and cycle to "large".
	for i := 0; i < 5; i++ {
		next, _ := sm.Update(tea.KeyMsg{Type: tea.KeyDown})
		sm = next.(SetupModel)
	}
	next, _ := sm.Update(tea.KeyMsg{Type: tea.KeyRight})
	sm = next.(SetupModel)
	if sm.Result().UIScale != "large" {
		t.Fatalf("expected UIScale -> large, got %q", sm.Result().UIScale)
	}
	if scaleView := sm.View(); !strings.Contains(scaleView, "Ctrl+=") {
		t.Fatalf("expected Ctrl+= font zoom guidance in UI Scale walkthrough:\n%s", scaleView)
	}

	// Move down 3 rows to Discord Presence (row 8) and cycle ON (Hide 18+) -> ON (All Anime) -> OFF.
	for i := 0; i < 3; i++ {
		next, _ = sm.Update(tea.KeyMsg{Type: tea.KeyDown})
		sm = next.(SetupModel)
	}
	if view := sm.View(); !strings.Contains(view, "Discord Presence") || !strings.Contains(view, "ON (Hide 18+)") {
		t.Fatalf("expected Discord Presence ON (Hide 18+) row in Setup Wizard:\n%s", view)
	}
	next, _ = sm.Update(tea.KeyMsg{Type: tea.KeyRight})
	sm = next.(SetupModel)
	if !sm.Result().DiscordPresence || sm.Result().DiscordDisableAdult {
		t.Fatalf("expected ON (All Anime) state, got %+v", sm.Result())
	}
	if view := sm.View(); !strings.Contains(view, "ON (All Anime)") {
		t.Fatalf("expected ON (All Anime) rendered:\n%s", view)
	}
	next, _ = sm.Update(tea.KeyMsg{Type: tea.KeyRight})
	sm = next.(SetupModel)
	if sm.Result().DiscordPresence {
		t.Fatalf("expected OFF state, got %+v", sm.Result())
	}

	// Verify rendered view shows welcome title, More settings note, Discord walkthrough, and buttons cleanly.
	view := sm.View()
	if !strings.Contains(view, "First-Time Setup") || !strings.Contains(view, "More settings") || !strings.Contains(view, "Hide R-17+/18+ Covers") || !strings.Contains(view, "Discord Presence") || !strings.Contains(view, "Save & Continue") {
		t.Fatalf("unexpected Setup Wizard render:\n%s", view)
	}

	// Save with 's'.
	next, _ = sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	sm = next.(SetupModel)
	if !sm.Result().Saved || sm.Result().StreamQuality != "best" {
		t.Fatalf("expected Saved=true and preserved StreamQuality='best', got %+v", sm.Result())
	}

	// FirstRun=true shows [ Skip Login · Use Defaults ] and sets UseDefaults=true instead of Aborted.
	first := NewSetupModel(SetupWizardOptions{FirstRun: true})
	if !strings.Contains(first.View(), "Skip Login · Use Defaults") {
		t.Fatalf("expected Skip Login button on FirstRun:\n%s", first.View())
	}
	firstNext, _ := first.Update(tea.KeyMsg{Type: tea.KeyUp}) // Wrap to secondary button
	first = firstNext.(SetupModel)
	firstNext, _ = first.Update(tea.KeyMsg{Type: tea.KeyEnter})
	first = firstNext.(SetupModel)
	if !first.Result().UseDefaults || first.Result().Aborted {
		t.Fatalf("expected UseDefaults=true and Aborted=false on Skip Login button, got %+v", first.Result())
	}

	// Pressing Esc on FirstRun=true sets Aborted=true so main exits cleanly without legacy prompt.
	escFirst := NewSetupModel(SetupWizardOptions{FirstRun: true})
	escNext, _ := escFirst.Update(tea.KeyMsg{Type: tea.KeyEsc})
	escFirst = escNext.(SetupModel)
	if !escFirst.Result().Aborted || escFirst.Result().UseDefaults || escFirst.Result().Saved {
		t.Fatalf("expected Aborted=true on Esc in FirstRun, got %+v", escFirst.Result())
	}
}

func TestHideRestrictedCoversAndRevealWithV(t *testing.T) {
	b := newTestMockBackend(t)
	b.settings.HideRestrictedCovers = true
	b.lib.Watching = []AnimeItem{
		{
			ID:             "al:1001",
			AnilistID:      1001,
			Title:          "Restricted Action Show",
			Rating:         "R-17+",
			CoverURL:       "https://example.com/r17.png",
			Progress:       1,
			TotalEpisodes:  12,
			IsTracked:      true,
		},
	}

	m := NewModel(b)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = next.(Model)
	m.activeTab = TabLibrary
	m.searchInput.Blur()
	m.syncLibrarySelection()

	if !m.libInfo.IsCoverHidden() {
		t.Fatalf("expected R-17+ cover hidden initially")
	}
	if out := m.libInfo.View(cover.ProtocolASCII); !strings.Contains(out, "Cover Hidden") || !strings.Contains(out, "Press v to view") {
		t.Fatalf("expected Cover Hidden placeholder in Watchlist InfoBox:\n%s", out)
	}

	// Action Menu offers View Hidden Cover (v).
	mModal, _ := sendKey(m, "enter")
	if mModal.actionModal == nil {
		t.Fatalf("expected actionModal open")
	}
	if modalView := mModal.View(); !strings.Contains(modalView, "View Hidden Cover (v)") {
		t.Fatalf("expected View Hidden Cover option in actionModal:\n%s", modalView)
	}

	// Pressing 'v' reveals the cover, and pressing 'v' again masks it.
	m, _ = sendKey(m, "v")
	if m.libInfo.IsCoverHidden() {
		t.Fatalf("expected cover revealed after pressing 'v'")
	}
	m, _ = sendKey(m, "v")
	if !m.libInfo.IsCoverHidden() {
		t.Fatalf("expected cover hidden again after second 'v'")
	}
}

func TestDiscordSettingsTogglePersists(t *testing.T) {
	b := newTestMockBackend(t)
	b.settings.DiscordPresence = true
	b.settings.DiscordDisableAdult = true

	m := NewModel(b)
	m.activeTab = TabSettings

	// Toggle Disable DRP for 18+ Anime -> OFF.
	m.settingsCursor = settingRowIndex(t, "Disable DRP for 18+ Anime")
	m, _ = sendKey(m, "enter")
	if m.settings.DiscordDisableAdult {
		t.Fatalf("expected DiscordDisableAdult toggled to false")
	}
	if len(b.saved) == 0 || b.saved[len(b.saved)-1].DiscordDisableAdult {
		t.Fatalf("expected SaveSettings called with DiscordDisableAdult=false, got %+v", b.saved)
	}

	// Toggle Discord Rich Presence (DRP) -> OFF.
	m.settingsCursor = settingRowIndex(t, "Discord Rich Presence (DRP)")
	m, _ = sendKey(m, "enter")
	if m.settings.DiscordPresence {
		t.Fatalf("expected DiscordPresence toggled to false")
	}
	if b.saved[len(b.saved)-1].DiscordPresence {
		t.Fatalf("expected SaveSettings called with DiscordPresence=false, got %+v", b.saved[len(b.saved)-1])
	}
}

func TestPostPlayModelNextEpisodeAndHomepage(t *testing.T) {
	// Stopped 10s into Ep 3 / 12: offers Next Ep (Ep 4), Resume Ep 3 (0:10), Back to Homepage, Quit.
	pm := NewPostPlayModel(PostPlayOptions{
		Title:           "Frieren",
		EpisodeNumber:   3,
		TotalEpisodes:   12,
		SubOrDub:        "sub",
		WatchedSeconds:  10,
		DurationSeconds: 1440,
		Completed:       false,
		IsLastEpisode:   false,
	})
	view := pm.View()
	for _, want := range []string{"Stopped Episode 3 at 0:10 / 24:00", "Play Next Episode (Ep 4 · SUB)", "Resume Episode 3 (from 0:10)", "Back to Homepage", "Quit Kaidy"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in post-play view:\n%s", want, view)
		}
	}

	// Pressing Esc returns to Homepage (never quits).
	nextEsc, _ := pm.Update(tea.KeyMsg{Type: tea.KeyEsc})
	pmEsc := nextEsc.(PostPlayModel)
	if pmEsc.Result().Action != PostPlayHome {
		t.Fatalf("expected Esc to return PostPlayHome, got %v", pmEsc.Result().Action)
	}

	// Pressing 'n' triggers Next Episode cleanly.
	nextN, _ := pm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	pmN := nextN.(PostPlayModel)
	if pmN.Result().Action != PostPlayNext {
		t.Fatalf("expected 'n' to return PostPlayNext, got %v", pmN.Result().Action)
	}

	// Pressing 'r' triggers Replay / Resume.
	nextR, _ := pm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	pmR := nextR.(PostPlayModel)
	if pmR.Result().Action != PostPlayReplay {
		t.Fatalf("expected 'r' to return PostPlayReplay, got %v", pmR.Result().Action)
	}
}

func TestPostPlayModelLastEpisodeRelatedAnime(t *testing.T) {
	// Final episode with related anime (released sequel + unreleased upcoming).
	pm := NewPostPlayModel(PostPlayOptions{
		Title:           "Solo Leveling",
		AnimeNameLang:   "english",
		EpisodeNumber:   12,
		TotalEpisodes:   12,
		SubOrDub:        "sub",
		WatchedSeconds:  2400,
		DurationSeconds: 2400,
		Completed:       true,
		IsLastEpisode:   true,
		Related: []RelatedAnime{
			{
				RelationType:  "SEQUEL",
				AnilistID:     176496,
				EnglishTitle:  "Solo Leveling Season 2",
				Format:        "TV",
				Status:        "FINISHED",
				TotalEpisodes: 13,
				Year:          2025,
			},
			{
				RelationType: "SIDE_STORY",
				AnilistID:    999999,
				EnglishTitle: "Future Movie",
				Format:       "MOVIE",
				Status:       "NOT_YET_RELEASED",
			},
		},
	})
	view := pm.View()
	for _, want := range []string{"Series Complete!", "Solo Leveling Season 2", "[Upcoming]", "Back to Homepage"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in last-episode view:\n%s", want, view)
		}
	}

	// Picking unreleased title (index 1 via '2') sets inline notice without closing.
	updUnreleased, cmd := pm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	pmU := updUnreleased.(PostPlayModel)
	if cmd != nil {
		t.Fatalf("expected no quit cmd when selecting unreleased title")
	}
	if !strings.Contains(pmU.View(), "not yet released") {
		t.Fatalf("expected inline unreleased notice, got:\n%s", pmU.View())
	}

	// Picking released sequel (index 0 via '1') returns PostPlayRelated with that sequel.
	updSeq, _ := pmU.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("1")})
	pmSeq := updSeq.(PostPlayModel)
	if pmSeq.Result().Action != PostPlayRelated || pmSeq.Result().Related == nil || pmSeq.Result().Related.AnilistID != 176496 {
		t.Fatalf("expected PostPlayRelated for AnilistID=176496, got %+v", pmSeq.Result())
	}

	// Empty related list displays clear fallback message + Back to Homepage.
	pmEmpty := NewPostPlayModel(PostPlayOptions{
		Title:         "Standalone Show",
		EpisodeNumber: 12,
		TotalEpisodes: 12,
		Completed:     true,
		IsLastEpisode: true,
	})
	if !strings.Contains(pmEmpty.View(), "No related anime found.") || !strings.Contains(pmEmpty.View(), "Back to Homepage") {
		t.Fatalf("expected No related anime message:\n%s", pmEmpty.View())
	}
	updHome, _ := pmEmpty.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	if updHome.(PostPlayModel).Result().Action != PostPlayHome {
		t.Fatalf("expected 'h' to return PostPlayHome")
	}
}

func TestDiscordEditorPresetsPreviewAndSave(t *testing.T) {
	b := newTestMockBackend(t)
	b.settings.DiscordPresence = true
	b.settings.DiscordDisableAdult = true
	b.settings.DiscordPreset = "full"

	m := NewModel(b)
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Edit Discord Presence (DRP)...")
	m, _ = sendKey(m, "enter")
	if m.discordEditor == nil {
		t.Fatalf("expected Edit Discord Presence (DRP)... row to open discordEditor modal")
	}

	// Verify live preview renders Playing state initially, and Tab switches to Paused preview.
	if view := m.View(); !strings.Contains(view, "LIVE DISCORD PREVIEW · Playing") || !strings.Contains(view, "Frieren: Beyond Journey's End") {
		t.Fatalf("expected Live Discord Playing preview:\n%s", view)
	}
	m, _ = sendKey(m, "tab")
	if view := m.View(); !strings.Contains(view, "LIVE DISCORD PREVIEW · Paused") {
		t.Fatalf("expected Live Discord Paused preview after Tab:\n%s", view)
	}

	// Move to Preset (index 2) and cycle Full -> Minimal -> Private.
	m, _ = sendKey(m, "down") // 1: Disable DRP for 18+
	m, _ = sendKey(m, "down") // 2: Preset
	m, _ = sendKey(m, "right")
	if m.discordEditor.rpc.Preset != "minimal" {
		t.Fatalf("expected Preset -> minimal, got %q", m.discordEditor.rpc.Preset)
	}
	m, _ = sendKey(m, "right")
	if m.discordEditor.rpc.Preset != "private" || !strings.Contains(m.View(), "Watching Anime") {
		t.Fatalf("expected Preset -> private with masked preview:\n%s", m.View())
	}

	// Reset back to Private defaults via 'r' then cycle back to Full and edit Line 1 Template.
	m, _ = sendKey(m, "right") // Full
	for m.discordEditor.cursor < 14 {
		m, _ = sendKey(m, "down")
	}
	m, _ = sendKey(m, "enter")
	if !m.discordEditor.editing {
		t.Fatalf("expected template row to enter text edit mode")
	}
	for _, r := range "Custom-{title}" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter")
	if m.discordEditor.editing || m.discordEditor.rpc.Line1Template != "Custom-{title}" {
		t.Fatalf("expected committed Line1Template, editing=%v val=%q", m.discordEditor.editing, m.discordEditor.rpc.Line1Template)
	}

	// Save with 's' and confirm persistence in discord_rpc.json + SettingsState.
	m, _ = sendKey(m, "s")
	if m.discordEditor != nil {
		t.Fatalf("expected discordEditor closed after save")
	}
	savedRPC := LoadDiscordRPCConfig(b.ThemeConfigDir())
	if savedRPC.Line1Template != "Custom-{title}" || m.settings.DiscordPreset != "full" {
		t.Fatalf("expected saved discord_rpc.json persisted, got rpc=%+v settings=%+v", savedRPC, m.settings)
	}
}

func TestNowPlayingModelUpdatesAndControls(t *testing.T) {
	pauses := 0
	seeks := 0
	lastSeek := 0
	speeds := 0
	np := NewNowPlayingModel(NowPlayingOptions{
		Title:         "Girls Beyond the Wasteland",
		Episode:       2,
		TotalEpisodes: 12,
		SubOrDub:      "sub",
		Quality:       "best",
		Provider:      "anikoto",
		TrackerLabel:  "AniList",
		DRPStatus:     "ON · Full",
		SkipOp:        true,
		SkipEd:        true,
		OnTogglePause: func() { pauses++ },
		OnSeek:        func(d int) { seeks++; lastSeek = d },
		OnAdjustSpeed: func(float64) { speeds++ },
	})

	// Push live progress update.
	upd, _ := np.Update(NowPlayingUpdateMsg{
		Episode:       2,
		TotalEpisodes: 12,
		PositionSec:   125,
		DurationSec:   1440,
		Paused:        false,
		Speed:         1.0,
		Started:       true,
		OpStart:       90,
		OpEnd:         180,
		Toast:         "Upstream progress → episode 1",
	})
	np = upd.(NowPlayingModel)
	view := np.View()
	for _, want := range []string{"KAIDY · NOW PLAYING", "Girls Beyond the Wasteland", "Episode 2 / 12", "2:05 / 24:00", "ON · Full", "Upstream progress"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in NowPlaying view:\n%s", want, view)
		}
	}

	// Space triggers OnTogglePause cmd; Right triggers OnSeek(+10).
	updSpace, cmdSpace := np.Update(tea.KeyMsg{Type: tea.KeySpace})
	np = updSpace.(NowPlayingModel)
	if cmdSpace == nil {
		t.Fatalf("expected pause callback cmd")
	}
	cmdSpace()
	if pauses != 1 || !strings.Contains(np.View(), "PAUSED") {
		t.Fatalf("expected pause toggle invoked and PAUSED badge shown, pauses=%d", pauses)
	}

	updRight, cmdRight := np.Update(tea.KeyMsg{Type: tea.KeyRight})
	np = updRight.(NowPlayingModel)
	cmdRight()
	if seeks != 1 || lastSeek != 10 {
		t.Fatalf("expected seek +10s, seeks=%d lastSeek=%d", seeks, lastSeek)
	}

	updSpeed, cmdSpeed := np.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	np = updSpeed.(NowPlayingModel)
	cmdSpeed()
	if speeds != 1 {
		t.Fatalf("expected speed adjustment callback invoked")
	}

	// Pressing 'n' exits with NowPlayingNext; Esc exits with NowPlayingStop; NowPlayingExitMsg yields NowPlayingNone.
	updNext, _ := np.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if updNext.(NowPlayingModel).Result().Action != NowPlayingNext {
		t.Fatalf("expected NowPlayingNext on 'n'")
	}
	updEsc, _ := np.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if updEsc.(NowPlayingModel).Result().Action != NowPlayingStop {
		t.Fatalf("expected NowPlayingStop on Esc")
	}
	updExt, _ := np.Update(NowPlayingExitMsg{})
	if updExt.(NowPlayingModel).Result().Action != NowPlayingNone {
		t.Fatalf("expected NowPlayingNone on NowPlayingExitMsg")
	}
}

func TestWatchTabUnnumberedPanesAndStatusHint(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	view := m.View()
	for _, want := range []string{"Anime Title", "Sub Episodes", "Dub Episodes", "←/→: panes"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in unnumbered Watch view:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"2 Anime Title", "3 Sub Episodes", "4 Dub Episodes", "1-5: panes"} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("did not expect %q in Watch view:\n%s", unwanted, view)
		}
	}
}

func TestViewSnapshotRestoresLibraryAndBrowseSearch(t *testing.T) {
	b := newTestMockBackend(t)

	// 1. Library tab snapshot + restore.
	mLib := NewModel(b)
	mLib, _ = sendKey(mLib, "tab") // Library
	if mLib.activeTab != TabLibrary {
		t.Fatalf("expected TabLibrary, got %v", mLib.activeTab)
	}
	mLib.libFilter.SetValue("Frieren")
	snapLib := mLib.SnapshotView()
	if snapLib.BackLabel() != "Library" {
		t.Fatalf("expected Library back label, got %q", snapLib.BackLabel())
	}
	restoredLib := NewModelWithSnapshot(b, snapLib)
	if restoredLib.activeTab != TabLibrary || restoredLib.libFilter.Value() != "Frieren" {
		t.Fatalf("expected restored Library tab & filter, got tab=%v filter=%q", restoredLib.activeTab, restoredLib.libFilter.Value())
	}

	// 2. Watch search results snapshot + restore.
	mBrowse := NewModel(b)
	mBrowse.searchInput.SetValue("one piece")
	items, _ := b.SearchTracked(context.Background(), "one piece")
	next, _ := mBrowse.Update(searchDoneMsg{query: "one piece", items: items})
	mBrowse = next.(Model)
	sub, dub, pid, pname, _ := b.FetchEpisodes(context.Background(), items[0])
	next, _ = mBrowse.Update(episodesLoadedMsg{animeID: items[0].ID, sub: sub, dub: dub, providerID: pid, providerName: pname})
	mBrowse = next.(Model)
	mBrowse, _ = sendKey(mBrowse, "3")
	mBrowse, _ = sendKey(mBrowse, "down")

	snapBrowse := mBrowse.SnapshotView()
	if snapBrowse.BackLabel() != "Search: one piece" {
		t.Fatalf("expected Search: one piece back label, got %q", snapBrowse.BackLabel())
	}
	restoredBrowse := NewModelWithSnapshot(b, snapBrowse)
	if restoredBrowse.activeTab != TabBrowse || restoredBrowse.searchInput.Value() != "one piece" ||
		len(restoredBrowse.searchResults) != 1 || len(restoredBrowse.subEpisodes) != 3 ||
		restoredBrowse.subCursor != 1 || restoredBrowse.browseFocus != FocusSubList ||
		restoredBrowse.selectedAnime == nil || restoredBrowse.selectedAnime.ID != items[0].ID {
		t.Fatalf("browse snapshot restore mismatch: %+v", restoredBrowse.SnapshotView())
	}
}

func TestPostPlayBackOptionAndKeys(t *testing.T) {
	pm := NewPostPlayModel(PostPlayOptions{
		Title:         "Frieren",
		EpisodeNumber: 10,
		TotalEpisodes: 28,
		HasBack:       true,
		BackLabel:     "Search: frieren",
	})
	view := pm.View()
	for _, want := range []string{"Back (Search: frieren)", "Back to Homepage", "b/Esc: back"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in PostPlay view:\n%s", want, view)
		}
	}
	updBack, cmdBack := pm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if cmdBack == nil || updBack.(PostPlayModel).Result().Action != PostPlayBack {
		t.Fatalf("expected 'b' to exit with PostPlayBack")
	}
	updEsc, cmdEsc := pm.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmdEsc == nil || updEsc.(PostPlayModel).Result().Action != PostPlayBack {
		t.Fatalf("expected Esc to exit with PostPlayBack when HasBack=true")
	}
	updHome, cmdHome := pm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	if cmdHome == nil || updHome.(PostPlayModel).Result().Action != PostPlayHome {
		t.Fatalf("expected 'h' to exit with PostPlayHome")
	}

	// Without HasBack, Esc falls back to PostPlayHome.
	pmNoBack := NewPostPlayModel(PostPlayOptions{Title: "Frieren", EpisodeNumber: 1, HasBack: false})
	updNoBackEsc, _ := pmNoBack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if updNoBackEsc.(PostPlayModel).Result().Action != PostPlayHome {
		t.Fatalf("expected Esc to return PostPlayHome when HasBack=false")
	}
}

func TestPlaybackSessionModelUnifiedTransition(t *testing.T) {
	exitCalls := 0
	sm := NewPlaybackSessionModel(NowPlayingOptions{
		Title:         "Frieren",
		Episode:       1,
		TotalEpisodes: 28,
		OnUserExit:    func(NowPlayingAction) { exitCalls++ },
	})
	if !strings.Contains(sm.View(), "RESOLVING STREAM...") {
		t.Fatalf("expected initial NowPlaying resolving stage:\n%s", sm.View())
	}

	// User stop transitions to Preparing stage without quitting the program.
	next, cmd := sm.Update(tea.KeyMsg{Type: tea.KeyEsc})
	sm = next.(PlaybackSessionModel)
	if sm.stage != playbackStageTransition || !strings.Contains(sm.View(), "Stopping player...") {
		t.Fatalf("expected transition view on Esc:\n%s", sm.View())
	}
	if cmd != nil {
		// Execute batch / OnUserExit callback simulation is safe via Update.
	}

	// Transition directly into PostPlay inside the same model.
	next, _ = sm.Update(PlaybackPreparingPostPlayMsg{Notice: "Loading related anime..."})
	sm = next.(PlaybackSessionModel)
	if !strings.Contains(sm.View(), "Loading related anime...") {
		t.Fatalf("expected Preparing notice in transition view:\n%s", sm.View())
	}

	next, _ = sm.Update(PlaybackShowPostPlayMsg{
		Options: PostPlayOptions{
			Title:         "Frieren",
			EpisodeNumber: 1,
			HasBack:       true,
			BackLabel:     "Library",
		},
	})
	sm = next.(PlaybackSessionModel)
	if sm.stage != playbackStagePostPlay || !strings.Contains(sm.View(), "Back (Library)") {
		t.Fatalf("expected PostPlay stage with Back (Library):\n%s", sm.View())
	}

	next, quitCmd := sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	sm = next.(PlaybackSessionModel)
	if quitCmd == nil || sm.Result().Action != PostPlayBack {
		t.Fatalf("expected unified session to return PostPlayBack, got %+v", sm.Result())
	}
	_ = exitCalls
}

func TestActionModalContinueLastEpAndWatchingStatus(t *testing.T) {
	b := newTestMockBackend(t)
	b.lib.Watching[0].ResumeEpisode = 10
	b.lib.Watching[0].ResumeSeconds = 425 // 7:05
	b.lib.Watching[0].ListStatus = "CURRENT"

	m := NewModel(b)
	m, _ = sendKey(m, "tab") // Library
	m, _ = sendKey(m, "enter")
	if m.actionModal == nil {
		t.Fatalf("expected actionModal open")
	}
	view := m.actionModal.render(m.styles, 100, 30)
	if !strings.Contains(view, "Continue Ep 10 (from 7:05") || !strings.Contains(view, "WATCHING") {
		t.Fatalf("expected resume time and WATCHING status in ActionModal:\n%s", view)
	}
	for _, opt := range m.actionModal.options {
		if opt.id == "quick_status" {
			t.Fatalf("did not expect quick_status option 6 to remain")
		}
	}

	// Launching Option 1 uses ResumeEpisode (10) with Resume=true.
	mPlay, _ := sendKey(m, "1")
	res := mPlay.Result()
	if res.Kind != ActionPlay || res.Playback == nil || res.Playback.Episode.Number != 10 || !res.Playback.Resume {
		t.Fatalf("expected ResumeEpisode 10 launch, got %+v", res)
	}

	// EditModal displays WATCHING / REWATCHING cleanly, while toUpdate sends API CURRENT / REPEATING.
	em := newEditModal(b.lib.Watching[0])
	if em.status != "WATCHING" {
		t.Fatalf("expected display status WATCHING, got %q", em.status)
	}
	if upd := em.toUpdate(); upd.Status != "CURRENT" {
		t.Fatalf("expected API status CURRENT in toUpdate, got %q", upd.Status)
	}
	em.status = "REWATCHING"
	if upd := em.toUpdate(); upd.Status != "REPEATING" {
		t.Fatalf("expected API status REPEATING for REWATCHING, got %q", upd.Status)
	}
}

func TestKeyBindingsPersistenceEditorAndCustomDispatch(t *testing.T) {
	dir := t.TempDir()
	kb := DefaultKeyBindings()
	kb.WatchNow = "g"
	kb.NowPlayNext = "x"
	if err := SaveKeyBindings(dir, kb); err != nil {
		t.Fatalf("SaveKeyBindings: %v", err)
	}
	loaded := LoadKeyBindings(dir)
	if loaded.WatchNow != "g" || loaded.NowPlayNext != "x" || loaded.Download != "d" {
		t.Fatalf("LoadKeyBindings mismatch: %+v", loaded)
	}

	// Open Keybindings editor via 'K' in Settings, rebind row 0 to 'o', reject reserved 'tab', save with 's'.
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.activeTab = TabSettings
	m, _ = sendKey(m, "K")
	if m.keybindingsEditor == nil {
		t.Fatalf("expected 'K' in Settings to open keybindingsEditor")
	}
	m, _ = sendKey(m, "enter") // start capture on row 0 (Watch Now)
	if !m.keybindingsEditor.capturing {
		t.Fatalf("expected capture mode active")
	}
	m, _ = sendKey(m, "tab") // reserved key rejected
	if !m.keybindingsEditor.capturing || !m.keybindingsEditor.noticeErr {
		t.Fatalf("expected reserved key rejection to stay in capture mode")
	}
	m, _ = sendKey(m, "o") // bind to 'o'
	if m.keybindingsEditor.capturing || m.keybindingsEditor.kb.WatchNow != "o" {
		t.Fatalf("expected WatchNow bound to 'o', got %+v", m.keybindingsEditor.kb)
	}
	m, _ = sendKey(m, "s") // save & close
	if m.keybindingsEditor != nil || m.keys.WatchNow != "o" {
		t.Fatalf("expected saved keybinding 'o' applied live, keys=%+v", m.keys)
	}

	// Pressing rebound 'o' in Library triggers quick watch.
	m, _ = sendKey(m, "tab") // wait tab -> Watch
	m.activeTab = TabLibrary
	mWatch, _ := sendKey(m, "o")
	if mWatch.Result().Kind != ActionPlay {
		t.Fatalf("expected custom WatchNow key 'o' to launch playback, got %+v", mWatch.Result())
	}

	// NowPlayingModel honors custom NowPlayNext key 'x'.
	np := NewNowPlayingModel(NowPlayingOptions{Title: "Test", Episode: 1, Keys: loaded})
	npNext, _ := np.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if npNext.(NowPlayingModel).Result().Action != NowPlayingNext {
		t.Fatalf("expected custom NowPlayNext 'x' to return NowPlayingNext")
	}
}

func TestSourcesEditorAutoManualCustomAndReset(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.activeTab = TabSettings
	m, _ = sendKey(m, "P")
	if m.sourcesEditor == nil {
		t.Fatalf("expected 'P' in Settings to open sourcesEditor")
	}

	// Toggle order mode with 'm', reorder first item down with ']', reset stats with 'r'.
	m, _ = sendKey(m, "m")
	if m.sourcesEditor.state.OrderMode != "manual" {
		t.Fatalf("expected OrderMode manual, got %q", m.sourcesEditor.state.OrderMode)
	}
	m, _ = sendKey(m, "]")
	if m.sourcesEditor.state.Sources[0].Name != "anikoto" || m.sourcesEditor.state.Sources[1].Name != "anipm" {
		t.Fatalf("expected reordered sources, got %+v", m.sourcesEditor.state.Sources)
	}
	m, _ = sendKey(m, "r")
	if b.resetStatsCalls != 1 {
		t.Fatalf("expected ResetSourceStats called once, got %d", b.resetStatsCalls)
	}

	// Add a custom source via 'a'.
	m, _ = sendKey(m, "a")
	for _, r := range "mycustom" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter") // -> type
	m, _ = sendKey(m, "enter") // -> endpoint
	for _, r := range "https://api.example.com" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter") // -> referrer
	m, _ = sendKey(m, "enter") // -> token_env (optional)
	m, _ = sendKey(m, "enter") // commit custom source
	if m.sourcesEditor.adding || m.sourcesEditor.state.Sources[0].Name != "mycustom" || !m.sourcesEditor.state.Sources[0].Custom {
		t.Fatalf("expected custom source inserted at top, got %+v", m.sourcesEditor.state.Sources)
	}

	// Save & close with 's'.
	m, _ = sendKey(m, "s")
	if m.sourcesEditor != nil || len(b.savedSources) != 1 || b.savedSources[0].Sources[0].Name != "mycustom" {
		t.Fatalf("expected SaveSources persisted custom source, got %+v", b.savedSources)
	}
}

func TestSettingsSteppingAndInlineTextEdit(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.activeTab = TabSettings

	// Bidirectional step on Mark Complete Threshold (85% -> 90% via right, 85% via left).
	m.settingsCursor = settingRowIndex(t, "Mark Complete Threshold")
	m, _ = sendKey(m, "right")
	if m.settings.PercentageToMarkComplete != 90 {
		t.Fatalf("expected right step 85 -> 90, got %d", m.settings.PercentageToMarkComplete)
	}
	m, _ = sendKey(m, "left")
	if m.settings.PercentageToMarkComplete != 85 {
		t.Fatalf("expected left step 90 -> 85, got %d", m.settings.PercentageToMarkComplete)
	}

	// Inline text editing on Extra MPV Args.
	m.settingsCursor = settingRowIndex(t, "Extra MPV Args")
	m, _ = sendKey(m, "enter")
	if !m.settingsEditing || !m.isTyping() {
		t.Fatalf("expected inline text edit mode for Extra MPV Args")
	}
	for _, r := range "--hwdec=auto" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter")
	if m.settingsEditing || m.settings.MpvArgs != "--hwdec=auto" {
		t.Fatalf("expected saved Extra MPV Args '--hwdec=auto', got %q", m.settings.MpvArgs)
	}
}

func TestSettingsLibraryStyleCategoriesFilterAndInspector(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.width = 140
	m.height = 38
	m.activeTab = TabSettings

	// Initial render shows All pill + right-pane Inspector with description & current value.
	view := m.renderSettingsTab()
	if !strings.Contains(view, "All (") || !strings.Contains(view, "[Appearance]") || !strings.Contains(view, "Current Value:") {
		t.Fatalf("expected Library-style category pills and Inspector in Settings:\n%s", view)
	}

	// 'l' switches category pill All -> Appearance, 'h' wraps back -> Controls & System -> Back to All.
	m, _ = sendKey(m, "l")
	if settingsCategories[m.settingsCatIdx] != "Appearance" {
		t.Fatalf("expected Appearance category via 'l', got %q", settingsCategories[m.settingsCatIdx])
	}
	for _, r := range m.filteredSettingsRows() {
		if r.category != "Appearance" {
			t.Fatalf("unexpected row %q in Appearance category", r.label)
		}
	}
	m, _ = sendKey(m, "h")
	if settingsCategories[m.settingsCatIdx] != "All" {
		t.Fatalf("expected All category via 'h', got %q", settingsCategories[m.settingsCatIdx])
	}

	// '/' filters settings live and stepping with right arrow updates the matched setting.
	m, _ = sendKey(m, "/")
	if !m.settingsFiltering || !m.isTyping() {
		t.Fatalf("expected '/' to activate settings filter")
	}
	for _, r := range "threshold" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter")
	rows := m.filteredSettingsRows()
	if len(rows) != 1 || rows[0].label != "Mark Complete Threshold" {
		t.Fatalf("expected filtered setting 'Mark Complete Threshold', got %+v", rows)
	}
	m, _ = sendKey(m, "right")
	if m.settings.PercentageToMarkComplete != 90 {
		t.Fatalf("expected right arrow to step filtered setting 85 -> 90, got %d", m.settings.PercentageToMarkComplete)
	}
	m, _ = sendKey(m, "esc")
	if m.settingsFilter.Value() != "" {
		t.Fatalf("expected esc to clear settings filter, got %q", m.settingsFilter.Value())
	}

	// Mouse click on second category pill (Appearance) switches category.
	firstLbl := "All (" + itoa(len(settingsRows)) + ")"
	xAppearance := lipgloss.Width(m.styles.PillActive.Render(firstLbl)) + 1
	upd, _ := m.Update(tea.MouseMsg{X: xAppearance, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = upd.(Model)
	if settingsCategories[m.settingsCatIdx] != "Appearance" {
		t.Fatalf("expected mouse click on pill row 2 to select Appearance, got %q", settingsCategories[m.settingsCatIdx])
	}
}

func TestLiveUpdateNoticeBannerAndSettingsDisplay(t *testing.T) {
	b := newTestMockBackend(t)
	b.updateCh = make(chan string, 1)
	m := NewModel(b)
	m.width = 140
	m.height = 38

	// Simulate Init() subscription + live update event arriving mid-session.
	b.updateCh <- "1.2.0"
	cmd := m.Init()
	if cmd == nil {
		t.Fatalf("expected Init command to listen for updates")
	}
	upd, _ := m.Update(updateAvailableMsg{version: "1.2.0"})
	m = upd.(Model)

	hdr := m.renderHeader()
	if !strings.Contains(hdr, "v1.2.0") || !strings.Contains(hdr, "kaidy -u") {
		t.Fatalf("expected live update badge in header, got:\n%s", hdr)
	}
	if !strings.Contains(m.statusMsg, "Update v1.2.0 available") {
		t.Fatalf("expected update status message, got %q", m.statusMsg)
	}
	m.activeTab = TabSettings
	if sView := m.renderSettingsTab(); !strings.Contains(sView, "Update v1.2.0 available") {
		t.Fatalf("expected update notice in Settings Inspector, got:\n%s", sView)
	}
}

func itoa(n int) string {
	return strings.TrimSpace(strings.ReplaceAll(fmtInt(n), " ", ""))
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func TestSourcesEditorEasyWebsiteTestingFlow(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.width = 120
	m.height = 36
	m.activeTab = TabSettings
	m, _ = sendKey(m, "P")
	if m.sourcesEditor == nil {
		t.Fatalf("expected Sources Editor open")
	}

	// Press 'w' to enter Easy Website URL mode, type URL, and press Enter.
	m, _ = sendKey(m, "w")
	if !m.sourcesEditor.easyWeb {
		t.Fatalf("expected easyWeb mode active after 'w'")
	}
	for _, r := range "https://open-anime.example" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter")

	// Before probe completes: screen must show "under testing" AND display the website URL!
	if !m.sourcesEditor.testing {
		t.Fatalf("expected testing screen active right after pressing Enter")
	}
	testingView := m.View()
	if !strings.Contains(strings.ToLower(testingView), "under testing") || !strings.Contains(testingView, "https://open-anime.example") {
		t.Fatalf("expected 'under testing' screen displaying URL, got:\n%s", testingView)
	}

	// Simulate successful 5-anime probe completion.
	probeID := m.sourcesEditor.testID
	upd, _ := m.Update(webSourceProbeDoneMsg{
		probeID: probeID,
		result: WebProbeResult{
			OK:      true,
			URL:     "https://open-anime.example/",
			BaseURL: "https://open-anime.example",
			Name:    "openanime",
			Samples: []WebProbeSample{
				{Title: "Frieren", Episodes: 28},
				{Title: "Dan Da Dan", Episodes: 12},
				{Title: "Bleach", Episodes: 13},
				{Title: "Solo Leveling", Episodes: 12},
				{Title: "Monster", Episodes: 74},
			},
		},
	})
	m = upd.(Model)
	if m.sourcesEditor.testing || m.sourcesEditor.state.Sources[0].Type != "web" || m.sourcesEditor.state.Sources[0].Name != "openanime" {
		t.Fatalf("expected verified web source prepended, got %+v", m.sourcesEditor.state.Sources)
	}
	okView := m.View()
	if !strings.Contains(okView, "Frieren (28 eps)") || !strings.Contains(okView, "https://open-anime.example/") {
		t.Fatalf("expected 5-anime summary view with URL, got:\n%s", okView)
	}

	// Press Esc to return to source list, then test failing website URL ('R: ...' & not added).
	m, _ = sendKey(m, "esc")
	m, _ = sendKey(m, "w")
	for _, r := range "https://blocked.example" {
		m, _ = sendKey(m, string(r))
	}
	m, _ = sendKey(m, "enter")
	failID := m.sourcesEditor.testID
	prevCount := len(m.sourcesEditor.state.Sources)

	upd2, _ := m.Update(webSourceProbeDoneMsg{
		probeID: failID,
		result: WebProbeResult{
			OK:     false,
			URL:    "https://blocked.example/",
			Reason: "Protected by Cloudflare / anti-bot challenge",
		},
	})
	m = upd2.(Model)
	if len(m.sourcesEditor.state.Sources) != prevCount {
		t.Fatalf("failed probe must not add source")
	}
	failView := m.View()
	if !strings.Contains(failView, "can't be added") || !strings.Contains(failView, "R: Protected by Cloudflare") || !strings.Contains(failView, "https://blocked.example/") {
		t.Fatalf("expected clear failure screen with R: reason and URL, got:\n%s", failView)
	}
}

func runPlaybackSessionCmds(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			runPlaybackSessionCmds(sub)
		}
	}
}

func TestPlaybackSessionModelNextKeyAndCustomBinding(t *testing.T) {
	var actions []NowPlayingAction
	sm := NewPlaybackSessionModel(NowPlayingOptions{
		Title:         "Girls Beyond the Wasteland",
		Episode:       2,
		TotalEpisodes: 12,
		OnUserExit:    func(a NowPlayingAction) { actions = append(actions, a) },
	})

	next, cmd := sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	sm = next.(PlaybackSessionModel)
	if sm.stage != playbackStageTransition || !strings.Contains(sm.View(), "Loading next episode...") {
		t.Fatalf("expected transition view with next episode notice on 'n', got stage=%v:\n%s", sm.stage, sm.View())
	}
	runPlaybackSessionCmds(cmd)
	if len(actions) != 1 || actions[0] != NowPlayingNext {
		t.Fatalf("expected OnUserExit(NowPlayingNext) on 'n', got %v", actions)
	}

	// On the final episode, 'n' shows "Loading related anime...".
	smLast := NewPlaybackSessionModel(NowPlayingOptions{
		Title:         "Girls Beyond the Wasteland",
		Episode:       12,
		TotalEpisodes: 12,
		OnUserExit:    func(a NowPlayingAction) {},
	})
	nextLast, _ := smLast.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	smLast = nextLast.(PlaybackSessionModel)
	if smLast.stage != playbackStageTransition || !strings.Contains(smLast.View(), "Loading related anime...") {
		t.Fatalf("expected transition view with related anime notice on final episode 'n', got stage=%v:\n%s", smLast.stage, smLast.View())
	}

	// Custom NowPlayNext binding ignores 'n' and triggers transition + NowPlayingNext on custom key 'x'.
	actions = nil
	keys := DefaultKeyBindings()
	keys.NowPlayNext = "x"
	smCustom := NewPlaybackSessionModel(NowPlayingOptions{
		Title:         "Girls Beyond the Wasteland",
		Episode:       2,
		TotalEpisodes: 12,
		Keys:          keys,
		OnUserExit:    func(a NowPlayingAction) { actions = append(actions, a) },
	})
	nextIgnored, _ := smCustom.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	smCustom = nextIgnored.(PlaybackSessionModel)
	if smCustom.stage != playbackStageNowPlaying || len(actions) != 0 {
		t.Fatalf("expected 'n' not to trigger transition when NowPlayNext is 'x', got stage=%v actions=%v", smCustom.stage, actions)
	}

	nextCustom, cmdCustom := smCustom.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	smCustom = nextCustom.(PlaybackSessionModel)
	if smCustom.stage != playbackStageTransition || !strings.Contains(smCustom.View(), "Loading next episode...") {
		t.Fatalf("expected transition view on custom key 'x', got stage=%v:\n%s", smCustom.stage, smCustom.View())
	}
	runPlaybackSessionCmds(cmdCustom)
	if len(actions) != 1 || actions[0] != NowPlayingNext {
		t.Fatalf("expected OnUserExit(NowPlayingNext) on custom key 'x', got %v", actions)
	}
}

func TestProgressUpdatedClearsLoadingAndClampsDownloadEp(t *testing.T) {
	b := newTestMockBackend(t)
	m := NewModel(b)
	m.activeTab = TabLibrary
	m.libCatIdx = 0 // Watching: Frieren Progress=10, TotalEpisodes=28

	// Simulate finishing +1 progress while loading=true.
	m.loading = true
	m.loadMsg = "Updating..."
	upd, _ := m.Update(progressUpdatedMsg{title: "Frieren", newProgress: 11})
	m = upd.(Model)
	if m.loading || m.loadMsg != "" || !strings.Contains(m.statusMsg, "Ep 11") {
		t.Fatalf("expected loading cleared & status updated after progressUpdatedMsg, got loading=%v msg=%q", m.loading, m.statusMsg)
	}

	// Download on completed 28/28 entry clamps next episode to 28 (never 29).
	m.libCatIdx = 2 // Completed
	m.libCursor = 0
	if cur, ok := m.currentLibraryItem(); ok && cur.TotalEpisodes > 0 && cur.Progress == cur.TotalEpisodes {
		_, dlCmd := sendKey(m, "d")
		_ = dlCmd
		snaps := b.DownloadManager().Snapshots()
		if len(snaps) == 0 || snaps[len(snaps)-1].EpisodeLabel != itoa(cur.TotalEpisodes) {
			t.Fatalf("expected download episode clamped to %d, got %+v", cur.TotalEpisodes, snaps)
		}
	}

	// Private mode blocks '+' progress mutation cleanly.
	b.privateMode = true
	m.libCatIdx = 0
	m.libCursor = 0
	m, _ = sendKey(m, "+")
	if m.loading || !strings.Contains(m.statusMsg, "Private session") {
		t.Fatalf("expected private mode notice without loading on '+', got loading=%v status=%q", m.loading, m.statusMsg)
	}

	// Sources editor blocks background tab mouse clicks.
	m.activeTab = TabSettings
	m.sourcesEditor = newSourcesEditorModal(b.LoadSources())
	updModal, _ := m.Update(tea.MouseMsg{X: 10, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = updModal.(Model)
	if m.activeTab != TabSettings {
		t.Fatalf("expected open sourcesEditor modal to block background tab click")
	}
	m.sourcesEditor = nil

	// Settings rows include Tracker Account & Sync and Run Setup Wizard, and omit Vim Keys (Classic Menus) and C classic shortcut.
	sView := m.renderSettingsTab()
	if strings.Contains(sView, "C Classic") || strings.Contains(sView, "Vim Keys (Classic Menus)") {
		t.Fatalf("expected classic UI references removed from Settings tab:\n%s", sView)
	}
	_ = settingRowIndex(t, "Tracker Account & Sync...")
	_ = settingRowIndex(t, "Run Setup Wizard...")

	_, cmdQuit := sendKey(m, "C")
	if cmdQuit != nil {
		t.Fatalf("expected 'C' key no longer exits into classic TUI")
	}
}

func TestSourcesEditorPrivateStorageToggle(t *testing.T) {
	b := newTestMockBackend(t)
	b.privateMode = true
	m := NewModel(b)
	m.activeTab = TabSettings

	// Verify Settings contains the new "Don't Save Custom Sources in -nh" option.
	_ = settingRowIndex(t, "Don't Save Custom Sources in -nh")

	st := b.LoadSources()
	st.PrivateMode = true
	st.NoSaveCustomSourcesInPrivate = true
	m.sourcesEditor = newSourcesEditorModal(st)

	viewOn := m.View()
	if !strings.Contains(viewOn, "Don't store (session-only)") || !strings.Contains(viewOn, "[PRIVATE · -nh] Custom sources added here won't be saved to disk") {
		t.Fatalf("expected private session-only custom source indicator in Sources Manager:\n%s", viewOn)
	}

	// Toggle with 'p' to opt in to storing on disk.
	m, _ = sendKey(m, "p")
	if m.sourcesEditor.state.NoSaveCustomSourcesInPrivate {
		t.Fatalf("expected 'p' key to toggle NoSaveCustomSourcesInPrivate off")
	}
	viewOff := m.View()
	if !strings.Contains(viewOff, "Store to disk") {
		t.Fatalf("expected 'Store to disk' label after toggling 'p':\n%s", viewOff)
	}

	// Save shows non-error status in private mode.
	m, _ = sendKey(m, "s")
	if m.sourcesEditor != nil || m.statusErr {
		t.Fatalf("expected Sources Manager to save and close cleanly in -nh mode, statusErr=%v msg=%q", m.statusErr, m.statusMsg)
	}
}

func TestDefaultLaunchModeSettingCycle(t *testing.T) {
	b := newTestMockBackend(t)
	b.settings.DefaultMode = "tui"
	m := NewModel(b)
	m.activeTab = TabSettings
	m.settingsCursor = settingRowIndex(t, "Default Launch Mode")

	m, _ = sendKey(m, "right")
	if m.settings.DefaultMode != "mui" {
		t.Fatalf("expected DefaultMode tui -> mui, got %q", m.settings.DefaultMode)
	}
	m, _ = sendKey(m, "right")
	if m.settings.DefaultMode != "web" {
		t.Fatalf("expected DefaultMode mui -> web, got %q", m.settings.DefaultMode)
	}
	m, _ = sendKey(m, "right")
	if m.settings.DefaultMode != "rofi" {
		t.Fatalf("expected DefaultMode web -> rofi, got %q", m.settings.DefaultMode)
	}
	m, _ = sendKey(m, "right")
	if m.settings.DefaultMode != "classic" {
		t.Fatalf("expected DefaultMode rofi -> classic, got %q", m.settings.DefaultMode)
	}
	m, _ = sendKey(m, "right")
	if m.settings.DefaultMode != "tui" {
		t.Fatalf("expected DefaultMode classic -> tui, got %q", m.settings.DefaultMode)
	}
	if len(b.saved) < 5 || b.saved[len(b.saved)-5].DefaultMode != "mui" || b.saved[len(b.saved)-4].DefaultMode != "web" || b.saved[len(b.saved)-3].DefaultMode != "rofi" || b.saved[len(b.saved)-2].DefaultMode != "classic" || b.saved[len(b.saved)-1].DefaultMode != "tui" {
		t.Fatalf("expected DefaultMode changes persisted to backend, got %+v", b.saved)
	}
}
