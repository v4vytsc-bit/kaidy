package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

// Tab identifies the active top-level dashboard view.
type Tab int

const (
	TabBrowse Tab = iota
	TabLibrary
	TabDownloads
	TabSettings
)

var tabNames = []string{"Watch", "Library", "Downloads", "Settings"}

var libraryCategories = []string{"Watching", "Planning", "Completed", "Paused", "Dropped", "Rewatching"}

var settingsCategories = []string{"All", "Appearance", "Playback", "Sources", "Downloads", "Privacy & DRP", "Controls & System"}

// BrowseFocus identifies which pane has focus inside the Browse tab.
type BrowseFocus int

const (
	FocusSearch BrowseFocus = iota
	FocusTable
	FocusSubList
	FocusDubList
	FocusInfoBox
)

// Async Bubble Tea messages.
type libraryRefreshedMsg struct{ snapshot LibrarySnapshot }
type searchDoneMsg struct {
	query     string
	untracked bool
	items     []AnimeItem
	err       error
}
type recommendationsLoadedMsg struct {
	source string
	items  []AnimeItem
}
type episodesLoadedMsg struct {
	animeID      string
	sub          []EpisodeItem
	dub          []EpisodeItem
	providerID   string
	providerName string
	err          error
}
type detailsLoadedMsg struct {
	item AnimeItem
	err  error
}
type coverLoadedMsg struct {
	rendered cover.RenderedCover
	url      string
	err      error
}
type downloadTickMsg struct{}
type progressUpdatedMsg struct {
	title       string
	newProgress int
	err         error
}
type entrySavedMsg struct {
	title string
	err   error
}
type browserOpenedMsg struct {
	err error
}
type updateAvailableMsg struct {
	version string
}
type webSourceProbeDoneMsg struct {
	probeID int
	result  WebProbeResult
}

// Model is the root Bubble Tea model for Kaidy's Kaizen-inspired dashboard.
type Model struct {
	backend  Backend
	styles   theme.Styles
	settings SettingsState
	proto    cover.Protocol
	ueberzug *cover.UeberzugLayer

	width  int
	height int

	activeTab         Tab
	showHelp          bool
	actionModal       *actionModal
	editModal         *editModal
	relatedModal      *relatedModal
	discordEditor     *discordEditorModal
	sourcesEditor     *sourcesEditorModal
	keybindingsEditor *keybindingsEditorModal
	keys              KeyBindings
	updateAvailable   string
	statusMsg         string
	statusErr         bool

	spinner spinner.Model
	loading bool
	loadMsg string

	// Library tab state
	library      LibrarySnapshot
	libCatIdx    int
	libCursor    int
	libScroll    int
	libFilter    textinput.Model
	libFiltering bool
	libInfo      InfoBox
	libInfoFocus bool

	// Browse tab state (Kaizen 5-pane layout)
	browseFocus    BrowseFocus
	searchInput    textinput.Model
	searchProvider bool // false = AniList tracked search, true = direct 10-provider stack
	searchResults  []AnimeItem
	tableCursor    int
	tableScroll    int
	selectedAnime  *AnimeItem
	subEpisodes    []EpisodeItem
	subCursor      int
	subScroll      int
	dubEpisodes    []EpisodeItem
	dubCursor      int
	dubScroll      int
	browseInfo     InfoBox

	// Downloads tab state
	dlCursor   int
	dlProgress progress.Model
	dlTicking  bool

	// Settings tab state
	settingsCatIdx    int
	settingsCursor    int
	settingsEditing   bool
	settingsInput     textinput.Model
	settingsFiltering bool
	settingsFilter    textinput.Model

	// Exit / handoff action
	result ActionResult
}

// NewModel builds the dashboard model backed by b.
func NewModel(b Backend) Model {
	return NewModelWithSnapshot(b, nil)
}

func applyInputTheme(in *textinput.Model, styles theme.Styles) {
	in.PromptStyle = styles.Accent
	in.TextStyle = styles.Foreground
	in.PlaceholderStyle = styles.Muted
	in.Cursor.Style = styles.Accent
}

func newThemedProgress(styles theme.Styles, width int) progress.Model {
	if width <= 0 {
		width = 40
	}
	p := progress.New(progress.WithGradient(styles.Palette.BorderActive, styles.Palette.DownloadAccent))
	p.Width = width
	return p
}

// NewModelWithSnapshot builds the dashboard model backed by b and optionally restores
// lightweight navigation state from snap (returning from playback via "Back").
func NewModelWithSnapshot(b Backend, snap *ViewSnapshot) Model {
	settings := b.LoadSettings()
	settings.AnimeNameLanguage = normalizeSettingsAnimeNameLanguage(settings.AnimeNameLanguage)
	settings.UIScale = normalizeSettingsUIScale(settings.UIScale)
	styles := theme.LoadScaled(b.ThemeConfigDir(), settings.Theme, settings.UIScale)
	proto := cover.DetectProtocol(settings.ImageProtocol, nil)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.Spinner

	searchIn := textinput.New()
	searchIn.Placeholder = "Search anime title... (Enter to search, Esc to navigate)"
	searchIn.CharLimit = 180
	searchIn.Width = 50
	applyInputTheme(&searchIn, styles)

	libFilter := textinput.New()
	libFilter.Placeholder = "Filter library..."
	libFilter.CharLimit = 80
	libFilter.Width = 30
	applyInputTheme(&libFilter, styles)

	prog := newThemedProgress(styles, 40)

	setIn := textinput.New()
	setIn.CharLimit = 240
	setIn.Width = 28
	applyInputTheme(&setIn, styles)

	setFilter := textinput.New()
	setFilter.Placeholder = "Filter settings..."
	setFilter.CharLimit = 80
	setFilter.Width = 24
	applyInputTheme(&setFilter, styles)

	keys := LoadKeyBindings(b.ThemeConfigDir())

	lib := b.LoadLibrary()
	// Always open on Watch/Browse by default so personal library entries are never exposed on launch.
	startTab := TabBrowse
	searchIn.Focus()
	if snap == nil && strings.EqualFold(strings.TrimSpace(b.StartTab()), "library") {
		startTab = TabLibrary
		searchIn.Blur()
	}

	libInfo := NewInfoBox(styles)
	libInfo.SetNameLanguage(settings.AnimeNameLanguage)
	libInfo.SetScale(settings.UIScale)
	libInfo.SetHideRestrictedCovers(settings.HideRestrictedCovers)
	browseInfo := NewInfoBox(styles)
	browseInfo.SetNameLanguage(settings.AnimeNameLanguage)
	browseInfo.SetScale(settings.UIScale)
	browseInfo.SetHideRestrictedCovers(settings.HideRestrictedCovers)

	m := Model{
		backend:     b,
		styles:      styles,
		settings:    settings,
		proto:       proto,
		ueberzug:    cover.NewUeberzugLayer(cover.UeberzugOutputMode(nil)),
		width:       120,
		height:      36,
		activeTab:   startTab,
		spinner:     sp,
		library:     lib,
		libFilter:   libFilter,
		libInfo:     libInfo,
		browseFocus: FocusSearch,
		searchInput: searchIn,
		browseInfo:    browseInfo,
		dlProgress:     prog,
		keys:           keys,
		updateAvailable: strings.TrimSpace(b.AvailableUpdate()),
		settingsInput:  setIn,
		settingsFilter: setFilter,
		result:         ActionResult{Kind: ActionQuit},
	}

	m.ensureActiveTabVisible()
	m.syncLibrarySelection()
	if snap != nil {
		m.applyViewSnapshot(snap)
	}
	return m
}

func (m *Model) findTrackedLibraryMatch(target AnimeItem) (AnimeItem, bool) {
	for _, cat := range libraryCategories {
		for _, it := range m.library.CategoryList(cat) {
			if animeItemsMatch(it, target) {
				return it, true
			}
		}
	}
	return AnimeItem{}, false
}

func refreshBrowseItemFromLibrary(item AnimeItem, libItem AnimeItem, ok bool) AnimeItem {
	if !ok {
		return item
	}
	item.Progress = libItem.Progress
	item.Status = libItem.Status
	item.Score = libItem.Score
	item.IsTracked = libItem.IsTracked
	item.HasNewEpisodes = libItem.HasNewEpisodes
	if item.TotalEpisodes == 0 && libItem.TotalEpisodes > 0 {
		item.TotalEpisodes = libItem.TotalEpisodes
	}
	return item
}

func (m *Model) applyViewSnapshot(snap *ViewSnapshot) {
	if snap == nil {
		return
	}
	m.activeTab = snap.ActiveTab
	m.ensureActiveTabVisible()

	if snap.ActiveTab == TabLibrary {
		m.searchInput.Blur()
		if snap.LibCatIdx >= 0 && snap.LibCatIdx < len(libraryCategories) {
			m.libCatIdx = snap.LibCatIdx
		}
		m.libFilter.SetValue(snap.LibFilter)
		items := m.filteredLibraryItems()
		m.libCursor = snap.LibCursor
		if snap.SelectedAnime != nil {
			for i, it := range items {
				if animeItemsMatch(it, *snap.SelectedAnime) {
					m.libCursor = i
					break
				}
			}
		}
		if len(items) == 0 {
			m.libCursor = 0
		} else if m.libCursor >= len(items) {
			m.libCursor = len(items) - 1
		} else if m.libCursor < 0 {
			m.libCursor = 0
		}
		m.syncLibrarySelection()
		return
	}

	if snap.ActiveTab == TabBrowse {
		m.searchInput.SetValue(snap.SearchQuery)
		m.searchProvider = snap.SearchProvider
		if len(snap.SearchResults) > 0 {
			m.searchResults = make([]AnimeItem, len(snap.SearchResults))
			for i, it := range snap.SearchResults {
				libMatch, ok := m.findTrackedLibraryMatch(it)
				m.searchResults[i] = refreshBrowseItemFromLibrary(it, libMatch, ok)
			}
		}
		m.tableCursor = snap.TableCursor
		if len(m.searchResults) == 0 {
			m.tableCursor = 0
		} else if m.tableCursor >= len(m.searchResults) {
			m.tableCursor = len(m.searchResults) - 1
		} else if m.tableCursor < 0 {
			m.tableCursor = 0
		}

		if len(snap.SubEpisodes) > 0 {
			m.subEpisodes = append([]EpisodeItem(nil), snap.SubEpisodes...)
		}
		if len(snap.DubEpisodes) > 0 {
			m.dubEpisodes = append([]EpisodeItem(nil), snap.DubEpisodes...)
		}
		m.subCursor = snap.SubCursor
		if len(m.subEpisodes) == 0 {
			m.subCursor = 0
		} else if m.subCursor >= len(m.subEpisodes) {
			m.subCursor = len(m.subEpisodes) - 1
		} else if m.subCursor < 0 {
			m.subCursor = 0
		}
		m.dubCursor = snap.DubCursor
		if len(m.dubEpisodes) == 0 {
			m.dubCursor = 0
		} else if m.dubCursor >= len(m.dubEpisodes) {
			m.dubCursor = len(m.dubEpisodes) - 1
		} else if m.dubCursor < 0 {
			m.dubCursor = 0
		}

		if snap.SelectedAnime != nil {
			sel := *snap.SelectedAnime
			libMatch, ok := m.findTrackedLibraryMatch(sel)
			sel = refreshBrowseItemFromLibrary(sel, libMatch, ok)
			m.selectedAnime = &sel
			m.browseInfo.SetAnime(m.selectedAnime)
		} else if len(m.searchResults) > 0 && m.tableCursor < len(m.searchResults) {
			sel := m.searchResults[m.tableCursor]
			m.selectedAnime = &sel
			m.browseInfo.SetAnime(m.selectedAnime)
		}

		m.browseFocus = snap.BrowseFocus
		if m.browseFocus == FocusSearch {
			m.searchInput.Focus()
		} else {
			m.searchInput.Blur()
		}
		if m.browseFocus == FocusInfoBox {
			m.browseInfo.Focus()
		} else {
			m.browseInfo.Blur()
		}
	}
}

// SnapshotView captures the user's current navigation view without retaining image or backend state.
func (m Model) SnapshotView() *ViewSnapshot {
	snap := &ViewSnapshot{
		ActiveTab:      m.activeTab,
		LibCatIdx:      m.libCatIdx,
		LibCursor:      m.libCursor,
		LibFilter:      m.libFilter.Value(),
		SearchQuery:    m.searchInput.Value(),
		SearchProvider: m.searchProvider,
		TableCursor:    m.tableCursor,
		SubCursor:      m.subCursor,
		DubCursor:      m.dubCursor,
		BrowseFocus:    m.browseFocus,
	}
	if len(m.searchResults) > 0 {
		snap.SearchResults = append([]AnimeItem(nil), m.searchResults...)
	}
	if len(m.subEpisodes) > 0 {
		snap.SubEpisodes = append([]EpisodeItem(nil), m.subEpisodes...)
	}
	if len(m.dubEpisodes) > 0 {
		snap.DubEpisodes = append([]EpisodeItem(nil), m.dubEpisodes...)
	}
	if m.activeTab == TabLibrary {
		if item, ok := m.currentLibraryItem(); ok {
			cp := item
			snap.SelectedAnime = &cp
		}
	} else if m.selectedAnime != nil {
		cp := *m.selectedAnime
		snap.SelectedAnime = &cp
	}
	return snap
}

// Result returns the action selected when the Bubble Tea program exits.
func (m Model) Result() ActionResult {
	return m.result
}

// Run launches the interactive Bubble Tea dashboard and returns the chosen action.
func Run(b Backend) (ActionResult, error) {
	return RunWithSnapshot(b, nil)
}

// RunWithSnapshot launches the dashboard, optionally restoring a previous ViewSnapshot.
func RunWithSnapshot(b Backend, snap *ViewSnapshot) (ActionResult, error) {
	m := NewModelWithSnapshot(b, snap)
	defer func() {
		if m.ueberzug != nil {
			m.ueberzug.Close()
		}
	}()
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if fm, ok := finalModel.(Model); ok {
		if fm.ueberzug != nil {
			fm.ueberzug.Close()
		}
		if err != nil {
			return ActionResult{Kind: ActionQuit}, err
		}
		res := fm.Result()
		if res.Kind == ActionPlay || res.Kind == ActionRemapProvider {
			res.ReturnView = fm.SnapshotView()
		}
		return res, nil
	}
	if err != nil {
		return ActionResult{Kind: ActionQuit}, err
	}
	return ActionResult{Kind: ActionQuit}, nil
}

