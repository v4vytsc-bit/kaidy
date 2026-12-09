package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

type mockBackend struct {
	lib       LibrarySnapshot
	settings  SettingsState
	saved     []SettingsState
	savedEnts []TrackerEntryUpdate
	openedURL []AnimeItem
	mangaList []MangaItem
	readCalls    int
	fetchEpCalls int
	privateMode  bool
	dlMgr       *downloader.Manager
	themeDir  string
}

func (b *mockBackend) LoadLibrary() LibrarySnapshot             { return b.lib }
func (b *mockBackend) LibraryUpdates() <-chan LibrarySnapshot   { return nil }
func (b *mockBackend) LoadSettings() SettingsState              { return b.settings }
func (b *mockBackend) SaveSettings(s SettingsState) error       { b.settings = s; b.saved = append(b.saved, s); return nil }
func (b *mockBackend) DownloadManager() *downloader.Manager     { return b.dlMgr }
func (b *mockBackend) CoverRenderer() *cover.Renderer           { return nil }
func (b *mockBackend) ThemeConfigDir() string                   { return b.themeDir }
func (b *mockBackend) Version() string                          { return "1.1.0-test" }
func (b *mockBackend) PrivateMode() bool                        { return b.privateMode }
func (b *mockBackend) StartTab() string                         { return "" }
func (b *mockBackend) ContinueLast() (*AnimeItem, int, bool)    { return nil, 0, false }
func (b *mockBackend) UpdateProgress(context.Context, AnimeItem, int) error {
	return nil
}
func (b *mockBackend) LoadMangaList(context.Context) ([]MangaItem, error) {
	return b.mangaList, nil
}
func (b *mockBackend) SearchManga(_ context.Context, query string) ([]MangaItem, error) {
	return []MangaItem{
		{
			ID:            "md:frieren",
			MangaDexID:    "frieren-uuid",
			Title:         "Frieren at the Funeral",
			Status:        "ONGOING",
			ContentRating: "All Ages",
			TotalChapters: 135,
			Source:        "MangaDex",
		},
	}, nil
}
func (b *mockBackend) FetchMangaChapters(_ context.Context, item MangaItem) ([]MangaChapter, string, error) {
	return []MangaChapter{
		{ID: "ch-1", Number: "1", NumFloat: 1, Title: "The Journey's End", Pages: 24},
		{ID: "ch-2", Number: "2", NumFloat: 2, Title: "Did Not Have To Be Magic", Pages: 20},
	}, "frieren-uuid", nil
}
func (b *mockBackend) ReadMangaChapter(_ context.Context, item MangaItem, ch MangaChapter) (string, error) {
	b.readCalls++
	return "/tmp/kaidy-manga/ch_1", nil
}
func (b *mockBackend) UpdateMangaProgress(context.Context, MangaItem, int) error {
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
			HideMatureContent: true,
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
	m, _ = sendKey(m, "tab") // Manga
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
	m.settingsCursor = 2 // Synopsis & Score Source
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

func TestAgeRatingAndMangaTabFlow(t *testing.T) {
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

	// Verify Manga Source & Video Player settings toggle cleanly.
	m.activeTab = TabSettings
	m.settingsCursor = 3 // Manga Source
	m, _ = sendKey(m, "enter")
	if m.settings.MangaProvider != "mangadex" {
		t.Fatalf("expected MangaProvider 'mangadex', got %q", m.settings.MangaProvider)
	}
	m.settingsCursor = 5 // Video Player
	m, _ = sendKey(m, "enter")
	if m.settings.Player != "vlc" {
		t.Fatalf("expected Player 'vlc', got %q", m.settings.Player)
	}

	// Switch to Manga tab, verify 'p' cycles provider, search Manga, load chapters, and open Ch. 1.
	m.activeTab = TabManga
	m, _ = sendKey(m, "p")
	if m.settings.MangaProvider != "weebcentral" {
		t.Fatalf("expected 'p' to cycle MangaProvider to 'weebcentral', got %q", m.settings.MangaProvider)
	}
	m, _ = sendKey(m, "/")
	for _, ch := range []string{"f", "r", "i", "e", "r", "e", "n"} {
		m, _ = sendKey(m, ch)
	}
	var searchCmd tea.Cmd
	m, searchCmd = sendKey(m, "enter")
	if searchCmd == nil {
		t.Fatalf("expected searchCmd on MangaDex submit")
	}
	if msg := searchCmd(); msg != nil {
		if bmsg, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range bmsg {
				if sub != nil {
					if r := sub(); r != nil {
						upd, _ := m.Update(r)
						m = upd.(Model)
					}
				}
			}
		}
	}
	if len(m.mangaList) != 1 || m.mangaList[0].Title != "Frieren at the Funeral" {
		t.Fatalf("expected MangaDex search results, got %+v", m.mangaList)
	}

	var chCmd tea.Cmd
	m, chCmd = sendKey(m, "enter")
	if chCmd != nil {
		if bmsg, ok := chCmd().(tea.BatchMsg); ok {
			for _, sub := range bmsg {
				if sub != nil {
					if r := sub(); r != nil {
						upd, _ := m.Update(r)
						m = upd.(Model)
					}
				}
			}
		}
	}
	if len(m.mangaChapters) != 2 {
		t.Fatalf("expected 2 chapters loaded, got %d", len(m.mangaChapters))
	}

	var readCmd tea.Cmd
	m, readCmd = sendKey(m, "enter")
	if readCmd != nil {
		if bmsg, ok := readCmd().(tea.BatchMsg); ok {
			for _, sub := range bmsg {
				if sub != nil {
					if r := sub(); r != nil {
						upd, _ := m.Update(r)
						m = upd.(Model)
					}
				}
			}
		}
	}
	if b.readCalls != 1 {
		t.Fatalf("expected 1 ReadMangaChapter call, got %d", b.readCalls)
	}

	// Verify Manga InfoBox uses chapter labels & manga shortcuts (not anime w: Watch).
	mangaView := m.mangaInfo.View(cover.ProtocolASCII)
	if !strings.Contains(mangaView, "Chapters:") || !strings.Contains(mangaView, "Switch Source") {
		t.Fatalf("expected Manga InfoBox labels, got:\n%s", mangaView)
	}
	if strings.Contains(mangaView, "w: Watch") {
		t.Fatalf("did not expect anime 'w: Watch' hint on Manga InfoBox")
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
	m.settingsCursor = len(settingsRows) - 1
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

	// Toggle Anime Title Language (settingsRows[8]) from english -> romaji.
	m.activeTab = TabSettings
	m.settingsCursor = 8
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