// Init wires initial async commands (spinner, library refresh listener, initial cover fetch).
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if ch := m.backend.LibraryUpdates(); ch != nil {
		cmds = append(cmds, waitForLibraryUpdate(ch))
	}
	if ch := m.backend.UpdateNotices(); ch != nil {
		cmds = append(cmds, waitForUpdateNotice(ch))
	}
	if m.activeTab == TabLibrary {
		if cmd := m.loadLibrarySelectionCmd(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	} else if m.activeTab == TabBrowse {
		if m.searchInput.Focused() {
			cmds = append(cmds, textinput.Blink)
		}
		if m.selectedAnime != nil {
			if cmd := m.fetchCoverCmd(m.selectedAnime.CoverURL, &m.browseInfo); cmd != nil {
				cmds = append(cmds, cmd)
			}
			if !m.selectedAnime.DetailsLoaded || strings.TrimSpace(m.selectedAnime.Description) == "" {
				if cmd := m.fetchDetailsCmd(*m.selectedAnime); cmd != nil {
					cmds = append(cmds, cmd)
				}
			}
		} else if len(m.searchResults) == 0 && strings.TrimSpace(m.searchInput.Value()) == "" {
			if cmd := m.fetchRecommendationsCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	if dm := m.backend.DownloadManager(); dm != nil && len(dm.Snapshots()) > 0 {
		cmds = append(cmds, downloadTickCmd())
	}
	return tea.Batch(cmds...)
}

func (m *Model) fetchRecommendationsCmd() tea.Cmd {
	if m.backend == nil {
		return nil
	}
	b := m.backend
	return func() tea.Msg {
		source, items := b.Recommendations(context.Background())
		return recommendationsLoadedMsg{source: source, items: items}
	}
}

func waitForLibraryUpdate(ch <-chan LibrarySnapshot) tea.Cmd {
	return func() tea.Msg {
		snap, ok := <-ch
		if !ok {
			return nil
		}
		return libraryRefreshedMsg{snapshot: snap}
	}
}

func waitForUpdateNotice(ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		ver, ok := <-ch
		if !ok {
			return nil
		}
		return updateAvailableMsg{version: ver}
	}
}

func downloadTickCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg {
		return downloadTickMsg{}
	})
}

func (m Model) isTyping() bool {
	if m.activeTab == TabBrowse && m.browseFocus == FocusSearch && m.searchInput.Focused() {
		return true
	}
	if m.activeTab == TabLibrary && m.libFiltering && m.libFilter.Focused() {
		return true
	}
	if m.activeTab == TabSettings && ((m.settingsEditing && m.settingsInput.Focused()) || (m.settingsFiltering && m.settingsFilter.Focused())) {
		return true
	}
	return false
}

// Update handles all Bubble Tea messages cleanly without blocking the UI thread.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < 40 {
			m.width = 40
		}
		if m.height < 14 {
			m.height = 14
		}
		m.resizeComponents()
		return m, nil

	case spinner.TickMsg:
		probing := m.sourcesEditor != nil && m.sourcesEditor.testing
		if !m.loading && !probing {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case libraryRefreshedMsg:
		m.library = msg.snapshot
		m.syncLibrarySelection()
		var cmds []tea.Cmd
		if ch := m.backend.LibraryUpdates(); ch != nil {
			cmds = append(cmds, waitForLibraryUpdate(ch))
		}
		if m.activeTab == TabLibrary {
			if cmd := m.loadLibrarySelectionCmd(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)

	case recommendationsLoadedMsg:
		if len(m.searchResults) > 0 || strings.TrimSpace(m.searchInput.Value()) != "" || len(msg.items) == 0 {
			return m, nil
		}
		m.searchResults = msg.items
		m.tableCursor = 0
		m.tableScroll = 0
		first := m.searchResults[0]
		m.selectedAnime = &first
		m.browseInfo.SetAnime(&first)
		m.statusMsg = fmt.Sprintf("Loaded %d titles from %s", len(msg.items), msg.source)
		m.statusErr = false
		return m, m.fetchCoverCmd(first.CoverURL, &m.browseInfo)

	case searchDoneMsg:
		m.loading = false
		m.loadMsg = ""
		if msg.err != nil {
			m.setStatus("Search failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.searchResults = msg.items
		m.tableCursor = 0
		m.tableScroll = 0
		m.subEpisodes = nil
		m.dubEpisodes = nil
		m.subCursor, m.dubCursor = 0, 0
		m.selectedAnime = nil
		m.browseInfo.SetAnime(nil)
		if len(msg.items) == 0 {
			m.setStatus(fmt.Sprintf("No results for %q", msg.query), false)
			return m, nil
		}
		m.setStatus(fmt.Sprintf("Found %d results for %q", len(msg.items), msg.query), false)
		m.searchInput.Blur()
		m.browseFocus = FocusTable
		return m, m.selectBrowseRowCmd()

	case episodesLoadedMsg:
		m.loading = false
		m.loadMsg = ""
		if m.selectedAnime == nil || m.selectedAnime.ID != msg.animeID {
			return m, nil
		}
		if msg.err != nil {
			m.setStatus("Episodes unavailable: "+msg.err.Error(), true)
			return m, nil
		}
		if msg.providerID != "" {
			m.selectedAnime.ProviderID = msg.providerID
		}
		if msg.providerName != "" {
			m.selectedAnime.ProviderName = msg.providerName
		}
		m.subEpisodes = msg.sub
		m.dubEpisodes = msg.dub
		m.subCursor, m.subScroll = 0, 0
		m.dubCursor, m.dubScroll = 0, 0
		m.browseInfo.SetAnime(m.selectedAnime)
		m.setStatus(fmt.Sprintf("Loaded %d sub / %d dub episodes", len(msg.sub), len(msg.dub)), false)
		return m, nil

	case detailsLoadedMsg:
		if msg.err != nil {
			if m.selectedAnime != nil && !m.selectedAnime.DetailsLoaded {
				m.selectedAnime.DetailsLoaded = true
				m.browseInfo.SetAnime(m.selectedAnime)
			}
			if libItem, ok := m.currentLibraryItem(); ok && !libItem.DetailsLoaded {
				libItem.DetailsLoaded = true
				m.libInfo.SetAnime(&libItem)
			}
			return m, nil
		}
		var cmds []tea.Cmd
		m.cacheDetailsInLibrary(msg.item)
		if m.selectedAnime != nil && animeItemsMatch(*m.selectedAnime, msg.item) {
			prevCover := m.selectedAnime.CoverURL
			merged := mergeAnimeDetails(*m.selectedAnime, msg.item)
			m.selectedAnime = &merged
			m.browseInfo.SetAnime(m.selectedAnime)
			if merged.CoverURL != "" && (merged.CoverURL != prevCover || m.activeTab == TabBrowse) {
				cmds = append(cmds, m.fetchCoverCmd(merged.CoverURL, &m.browseInfo))
			}
		}
		if libItem, ok := m.currentLibraryItem(); ok && animeItemsMatch(libItem, msg.item) {
			prevCover := libItem.CoverURL
			merged := mergeAnimeDetails(libItem, msg.item)
			m.libInfo.SetAnime(&merged)
			if merged.CoverURL != "" && merged.CoverURL != prevCover {
				cmds = append(cmds, m.fetchCoverCmd(merged.CoverURL, &m.libInfo))
			}
		}
		return m, tea.Batch(cmds...)

	case coverLoadedMsg:
		if msg.err != nil {
			m.libInfo.SetCoverError(msg.url)
			m.browseInfo.SetCoverError(msg.url)
			return m, nil
		}
		m.libInfo.SetCover(msg.rendered)
		m.browseInfo.SetCover(msg.rendered)
		return m, nil

	case downloadTickMsg:
		dm := m.backend.DownloadManager()
		if dm == nil {
			m.dlTicking = false
			return m, nil
		}
		hasRunning := false
		for _, s := range dm.Snapshots() {
			if s.Status == downloader.StatusQueued || s.Status == downloader.StatusResolving ||
				s.Status == downloader.StatusDownloading || s.Status == downloader.StatusPaused {
				hasRunning = true
				break
			}
		}
		m.dlTicking = hasRunning
		if hasRunning {
			return m, downloadTickCmd()
		}
		return m, nil

	case progressUpdatedMsg:
		m.loading = false
		m.loadMsg = ""
		if msg.err != nil {
			m.setStatus("Progress update failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.library = m.backend.LoadLibrary()
		m.syncLibrarySelection()
		m.setStatus(fmt.Sprintf("Updated %s -> Ep %d", msg.title, msg.newProgress), false)
		return m, nil

	case entrySavedMsg:
		m.loading = false
		m.loadMsg = ""
		if msg.err != nil {
			m.setStatus("Save failed: "+msg.err.Error(), true)
			return m, nil
		}
		m.library = m.backend.LoadLibrary()
		m.syncLibrarySelection()
		m.setStatus("Saved tracker entry for "+msg.title, false)
		return m, nil

	case browserOpenedMsg:
		if msg.err != nil {
			m.setStatus("Open browser failed: "+msg.err.Error(), true)
		} else {
			m.setStatus("Opened anime page in browser", false)
		}
		return m, nil

	case updateAvailableMsg:
		ver := strings.TrimSpace(msg.version)
		if ver != "" {
			m.updateAvailable = ver
			if !m.loading && !m.statusErr {
				m.setStatus(fmt.Sprintf("⬆ Update v%s available — run kaidy -u to update", ver), false)
			}
		}
		if ch := m.backend.UpdateNotices(); ch != nil {
			return m, waitForUpdateNotice(ch)
		}
		return m, nil

	case webSourceProbeDoneMsg:
		if m.sourcesEditor != nil {
			m.sourcesEditor.applyProbeResult(msg.probeID, msg.result)
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Ctrl+C always exits cleanly.
	if key == "ctrl+c" {
		m.result = ActionResult{Kind: ActionQuit}
		return m, tea.Quit
	}

	// Sources manager modal intercepts keys when active.
	if m.sourcesEditor != nil {
		act := m.sourcesEditor.handleKey(msg)
		if act.resetStats {
			if err := m.backend.ResetSourceStats(); err != nil {
				m.sourcesEditor.notice = "Failed to reset stats: " + err.Error()
				m.sourcesEditor.noticeErr = true
			} else {
				curMode := m.sourcesEditor.state.OrderMode
				reloaded := m.backend.LoadSources()
				reloaded.OrderMode = curMode
				m.sourcesEditor.state.Sources = reloaded.Sources
				m.sourcesEditor.notice = "Cleared Smart Sources speed & health stats"
				m.sourcesEditor.noticeErr = false
			}
			return m, nil
		}
		if act.startProbe {
			return m, tea.Batch(m.spinner.Tick, m.probeWebSourceCmd(act.probeID, act.probeURL))
		}
		if act.save {
			if err := m.backend.SaveSources(m.sourcesEditor.state); err != nil {
				m.setStatus(err.Error(), true)
			} else {
				m.settings = m.backend.LoadSettings()
				m.library = m.backend.LoadLibrary()
				switch {
				case m.backend.PrivateMode() && m.sourcesEditor.state.NoSaveCustomSourcesInPrivate:
					m.setStatus("Applied sources for this -nh session only (not saved to disk)", false)
				case m.backend.PrivateMode():
					m.setStatus("Saved custom sources to disk (other -nh settings in memory only)", false)
				default:
					m.setStatus("Saved streaming sources ("+m.sourcesEditor.state.OrderMode+")", false)
				}
			}
		}
		if act.closeModal {
			m.sourcesEditor = nil
		}
		return m, nil
	}

	// Keyboard shortcuts editor modal intercepts keys when active.
	if m.keybindingsEditor != nil {
		saved, closed := m.keybindingsEditor.handleKey(msg)
		if saved {
			m.keys = m.keybindingsEditor.kb.WithDefaults()
			if err := SaveKeyBindings(m.backend.ThemeConfigDir(), m.keys); err != nil {
				m.setStatus("Failed to save keybindings: "+err.Error(), true)
			} else {
				m.setStatus("Saved keyboard shortcuts to keybindings.json", false)
			}
		}
		if closed {
			m.keybindingsEditor = nil
		}
		return m, nil
	}

	// Discord RPC editor modal intercepts keys when active.
	if m.discordEditor != nil {
		closed, res, cmd := m.discordEditor.handleKey(msg)
		if closed {
			m.discordEditor = nil
			if res.Saved {
				m.settings.DiscordPresence = res.Enabled
				m.settings.DiscordDisableAdult = res.DisableAdult
				m.settings.DiscordClientId = res.ClientID
				m.settings.DiscordPreset = res.RPC.Preset
				if m.backend.PrivateMode() {
					m.setStatus("DRP settings applied in memory (private mode)", false)
				} else {
					if err := SaveDiscordRPCConfig(m.backend.ThemeConfigDir(), res.RPC); err != nil {
						m.setStatus("Failed to save DRP config: "+err.Error(), true)
						return m, cmd
					}
					if err := m.backend.SaveSettings(m.settings); err != nil {
						m.setStatus("Failed to save DRP settings: "+err.Error(), true)
						return m, cmd
					}
					m.setStatus("Saved Discord Rich Presence ("+discordPresetDisplayName(res.RPC.Preset)+")", false)
				}
			}
		}
		return m, cmd
	}

	// Entry editor modal intercepts keys when active.
	if m.editModal != nil {
		return m.handleEditModalKey(msg)
	}

	// Related anime modal intercepts keys when active.
	if m.relatedModal != nil {
		return m.handleRelatedModalKey(msg)
	}

	// Action menu modal intercepts keys when active.
	if m.actionModal != nil {
		return m.handleActionModalKey(msg)
	}

	// Help overlay intercepts keys when visible.
	if m.showHelp {
		if key == m.keys.Help || key == "?" || key == "esc" || key == m.keys.Quit || key == "q" {
			m.showHelp = false
		}
		return m, nil
	}

	// While typing in a text input, NEVER hijack printable characters (?, !, @, #, $, %, 1-5, d, q, etc.).
	if m.isTyping() {
		return m.handleTypingKey(msg)
	}

	// Global non-typing shortcuts.
	switch {
	case key == m.keys.Help:
		m.showHelp = true
		return m, nil
	case key == m.keys.Quit:
		m.result = ActionResult{Kind: ActionQuit}
		return m, tea.Quit
	case key == "tab":
		m.stepTab(1)
		return m, m.onTabEntered()
	case key == "shift+tab":
		m.stepTab(-1)
		return m, m.onTabEntered()
	case key == "ctrl+d":
		m.activeTab = TabDownloads
		return m, m.onTabEntered()
	}

	switch m.activeTab {
	case TabLibrary:
		return m.handleLibraryKey(msg)
	case TabBrowse:
		return m.handleBrowseKey(msg)
	case TabDownloads:
		return m.handleDownloadsKey(msg)
	case TabSettings:
		return m.handleSettingsKey(msg)
	}

	return m, nil
}

func (m Model) handleTypingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	// Tab / Shift+Tab always switch dashboard tabs cleanly even from search/filter inputs.
	if key == "tab" {
		m.stepTab(1)
		return m, m.onTabEntered()
	}
	if key == "shift+tab" {
		m.stepTab(-1)
		return m, m.onTabEntered()
	}

	if m.activeTab == TabBrowse && m.browseFocus == FocusSearch {
		switch key {
		case "esc":
			m.searchInput.Blur()
			if len(m.searchResults) > 0 {
				m.browseFocus = FocusTable
			}
			return m, nil
		case "enter":
			query := strings.TrimSpace(m.searchInput.Value())
			if query == "" {
				m.setStatus("Type an anime title to search", false)
				return m, nil
			}
			m.loading = true
			if m.searchProvider {
				m.loadMsg = fmt.Sprintf("Searching 10-provider stack for %q...", query)
			} else {
				m.loadMsg = fmt.Sprintf("Searching AniList for %q...", query)
			}
			return m, tea.Batch(m.spinner.Tick, m.runSearchCmd(query, m.searchProvider))
		}
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		return m, cmd
	}

	if m.activeTab == TabLibrary && m.libFiltering {
		switch key {
		case "esc", "enter":
			m.libFilter.Blur()
			m.libFiltering = false
			m.libCursor = 0
			m.libScroll = 0
			m.syncLibrarySelection()
			return m, m.loadLibrarySelectionCmd()
		}
		var cmd tea.Cmd
		m.libFilter, cmd = m.libFilter.Update(msg)
		m.libCursor = 0
		m.libScroll = 0
		m.syncLibrarySelection()
		return m, cmd
	}
	if m.activeTab == TabSettings && m.settingsFiltering {
		switch key {
		case "esc", "enter":
			m.settingsFilter.Blur()
			m.settingsFiltering = false
			m.settingsCursor = 0
			return m, nil
		}
		var cmd tea.Cmd
		m.settingsFilter, cmd = m.settingsFilter.Update(msg)
		m.settingsCursor = 0
		return m, cmd
	}
	if m.activeTab == TabSettings && m.settingsEditing {
		switch key {
		case "esc":
			m.settingsEditing = false
			m.settingsInput.Blur()
			m.setStatus("Edit cancelled", false)
			return m, nil
		case "enter":
			m.settingsEditing = false
			m.settingsInput.Blur()
			if row, ok := m.currentSettingRow(); ok && row.setText != nil {
				prevMeta := normalizeSettingsMetadataSource(m.settings.MetadataSource)
				prevLang := normalizeSettingsAnimeNameLanguage(m.settings.AnimeNameLanguage)
				prevScale := normalizeSettingsUIScale(m.settings.UIScale)
				prevHideCovers := m.settings.HideRestrictedCovers
				prevProto := m.proto
				row.setText(&m.settings, m.settingsInput.Value())
				return m.finishSettingsChange(row.label, prevMeta, prevLang, prevScale, prevHideCovers, prevProto)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.settingsInput, cmd = m.settingsInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleLibraryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	items := m.filteredLibraryItems()

	if m.libInfoFocus {
		if key == "esc" || key == "h" || key == "left" {
			m.libInfoFocus = false
			m.libInfo.Blur()
			return m, nil
		}
		return m, m.libInfo.Update(msg)
	}

	switch {
	case key == m.keys.SearchFocus:
		m.libFiltering = true
		m.libFilter.Focus()
		return m, textinput.Blink
	case key == "esc":
		if m.libFilter.Value() != "" {
			m.libFilter.SetValue("")
			m.libCursor = 0
			m.libScroll = 0
			m.syncLibrarySelection()
			return m, m.loadLibrarySelectionCmd()
		}
		return m, nil
	case key == "h" || key == "[" || key == "left":
		m.libCatIdx = (m.libCatIdx + len(libraryCategories) - 1) % len(libraryCategories)
		m.libCursor = 0
		m.libScroll = 0
		m.syncLibrarySelection()
		return m, m.loadLibrarySelectionCmd()
	case key == "l" || key == "]" || key == "right":
		m.libCatIdx = (m.libCatIdx + 1) % len(libraryCategories)
		m.libCursor = 0
		m.libScroll = 0
		m.syncLibrarySelection()
		return m, m.loadLibrarySelectionCmd()
	case key == "i":
		m.libInfoFocus = true
		m.libInfo.Focus()
		return m, nil
	case key == "up" || key == "k":
		if m.libCursor > 0 {
			m.libCursor--
			m.syncLibrarySelection()
			return m, m.loadLibrarySelectionCmd()
		}
		return m, nil
	case key == "down" || key == "j":
		if m.libCursor+1 < len(items) {
			m.libCursor++
			m.syncLibrarySelection()
			return m, m.loadLibrarySelectionCmd()
		}
		return m, nil
	case key == "enter":
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		m.actionModal = newActionModal(item, m.settings.SubOrDub).withCoverToggle(m.libInfo.IsCoverRestricted(), m.libInfo.IsCoverHidden())
		return m, nil
	case key == m.keys.RevealCover:
		if cmd := m.toggleActiveCoverReveal(); cmd != nil {
			return m, cmd
		}
		return m, nil
	case key == m.keys.WatchNow:
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		return m.launchWatchNext(item)
	case key == m.keys.EditEntry || key == "u":
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		m.editModal = newEditModal(item)
		return m, nil
	case key == m.keys.OpenEpisodes:
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		m.activeTab = TabBrowse
		m.searchResults = []AnimeItem{item}
		m.tableCursor = 0
		m.tableScroll = 0
		m.browseFocus = FocusSubList
		return m, m.selectBrowseRowCmd()
	case key == m.keys.Download:
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		nextEp := item.Progress + 1
		if item.TotalEpisodes > 0 && nextEp > item.TotalEpisodes {
			nextEp = item.TotalEpisodes
		}
		if nextEp < 1 {
			nextEp = 1
		}
		mode := m.settings.SubOrDub
		if mode != "dub" {
			mode = "sub"
		}
		return m, m.enqueueDownload(item, EpisodeItem{Number: nextEp, Label: fmt.Sprintf("%d", nextEp), Mode: mode})
	case key == "+":
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		if m.backend.PrivateMode() {
			m.setStatus("Private session (-nh): tracker progress updates are disabled", false)
			return m, nil
		}
		if !item.IsTracked {
			m.setStatus("Not a tracked entry — press Edit to add to tracker", false)
			return m, nil
		}
		nextProg := item.Progress + 1
		if item.TotalEpisodes > 0 && nextProg > item.TotalEpisodes {
			nextProg = item.TotalEpisodes
		}
		m.loading = true
		m.loadMsg = fmt.Sprintf("Updating %s to Ep %d...", item.DisplayTitle(), nextProg)
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			err := m.backend.UpdateProgress(ctx, item, nextProg)
			return progressUpdatedMsg{title: item.DisplayTitle(), newProgress: nextProg, err: err}
		})
	case key == "c":
		item, ep, ok := m.backend.ContinueLast()
		if !ok || item == nil {
			m.setStatus("No recently watched anime found in history", false)
			return m, nil
		}
		mode := m.settings.SubOrDub
		if mode != "dub" {
			mode = "sub"
		}
		m.result = ActionResult{
			Kind: ActionPlay,
			Playback: &PlaybackRequest{
				Anime:   *item,
				Episode: EpisodeItem{Number: ep, Label: fmt.Sprintf("%d", ep), Mode: mode},
				Resume:  true,
			},
		}
		return m, tea.Quit
	case key == m.keys.RemapProvider:
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		cp := item
		m.result = ActionResult{Kind: ActionRemapProvider, Anime: &cp}
		return m, tea.Quit
	case key == m.keys.Related:
		item, ok := m.currentLibraryItem()
		if !ok {
			return m, nil
		}
		if len(item.Related) == 0 {
			m.setStatus("No related anime found for this title", false)
			return m, nil
		}
		m.relatedModal = newRelatedModal(item, m.settings.AnimeNameLanguage)
		return m, nil
	}
	return m, nil
}

func (m Model) handleBrowseKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Direct pane jump shortcuts and customizable actions (only active when NOT typing).
	switch {
	case key == m.keys.SearchFocus || key == "1" || key == "!":
		m.browseFocus = FocusSearch
		m.browseInfo.Blur()
		m.searchInput.Focus()
		return m, textinput.Blink
	case key == "2" || key == "@":
		m.browseFocus = FocusTable
		m.searchInput.Blur()
		m.browseInfo.Blur()
		return m, nil
	case key == "3" || key == "#":
		m.browseFocus = FocusSubList
		m.searchInput.Blur()
		m.browseInfo.Blur()
		return m, nil
	case key == "4" || key == "$":
		m.browseFocus = FocusDubList
		m.searchInput.Blur()
		m.browseInfo.Blur()
		return m, nil
	case key == "5" || key == "%":
		m.browseFocus = FocusInfoBox
		m.searchInput.Blur()
		m.browseInfo.Focus()
		return m, nil
	case key == m.keys.ToggleSource:
		m.searchProvider = !m.searchProvider
		if m.searchProvider {
			m.setStatus("Browse source: Direct Provider Stack (Untracked)", false)
		} else {
			m.setStatus("Browse source: AniList Metadata (Tracked)", false)
		}
		return m, nil
	case key == m.keys.ActionMenu:
		if m.selectedAnime != nil {
			m.actionModal = newActionModal(*m.selectedAnime, m.settings.SubOrDub).withCoverToggle(m.browseInfo.IsCoverRestricted(), m.browseInfo.IsCoverHidden())
		}
		return m, nil
	case key == m.keys.RevealCover:
		if cmd := m.toggleActiveCoverReveal(); cmd != nil {
			return m, cmd
		}
		return m, nil
	case key == m.keys.Related:
		if m.selectedAnime != nil {
			if len(m.selectedAnime.Related) == 0 {
				m.setStatus("No related anime found for this title", false)
				return m, nil
			}
			m.relatedModal = newRelatedModal(*m.selectedAnime, m.settings.AnimeNameLanguage)
		}
		return m, nil
	}

	switch m.browseFocus {
	case FocusSearch:
		if key == "enter" || key == "i" {
			m.searchInput.Focus()
			return m, textinput.Blink
		}
		if key == "down" || key == "j" {
			m.browseFocus = FocusTable
		}
		return m, nil

	case FocusTable:
		switch key {
		case "up", "k":
			if m.tableCursor > 0 {
				m.tableCursor--
				return m, m.selectBrowseRowCmd()
			}
		case "down", "j":
			if m.tableCursor+1 < len(m.searchResults) {
				m.tableCursor++
				return m, m.selectBrowseRowCmd()
			}
		case "enter", "right", "l":
			if len(m.searchResults) > 0 {
				m.browseFocus = FocusSubList
				if len(m.subEpisodes) == 0 && len(m.dubEpisodes) == 0 {
					return m, m.selectBrowseRowCmd()
				}
			}
		}
		return m, nil

	case FocusSubList:
		switch {
		case key == "up" || key == "k":
			if m.subCursor > 0 {
				m.subCursor--
			}
		case key == "down" || key == "j":
			if m.subCursor+1 < len(m.subEpisodes) {
				m.subCursor++
			}
		case key == "right" || key == "l":
			m.browseFocus = FocusDubList
		case key == "left" || key == "h":
			m.browseFocus = FocusTable
		case key == "enter":
			if m.selectedAnime != nil && m.subCursor < len(m.subEpisodes) {
				m.result = ActionResult{
					Kind: ActionPlay,
					Playback: &PlaybackRequest{
						Anime:     *m.selectedAnime,
						Episode:   m.subEpisodes[m.subCursor],
						Untracked: m.searchProvider,
					},
				}
				return m, tea.Quit
			}
		case key == m.keys.Download:
			if m.selectedAnime != nil && m.subCursor < len(m.subEpisodes) {
				return m, m.enqueueDownload(*m.selectedAnime, m.subEpisodes[m.subCursor])
			}
		}
		return m, nil

	case FocusDubList:
		switch {
		case key == "up" || key == "k":
			if m.dubCursor > 0 {
				m.dubCursor--
			}
		case key == "down" || key == "j":
			if m.dubCursor+1 < len(m.dubEpisodes) {
				m.dubCursor++
			}
		case key == "right" || key == "l":
			m.browseFocus = FocusInfoBox
			m.browseInfo.Focus()
		case key == "left" || key == "h":
			m.browseFocus = FocusSubList
		case key == "enter":
			if m.selectedAnime != nil && m.dubCursor < len(m.dubEpisodes) {
				m.result = ActionResult{
					Kind: ActionPlay,
					Playback: &PlaybackRequest{
						Anime:     *m.selectedAnime,
						Episode:   m.dubEpisodes[m.dubCursor],
						Untracked: m.searchProvider,
					},
				}
				return m, tea.Quit
			}
		case key == m.keys.Download:
			if m.selectedAnime != nil && m.dubCursor < len(m.dubEpisodes) {
				return m, m.enqueueDownload(*m.selectedAnime, m.dubEpisodes[m.dubCursor])
			}
		}
		return m, nil

	case FocusInfoBox:
		if key == "left" || key == "h" || key == "esc" {
			m.browseFocus = FocusDubList
			m.browseInfo.Blur()
			return m, nil
		}
		return m, m.browseInfo.Update(msg)
	}
	return m, nil
}

func (m Model) handleDownloadsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	dm := m.backend.DownloadManager()
	if dm == nil {
		return m, nil
	}
	snaps := dm.Snapshots()
	switch msg.String() {
	case "up", "k":
		if m.dlCursor > 0 {
			m.dlCursor--
		}
	case "down", "j":
		if m.dlCursor+1 < len(snaps) {
			m.dlCursor++
		}
	case "p", " ":
		if m.dlCursor < len(snaps) {
			if dm.PauseToggle(snaps[m.dlCursor].ID) {
				m.setStatus("Toggled pause on download", false)
			}
		} else if active, ok := dm.ActiveSnapshot(); ok {
			dm.PauseToggle(active.ID)
		}
	case "x":
		if m.dlCursor < len(snaps) {
			if dm.Cancel(snaps[m.dlCursor].ID) {
				m.setStatus("Cancelled download", false)
			}
		}
	case "c":
		dm.ClearFinished()
		m.dlCursor = 0
		m.setStatus("Cleared finished downloads", false)
	}
	return m, nil
}

func normalizeSettingsAnimeNameLanguage(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "romaji") {
		return "romaji"
	}
	return "english"
}

type settingRow struct {
	label       string
	category    string
	description string
	hint        string
	value       func(SettingsState) string
	apply       func(*SettingsState)
	step        func(*SettingsState, int)
	textEdit    bool
	getText     func(SettingsState) string
	setText     func(*SettingsState, string)
}

func cycleOption(cur string, order []string, delta int, fallback string) string {
	for i, v := range order {
		if v == cur {
			idx := (i + delta + len(order)) % len(order)
			return order[idx]
		}
	}
	return fallback
}

var settingsRows = []settingRow{
	{
		label:       "Theme Preset",
		category:    "Appearance",
		description: "Switches Kaidy's color palette across all tabs, tables, pills, and modals immediately.",
		hint:        "←/→ or Enter to cycle presets",
		value:       func(s SettingsState) string { return theme.NormalizePreset(s.Theme) },
		step: func(s *SettingsState, d int) {
			presets := theme.PresetNames()
			s.Theme = cycleOption(theme.NormalizePreset(s.Theme), presets, d, presets[0])
		},
	},
	{
		label:       "UI Scale (Text Density)",
		category:    "Appearance",
		description: "Controls padding, row spacing, and cover art proportions (compact, normal, or large).",
		hint:        "←/→ or Enter to cycle scale",
		value:       func(s SettingsState) string { return normalizeSettingsUIScale(s.UIScale) },
		step: func(s *SettingsState, d int) {
			s.UIScale = cycleOption(normalizeSettingsUIScale(s.UIScale), []string{"compact", "normal", "large"}, d, "normal")
		},
	},
	{
		label:       "Default Start Tab",
		category:    "Appearance",
		description: "Choose whether Kaidy opens on Watch (hides Library on launch) or Library (always Watch in -nh private mode).",
		hint:        "← / → or Enter to switch (watch / library)",
		value:       func(s SettingsState) string { return defaultString(s.StartTab, "watch") },
		apply:       func(s *SettingsState) { s.StartTab = cycleOption(s.StartTab, []string{"watch", "library"}, 1, "watch") },
		step:        func(s *SettingsState, dir int) { s.StartTab = cycleOption(s.StartTab, []string{"watch", "library"}, dir, "watch") },
	},
	{
		label:       "Default Launch Mode",
		category:    "Appearance",
		description: "Interface opened when running kaidy with no mode flag: tui (dashboard), web (local streaming web app), rofi (launcher), or classic (compact list). Override anytime with -tui, -web, -rofi, or -classic.",
		hint:        "← / → or Enter to switch (tui / web / rofi / classic)",
		value:       func(s SettingsState) string { return normalizeSettingsDefaultMode(s.DefaultMode) },
		apply: func(s *SettingsState) {
			s.DefaultMode = cycleOption(normalizeSettingsDefaultMode(s.DefaultMode), []string{"tui", "web", "rofi", "classic"}, 1, "tui")
		},
		step: func(s *SettingsState, dir int) {
			s.DefaultMode = cycleOption(normalizeSettingsDefaultMode(s.DefaultMode), []string{"tui", "web", "rofi", "classic"}, dir, "tui")
		},
	},
	{
		label:       "Cover Image Protocol",
		category:    "Appearance",
		description: "Selects how anime cover art renders inside the terminal (auto picks best supported protocol).",
		hint:        "←/→ or Enter to cycle protocol",
		value:       func(s SettingsState) string { return string(cover.NormalizeProtocol(s.ImageProtocol)) },
		step: func(s *SettingsState, d int) {
			s.ImageProtocol = cycleOption(string(cover.NormalizeProtocol(s.ImageProtocol)), []string{"auto", "ueberzug", "kitty", "sixel", "halfblock", "ascii", "off"}, d, "auto")
		},
	},
	{
		label:       "Synopsis & Score Source",
		category:    "Sources",
		description: "Chooses whether synopses, community scores, and studios load from AniList or MyAnimeList.",
		hint:        "←/→ or Enter to cycle metadata source",
		value:       func(s SettingsState) string { return normalizeSettingsMetadataSource(s.MetadataSource) },
		step: func(s *SettingsState, d int) {
			s.MetadataSource = cycleOption(normalizeSettingsMetadataSource(s.MetadataSource), []string{"auto", "anilist", "myanimelist"}, d, "auto")
		},
	},
	{
		label:       "Manage Sources (Smart / Custom)...",
		category:    "Sources",
		description: "Switch Auto Smart Sources (latency & success ranking) vs Manual priority, reorder providers, or add custom endpoints.",
		hint:        "Enter or P to open Sources Manager",
		value: func(s SettingsState) string {
			mode := "Auto"
			if strings.EqualFold(strings.TrimSpace(s.ProviderOrderMode), "manual") {
				mode = "Manual"
			}
			return fmt.Sprintf("[%s] →", mode)
		},
	},
	{
		label:       "Don't Save Custom Sources in -nh",
		category:    "Sources",
		description: "When ON, custom sources added or edited while running `kaidy -nh` apply only to that private session and are not saved to custom_sources.json.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.NoSaveCustomSourcesInPrivate) },
		apply:       func(s *SettingsState) { s.NoSaveCustomSourcesInPrivate = !s.NoSaveCustomSourcesInPrivate },
	},
	{
		label:       "Edit Keyboard Shortcuts...",
		category:    "Controls & System",
		description: "Customize single-key dashboard and Now Playing shortcuts stored in keybindings.json.",
		hint:        "Enter or K to open Shortcuts Editor",
		value:       func(_ SettingsState) string { return "[Customize] →" },
	},
	{
		label:       "Stream Quality",
		category:    "Playback",
		description: "Preferred stream & download resolution; best automatically picks the highest working quality without errors.",
		hint:        "←/→ or Enter to step quality",
		value: func(s SettingsState) string {
			if strings.TrimSpace(s.StreamQuality) == "" {
				return "best"
			}
			return s.StreamQuality
		},
		step: func(s *SettingsState, d int) {
			cur := strings.ToLower(strings.TrimSpace(s.StreamQuality))
			if cur == "" {
				cur = "best"
			}
			s.StreamQuality = cycleOption(cur, []string{"best", "1080p", "720p", "480p", "360p", "worst"}, d, "1080p")
		},
	},
	{
		label:       "Video Player",
		category:    "Playback",
		description: "External media player used for playback: mpv (recommended, IPC progress + AniSkip), vlc, or iina (macOS).",
		hint:        "←/→ or Enter to cycle player",
		value: func(s SettingsState) string {
			p := strings.ToLower(strings.TrimSpace(s.Player))
			if p == "" {
				return "mpv"
			}
			return p
		},
		step: func(s *SettingsState, d int) {
			cur := strings.ToLower(strings.TrimSpace(s.Player))
			if cur == "" {
				cur = "mpv"
			}
			s.Player = cycleOption(cur, []string{"mpv", "vlc", "iina"}, d, "vlc")
		},
	},
	{
		label:       "Preferred Audio (Sub/Dub)",
		category:    "Playback",
		description: "Default audio stream preference when launching episodes via Quick Watch or Continue.",
		hint:        "Enter / ← / → to toggle sub/dub",
		value:       func(s SettingsState) string { return s.SubOrDub },
		apply: func(s *SettingsState) {
			if s.SubOrDub == "dub" {
				s.SubOrDub = "sub"
			} else {
				s.SubOrDub = "dub"
			}
		},
	},
	{
		label:       "Subtitle Style",
		category:    "Playback",
		description: "Chooses soft (toggleable track), hard (burned-in), or ask when providers offer both.",
		hint:        "←/→ or Enter to cycle style",
		value:       func(s SettingsState) string { return s.SubStyle },
		step: func(s *SettingsState, d int) {
			s.SubStyle = cycleOption(s.SubStyle, []string{"soft", "hard", "ask"}, d, "soft")
		},
	},
	{
		label:       "Subtitle Language",
		category:    "Playback",
		description: "Preferred subtitle language requested from providers and players.",
		hint:        "← / → or Enter to cycle language",
		value:       func(s SettingsState) string { return defaultString(s.SubsLanguage, "english") },
		apply: func(s *SettingsState) {
			s.SubsLanguage = cycleOption(s.SubsLanguage, []string{"english", "spanish", "french", "german", "portuguese", "arabic", "italian", "indonesian"}, 1, "english")
		},
		step: func(s *SettingsState, dir int) {
			s.SubsLanguage = cycleOption(s.SubsLanguage, []string{"english", "spanish", "french", "german", "portuguese", "arabic", "italian", "indonesian"}, dir, "english")
		},
	},
	{
		label:       "Next Episode Prompt",
		category:    "Playback",
		description: "Ask before advancing to the next episode after the current one finishes.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.NextEpisodePrompt) },
		apply:       func(s *SettingsState) { s.NextEpisodePrompt = !s.NextEpisodePrompt },
	},
	{
		label:       "Anime Title Language",
		category:    "Appearance",
		description: "Displays anime and Related Anime titles in English or Romaji across Library, Watch, and Modals.",
		hint:        "Enter / ← / → to toggle english/romaji",
		value:       func(s SettingsState) string { return normalizeSettingsAnimeNameLanguage(s.AnimeNameLanguage) },
		apply: func(s *SettingsState) {
			if normalizeSettingsAnimeNameLanguage(s.AnimeNameLanguage) == "romaji" {
				s.AnimeNameLanguage = "english"
			} else {
				s.AnimeNameLanguage = "romaji"
			}
		},
	},
	{
		label:       "Mark Complete Threshold",
		category:    "Playback",
		description: "Percentage of an episode watched before automatically updating tracker progress as completed (50%-100%).",
		hint:        "←/→ to step by 5%",
		value: func(s SettingsState) string {
			pct := s.PercentageToMarkComplete
			if pct <= 0 {
				pct = 85
			}
			return fmt.Sprintf("%d%%", pct)
		},
		step: func(s *SettingsState, d int) {
			pct := s.PercentageToMarkComplete
			if pct <= 0 {
				pct = 85
			}
			pct += d * 5
			if pct > 100 {
				pct = 50
			} else if pct < 50 {
				pct = 100
			}
			s.PercentageToMarkComplete = pct
		},
	},
	{
		label:       "Player Start Timeout",
		category:    "Playback",
		description: "Seconds to wait for MPV IPC socket initialization before failing over or timing out (10s-60s).",
		hint:        "←/→ to step by 5s",
		value: func(s SettingsState) string {
			t := s.MpvPlaybackStartTimeout
			if t <= 0 {
				t = 20
			}
			return fmt.Sprintf("%ds", t)
		},
		step: func(s *SettingsState, d int) {
			t := s.MpvPlaybackStartTimeout
			if t <= 0 {
				t = 20
			}
			t += d * 5
			if t > 60 {
				t = 10
			} else if t < 10 {
				t = 60
			}
			s.MpvPlaybackStartTimeout = t
		},
	},
	{
		label:       "Download Directory",
		category:    "Downloads",
		description: "Base folder where downloaded episodes are saved when Download to Working Dir is OFF.",
		hint:        "Enter to edit path inline",
		textEdit:    true,
		value: func(s SettingsState) string {
			if strings.TrimSpace(s.DownloadDir) == "" {
				return "$HOME/Videos/kaidy"
			}
			return s.DownloadDir
		},
		getText: func(s SettingsState) string { return s.DownloadDir },
		setText: func(s *SettingsState, v string) { s.DownloadDir = strings.TrimSpace(v) },
	},
	{
		label:       "Extra MPV Args",
		category:    "Playback",
		description: "Additional flags passed directly to MPV on launch (for example: --hwdec=auto or --fs).",
		hint:        "Enter to edit flags inline",
		textEdit:    true,
		value: func(s SettingsState) string {
			if strings.TrimSpace(s.MpvArgs) == "" {
				return "(none)"
			}
			return s.MpvArgs
		},
		getText: func(s SettingsState) string { return s.MpvArgs },
		setText: func(s *SettingsState, v string) { s.MpvArgs = strings.TrimSpace(v) },
	},
	{
		label:       "Auto-Skip Openings (AniSkip)",
		category:    "Playback",
		description: "Automatically seeks past anime opening theme timestamps supplied by AniSkip inside MPV.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.SkipOp) },
		apply:       func(s *SettingsState) { s.SkipOp = !s.SkipOp },
	},
	{
		label:       "Auto-Skip Endings (AniSkip)",
		category:    "Playback",
		description: "Automatically skips ending credits when AniSkip ending timestamps are available.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.SkipEd) },
		apply:       func(s *SettingsState) { s.SkipEd = !s.SkipEd },
	},
	{
		label:       "Skip Filler Episodes (Jikan)",
		category:    "Playback",
		description: "Detects filler episodes via MyAnimeList/Jikan metadata and prompts to skip over them.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.SkipFiller) },
		apply:       func(s *SettingsState) { s.SkipFiller = !s.SkipFiller },
	},
	{
		label:       "Skip Recap Episodes (Jikan)",
		category:    "Playback",
		description: "Detects recap episodes via Jikan metadata and skips them during continuous playback.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.SkipRecap) },
		apply:       func(s *SettingsState) { s.SkipRecap = !s.SkipRecap },
	},
	{
		label:       "In-MPV Episode Playlist",
		category:    "Playback",
		description: "Loads the season's episodes into MPV's playlist so pressing > / < advances inside MPV smoothly.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.MpvEpisodePlaylist) },
		apply:       func(s *SettingsState) { s.MpvEpisodePlaylist = !s.MpvEpisodePlaylist },
	},
	{
		label:       "Score on Completion",
		category:    "Playback",
		description: "Prompts you to rate an anime on AniList/MAL right when you complete its final episode.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.ScoreOnCompletion) },
		apply:       func(s *SettingsState) { s.ScoreOnCompletion = !s.ScoreOnCompletion },
	},
	{
		label:       "Remember MPV Speed",
		category:    "Playback",
		description: "Preserves your adjusted MPV playback speed across episodes in the same watching session.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.SaveMpvSpeed) },
		apply:       func(s *SettingsState) { s.SaveMpvSpeed = !s.SaveMpvSpeed },
	},
	{
		label:       "Show [NEW] Episode Badges",
		category:    "Appearance",
		description: "Highlights airing shows in your Library with a [NEW] badge when unseen aired episodes are out.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.ShowNewEpisodes) },
		apply:       func(s *SettingsState) { s.ShowNewEpisodes = !s.ShowNewEpisodes },
	},
	{
		label:       "Check Updates on Startup",
		category:    "Controls & System",
		description: "Checks GitHub Releases in the background without slowing launch and surfaces live update notices.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.CheckUpdates) },
		apply:       func(s *SettingsState) { s.CheckUpdates = !s.CheckUpdates },
	},
	{
		label:       "Discord Rich Presence (DRP)",
		category:    "Privacy & DRP",
		description: "Broadcasts current anime title, episode, and progress to Discord while watching.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.DiscordPresence) },
		apply:       func(s *SettingsState) { s.DiscordPresence = !s.DiscordPresence },
	},
	{
		label:       "Disable DRP for 18+ Anime",
		category:    "Privacy & DRP",
		description: "Automatically suppresses Discord Rich Presence whenever the active anime is rated 18+ or Adult.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.DiscordDisableAdult) },
		apply:       func(s *SettingsState) { s.DiscordDisableAdult = !s.DiscordDisableAdult },
	},
	{
		label:       "Edit Discord Presence (DRP)...",
		category:    "Privacy & DRP",
		description: "Configure DRP presets, custom line templates, playback timestamps, Client ID, and live preview.",
		hint:        "Enter or D to open DRP Editor",
		value:       func(s SettingsState) string { return fmt.Sprintf("[%s] →", discordPresetDisplayName(s.DiscordPreset)) },
	},
	{
		label:       "Download to Working Dir",
		category:    "Downloads",
		description: "Saves downloaded episodes inside the directory where kaidy was launched instead of Download Directory.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.DownloadToWorkingDirectory) },
		apply:       func(s *SettingsState) { s.DownloadToWorkingDirectory = !s.DownloadToWorkingDirectory },
	},
	{
		label:       "Vim Keys (Classic Menus)",
		category:    "Controls & System",
		description: "Enable Vim navigation keys (j/k/h/l, /) inside classic fuzzy-list menus.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.VimKeys) },
		apply:       func(s *SettingsState) { s.VimKeys = !s.VimKeys },
	},
	{
		label:       "Start Menu / App Icon",
		category:    "Controls & System",
		description: "Controls whether Kaidy installs an application launcher entry and icon on your desktop.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.StartMenuIcon) },
		apply:       func(s *SettingsState) { s.StartMenuIcon = !s.StartMenuIcon },
	},
	{
		label:       "Tracker Account & Sync...",
		category:    "Controls & System",
		description: "Switch tracking mode (AniList, MyAnimeList, Both, or Local) and run two-way list sync.",
		hint:        "Enter or T to open Tracker selector",
		value:       func(s SettingsState) string { return fmt.Sprintf("[%s] →", defaultString(s.TrackingRemote, "Local")) },
	},
	{
		label:       "Run Setup Wizard...",
		category:    "Controls & System",
		description: "Re-open Kaidy's interactive setup wizard for tracking, theme, player, and privacy defaults.",
		hint:        "Enter or S to launch Setup Wizard",
		value:       func(s SettingsState) string { return "[Open] →" },
	},
	{
		label:       "Hide Mature Content",
		category:    "Privacy & DRP",
		description: "Hides 18+ / Adult titles from Watch searches and your Library front page by default.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.HideMatureContent) },
		apply:       func(s *SettingsState) { s.HideMatureContent = !s.HideMatureContent },
	},
	{
		label:       "Private Session Tracker (-nh)",
		category:    "Privacy & DRP",
		description: "Remembered remote tracker choice for -nh private mode. Local history and Discord stay off regardless.",
		hint:        "← / → or Enter to cycle (none / anilist / myanimelist / both)",
		value:       func(s SettingsState) string { return defaultString(s.PrivateTrackingRemote, "none") },
		apply: func(s *SettingsState) {
			s.PrivateTrackingRemote = cycleOption(s.PrivateTrackingRemote, []string{"none", "anilist", "myanimelist", "anilist+myanimelist"}, 1, "none")
		},
		step: func(s *SettingsState, dir int) {
			s.PrivateTrackingRemote = cycleOption(s.PrivateTrackingRemote, []string{"none", "anilist", "myanimelist", "anilist+myanimelist"}, dir, "none")
		},
	},
	{
		label:       "Hide R-17+/18+ Covers",
		category:    "Privacy & DRP",
		description: "Replaces R-17+/18+ cover art with a safe placeholder until revealed with v.",
		hint:        "Enter / ← / → to toggle ON/OFF",
		value:       func(s SettingsState) string { return boolBadge(s.HideRestrictedCovers) },
		apply:       func(s *SettingsState) { s.HideRestrictedCovers = !s.HideRestrictedCovers },
	},
}

func boolBadge(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func (m Model) finishSettingsChange(label, prevMeta, prevLang, prevScale string, prevHideCovers bool, prevProto cover.Protocol) (tea.Model, tea.Cmd) {
	nextScale := normalizeSettingsUIScale(m.settings.UIScale)
	m.settings.UIScale = nextScale
	m.styles = theme.LoadScaled(m.backend.ThemeConfigDir(), m.settings.Theme, nextScale)
	m.proto = cover.DetectProtocol(m.settings.ImageProtocol, nil)
	m.libInfo.SetStyles(m.styles)
	m.browseInfo.SetStyles(m.styles)
	m.libInfo.SetScale(nextScale)
	m.browseInfo.SetScale(nextScale)
	m.libInfo.SetHideRestrictedCovers(m.settings.HideRestrictedCovers)
	m.browseInfo.SetHideRestrictedCovers(m.settings.HideRestrictedCovers)
	m.spinner.Style = m.styles.Spinner
	applyInputTheme(&m.searchInput, m.styles)
	applyInputTheme(&m.libFilter, m.styles)
	applyInputTheme(&m.settingsInput, m.styles)
	applyInputTheme(&m.settingsFilter, m.styles)
	m.dlProgress = newThemedProgress(m.styles, m.dlProgress.Width)
	m.resizeComponents()
	m.ensureActiveTabVisible()
	var cmds []tea.Cmd
	hideCoversChanged := m.settings.HideRestrictedCovers != prevHideCovers
	if hideCoversChanged && m.settings.HideRestrictedCovers {
		m.libInfo.SetCoverRevealed(false)
		m.browseInfo.SetCoverRevealed(false)
		if m.ueberzug != nil {
			m.ueberzug.Clear()
		}
	}
	if m.proto != prevProto || nextScale != prevScale || (hideCoversChanged && !m.settings.HideRestrictedCovers) {
		if m.ueberzug != nil {
			if prevProto == cover.ProtocolUeberzug {
				m.ueberzug.Clear()
			}
			m.ueberzug.SetOutputMode(cover.UeberzugOutputMode(nil))
		}
		m.libInfo.ClearCover()
		m.browseInfo.ClearCover()
		if item, ok := m.currentLibraryItem(); ok && item.CoverURL != "" {
			if cmd := m.fetchCoverCmd(item.CoverURL, &m.libInfo); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		if m.selectedAnime != nil && m.selectedAnime.CoverURL != "" {
			if cmd := m.fetchCoverCmd(m.selectedAnime.CoverURL, &m.browseInfo); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	if normalizeSettingsMetadataSource(m.settings.MetadataSource) != prevMeta {
		m.resetCachedMetadata()
	}
	if nextLang := normalizeSettingsAnimeNameLanguage(m.settings.AnimeNameLanguage); nextLang != prevLang {
		m.applyAnimeNameLanguage(nextLang)
	}
	m.library = m.backend.LoadLibrary()
	m.syncLibrarySelection()
	if err := m.backend.SaveSettings(m.settings); err != nil {
		m.setStatus("Failed to save setting: "+err.Error(), true)
	} else {
		m.setStatus("Saved setting: "+label, false)
	}
	if len(cmds) > 0 {
		return m, tea.Batch(cmds...)
	}
	return m, nil
}

func (m Model) settingsRowsForCategory(cat string) []settingRow {
	if cat == "" || cat == "All" {
		return settingsRows
	}
	out := make([]settingRow, 0, len(settingsRows))
	for _, r := range settingsRows {
		if r.category == cat {
			out = append(out, r)
		}
	}
	return out
}

func (m Model) filteredSettingsRows() []settingRow {
	idx := m.settingsCatIdx
	if idx < 0 || idx >= len(settingsCategories) {
		idx = 0
	}
	raw := m.settingsRowsForCategory(settingsCategories[idx])
	q := strings.ToLower(strings.TrimSpace(m.settingsFilter.Value()))
	if q == "" {
		return raw
	}
	filtered := make([]settingRow, 0, len(raw))
	for _, r := range raw {
		val := strings.ToLower(r.value(m.settings))
		if strings.Contains(strings.ToLower(r.label), q) ||
			strings.Contains(strings.ToLower(r.category), q) ||
			strings.Contains(strings.ToLower(r.description), q) ||
			strings.Contains(val, q) {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func (m Model) currentSettingRow() (settingRow, bool) {
	rows := m.filteredSettingsRows()
	if len(rows) == 0 {
		return settingRow{}, false
	}
	cur := m.settingsCursor
	if cur < 0 {
		cur = 0
	}
	if cur >= len(rows) {
		cur = len(rows) - 1
	}
	return rows[cur], true
}

func (m Model) handleSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	rows := m.filteredSettingsRows()
	switch key {
	case m.keys.SearchFocus:
		m.settingsFiltering = true
		m.settingsFilter.Focus()
		return m, textinput.Blink
	case "esc":
		if m.settingsFilter.Value() != "" {
			m.settingsFilter.SetValue("")
			m.settingsCursor = 0
		}
		return m, nil
	case "h", "[":
		m.settingsCatIdx = (m.settingsCatIdx + len(settingsCategories) - 1) % len(settingsCategories)
		m.settingsCursor = 0
		return m, nil
	case "l", "]":
		m.settingsCatIdx = (m.settingsCatIdx + 1) % len(settingsCategories)
		m.settingsCursor = 0
		return m, nil
	case "up", "k":
		if m.settingsCursor > 0 {
			m.settingsCursor--
		}
	case "down", "j":
		if m.settingsCursor+1 < len(rows) {
			m.settingsCursor++
		}
	case "left", "right", "enter", " ":
		if row, ok := m.currentSettingRow(); ok {
			switch row.label {
			case "Edit Discord Presence (DRP)...":
				if key == "enter" || key == " " || key == "right" {
					m.discordEditor = newDiscordEditorModal(m.settings, LoadDiscordRPCConfig(m.backend.ThemeConfigDir()))
				}
				return m, nil
			case "Manage Sources (Smart / Custom)...":
				if key == "enter" || key == " " || key == "right" {
					m.sourcesEditor = newSourcesEditorModal(m.backend.LoadSources())
				}
				return m, nil
			case "Edit Keyboard Shortcuts...":
				if key == "enter" || key == " " || key == "right" {
					m.keybindingsEditor = newKeybindingsEditorModal(m.keys)
				}
				return m, nil
			case "Tracker Account & Sync...":
				if key == "enter" || key == " " || key == "right" {
					m.result = ActionResult{Kind: ActionChangeTracker}
					return m, tea.Quit
				}
				return m, nil
			case "Run Setup Wizard...":
				if key == "enter" || key == " " || key == "right" {
					m.result = ActionResult{Kind: ActionRunSetup}
					return m, tea.Quit
				}
				return m, nil
			}
			if row.textEdit {
				if key == "enter" || key == " " {
					m.settingsEditing = true
					m.settingsInput.SetValue(row.getText(m.settings))
					m.settingsInput.Focus()
					return m, textinput.Blink
				}
				return m, nil
			}
			delta := 1
			if key == "left" {
				delta = -1
			}
			prevMeta := normalizeSettingsMetadataSource(m.settings.MetadataSource)
			prevLang := normalizeSettingsAnimeNameLanguage(m.settings.AnimeNameLanguage)
			prevScale := normalizeSettingsUIScale(m.settings.UIScale)
			prevHideCovers := m.settings.HideRestrictedCovers
			prevProto := m.proto
			if row.step != nil {
				row.step(&m.settings, delta)
			} else if row.apply != nil {
				row.apply(&m.settings)
			}
			return m.finishSettingsChange(row.label, prevMeta, prevLang, prevScale, prevHideCovers, prevProto)
		}
	case "P":
		m.sourcesEditor = newSourcesEditorModal(m.backend.LoadSources())
		return m, nil
	case "K":
		m.keybindingsEditor = newKeybindingsEditorModal(m.keys)
		return m, nil
	case "D":
		m.discordEditor = newDiscordEditorModal(m.settings, LoadDiscordRPCConfig(m.backend.ThemeConfigDir()))
		return m, nil
	case "T":
		m.result = ActionResult{Kind: ActionChangeTracker}
		return m, tea.Quit
	case "S":
		m.result = ActionResult{Kind: ActionRunSetup}
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) onTabEntered() tea.Cmd {
	m.searchInput.Blur()
	m.libFilter.Blur()
	m.libFiltering = false
	m.settingsEditing = false
	m.settingsInput.Blur()
	m.settingsFiltering = false
	m.settingsFilter.Blur()
	m.libInfoFocus = false
	m.libInfo.Blur()
	m.browseInfo.Blur()

	switch m.activeTab {
	case TabLibrary:
		return m.loadLibrarySelectionCmd()
	case TabBrowse:
		if len(m.searchResults) == 0 {
			m.browseFocus = FocusSearch
			m.searchInput.Focus()
			return textinput.Blink
		}
		if m.selectedAnime != nil {
			return m.fetchCoverCmd(m.selectedAnime.CoverURL, &m.browseInfo)
		}
	case TabDownloads:
		if !m.dlTicking {
			m.dlTicking = true
			return downloadTickCmd()
		}
	}
	return nil
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusErr = isErr
}

func (m *Model) enqueueDownload(item AnimeItem, ep EpisodeItem) tea.Cmd {
	dm := m.backend.DownloadManager()
	if dm == nil {
		m.setStatus("Download manager unavailable", true)
		return nil
	}
	dm.Enqueue(downloader.JobRequest{
		AnimeTitle:    item.DisplayTitle(),
		ProviderID:    item.ProviderID,
		ProviderName:  item.ProviderName,
		MalID:         item.MalID,
		AnilistID:     item.AnilistID,
		EpisodeNumber: ep.Number,
		EpisodeLabel:  ep.Label,
		Mode:          ep.Mode,
		Quality:       m.settings.StreamQuality,
	})
	m.setStatus(fmt.Sprintf("Queued download: %s Ep %s (%s)", item.DisplayTitle(), ep.Label, strings.ToUpper(ep.Mode)), false)
	if !m.dlTicking {
		m.dlTicking = true
		return downloadTickCmd()
	}
	return nil
}

func (m *Model) probeWebSourceCmd(probeID int, rawURL string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		return webSourceProbeDoneMsg{
			probeID: probeID,
			result:  m.backend.ProbeWebSource(ctx, rawURL),
		}
	}
}

func (m *Model) runSearchCmd(query string, untracked bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var items []AnimeItem
		var err error
		if untracked {
			items, err = m.backend.SearchProviders(ctx, query, m.settings.SubOrDub)
		} else {
			items, err = m.backend.SearchTracked(ctx, query)
		}
		return searchDoneMsg{query: query, untracked: untracked, items: items, err: err}
	}
}

func (m *Model) selectBrowseRowCmd() tea.Cmd {
	if m.tableCursor < 0 || m.tableCursor >= len(m.searchResults) {
		return nil
	}
	cp := m.searchResults[m.tableCursor]
	m.selectedAnime = &cp
	m.browseInfo.SetAnime(m.selectedAnime)
	m.subEpisodes = nil
	m.dubEpisodes = nil
	m.subCursor, m.dubCursor = 0, 0

	detailCmd := func() tea.Msg {
		if cp.DetailsLoaded && cp.Description != "" && cp.MetaSource != "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		item, err := m.backend.FetchDetails(ctx, cp)
		return detailsLoadedMsg{item: item, err: err}
	}
	coverCmd := m.fetchCoverCmd(cp.CoverURL, &m.browseInfo)

	if IsUnreleasedStatus(cp.Status) {
		m.loading = false
		m.loadMsg = ""
		m.browseFocus = FocusInfoBox
		m.browseInfo.Focus()
		m.setStatus("Upcoming (not yet released) — press m to add to Planning", false)
		return tea.Batch(detailCmd, coverCmd)
	}

	m.loading = true
	m.loadMsg = fmt.Sprintf("Loading episodes for %s...", cp.DisplayTitle())

	epCmd := func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		sub, dub, pid, pname, err := m.backend.FetchEpisodes(ctx, cp)
		return episodesLoadedMsg{
			animeID:      cp.ID,
			sub:          sub,
			dub:          dub,
			providerID:   pid,
			providerName: pname,
			err:          err,
		}
	}
	return tea.Batch(m.spinner.Tick, epCmd, detailCmd, coverCmd)
}

func (m *Model) fetchDetailsCmd(item AnimeItem) tea.Cmd {
	if item.AnilistID <= 0 && item.MalID <= 0 {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		enriched, err := m.backend.FetchDetails(ctx, item)
		return detailsLoadedMsg{item: enriched, err: err}
	}
}

func (m *Model) loadLibrarySelectionCmd() tea.Cmd {
	item, ok := m.currentLibraryItem()
	if !ok {
		return nil
	}
	var cmds []tea.Cmd
	if cmd := m.fetchCoverCmd(item.CoverURL, &m.libInfo); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if !item.DetailsLoaded || strings.TrimSpace(item.Description) == "" {
		if cmd := m.fetchDetailsCmd(item); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}

func (m *Model) fetchCoverCmd(imgURL string, box *InfoBox) tea.Cmd {
	imgURL = strings.TrimSpace(imgURL)
	if imgURL == "" || m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		return nil
	}
	if box != nil && box.IsCoverHidden() {
		return nil
	}
	renderer := m.backend.CoverRenderer()
	if renderer == nil {
		return nil
	}
	cols, rows := box.CoverDimensions()
	proto := m.proto
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		rendered, err := renderer.RenderURL(ctx, imgURL, proto, cols, rows)
		return coverLoadedMsg{rendered: rendered, url: imgURL, err: err}
	}
}

func isMatureAnimeItem(it AnimeItem) bool {
	if it.IsAdult {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(it.Rating)) {
	case "18+", "rx", "r+", "hentai", "erotica", "pornographic", "adult", "mature", "nsfw", "explicit":
		return true
	}
	for _, g := range it.Genres {
		switch strings.ToLower(strings.TrimSpace(g)) {
		case "hentai", "erotica", "adult", "smut", "pornographic", "nsfw", "mature":
			return true
		}
	}
	return false
}

func isRestrictedCoverItem(it AnimeItem) bool {
	if isMatureAnimeItem(it) {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(it.Rating)) {
	case "r-17+", "r", "17+", "suggestive":
		return true
	}
	for _, g := range it.Genres {
		if strings.EqualFold(strings.TrimSpace(g), "ecchi") {
			return true
		}
	}
	return false
}

func (m *Model) activeInfoBoxPtr() *InfoBox {
	switch m.activeTab {
	case TabLibrary:
		return &m.libInfo
	case TabBrowse:
		return &m.browseInfo
	default:
		return nil
	}
}

func (m Model) activeTabCoverHidden() bool {
	switch m.activeTab {
	case TabLibrary:
		return m.libInfo.IsCoverHidden()
	case TabBrowse:
		return m.browseInfo.IsCoverHidden()
	default:
		return false
	}
}

func (m *Model) toggleActiveCoverReveal() tea.Cmd {
	box := m.activeInfoBoxPtr()
	if box == nil || box.item == nil {
		return nil
	}
	if !m.settings.HideRestrictedCovers || !box.IsCoverRestricted() {
		m.setStatus("Cover is already visible", false)
		return nil
	}
	if box.IsCoverHidden() {
		box.SetCoverRevealed(true)
		m.setStatus("Restricted cover revealed — press v to hide again", false)
		return m.fetchCoverCmd(box.item.CoverURL, box)
	}
	box.SetCoverRevealed(false)
	if m.ueberzug != nil {
		m.ueberzug.Clear()
	}
	m.setStatus("Restricted cover hidden — press v to view", false)
	return nil
}

func (m *Model) visibleCategoryItems(cat string) []AnimeItem {
	raw := m.library.CategoryList(cat)
	if !m.settings.HideMatureContent {
		return raw
	}
	visible := make([]AnimeItem, 0, len(raw))
	for _, it := range raw {
		if isMatureAnimeItem(it) {
			continue
		}
		visible = append(visible, it)
	}
	return visible
}

func (m *Model) filteredLibraryItems() []AnimeItem {
	raw := m.visibleCategoryItems(libraryCategories[m.libCatIdx])
	q := strings.ToLower(strings.TrimSpace(m.libFilter.Value()))
	if q == "" {
		return raw
	}
	filtered := make([]AnimeItem, 0, len(raw))
	for _, it := range raw {
		if strings.Contains(strings.ToLower(it.DisplayTitle()), q) ||
			strings.Contains(strings.ToLower(it.RomajiTitle), q) ||
			strings.Contains(strings.ToLower(it.EnglishTitle), q) {
			filtered = append(filtered, it)
		}
	}
	return filtered
}

func (m *Model) currentLibraryItem() (AnimeItem, bool) {
	items := m.filteredLibraryItems()
	if len(items) == 0 {
		return AnimeItem{}, false
	}
	if m.libCursor >= len(items) {
		m.libCursor = len(items) - 1
	}
	if m.libCursor < 0 {
		m.libCursor = 0
	}
	return items[m.libCursor], true
}

func (m *Model) syncLibrarySelection() {
	if item, ok := m.currentLibraryItem(); ok {
		m.libInfo.SetAnime(&item)
	} else {
		m.libInfo.SetAnime(nil)
	}
}

func (m *Model) resizeComponents() {
	bodyH := m.height - 5
	if bodyH < 10 {
		bodyH = 10
	}
	m.searchInput.Width = maxInt(20, m.width-34)
	m.libFilter.Width = maxInt(16, m.width/3)
	m.settingsFilter.Width = maxInt(14, minInt(28, m.width/4))
	m.dlProgress.Width = maxInt(20, m.width/2-8)

	// Library InfoBox dimensions.
	libInfoW := m.width / 2
	if m.width < 95 {
		libInfoW = m.width - 2
	}
	m.libInfo.SetSize(libInfoW, bodyH-2)

	// Browse bottom-right InfoBox dimensions.
	epCols := 22
	if m.width < 110 {
		epCols = 18
	}
	browseInfoW := m.width - epCols*2 - 4
	if m.width < 95 {
		browseInfoW = m.width - 2
	}
	bottomH := bodyH / 2
	if bottomH < 10 {
		bottomH = 10
	}
	m.browseInfo.SetSize(browseInfoW, bottomH)
}

// View renders the active dashboard tab, status bar, and any active modal.
func (m Model) View() string {
	m.syncUeberzugOverlay()
	var prefix string
	modalOpen := m.showHelp || m.actionModal != nil || m.editModal != nil || m.relatedModal != nil || m.discordEditor != nil || m.sourcesEditor != nil || m.keybindingsEditor != nil
	if m.proto == cover.ProtocolKitty && (modalOpen || m.activeTab == TabDownloads || m.activeTab == TabSettings || m.activeTabCoverHidden()) {
		prefix = cover.ClearKitty(cover.DefaultKittyImageID)
	}

	if m.sourcesEditor != nil {
		return prefix + m.styles.PaintCanvas(m.sourcesEditor.render(m.styles, m.spinner.View(), m.width, m.height), m.width, m.height)
	}
	if m.keybindingsEditor != nil {
		return prefix + m.styles.PaintCanvas(m.keybindingsEditor.render(m.styles, m.width, m.height), m.width, m.height)
	}
	if m.discordEditor != nil {
		return prefix + m.styles.PaintCanvas(m.discordEditor.render(m.styles, m.width, m.height), m.width, m.height)
	}

	if m.editModal != nil {
		return prefix + m.styles.PaintCanvas(m.editModal.render(m.styles, m.width, m.height), m.width, m.height)
	}
	if m.relatedModal != nil {
		return prefix + m.styles.PaintCanvas(m.relatedModal.render(m.styles, m.width, m.height), m.width, m.height)
	}
	if m.actionModal != nil {
		return prefix + m.styles.PaintCanvas(m.actionModal.render(m.styles, m.width, m.height), m.width, m.height)
	}
	if m.showHelp {
		return prefix + m.styles.PaintCanvas(renderHelpOverlay(m.styles, m.keys, m.width, m.height), m.width, m.height)
	}

	header := m.renderHeader()
	var body string
	switch m.activeTab {
	case TabLibrary:
		body = m.renderLibraryTab()
	case TabBrowse:
		body = m.renderBrowseTab()
	case TabDownloads:
		body = m.renderDownloadsTab()
	case TabSettings:
		body = m.renderSettingsTab()
	}
	footer := m.renderStatusBar()

	return prefix + m.styles.PaintCanvas(lipgloss.JoinVertical(lipgloss.Left, header, body, footer), m.width, m.height)
}

func (m Model) syncUeberzugOverlay() {
	if m.ueberzug == nil {
		return
	}
	modalOpen := m.showHelp || m.actionModal != nil || m.editModal != nil || m.relatedModal != nil || m.discordEditor != nil || m.sourcesEditor != nil || m.keybindingsEditor != nil
	if m.proto != cover.ProtocolUeberzug || modalOpen || m.activeTab == TabDownloads || m.activeTab == TabSettings {
		m.ueberzug.Clear()
		return
	}
	var box *InfoBox
	var x, y int
	switch m.activeTab {
	case TabLibrary:
		if m.width < 95 {
			m.ueberzug.Clear()
			return
		}
		leftW := m.width / 2
		box = &m.libInfo
		x = leftW + 2
		y = 4
	case TabBrowse:
		if m.width < 80 {
			m.ueberzug.Clear()
			return
		}
		bodyH := maxInt(12, m.height-5)
		tableH := maxInt(6, (bodyH-4)/2)
		epW := 22
		if m.width < 110 {
			epW = 18
		}
		box = &m.browseInfo
		x = epW*2 + 2
		y = 5 + tableH + 1
	default:
		m.ueberzug.Clear()
		return
	}
	if box == nil || box.IsCoverHidden() || box.cover == nil || box.cover.Protocol != cover.ProtocolUeberzug || box.cover.FilePath == "" {
		m.ueberzug.Clear()
		return
	}
	cols, rows := box.CoverDimensions()
	m.ueberzug.Show(box.cover.FilePath, x, y, cols, rows)
}

func (m Model) visibleTabs() []Tab {
	return []Tab{TabBrowse, TabLibrary, TabDownloads, TabSettings}
}

func (m Model) tabDisplayName(t Tab) string {
	switch t {
	case TabBrowse:
		return "Watch"
	case TabLibrary:
		return "Library"
	case TabDownloads:
		return "Downloads"
	case TabSettings:
		return "Settings"
	default:
		return "Watch"
	}
}

func (m *Model) stepTab(delta int) {
	vis := m.visibleTabs()
	if len(vis) == 0 {
		return
	}
	cur := 0
	for i, t := range vis {
		if t == m.activeTab {
			cur = i
			break
		}
	}
	next := (cur + delta + len(vis)) % len(vis)
	m.activeTab = vis[next]
}

func (m *Model) ensureActiveTabVisible() {
	vis := m.visibleTabs()
	for _, t := range vis {
		if t == m.activeTab {
			return
		}
	}
	if len(vis) > 0 {
		m.activeTab = vis[0]
		if m.activeTab != TabBrowse {
			m.searchInput.Blur()
		}
	}
}

func (m Model) listRowStride() int {
	if normalizeSettingsUIScale(m.settings.UIScale) == "large" {
		return 2
	}
	return 1
}

func (m Model) renderHeader() string {
	vis := m.visibleTabs()
	tabs := make([]string, 0, len(vis))
	for _, t := range vis {
		label := m.tabDisplayName(t)
		if t == TabDownloads {
			if dm := m.backend.DownloadManager(); dm != nil {
				if n := len(dm.Snapshots()); n > 0 {
					label = fmt.Sprintf("%s (%d)", label, n)
				}
			}
		}
		if t == m.activeTab {
			tabs = append(tabs, m.styles.TabActive.Render(label))
		} else {
			tabs = append(tabs, m.styles.TabInactive.Render(label))
		}
	}
	brand := m.styles.TitleBanner.Render("KAIDY")
	if m.backend.PrivateMode() {
		brand = lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", m.styles.Warning.Render("[PRIVATE · -nh]"))
	}
	qual := m.settings.StreamQuality
	if qual == "" {
		qual = "best"
	}
	rightText := fmt.Sprintf("v%s · %s · %s · %s", m.backend.Version(), m.settings.SubOrDub, qual, string(m.proto))
	left := lipgloss.JoinHorizontal(lipgloss.Center, append([]string{brand, " "}, tabs...)...)

	updateBadge := ""
	if ver := strings.TrimSpace(m.updateAvailable); ver != "" {
		shortBadge := "⬆ v" + ver
		fullBadge := shortBadge + " (kaidy -u)"
		if lipgloss.Width(left)+lipgloss.Width(fullBadge)+lipgloss.Width(rightText)+5 <= m.width {
			updateBadge = m.styles.Warning.Render(fullBadge) + "  "
		} else {
			updateBadge = m.styles.Warning.Render(shortBadge) + "  "
		}
	}
	rightMeta := updateBadge + m.styles.Muted.Render(rightText)

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(rightMeta) - 1
	if gap < 1 {
		gap = 1
	}
	bar := left + strings.Repeat(" ", gap) + rightMeta
	return m.styles.TabBar.Width(m.width).Render(bar)
}

func (m Model) renderStatusBar() string {
	left := fmt.Sprintf("Tab: tabs  •  %s: help  •  %s: quit", m.keys.Help, m.keys.Quit)
	switch m.activeTab {
	case TabLibrary:
		left = fmt.Sprintf("Enter/Click: actions  •  %s: watch  •  %s: edit  •  %s: episodes  •  %s: download  •  h/l: category  •  %s: help",
			m.keys.WatchNow, m.keys.EditEntry, m.keys.OpenEpisodes, m.keys.Download, m.keys.Help)
	case TabBrowse:
		left = fmt.Sprintf("%s: search  •  ←/→: panes  •  %s: actions/edit  •  %s: AniList/Providers  •  Enter: watch  •  %s: download",
			m.keys.SearchFocus, m.keys.ActionMenu, m.keys.ToggleSource, m.keys.Download)
	case TabDownloads:
		left = fmt.Sprintf("j/k: select  •  p: pause/resume  •  x: cancel  •  c: clear finished  •  %s: help", m.keys.Help)
	case TabSettings:
		left = fmt.Sprintf("←/→/Enter: edit  •  h/l: category  •  %s: filter  •  P: sources  •  K: keys  •  D: DRP  •  S: setup", m.keys.SearchFocus)
	}

	status := m.statusMsg
	if m.loading {
		status = m.spinner.View() + " " + m.loadMsg
	}

	styledStatus := m.styles.Foreground.Render(status)
	if m.statusErr && !m.loading {
		styledStatus = m.styles.Error.Render(status)
	}

	if status == "" {
		return m.styles.StatusBar.Width(m.width).Render(truncateRunes(left, m.width-2))
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(status) - 4
	if gap < 2 {
		return m.styles.StatusBar.Width(m.width).Render(truncateRunes(status, m.width-2))
	}
	return m.styles.StatusBar.Width(m.width).Render(left + strings.Repeat(" ", gap) + styledStatus)
}

func (m Model) renderLibraryTab() string {
	bodyH := maxInt(10, m.height-5)

	// Category pills row
	pills := make([]string, 0, len(libraryCategories))
	for i, cat := range libraryCategories {
		cnt := len(m.visibleCategoryItems(cat))
		lbl := fmt.Sprintf("%s (%d)", cat, cnt)
		if i == m.libCatIdx {
			pills = append(pills, m.styles.PillActive.Render(lbl))
		} else {
			pills = append(pills, m.styles.PillInactive.Render(lbl))
		}
	}
	pillBar := lipgloss.JoinHorizontal(lipgloss.Center, pills...)
	if m.libFiltering || m.libFilter.Value() != "" {
		pillBar = lipgloss.JoinHorizontal(lipgloss.Center, pillBar, "  ", m.libFilter.View())
	}

	items := m.filteredLibraryItems()
	listPaneH := maxInt(8, bodyH-3)
	narrow := m.width < 95
	leftW := m.width / 2
	if narrow {
		leftW = m.width
	}
	rightW := m.width - leftW

	stride := m.listRowStride()
	rowsVisible := maxInt(2, (listPaneH-4)/stride)
	start := scrollWindow(m.libCursor, rowsVisible, len(items))
	end := minInt(len(items), start+rowsVisible)

	titleW := maxInt(14, leftW-24)
	headerLine := m.styles.TableHeader.Width(leftW - 4).Render(
		fmt.Sprintf("%-3s %-*s %7s %5s", "#", titleW, "Title", "Prog", "Score"),
	)

	var lines []string
	lines = append(lines, headerLine)
	if len(items) == 0 {
		lines = append(lines, "", m.styles.Muted.Render("  No entries in "+libraryCategories[m.libCatIdx]+". Press Shift+Tab to search Watch!"))
	} else {
		for idx := start; idx < end; idx++ {
			it := items[idx]
			epStr := "?"
			if it.TotalEpisodes > 0 {
				epStr = fmt.Sprintf("%d", it.TotalEpisodes)
			}
			prog := fmt.Sprintf("%d/%s", it.Progress, epStr)
			score := "-"
			if it.Score > 0 {
				score = fmt.Sprintf("%.1f", it.Score)
			}
			title := it.DisplayTitle()
			if it.HasNewEpisodes {
				title = "[NEW] " + title
			}
			rowStr := fmt.Sprintf("%-3d %-*s %7s %5s", idx+1, titleW, truncateRunes(title, titleW), prog, score)
			if idx == m.libCursor {
				lines = append(lines, m.styles.TableSelected.Width(leftW-4).Render(rowStr))
			} else {
				lines = append(lines, m.styles.Foreground.Render(rowStr))
			}
			if stride > 1 && idx+1 < end {
				lines = append(lines, "")
			}
		}
	}

	leftBorder := m.styles.PaneActive
	if m.libInfoFocus {
		leftBorder = m.styles.PaneInactive
	}
	leftPane := leftBorder.Width(leftW - 2).Height(listPaneH - 2).Render(strings.Join(lines, "\n"))

	if narrow {
		return lipgloss.JoinVertical(lipgloss.Left, pillBar, leftPane)
	}
	m.libInfo.SetSize(rightW, listPaneH)
	rightPane := m.libInfo.View(m.proto)
	return lipgloss.JoinVertical(lipgloss.Left, pillBar, lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane))
}

func (m Model) renderBrowseTab() string {
	bodyH := maxInt(12, m.height-5)

	// Pane 1: Search bar
	sourceBadge := m.styles.BadgeSub.Render("[AniList]")
	if m.searchProvider {
		sourceBadge = m.styles.BadgeDub.Render("[10-Providers]")
	}
	searchBorder := m.styles.PaneInactive
	if m.browseFocus == FocusSearch {
		searchBorder = m.styles.PaneActive
	}
	searchRow := lipgloss.JoinHorizontal(lipgloss.Center, m.searchInput.View(), " ", sourceBadge)
	searchPane := searchBorder.Width(m.width - 2).Render(searchRow)

	// Pane 2: Results Table
	tableH := maxInt(6, (bodyH-4)/2)
	stride := m.listRowStride()
	tableRowsVisible := maxInt(2, (tableH-4)/stride)
	tStart := scrollWindow(m.tableCursor, tableRowsVisible, len(m.searchResults))
	tEnd := minInt(len(m.searchResults), tStart+tableRowsVisible)

	showRating := m.width >= 100
	extraW := 44
	if showRating {
		extraW = 51
	}
	titleW := maxInt(18, m.width-extraW)
	var headerRow string
	if showRating {
		headerRow = fmt.Sprintf("%-3s %-*s %6s %6s %-6s %-8s %-10s", "#", titleW, "Anime Title", "Eps", "Score", "Rating", "Type", "Status")
	} else {
		headerRow = fmt.Sprintf("%-3s %-*s %6s %6s %-8s %-10s", "#", titleW, "Anime Title", "Eps", "Score", "Type", "Status")
	}
	tHeader := m.styles.TableHeader.Width(m.width - 4).Render(headerRow)
	var tLines []string
	tLines = append(tLines, tHeader)
	if len(m.searchResults) == 0 {
		tLines = append(tLines, m.styles.Muted.Render("  Press / to search anime (Enter submits, t toggles AniList vs direct 10-provider stack)"))
	} else {
		for idx := tStart; idx < tEnd; idx++ {
			it := m.searchResults[idx]
			eps := "?"
			if it.TotalEpisodes > 0 {
				eps = fmt.Sprintf("%d", it.TotalEpisodes)
			}
			sc := "-"
			rating := it.CommunityScore
			if rating <= 0 {
				rating = it.Score
			}
			if rating > 0 {
				sc = fmt.Sprintf("%.1f", rating)
			}
			age := it.Rating
			if age == "" {
				age = "-"
			}
			var row string
			if showRating {
				row = fmt.Sprintf("%-3d %-*s %6s %6s %-6s %-8s %-10s",
					idx+1, titleW, truncateRunes(it.DisplayTitle(), titleW),
					eps, sc, truncateRunes(age, 6), truncateRunes(it.Format, 8), truncateRunes(it.Status, 10))
			} else {
				row = fmt.Sprintf("%-3d %-*s %6s %6s %-8s %-10s",
					idx+1, titleW, truncateRunes(it.DisplayTitle(), titleW),
					eps, sc, truncateRunes(it.Format, 8), truncateRunes(it.Status, 10))
			}
			if idx == m.tableCursor {
				tLines = append(tLines, m.styles.TableSelected.Width(m.width-4).Render(row))
			} else {
				tLines = append(tLines, m.styles.Foreground.Render(row))
			}
			if stride > 1 && idx+1 < tEnd {
				tLines = append(tLines, "")
			}
		}
	}
	tableBorder := m.styles.PaneInactive
	if m.browseFocus == FocusTable {
		tableBorder = m.styles.PaneActive
	}
	tablePane := tableBorder.Width(m.width - 2).Height(tableH - 2).Render(strings.Join(tLines, "\n"))

	// Bottom row: Pane 3 (Sub) | Pane 4 (Dub) | Pane 5 (InfoBox)
	bottomH := maxInt(8, bodyH-tableH-3)
	epW := 22
	if m.width < 110 {
		epW = 18
	}
	if m.width < 80 {
		epW = m.width / 2
	}
	subPane := m.renderEpisodePane("Sub Episodes", m.subEpisodes, m.subCursor, m.browseFocus == FocusSubList, epW, bottomH, m.styles.BadgeSub)
	dubPane := m.renderEpisodePane("Dub Episodes", m.dubEpisodes, m.dubCursor, m.browseFocus == FocusDubList, epW, bottomH, m.styles.BadgeDub)

	if m.width < 80 {
		bottomRow := lipgloss.JoinHorizontal(lipgloss.Top, subPane, dubPane)
		return lipgloss.JoinVertical(lipgloss.Left, searchPane, tablePane, bottomRow)
	}

	infoW := maxInt(30, m.width-epW*2)
	m.browseInfo.SetSize(infoW, bottomH)
	infoPane := m.browseInfo.View(m.proto)
	bottomRow := lipgloss.JoinHorizontal(lipgloss.Top, subPane, dubPane, infoPane)
	return lipgloss.JoinVertical(lipgloss.Left, searchPane, tablePane, bottomRow)
}

func (m Model) renderEpisodePane(title string, eps []EpisodeItem, cursor int, active bool, width, height int, badgeStyle lipgloss.Style) string {
	border := m.styles.PaneInactive
	if active {
		border = m.styles.PaneActive
	}
	innerW := maxInt(10, width-4)
	rowsVisible := maxInt(2, height-4)
	start := scrollWindow(cursor, rowsVisible, len(eps))
	end := minInt(len(eps), start+rowsVisible)

	lines := []string{badgeStyle.Render(fmt.Sprintf("%s (%d)", truncateRunes(title, innerW-5), len(eps)))}
	if len(eps) == 0 {
		lines = append(lines, m.styles.Muted.Render("No episodes"))
	} else {
		for i := start; i < end; i++ {
			lbl := truncateRunes(eps[i].DisplayLabel(), innerW)
			if i == cursor && active {
				lines = append(lines, m.styles.TableSelected.Width(innerW).Render(lbl))
			} else if i == cursor {
				lines = append(lines, m.styles.Accent.Render("▸ "+lbl))
			} else {
				lines = append(lines, m.styles.Foreground.Render("  "+lbl))
			}
		}
	}
	return border.Width(width - 2).Height(height - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderDownloadsTab() string {
	bodyH := maxInt(10, m.height-5)
	dm := m.backend.DownloadManager()
	var snaps []downloader.JobSnapshot
	var active downloader.JobSnapshot
	hasActive := false
	if dm != nil {
		snaps = dm.Snapshots()
		active, hasActive = dm.ActiveSnapshot()
	}

	leftW := m.width * 2 / 3
	if m.width < 95 {
		leftW = m.width
	}
	rightW := m.width - leftW

	// Active progress card
	var activeLines []string
	activeLines = append(activeLines, m.styles.Download.Render("Active Download"))
	if hasActive {
		activeLines = append(activeLines,
			fmt.Sprintf("%s — Ep %s (%s) [%s]", active.AnimeTitle, active.EpisodeLabel, strings.ToUpper(active.Mode), active.ProviderName),
			m.dlProgress.ViewAs(active.Percent),
			fmt.Sprintf("Status: %s   Downloaded: %s   Speed: %s",
				active.Status, formatBytes(active.BytesDone), formatSpeed(active.SpeedBPS)),
		)
	} else {
		activeLines = append(activeLines, m.styles.Muted.Render("No active download. Press 'd' on any anime or episode in Library or Browse to queue."))
	}
	activeCard := m.styles.PaneActive.Width(leftW - 2).Render(strings.Join(activeLines, "\n"))

	// Queue table
	queueH := maxInt(6, bodyH-7)
	var qLines []string
	qLines = append(qLines, m.styles.PaneTitle.Render(fmt.Sprintf("Download Queue (%d)", len(snaps))))
	if len(snaps) == 0 {
		qLines = append(qLines, m.styles.Muted.Render("Queue is empty."))
	} else {
		visible := maxInt(2, queueH-4)
		start := scrollWindow(m.dlCursor, visible, len(snaps))
		end := minInt(len(snaps), start+visible)
		titleW := maxInt(14, leftW-38)
		for i := start; i < end; i++ {
			j := snaps[i]
			line := fmt.Sprintf("#%-2d %-*s Ep%-4s %-3s %-11s %3.0f%%",
				j.ID, titleW, truncateRunes(j.AnimeTitle, titleW), j.EpisodeLabel,
				strings.ToUpper(j.Mode), j.Status, j.Percent*100)
			if i == m.dlCursor {
				qLines = append(qLines, m.styles.TableSelected.Width(leftW-4).Render(line))
			} else {
				qLines = append(qLines, m.styles.Foreground.Render(line))
			}
			if j.Error != "" && i == m.dlCursor {
				qLines = append(qLines, m.styles.Error.Render("    └ "+truncateRunes(j.Error, leftW-10)))
			} else if j.OutputPath != "" && j.Status == downloader.StatusDone && i == m.dlCursor {
				qLines = append(qLines, m.styles.Success.Render("    └ "+truncateRunes(j.OutputPath, leftW-10)))
			}
		}
	}
	queueCard := m.styles.PaneInactive.Width(leftW - 2).Height(queueH - 2).Render(strings.Join(qLines, "\n"))
	leftCol := lipgloss.JoinVertical(lipgloss.Left, activeCard, queueCard)

	if m.width < 95 {
		return leftCol
	}

	dest := m.settings.DownloadDir
	if m.settings.DownloadToWorkingDirectory {
		dest = "(Current Working Directory)"
	}
	rightContent := lipgloss.JoinVertical(lipgloss.Center,
		m.styles.Download.Render(cover.KaidyJapaneseASCII()),
		"",
		m.styles.PaneTitle.Render("Save Location"),
		m.styles.Muted.Render(truncateRunes(dest, rightW-6)),
		"",
		m.styles.Muted.Render("Supports MP4 + HLS (.m3u8)"),
		m.styles.Muted.Render("Auto-remuxes via ffmpeg"),
	)
	rightCard := m.styles.PaneInactive.Width(rightW - 2).Height(bodyH - 2).Render(
		lipgloss.Place(rightW-4, bodyH-4, lipgloss.Center, lipgloss.Center, rightContent),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightCard)
}

func (m Model) renderSettingsTab() string {
	bodyH := maxInt(10, m.height-5)

	// Category pills row (matching Library tab layout)
	pills := make([]string, 0, len(settingsCategories))
	for i, cat := range settingsCategories {
		cnt := len(m.settingsRowsForCategory(cat))
		lbl := fmt.Sprintf("%s (%d)", cat, cnt)
		if i == m.settingsCatIdx {
			pills = append(pills, m.styles.PillActive.Render(lbl))
		} else {
			pills = append(pills, m.styles.PillInactive.Render(lbl))
		}
	}
	pillBar := lipgloss.JoinHorizontal(lipgloss.Center, pills...)
	if m.settingsFiltering || m.settingsFilter.Value() != "" {
		pillBar = lipgloss.JoinHorizontal(lipgloss.Center, pillBar, "  ", m.settingsFilter.View())
	}

	rows := m.filteredSettingsRows()
	listPaneH := maxInt(8, bodyH-3)
	narrow := m.width < 95
	leftW := m.width / 2
	if narrow {
		leftW = m.width
	}
	rightW := m.width - leftW

	cur := m.settingsCursor
	if cur >= len(rows) {
		cur = maxInt(0, len(rows)-1)
	}
	stride := m.listRowStride()
	rowsVisible := maxInt(2, (listPaneH-4)/stride)
	start := scrollWindow(cur, rowsVisible, len(rows))
	end := minInt(len(rows), start+rowsVisible)

	innerLeftW := maxInt(20, leftW-4)
	valW := minInt(22, maxInt(14, innerLeftW/3))
	labelW := maxInt(16, innerLeftW-valW-4)
	headerLine := m.styles.TableHeader.Width(innerLeftW).Render(
		fmt.Sprintf("  %-*s  %s", labelW, "Setting", "Value"),
	)

	var lines []string
	lines = append(lines, headerLine)
	if len(rows) == 0 {
		lines = append(lines, "", m.styles.Muted.Render("  No matching settings. Press Esc to clear filter."))
	} else {
		for i := start; i < end; i++ {
			row := rows[i]
			val := row.value(m.settings)
			if i == cur && m.settingsEditing && row.textEdit {
				line := fmt.Sprintf("  %-*s  %s", labelW, truncateRunes(row.label, labelW), m.settingsInput.View())
				lines = append(lines, m.styles.TableSelected.Width(innerLeftW).Render(line))
			} else {
				line := fmt.Sprintf("  %-*s  %-*s", labelW, truncateRunes(row.label, labelW), valW, truncateRunes(val, valW))
				if i == cur {
					lines = append(lines, m.styles.TableSelected.Width(innerLeftW).Render(line))
				} else {
					lines = append(lines, m.styles.Foreground.Render(line))
				}
			}
			if stride > 1 && i+1 < end {
				lines = append(lines, "")
			}
		}
	}

	leftPane := m.styles.PaneActive.Width(leftW - 2).Height(listPaneH - 2).Render(strings.Join(lines, "\n"))
	if narrow {
		return lipgloss.JoinVertical(lipgloss.Left, pillBar, leftPane)
	}

	// Right pane: contextual Setting Inspector + Kaidy Status & Shortcuts
	innerRightW := maxInt(24, rightW-4)
	var inspector []string
	if row, ok := m.currentSettingRow(); ok {
		catBadge := m.styles.BadgeSub.Render("[" + row.category + "]")
		inspector = append(inspector,
			lipgloss.JoinHorizontal(lipgloss.Center, m.styles.Accent.Render(truncateRunes(row.label, innerRightW-len(row.category)-5)), "  ", catBadge),
			"",
			m.styles.PaneTitle.Render("Current Value: ")+m.styles.Foreground.Render(truncateRunes(row.value(m.settings), innerRightW-16)),
			"",
		)
		if desc := strings.TrimSpace(row.description); desc != "" {
			for _, dl := range strings.Split(wrapText(desc, innerRightW), "\n") {
				inspector = append(inspector, m.styles.Foreground.Render(dl))
			}
		}
		if row.hint != "" {
			inspector = append(inspector, "", m.styles.BadgeSub.Render("▸ "+truncateRunes(row.hint, innerRightW-2)))
		}
	} else {
		inspector = append(inspector,
			m.styles.Accent.Render("Settings Inspector"),
			"",
			m.styles.Muted.Render("No setting matches the current filter."),
		)
	}

	divW := maxInt(10, innerRightW)
	inspector = append(inspector, "", m.styles.Muted.Render(strings.Repeat("─", divW)), "")

	verLine := m.styles.Accent.Render("Kaidy v" + m.backend.Version())
	if ver := strings.TrimSpace(m.updateAvailable); ver != "" {
		verLine += "  " + m.styles.Warning.Render("⬆ Update v"+ver+" available (run kaidy -u)")
	}
	themePath := theme.ThemeFilePath(m.backend.ThemeConfigDir())
	inspector = append(inspector,
		verLine,
		m.styles.Muted.Render(truncateRunes("Tracker: "+m.settings.TrackingRemote+"  •  Stack: "+m.settings.Provider+" ("+strings.ToLower(defaultString(m.settings.ProviderOrderMode, "auto"))+")", innerRightW)),
		m.styles.Muted.Render(truncateRunes("UI Scale: "+normalizeSettingsUIScale(m.settings.UIScale)+"  •  Covers: "+string(m.proto)+"  •  Zoom: Ctrl+= / Ctrl+-", innerRightW)),
		m.styles.Muted.Render(truncateRunes("Theme File: "+themePath, innerRightW)),
		"",
		m.styles.Muted.Render(truncateRunes("Shortcuts: P Sources • K Keys • D DRP • T Tracker • S Setup", innerRightW)),
	)
	if m.proto == cover.ProtocolHalfBlock {
		inspector = append(inspector, m.styles.Muted.Render(truncateRunes("Cover Tip: For HD covers try Konsole, Kitty, Ghostty, WezTerm, or Foot.", innerRightW)))
	}

	rightPane := m.styles.PaneInactive.Width(rightW - 2).Height(listPaneH - 2).Render(strings.Join(inspector, "\n"))
	return lipgloss.JoinVertical(lipgloss.Left, pillBar, lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane))
}

func defaultString(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func normalizeSettingsUIScale(v string) string {
	return theme.NormalizeScale(v)
}

func normalizeSettingsDefaultMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "web", "webui":
		return "web"
	case "rofi":
		return "rofi"
	case "classic":
		return "classic"
	default:
		return "tui"
	}
}

func normalizeSettingsMetadataSource(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "anilist", "al":
		return "anilist"
	case "myanimelist", "mal":
		return "myanimelist"
	default:
		return "auto"
	}
}

func animeItemsMatch(a, b AnimeItem) bool {
	if a.ID != "" && b.ID != "" && a.ID == b.ID {
		return true
	}
	if a.AnilistID > 0 && b.AnilistID > 0 && a.AnilistID == b.AnilistID {
		return true
	}
	if a.MalID > 0 && b.MalID > 0 && a.MalID == b.MalID {
		return true
	}
	return false
}

func (m *Model) cacheDetailsInLibrary(enriched AnimeItem) {
	lists := []*[]AnimeItem{
		&m.library.Watching,
		&m.library.Planning,
		&m.library.Completed,
		&m.library.Paused,
		&m.library.Dropped,
		&m.library.Rewatching,
	}
	for _, listPtr := range lists {
		list := *listPtr
		for i := range list {
			if animeItemsMatch(list[i], enriched) {
				list[i] = mergeAnimeDetails(list[i], enriched)
			}
		}
	}
}

func (m *Model) applyAnimeNameLanguage(lang string) {
	norm := normalizeSettingsAnimeNameLanguage(lang)
	m.libInfo.SetNameLanguage(norm)
	m.browseInfo.SetNameLanguage(norm)

	updateItem := func(it *AnimeItem) {
		it.Title = it.DisplayTitleFor(norm)
		for i := range it.Related {
			it.Related[i].Title = it.Related[i].DisplayTitle(norm)
		}
	}

	lists := []*[]AnimeItem{
		&m.library.Watching,
		&m.library.Planning,
		&m.library.Completed,
		&m.library.Paused,
		&m.library.Dropped,
		&m.library.Rewatching,
	}
	for _, listPtr := range lists {
		list := *listPtr
		for i := range list {
			updateItem(&list[i])
		}
	}
	for i := range m.searchResults {
		updateItem(&m.searchResults[i])
	}
	if m.selectedAnime != nil {
		updateItem(m.selectedAnime)
		m.browseInfo.SetAnime(m.selectedAnime)
	}
	m.syncLibrarySelection()
}

func (m *Model) resetCachedMetadata() {
	clear := func(it *AnimeItem) {
		it.Description = ""
		it.CommunityScore = 0
		it.MetaSource = ""
		it.Rating = ""
		it.Studios = nil
		it.Related = nil
		it.Rank = 0
		it.DetailsLoaded = false
	}
	lists := []*[]AnimeItem{
		&m.library.Watching,
		&m.library.Planning,
		&m.library.Completed,
		&m.library.Paused,
		&m.library.Dropped,
		&m.library.Rewatching,
	}
	for _, listPtr := range lists {
		list := *listPtr
		for i := range list {
			clear(&list[i])
		}
	}
	for i := range m.searchResults {
		clear(&m.searchResults[i])
	}
	if m.selectedAnime != nil {
		clear(m.selectedAnime)
		m.browseInfo.SetAnime(m.selectedAnime)
	}
	m.syncLibrarySelection()
}

func mergeAnimeDetails(base, extra AnimeItem) AnimeItem {
	out := base
	if out.CoverURL == "" || (extra.CoverURL != "" && strings.Contains(extra.CoverURL, "large")) {
		if extra.CoverURL != "" {
			out.CoverURL = extra.CoverURL
		}
	}
	if strings.TrimSpace(extra.Description) != "" {
		out.Description = extra.Description
	}
	if len(extra.Genres) > 0 {
		out.Genres = extra.Genres
	}
	if len(extra.Studios) > 0 {
		out.Studios = extra.Studios
	}
	if extra.CommunityScore > 0 {
		out.CommunityScore = extra.CommunityScore
	}
	if extra.Rank > 0 {
		out.Rank = extra.Rank
	}
	if extra.MetaSource != "" {
		out.MetaSource = extra.MetaSource
	}
	if extra.Rating != "" {
		out.Rating = extra.Rating
	}
	if extra.Season != "" {
		out.Season = extra.Season
	}
	if len(extra.Related) > 0 {
		out.Related = extra.Related
	}
	if extra.DetailsLoaded {
		out.DetailsLoaded = true
	}
	// Preserve personal Score on base unless base has no personal score and extra isn't community-only.
	if out.Format == "" {
		out.Format = extra.Format
	}
	if out.Status == "" {
		out.Status = extra.Status
	}
	if out.TotalEpisodes == 0 {
		out.TotalEpisodes = extra.TotalEpisodes
	}
	if out.AnilistID == 0 {
		out.AnilistID = extra.AnilistID
	}
	if out.MalID == 0 {
		out.MalID = extra.MalID
	}
	if out.Year == 0 {
		out.Year = extra.Year
	}
	return out
}

func scrollWindow(cursor, visible, total int) int {
	if total <= visible || cursor < visible/2 {
		return 0
	}
	start := cursor - visible/2
	if start+visible > total {
		start = total - visible
	}
	if start < 0 {
		return 0
	}
	return start
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatSpeed(bps float64) string {
	if bps <= 0 {
		return "--"
	}
	return formatBytes(int64(bps)) + "/s"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
