package mui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

// Page identifies the active screen in Kaidy's Modern UI (-mui).
type Page int

const (
	PageHome Page = iota
	PageWatch
	PageLibrary
	PageDownloads
	PageSettings
)

// HomeZone identifies which zone is focused on the Anikoto-style Home page.
type HomeZone int

const (
	ZoneSpotlight HomeZone = iota
	ZoneGrid
	ZoneSidebar
)

// HomeShelf controls which card collection is shown in the main Home grid.
type HomeShelf int

const (
	ShelfTrending HomeShelf = iota
	ShelfContinue
	ShelfSearch
)

// SettingsPane controls focus inside the Settings studio (Themes vs Options).
type SettingsPane int

const (
	SettingsPaneThemes SettingsPane = iota
	SettingsPaneOptions
)

var libraryCats = []string{"Watching", "Planning", "Completed", "Paused", "Dropped", "Rewatching"}

// Async Bubble Tea messages.
type recsLoadedMsg struct {
	source string
	items  []tui.AnimeItem
}

type libRefreshedMsg struct {
	snap tui.LibrarySnapshot
}

type searchLoadedMsg struct {
	query     string
	untracked bool
	items     []tui.AnimeItem
	err       error
}

type watchLoadedMsg struct {
	animeID      string
	details      tui.AnimeItem
	sub          []tui.EpisodeItem
	dub          []tui.EpisodeItem
	providerID   string
	providerName string
	err          error
}

type coverReadyMsg struct {
	key      string
	rendered cover.RenderedCover
	err      error
}

type progressDoneMsg struct {
	title    string
	progress int
	err      error
}

type updateNoticeMsg struct {
	version string
}

type dlTickMsg struct{}
type spotlightTickMsg struct{}

// Model is the root Bubble Tea model for Kaidy's Anikoto-inspired Modern UI (-mui).
type Model struct {
	backend  tui.Backend
	styles   theme.Styles
	settings tui.SettingsState
	proto    cover.Protocol

	width  int
	height int

	page            Page
	prevPage        Page
	showHelp        bool
	showRelated     bool
	relatedCursor   int
	statusMsg       string
	statusErr       bool
	updateAvailable string

	spinner spinner.Model
	loading bool
	loadMsg string

	// Global top search bar
	searchInput   textinput.Model
	searchFocused bool
	searchMode    string // "anilist" or "providers"
	searchQuery   string
	searchResults []tui.AnimeItem

	// Home page (Anikoto Spotlight + Card Grid + Ranked Sidebar)
	homeZone         HomeZone
	homeShelf        HomeShelf
	recSource        string
	trending         []tui.AnimeItem
	spotlightIdx     int
	spotlightLocked  bool // true once user moves in Grid/Sidebar; false = auto-rotating Spotlight carousel
	gridCursor       int
	gridScrollRow    int
	sidebarWatching  bool // false = Top Airing, true = Watching
	sidebarCursor    int
	sidebarScroll    int

	// Watch / Detail page (Anikoto Banner + Numbered Episode Grid)
	watchAnime      tui.AnimeItem
	watchSubEps     []tui.EpisodeItem
	watchDubEps     []tui.EpisodeItem
	watchAudioMode  string // "sub" or "dub"
	watchEpCursor   int
	watchRangeIdx   int
	watchEpError    string
	watchRevealNSFW bool

	// Inline cover cache (keyed by url|colsxrows|slotID)
	covers         map[string]cover.RenderedCover
	inFlightCovers map[string]bool

	// Library page
	library       tui.LibrarySnapshot
	libCatIdx     int
	libCursor     int
	libScrollRow  int
	libFilter     textinput.Model
	libFiltering  bool

	// Downloads page
	dlCursor int

	// Settings studio
	settingsPane   SettingsPane
	themeCursor    int
	optCursor      int
	themeNames     []string

	// Result returned to cmd/kaidy/main.go sessionLoop
	result tui.ActionResult
}

// NewModel builds an initialized Modern UI Bubble Tea model.
func NewModel(b tui.Backend) Model {
	settings := b.LoadSettings()
	settings.Theme = theme.NormalizePreset(settings.Theme)
	settings.UIScale = theme.NormalizeScale(settings.UIScale)
	styles := theme.LoadScaled(b.ThemeConfigDir(), settings.Theme, settings.UIScale)
	proto := cover.DetectProtocol(settings.ImageProtocol, nil)

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = styles.Spinner

	si := textinput.New()
	si.Placeholder = "Search anime... (Enter to search, t toggles source)"
	si.CharLimit = 120
	si.Prompt = "🔍 "
	si.TextStyle = styles.Foreground
	si.PlaceholderStyle = styles.Muted
	si.PromptStyle = styles.Accent

	lf := textinput.New()
	lf.Placeholder = "Filter library..."
	lf.CharLimit = 80
	lf.Prompt = "/ "
	lf.TextStyle = styles.Foreground
	lf.PlaceholderStyle = styles.Muted
	lf.PromptStyle = styles.Accent

	lib := b.LoadLibrary()
	presets := theme.PresetNames()
	tIdx := 0
	for i, n := range presets {
		if n == settings.Theme {
			tIdx = i
			break
		}
	}

	audio := "sub"
	if strings.EqualFold(strings.TrimSpace(settings.SubOrDub), "dub") {
		audio = "dub"
	}

	return Model{
		backend:         b,
		styles:          styles,
		settings:        settings,
		proto:           proto,
		width:           120,
		height:          36,
		page:            PageHome,
		prevPage:        PageHome,
		updateAvailable: b.AvailableUpdate(),
		spinner:         sp,
		loading:         true,
		loadMsg:         "Loading trending anime...",
		searchInput:     si,
		searchMode:      "anilist",
		homeZone:        ZoneGrid,
		homeShelf:       ShelfTrending,
		watchAudioMode:  audio,
		covers:          make(map[string]cover.RenderedCover, 64),
		inFlightCovers:  make(map[string]bool, 32),
		library:         lib,
		libFilter:       lf,
		themeNames:      presets,
		themeCursor:     tIdx,
	}
}

// Run launches Kaidy's Anikoto-style Modern UI (-mui) and returns the selected action.
func Run(b tui.Backend) (tui.ActionResult, error) {
	m := NewModel(b)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if fm, ok := finalModel.(Model); ok {
		if fm.proto == cover.ProtocolKitty {
			fmt.Print(cover.ClearKitty(0))
		}
		if err != nil {
			return tui.ActionResult{Kind: tui.ActionQuit}, err
		}
		return fm.Result(), nil
	}
	if err != nil {
		return tui.ActionResult{Kind: tui.ActionQuit}, err
	}
	return tui.ActionResult{Kind: tui.ActionQuit}, nil
}

// Result returns the action selected when the Modern UI exited.
func (m Model) Result() tui.ActionResult {
	if m.result.Kind == 0 {
		return tui.ActionResult{Kind: tui.ActionQuit}
	}
	return m.result
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.spinner.Tick,
		m.loadRecommendationsCmd(),
		spotlightTickCmd(),
	}
	if ch := m.backend.LibraryUpdates(); ch != nil {
		cmds = append(cmds, waitForLibUpdate(ch))
	}
	if ch := m.backend.UpdateNotices(); ch != nil {
		cmds = append(cmds, waitForUpdateNotice(ch))
	}
	if dm := m.backend.DownloadManager(); dm != nil {
		cmds = append(cmds, dlTickCmd())
	}
	return tea.Batch(cmds...)
}

func waitForLibUpdate(ch <-chan tui.LibrarySnapshot) tea.Cmd {
	return func() tea.Msg {
		snap, ok := <-ch
		if !ok {
			return nil
		}
		return libRefreshedMsg{snap: snap}
	}
}

func waitForUpdateNotice(ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		v, ok := <-ch
		if !ok || strings.TrimSpace(v) == "" {
			return nil
		}
		return updateNoticeMsg{version: v}
	}
}

func dlTickCmd() tea.Cmd {
	return tea.Tick(750*time.Millisecond, func(time.Time) tea.Msg {
		return dlTickMsg{}
	})
}

func spotlightTickCmd() tea.Cmd {
	return tea.Tick(7*time.Second, func(time.Time) tea.Msg {
		return spotlightTickMsg{}
	})
}

func (m Model) loadRecommendationsCmd() tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		src, items := b.Recommendations(ctx)
		return recsLoadedMsg{source: src, items: items}
	}
}

func (m Model) runSearchCmd(query, mode string) tea.Cmd {
	b := m.backend
	audio := m.watchAudioMode
	if audio != "dub" {
		audio = "sub"
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if mode == "providers" {
			items, err := b.SearchProviders(ctx, query, audio)
			return searchLoadedMsg{query: query, untracked: true, items: items, err: err}
		}
		items, err := b.SearchTracked(ctx, query)
		return searchLoadedMsg{query: query, untracked: false, items: items, err: err}
	}
}

func (m Model) loadWatchAnimeCmd(item tui.AnimeItem) tea.Cmd {
	b := m.backend
	key := animeKey(item)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		det, detErr := b.FetchDetails(ctx, item)
		if detErr != nil {
			det = item
		}
		sub, dub, provID, provName, epErr := b.FetchEpisodes(ctx, det)
		if provID != "" {
			det.ProviderID = provID
		}
		if provName != "" {
			det.ProviderName = provName
		}
		return watchLoadedMsg{
			animeID:      key,
			details:      det,
			sub:          sub,
			dub:          dub,
			providerID:   det.ProviderID,
			providerName: det.ProviderName,
			err:          epErr,
		}
	}
}

func coverCacheKey(imgURL string, cols, rows int, slotID uint32) string {
	return fmt.Sprintf("%s|%dx%d|%d", strings.TrimSpace(imgURL), cols, rows, slotID)
}

func (m *Model) loadCoverSlotCmd(imgURL string, cols, rows int, slotID uint32) tea.Cmd {
	imgURL = strings.TrimSpace(imgURL)
	if imgURL == "" || m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		return nil
	}
	if slotID == 0 {
		slotID = cover.DefaultKittyImageID
	}
	key := coverCacheKey(imgURL, cols, rows, slotID)
	if _, ok := m.covers[key]; ok {
		return nil
	}
	if m.inFlightCovers[key] {
		return nil
	}
	renderer := m.backend.CoverRenderer()
	if renderer == nil {
		return nil
	}
	m.inFlightCovers[key] = true
	proto := m.proto
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		rc, err := renderer.RenderURLWithID(ctx, imgURL, proto, cols, rows, slotID)
		return coverReadyMsg{key: key, rendered: rc, err: err}
	}
}

func (m *Model) loadCoverCmd(imgURL string, cols, rows int) tea.Cmd {
	return m.loadCoverSlotCmd(imgURL, cols, rows, cover.DefaultKittyImageID)
}

// loadVisibleHomeCoversCmd queues cover fetches for the Hero banner, every visible
// card in the Home grid (slots 100..), and every visible sidebar item (slots 200..).
func (m *Model) loadVisibleHomeCoversCmd() tea.Cmd {
	if m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		return nil
	}
	var cmds []tea.Cmd
	if hero, _, _, _, ok := m.activeHeroItem(); ok && !m.isRestrictedCoverHidden(hero) {
		if c := m.loadCoverSlotCmd(hero.CoverURL, 18, 7, cover.DefaultKittyImageID); c != nil {
			cmds = append(cmds, c)
		}
	}
	items := m.activeGridItems()
	cols := m.gridCols()
	visRows := m.homeGridVisibleRows()
	totalRows := (len(items) + cols - 1) / cols
	startRow := minInt(m.gridScrollRow, maxInt(0, totalRows-1))
	endRow := minInt(totalRows, startRow+visRows)
	slot := uint32(100)
	for r := startRow; r < endRow; r++ {
		for col := 0; col < cols; col++ {
			idx := r*cols + col
			if idx < len(items) && !m.isRestrictedCoverHidden(items[idx]) {
				if c := m.loadCoverSlotCmd(items[idx].CoverURL, 6, 4, slot); c != nil {
					cmds = append(cmds, c)
				}
			}
			slot++
		}
	}
	if m.homeSidebarWidth() > 0 {
		sideItems := m.activeSidebarItems()
		maxSide := maxInt(3, (m.height-20)/2)
		sStart := 0
		if m.sidebarCursor >= maxSide {
			sStart = m.sidebarCursor - maxSide + 1
		}
		sEnd := minInt(len(sideItems), sStart+maxSide)
		sSlot := uint32(200)
		for i := sStart; i < sEnd; i++ {
			if !m.isRestrictedCoverHidden(sideItems[i]) {
				if c := m.loadCoverSlotCmd(sideItems[i].CoverURL, 4, 2, sSlot); c != nil {
					cmds = append(cmds, c)
				}
			}
			sSlot++
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// loadVisibleLibraryCoversCmd queues cover fetches for the selected Library preview banner
// and every visible card in the Library grid (slots 100..).
func (m *Model) loadVisibleLibraryCoversCmd() tea.Cmd {
	if m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		return nil
	}
	items := m.filteredLibraryItems()
	if len(items) == 0 {
		return nil
	}
	var cmds []tea.Cmd
	selIdx := minInt(maxInt(0, m.libCursor), len(items)-1)
	if !m.isRestrictedCoverHidden(items[selIdx]) {
		if c := m.loadCoverSlotCmd(items[selIdx].CoverURL, 18, 7, cover.DefaultKittyImageID); c != nil {
			cmds = append(cmds, c)
		}
	}
	cols := m.libGridCols()
	visRows := maxInt(1, (m.height-19)/6)
	totalRows := (len(items) + cols - 1) / cols
	startRow := minInt(m.libScrollRow, maxInt(0, totalRows-1))
	endRow := minInt(totalRows, startRow+visRows)
	slot := uint32(100)
	for r := startRow; r < endRow; r++ {
		for col := 0; col < cols; col++ {
			idx := r*cols + col
			if idx < len(items) && !m.isRestrictedCoverHidden(items[idx]) {
				if c := m.loadCoverSlotCmd(items[idx].CoverURL, 6, 4, slot); c != nil {
					cmds = append(cmds, c)
				}
			}
			slot++
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m Model) updateProgressCmd(item tui.AnimeItem, nextEp int) tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := b.UpdateProgress(ctx, item, nextEp)
		return progressDoneMsg{title: item.DisplayTitle(), progress: nextEp, err: err}
	}
}

func animeKey(a tui.AnimeItem) string {
	if a.AnilistID > 0 {
		return fmt.Sprintf("al:%d", a.AnilistID)
	}
	if a.ProviderID != "" {
		return "prov:" + a.ProviderID
	}
	if a.ID != "" {
		return "id:" + a.ID
	}
	return "t:" + strings.ToLower(strings.TrimSpace(a.DisplayTitle()))
}

func (m Model) gridCols() int {
	mainW := m.homeMainWidth()
	switch {
	case mainW >= 116:
		return 4
	case mainW >= 82:
		return 3
	case mainW >= 50:
		return 2
	default:
		return 1
	}
}

func (m Model) libGridCols() int {
	w := m.width - 4
	switch {
	case w >= 132:
		return 4
	case w >= 94:
		return 3
	case w >= 58:
		return 2
	default:
		return 1
	}
}

func (m Model) epGridCols() int {
	w := m.width - 8
	cols := w / 9
	if cols < 4 {
		cols = 4
	}
	if cols > 12 {
		cols = 12
	}
	return cols
}

func (m Model) homeMainWidth() int {
	if m.width < 92 {
		return maxInt(36, m.width-4)
	}
	sideW := m.homeSidebarWidth()
	return maxInt(44, m.width-sideW-5)
}

func (m Model) homeSidebarWidth() int {
	if m.width < 92 {
		return 0
	}
	w := m.width * 30 / 100
	if w < 28 {
		w = 28
	}
	if w > 40 {
		w = 40
	}
	return w
}

func (m Model) spotlightItems() []tui.AnimeItem {
	if len(m.trending) == 0 {
		if len(m.library.Watching) > 6 {
			return m.library.Watching[:6]
		}
		return m.library.Watching
	}
	if len(m.trending) > 6 {
		return m.trending[:6]
	}
	return m.trending
}

func (m Model) activeGridItems() []tui.AnimeItem {
	switch m.homeShelf {
	case ShelfContinue:
		return m.library.Watching
	case ShelfSearch:
		return m.searchResults
	default:
		return m.trending
	}
}

func (m Model) activeSidebarItems() []tui.AnimeItem {
	if m.sidebarWatching {
		return m.library.Watching
	}
	if len(m.trending) > 10 {
		return m.trending[:10]
	}
	return m.trending
}

func (m Model) filteredLibraryItems() []tui.AnimeItem {
	cat := libraryCats[m.libCatIdx%len(libraryCats)]
	raw := m.library.CategoryList(cat)
	q := strings.ToLower(strings.TrimSpace(m.libFilter.Value()))
	if q == "" {
		return raw
	}
	out := make([]tui.AnimeItem, 0, len(raw))
	for _, it := range raw {
		if strings.Contains(strings.ToLower(it.DisplayTitle()), q) ||
			strings.Contains(strings.ToLower(it.RomajiTitle), q) {
			out = append(out, it)
		}
	}
	return out
}

func (m Model) activeWatchEpisodes() []tui.EpisodeItem {
	if m.watchAudioMode == "dub" {
		return m.watchDubEps
	}
	return m.watchSubEps
}

const epRangeChunk = 50

func (m Model) watchRangeCount() int {
	eps := m.activeWatchEpisodes()
	if len(eps) == 0 {
		return 1
	}
	return (len(eps) + epRangeChunk - 1) / epRangeChunk
}

func (m Model) watchVisibleEpisodes() ([]tui.EpisodeItem, int) {
	eps := m.activeWatchEpisodes()
	if len(eps) == 0 {
		return nil, 0
	}
	rIdx := m.watchRangeIdx
	rc := m.watchRangeCount()
	if rIdx < 0 {
		rIdx = 0
	}
	if rIdx >= rc {
		rIdx = rc - 1
	}
	start := rIdx * epRangeChunk
	end := start + epRangeChunk
	if end > len(eps) {
		end = len(eps)
	}
	return eps[start:end], start
}

func (m *Model) openWatchPage(item tui.AnimeItem) tea.Cmd {
	m.prevPage = m.page
	m.page = PageWatch
	m.watchAnime = item
	m.watchSubEps = nil
	m.watchDubEps = nil
	m.watchEpCursor = 0
	m.watchRangeIdx = 0
	m.watchEpError = ""
	m.watchRevealNSFW = false
	m.showRelated = false
	m.loading = true
	m.loadMsg = "Loading episodes for " + item.DisplayTitle() + "..."
	m.statusMsg = ""
	m.statusErr = false

	cmds := []tea.Cmd{
		m.loadWatchAnimeCmd(item),
	}
	if cmd := m.loadCoverCmd(item.CoverURL, 18, 7); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

func (m *Model) applyThemeLive(preset string) {
	preset = theme.NormalizePreset(preset)
	m.settings.Theme = preset
	m.styles = theme.LoadScaled(m.backend.ThemeConfigDir(), preset, m.settings.UIScale)
	m.spinner.Style = m.styles.Spinner
	m.searchInput.TextStyle = m.styles.Foreground
	m.searchInput.PlaceholderStyle = m.styles.Muted
	m.searchInput.PromptStyle = m.styles.Accent
	m.libFilter.TextStyle = m.styles.Foreground
	m.libFilter.PlaceholderStyle = m.styles.Muted
	m.libFilter.PromptStyle = m.styles.Accent
	for i, n := range m.themeNames {
		if n == preset {
			m.themeCursor = i
			break
		}
	}
	if err := m.backend.SaveSettings(m.settings); err != nil {
		m.statusMsg = err.Error()
		m.statusErr = false
	} else {
		m.statusMsg = "Theme switched to " + preset
		m.statusErr = false
	}
}

func (m *Model) saveCurrentSettings(msg string) {
	prevProto := m.proto
	m.styles = theme.LoadScaled(m.backend.ThemeConfigDir(), m.settings.Theme, m.settings.UIScale)
	m.proto = cover.DetectProtocol(m.settings.ImageProtocol, nil)
	if m.proto != prevProto {
		m.covers = make(map[string]cover.RenderedCover, 64)
		m.inFlightCovers = make(map[string]bool, 32)
	}
	if err := m.backend.SaveSettings(m.settings); err != nil {
		m.statusMsg = err.Error()
		m.statusErr = false
	} else {
		m.statusMsg = msg
		m.statusErr = false
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = maxInt(60, msg.Width)
		m.height = maxInt(22, msg.Height)
		if m.page == PageHome {
			return m, m.loadVisibleHomeCoversCmd()
		}
		if m.page == PageLibrary {
			return m, m.loadVisibleLibraryCoversCmd()
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case dlTickMsg:
		return m, dlTickCmd()

	case spotlightTickMsg:
		if m.page == PageHome && !m.spotlightLocked && !m.searchFocused && !m.showHelp && !m.showRelated {
			if spots := m.spotlightItems(); len(spots) > 1 {
				m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
				return m, tea.Batch(spotlightTickCmd(), m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, 18, 7))
			}
		}
		return m, spotlightTickCmd()

	case libRefreshedMsg:
		m.library = msg.snap
		if ch := m.backend.LibraryUpdates(); ch != nil {
			return m, waitForLibUpdate(ch)
		}
		return m, nil

	case updateNoticeMsg:
		m.updateAvailable = msg.version
		m.statusMsg = fmt.Sprintf("Update v%s available — run 'kaidy -u'", msg.version)
		m.statusErr = false
		return m, nil

	case recsLoadedMsg:
		m.loading = false
		m.loadMsg = ""
		m.recSource = msg.source
		m.trending = msg.items
		if len(m.trending) == 0 && len(m.library.Watching) > 0 {
			m.homeShelf = ShelfContinue
		}
		return m, m.loadVisibleHomeCoversCmd()

	case searchLoadedMsg:
		m.loading = false
		m.loadMsg = ""
		if msg.err != nil {
			m.statusMsg = "Search failed: " + msg.err.Error()
			m.statusErr = true
			return m, nil
		}
		m.searchQuery = msg.query
		m.searchResults = msg.items
		m.page = PageHome
		m.homeShelf = ShelfSearch
		m.homeZone = ZoneGrid
		m.spotlightLocked = true
		m.gridCursor = 0
		m.gridScrollRow = 0
		m.statusMsg = fmt.Sprintf("Found %d results for %q", len(msg.items), msg.query)
		m.statusErr = false
		return m, m.loadVisibleHomeCoversCmd()

	case watchLoadedMsg:
		if animeKey(m.watchAnime) != msg.animeID {
			return m, nil
		}
		m.loading = false
		m.loadMsg = ""
		m.watchAnime = msg.details
		m.watchSubEps = msg.sub
		m.watchDubEps = msg.dub
		if msg.err != nil {
			m.watchEpError = msg.err.Error()
		}
		// Auto-switch audio mode if preferred has 0 episodes and alternate has some.
		if m.watchAudioMode == "sub" && len(m.watchSubEps) == 0 && len(m.watchDubEps) > 0 {
			m.watchAudioMode = "dub"
		} else if m.watchAudioMode == "dub" && len(m.watchDubEps) == 0 && len(m.watchSubEps) > 0 {
			m.watchAudioMode = "sub"
		}
		// Jump cursor to next unwatched episode.
		eps := m.activeWatchEpisodes()
		targetEp := m.watchAnime.Progress + 1
		if targetEp < 1 {
			targetEp = 1
		}
		for i, ep := range eps {
			if ep.Number >= targetEp {
				m.watchEpCursor = i
				m.watchRangeIdx = i / epRangeChunk
				break
			}
		}
		var cmds []tea.Cmd
		if cmd := m.loadCoverCmd(m.watchAnime.CoverURL, 18, 7); cmd != nil {
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)

	case coverReadyMsg:
		delete(m.inFlightCovers, msg.key)
		if msg.err == nil && msg.key != "" {
			if len(m.covers) > 256 {
				m.covers = make(map[string]cover.RenderedCover, 64)
			}
			m.covers[msg.key] = msg.rendered
		}
		return m, nil

	case progressDoneMsg:
		if msg.err != nil {
			m.statusMsg = msg.err.Error()
			m.statusErr = true
		} else {
			m.statusMsg = fmt.Sprintf("Updated %s → Ep %d", msg.title, msg.progress)
			m.statusErr = false
			m.library = m.backend.LoadLibrary()
			if m.page == PageWatch && strings.EqualFold(m.watchAnime.DisplayTitle(), msg.title) {
				m.watchAnime.Progress = msg.progress
			}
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
	k := msg.String()

	if k == "ctrl+c" {
		m.result = tui.ActionResult{Kind: tui.ActionQuit}
		return m, tea.Quit
	}

	// Global search input capture.
	if m.searchFocused {
		switch k {
		case "esc":
			m.searchFocused = false
			m.searchInput.Blur()
			return m, nil
		case "enter":
			q := strings.TrimSpace(m.searchInput.Value())
			m.searchFocused = false
			m.searchInput.Blur()
			if q == "" {
				return m, nil
			}
			m.loading = true
			m.loadMsg = "Searching " + q + "..."
			return m, m.runSearchCmd(q, m.searchMode)
		default:
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}
	}

	// Library filter input capture.
	if m.libFiltering {
		switch k {
		case "esc":
			m.libFiltering = false
			m.libFilter.Blur()
			m.libFilter.SetValue("")
			m.libCursor = 0
			m.libScrollRow = 0
			return m, nil
		case "enter":
			m.libFiltering = false
			m.libFilter.Blur()
			return m, nil
		default:
			var cmd tea.Cmd
			m.libFilter, cmd = m.libFilter.Update(msg)
			m.libCursor = 0
			m.libScrollRow = 0
			return m, cmd
		}
	}

	// Help modal capture.
	if m.showHelp {
		if k == "esc" || k == "?" || k == "q" || k == "enter" {
			m.showHelp = false
		}
		return m, nil
	}

	// Related Anime modal capture.
	if m.showRelated {
		rels := m.watchAnime.Related
		switch k {
		case "esc", "r", "q":
			m.showRelated = false
		case "up", "k":
			if m.relatedCursor > 0 {
				m.relatedCursor--
			}
		case "down", "j":
			if m.relatedCursor < len(rels)-1 {
				m.relatedCursor++
			}
		case "enter":
			if m.relatedCursor >= 0 && m.relatedCursor < len(rels) {
				rel := rels[m.relatedCursor]
				m.showRelated = false
				nextItem := tui.AnimeItem{
					Title:         rel.DisplayTitle(m.settings.AnimeNameLanguage),
					EnglishTitle:  rel.EnglishTitle,
					RomajiTitle:   rel.RomajiTitle,
					AnilistID:     rel.AnilistID,
					MalID:         rel.MalID,
					TotalEpisodes: rel.TotalEpisodes,
					Format:        rel.Format,
					Status:        rel.Status,
					CoverURL:      rel.CoverURL,
				}
				cmd := m.openWatchPage(nextItem)
				return m, cmd
			}
		}
		return m, nil
	}

	// Global shortcuts
	switch k {
	case "q":
		if m.page == PageWatch {
			m.page = m.prevPage
			return m, nil
		}
		m.result = tui.ActionResult{Kind: tui.ActionQuit}
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, nil
	case "/":
		if m.page == PageLibrary {
			m.libFiltering = true
			m.libFilter.Focus()
			return m, textinput.Blink
		}
		m.searchFocused = true
		m.searchInput.Focus()
		return m, textinput.Blink
	case "t":
		if m.searchMode == "anilist" {
			m.searchMode = "providers"
			m.statusMsg = "Search source: Direct 10-provider stack"
		} else {
			m.searchMode = "anilist"
			m.statusMsg = "Search source: AniList catalog"
		}
		m.statusErr = false
		return m, nil
	case "c":
		// Cycle live across all 18 Kaidy themes from anywhere in -mui!
		if len(m.themeNames) > 0 {
			nextIdx := (m.themeCursor + 1) % len(m.themeNames)
			m.applyThemeLive(m.themeNames[nextIdx])
		}
		return m, nil
	case "1":
		m.page = PageHome
		return m, m.loadVisibleHomeCoversCmd()
	case "2":
		m.page = PageLibrary
		m.library = m.backend.LoadLibrary()
		return m, m.loadVisibleLibraryCoversCmd()
	case "3", "ctrl+d":
		m.page = PageDownloads
		return m, nil
	case "4":
		m.page = PageSettings
		return m, nil
	case "tab":
		switch m.page {
		case PageHome:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.loadVisibleLibraryCoversCmd()
		case PageLibrary:
			m.page = PageDownloads
		case PageDownloads:
			m.page = PageSettings
		default:
			m.page = PageHome
			return m, m.loadVisibleHomeCoversCmd()
		}
		return m, nil
	case "shift+tab":
		switch m.page {
		case PageHome:
			m.page = PageSettings
		case PageLibrary:
			m.page = PageHome
			return m, m.loadVisibleHomeCoversCmd()
		case PageDownloads:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.loadVisibleLibraryCoversCmd()
		default:
			m.page = PageDownloads
		}
		return m, nil
	case "T":
		m.result = tui.ActionResult{Kind: tui.ActionChangeTracker}
		return m, tea.Quit
	case "S":
		m.result = tui.ActionResult{Kind: tui.ActionRunSetup}
		return m, tea.Quit
	}

	switch m.page {
	case PageHome:
		return m.handleHomeKey(k)
	case PageWatch:
		return m.handleWatchKey(k)
	case PageLibrary:
		return m.handleLibraryKey(k)
	case PageDownloads:
		return m.handleDownloadsKey(k)
	case PageSettings:
		return m.handleSettingsKey(k)
	}
	return m, nil
}

func (m Model) handleHomeKey(k string) (tea.Model, tea.Cmd) {
	spots := m.spotlightItems()
	gridItems := m.activeGridItems()
	sideItems := m.activeSidebarItems()
	cols := m.gridCols()

	switch k {
	case "[":
		if len(spots) > 0 {
			m.spotlightLocked = false
			m.spotlightIdx = (m.spotlightIdx - 1 + len(spots)) % len(spots)
			return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, 18, 7)
		}
		return m, nil
	case "]":
		if len(spots) > 0 {
			m.spotlightLocked = false
			m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
			return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, 18, 7)
		}
		return m, nil
	case "s":
		// Cycle Home shelf: Trending -> Continue Watching -> Search Results
		if m.homeShelf == ShelfTrending {
			m.homeShelf = ShelfContinue
		} else if m.homeShelf == ShelfContinue && len(m.searchResults) > 0 {
			m.homeShelf = ShelfSearch
		} else {
			m.homeShelf = ShelfTrending
		}
		m.homeZone = ZoneGrid
		m.spotlightLocked = true
		m.gridCursor = 0
		m.gridScrollRow = 0
		return m, m.loadHeroCoverCmd()
	case "w":
		m.sidebarWatching = !m.sidebarWatching
		m.sidebarCursor = 0
		m.sidebarScroll = 0
		return m, m.loadHeroCoverCmd()
	case "f":
		// Focus toggle between Spotlight -> Card Grid -> Ranked Sidebar
		switch m.homeZone {
		case ZoneSpotlight:
			m.homeZone = ZoneGrid
			m.spotlightLocked = true
		case ZoneGrid:
			if m.homeSidebarWidth() > 0 {
				m.homeZone = ZoneSidebar
				m.spotlightLocked = true
			} else {
				m.homeZone = ZoneSpotlight
				m.spotlightLocked = false
			}
		default:
			m.homeZone = ZoneSpotlight
			m.spotlightLocked = false
		}
		return m, m.loadHeroCoverCmd()
	}

	switch m.homeZone {
	case ZoneSpotlight:
		switch k {
		case "left", "h":
			if len(spots) > 0 {
				m.spotlightLocked = false
				m.spotlightIdx = (m.spotlightIdx - 1 + len(spots)) % len(spots)
				return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, 18, 7)
			}
		case "right", "l":
			if len(spots) > 0 {
				m.spotlightLocked = false
				m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
				return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, 18, 7)
			}
		case "down", "j":
			m.homeZone = ZoneGrid
			m.spotlightLocked = true
			return m, m.loadHeroCoverCmd()
		case "enter":
			if len(spots) > 0 {
				idx := m.spotlightIdx % len(spots)
				cmd := m.openWatchPage(spots[idx])
				return m, cmd
			}
		}

	case ZoneGrid:
		switch k {
		case "left", "h":
			if m.gridCursor > 0 {
				m.gridCursor--
				m.spotlightLocked = true
			}
		case "right", "l":
			if (m.gridCursor+1)%cols == 0 && m.homeSidebarWidth() > 0 && len(sideItems) > 0 {
				m.homeZone = ZoneSidebar
				m.spotlightLocked = true
				return m, m.loadHeroCoverCmd()
			}
			if m.gridCursor < len(gridItems)-1 {
				m.gridCursor++
				m.spotlightLocked = true
			}
		case "up", "k":
			if m.gridCursor >= cols {
				m.gridCursor -= cols
				m.spotlightLocked = true
			} else {
				m.homeZone = ZoneSpotlight
				m.spotlightLocked = false
				return m, m.loadHeroCoverCmd()
			}
		case "down", "j":
			if m.gridCursor+cols < len(gridItems) {
				m.gridCursor += cols
				m.spotlightLocked = true
			} else if len(gridItems) > 0 {
				m.gridCursor = len(gridItems) - 1
				m.spotlightLocked = true
			}
		case "enter":
			if m.gridCursor >= 0 && m.gridCursor < len(gridItems) {
				cmd := m.openWatchPage(gridItems[m.gridCursor])
				return m, cmd
			}
		}
		m.ensureGridScrollVisible(cols)
		return m, m.loadHeroCoverCmd()

	case ZoneSidebar:
		switch k {
		case "left", "h":
			m.homeZone = ZoneGrid
			m.spotlightLocked = true
			return m, m.loadHeroCoverCmd()
		case "up", "k":
			if m.sidebarCursor > 0 {
				m.sidebarCursor--
				m.spotlightLocked = true
			} else {
				m.homeZone = ZoneSpotlight
				m.spotlightLocked = false
			}
			return m, m.loadHeroCoverCmd()
		case "down", "j":
			if m.sidebarCursor < len(sideItems)-1 {
				m.sidebarCursor++
				m.spotlightLocked = true
			}
			return m, m.loadHeroCoverCmd()
		case "enter":
			if m.sidebarCursor >= 0 && m.sidebarCursor < len(sideItems) {
				cmd := m.openWatchPage(sideItems[m.sidebarCursor])
				return m, cmd
			}
		}
	}
	return m, nil
}

// activeHeroItem returns the item currently showcased in the Home Spotlight banner:
// either the auto-rotating/slidable Spotlight pick or the active Grid/Sidebar selection.
func (m Model) activeHeroItem() (item tui.AnimeItem, badge string, isCarousel bool, carouselIdx int, ok bool) {
	if m.spotlightLocked {
		switch m.homeZone {
		case ZoneGrid:
			items := m.activeGridItems()
			if len(items) > 0 {
				idx := minInt(maxInt(0, m.gridCursor), len(items)-1)
				label := fmt.Sprintf("#%02d TRENDING", idx+1)
				if m.homeShelf == ShelfContinue {
					label = fmt.Sprintf("#%02d WATCHING", idx+1)
				} else if m.homeShelf == ShelfSearch {
					label = fmt.Sprintf("#%02d RESULT", idx+1)
				}
				return items[idx], label, false, idx, true
			}
		case ZoneSidebar:
			items := m.activeSidebarItems()
			if len(items) > 0 {
				idx := minInt(maxInt(0, m.sidebarCursor), len(items)-1)
				label := fmt.Sprintf("#%02d TOP AIRING", idx+1)
				if m.sidebarWatching {
					label = fmt.Sprintf("#%02d WATCHING", idx+1)
				}
				return items[idx], label, false, idx, true
			}
		}
	}
	spots := m.spotlightItems()
	if len(spots) == 0 {
		return tui.AnimeItem{}, "", true, 0, false
	}
	idx := m.spotlightIdx % len(spots)
	return spots[idx], fmt.Sprintf("#%d SPOTLIGHT", idx+1), true, idx, true
}

func (m *Model) loadHeroCoverCmd() tea.Cmd {
	return m.loadVisibleHomeCoversCmd()
}

func (m *Model) ensureGridScrollVisible(cols int) {
	if cols < 1 {
		cols = 1
	}
	curRow := m.gridCursor / cols
	visRows := m.homeGridVisibleRows()
	if curRow < m.gridScrollRow {
		m.gridScrollRow = curRow
	} else if curRow >= m.gridScrollRow+visRows {
		m.gridScrollRow = curRow - visRows + 1
	}
	if m.gridScrollRow < 0 {
		m.gridScrollRow = 0
	}
}

func (m Model) homeGridVisibleRows() int {
	// Header(3) + Spotlight(11) + Shelf bar(2) + Footer(2) = ~18 lines
	avail := m.height - 19
	rows := avail / 6
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) handleWatchKey(k string) (tea.Model, tea.Cmd) {
	eps := m.activeWatchEpisodes()
	cols := m.epGridCols()
	visEps, startOff := m.watchVisibleEpisodes()

	switch k {
	case "esc", "backspace":
		m.page = m.prevPage
		return m, nil
	case "a":
		if m.watchAudioMode == "sub" {
			m.watchAudioMode = "dub"
		} else {
			m.watchAudioMode = "sub"
		}
		m.watchEpCursor = 0
		m.watchRangeIdx = 0
		return m, nil
	case "[":
		if m.watchRangeIdx > 0 {
			m.watchRangeIdx--
			m.watchEpCursor = m.watchRangeIdx * epRangeChunk
		}
		return m, nil
	case "]":
		if m.watchRangeIdx < m.watchRangeCount()-1 {
			m.watchRangeIdx++
			m.watchEpCursor = m.watchRangeIdx * epRangeChunk
		}
		return m, nil
	case "v":
		m.watchRevealNSFW = !m.watchRevealNSFW
		return m, nil
	case "r", "R":
		if len(m.watchAnime.Related) > 0 {
			m.showRelated = true
			m.relatedCursor = 0
		} else {
			m.statusMsg = "No related anime entries listed for this title"
			m.statusErr = false
		}
		return m, nil
	case "+":
		nextEp := m.watchAnime.Progress + 1
		if m.watchAnime.TotalEpisodes > 0 && nextEp > m.watchAnime.TotalEpisodes {
			nextEp = m.watchAnime.TotalEpisodes
		}
		return m, m.updateProgressCmd(m.watchAnime, nextEp)
	case "d":
		if len(eps) > 0 && m.watchEpCursor >= 0 && m.watchEpCursor < len(eps) {
			ep := eps[m.watchEpCursor]
			if dm := m.backend.DownloadManager(); dm != nil {
				dm.Enqueue(downloader.JobRequest{
					AnimeTitle:    m.watchAnime.DisplayTitle(),
					ProviderID:    m.watchAnime.ProviderID,
					ProviderName:  m.watchAnime.ProviderName,
					MalID:         m.watchAnime.MalID,
					AnilistID:     m.watchAnime.AnilistID,
					EpisodeNumber: ep.Number,
					EpisodeLabel:  ep.Label,
					Mode:          m.watchAudioMode,
					Quality:       m.settings.StreamQuality,
				})
				m.statusMsg = fmt.Sprintf("Queued download: %s Ep %s (%s)", m.watchAnime.DisplayTitle(), ep.Label, strings.ToUpper(m.watchAudioMode))
				m.statusErr = false
			}
		}
		return m, nil
	case "left", "h":
		if m.watchEpCursor > startOff {
			m.watchEpCursor--
		} else if m.watchRangeIdx > 0 {
			m.watchRangeIdx--
			m.watchEpCursor = startOff - 1
		}
	case "right", "l":
		if m.watchEpCursor < startOff+len(visEps)-1 {
			m.watchEpCursor++
		} else if m.watchRangeIdx < m.watchRangeCount()-1 {
			m.watchRangeIdx++
			m.watchEpCursor = m.watchRangeIdx * epRangeChunk
		}
	case "up", "k":
		if m.watchEpCursor-cols >= startOff {
			m.watchEpCursor -= cols
		}
	case "down", "j":
		if m.watchEpCursor+cols < startOff+len(visEps) {
			m.watchEpCursor += cols
		} else if len(visEps) > 0 {
			m.watchEpCursor = startOff + len(visEps) - 1
		}
	case "enter":
		var selected tui.EpisodeItem
		if len(eps) > 0 && m.watchEpCursor >= 0 && m.watchEpCursor < len(eps) {
			selected = eps[m.watchEpCursor]
		} else {
			epNo := m.watchAnime.Progress + 1
			if epNo < 1 {
				epNo = 1
			}
			selected = tui.EpisodeItem{Number: epNo, Label: fmt.Sprintf("%d", epNo), Mode: m.watchAudioMode}
		}
		selected.Mode = m.watchAudioMode
		m.result = tui.ActionResult{
			Kind: tui.ActionPlay,
			Playback: &tui.PlaybackRequest{
				Anime:     m.watchAnime,
				Episode:   selected,
				Resume:    true,
				Untracked: m.watchAnime.AnilistID <= 0,
			},
		}
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleLibraryKey(k string) (tea.Model, tea.Cmd) {
	items := m.filteredLibraryItems()
	cols := m.libGridCols()

	switch k {
	case "[":
		m.libCatIdx = (m.libCatIdx - 1 + len(libraryCats)) % len(libraryCats)
		m.libCursor = 0
		m.libScrollRow = 0
		return m, m.loadActiveLibraryCoverCmd()
	case "]":
		m.libCatIdx = (m.libCatIdx + 1) % len(libraryCats)
		m.libCursor = 0
		m.libScrollRow = 0
		return m, m.loadActiveLibraryCoverCmd()
	case "left", "h":
		if m.libCursor > 0 {
			m.libCursor--
		}
	case "right", "l":
		if m.libCursor < len(items)-1 {
			m.libCursor++
		}
	case "up", "k":
		if m.libCursor >= cols {
			m.libCursor -= cols
		}
	case "down", "j":
		if m.libCursor+cols < len(items) {
			m.libCursor += cols
		} else if len(items) > 0 {
			m.libCursor = len(items) - 1
		}
	case "+":
		if m.libCursor >= 0 && m.libCursor < len(items) {
			it := items[m.libCursor]
			nextEp := it.Progress + 1
			if it.TotalEpisodes > 0 && nextEp > it.TotalEpisodes {
				nextEp = it.TotalEpisodes
			}
			return m, m.updateProgressCmd(it, nextEp)
		}
	case "enter":
		if m.libCursor >= 0 && m.libCursor < len(items) {
			cmd := m.openWatchPage(items[m.libCursor])
			return m, cmd
		}
	}

	curRow := m.libCursor / maxInt(1, cols)
	visRows := maxInt(1, (m.height-19)/6)
	if curRow < m.libScrollRow {
		m.libScrollRow = curRow
	} else if curRow >= m.libScrollRow+visRows {
		m.libScrollRow = curRow - visRows + 1
	}
	return m, m.loadVisibleLibraryCoversCmd()
}

func (m *Model) loadActiveLibraryCoverCmd() tea.Cmd {
	return m.loadVisibleLibraryCoversCmd()
}

func (m Model) handleDownloadsKey(k string) (tea.Model, tea.Cmd) {
	dm := m.backend.DownloadManager()
	if dm == nil {
		return m, nil
	}
	jobs := dm.Snapshots()
	switch k {
	case "up", "k":
		if m.dlCursor > 0 {
			m.dlCursor--
		}
	case "down", "j":
		if m.dlCursor < len(jobs)-1 {
			m.dlCursor++
		}
	case "p":
		if m.dlCursor >= 0 && m.dlCursor < len(jobs) {
			dm.PauseToggle(jobs[m.dlCursor].ID)
		}
	case "x":
		if m.dlCursor >= 0 && m.dlCursor < len(jobs) {
			dm.Cancel(jobs[m.dlCursor].ID)
		}
	case "C":
		dm.ClearFinished()
		m.dlCursor = 0
	}
	return m, nil
}

type muiSettingOpt struct {
	label string
	value func(tui.SettingsState) string
	step  func(*tui.SettingsState, int)
}

var muiSettingsOpts = []muiSettingOpt{
	{
		label: "Default Launch Mode",
		value: func(s tui.SettingsState) string {
			v := strings.ToLower(strings.TrimSpace(s.DefaultMode))
			if v == "" {
				return "tui"
			}
			return v
		},
		step: func(s *tui.SettingsState, d int) {
			s.DefaultMode = cycleList(s.DefaultMode, []string{"tui", "mui", "web", "rofi", "classic"}, d, "tui")
		},
	},
	{
		label: "Stream Quality",
		value: func(s tui.SettingsState) string {
			if strings.TrimSpace(s.StreamQuality) == "" {
				return "best"
			}
			return s.StreamQuality
		},
		step: func(s *tui.SettingsState, d int) {
			s.StreamQuality = cycleList(s.StreamQuality, []string{"best", "1080p", "720p", "480p", "360p", "worst"}, d, "best")
		},
	},
	{
		label: "Preferred Audio",
		value: func(s tui.SettingsState) string {
			if strings.EqualFold(s.SubOrDub, "dub") {
				return "dub"
			}
			return "sub"
		},
		step: func(s *tui.SettingsState, d int) {
			if strings.EqualFold(s.SubOrDub, "dub") {
				s.SubOrDub = "sub"
			} else {
				s.SubOrDub = "dub"
			}
		},
	},
	{
		label: "Video Player",
		value: func(s tui.SettingsState) string {
			if strings.TrimSpace(s.Player) == "" {
				return "mpv"
			}
			return s.Player
		},
		step: func(s *tui.SettingsState, d int) {
			s.Player = cycleList(s.Player, []string{"mpv", "vlc", "iina"}, d, "mpv")
		},
	},
	{
		label: "Cover Art Protocol",
		value: func(s tui.SettingsState) string { return string(cover.NormalizeProtocol(s.ImageProtocol)) },
		step: func(s *tui.SettingsState, d int) {
			s.ImageProtocol = cycleList(string(cover.NormalizeProtocol(s.ImageProtocol)), []string{"auto", "kitty", "sixel", "ueberzug", "halfblock", "ascii", "off"}, d, "auto")
		},
	},
	{
		label: "UI Scale",
		value: func(s tui.SettingsState) string { return theme.NormalizeScale(s.UIScale) },
		step: func(s *tui.SettingsState, d int) {
			s.UIScale = cycleList(theme.NormalizeScale(s.UIScale), []string{"compact", "normal", "large"}, d, "normal")
		},
	},
	{
		label: "Title Language",
		value: func(s tui.SettingsState) string {
			if strings.EqualFold(s.AnimeNameLanguage, "romaji") {
				return "romaji"
			}
			return "english"
		},
		step: func(s *tui.SettingsState, d int) {
			if strings.EqualFold(s.AnimeNameLanguage, "romaji") {
				s.AnimeNameLanguage = "english"
			} else {
				s.AnimeNameLanguage = "romaji"
			}
		},
	},
	{
		label: "Auto-Skip Openings",
		value: func(s tui.SettingsState) string { return onOff(s.SkipOp) },
		step:  func(s *tui.SettingsState, _ int) { s.SkipOp = !s.SkipOp },
	},
	{
		label: "Auto-Skip Endings",
		value: func(s tui.SettingsState) string { return onOff(s.SkipEd) },
		step:  func(s *tui.SettingsState, _ int) { s.SkipEd = !s.SkipEd },
	},
	{
		label: "Discord Rich Presence",
		value: func(s tui.SettingsState) string { return onOff(s.DiscordPresence) },
		step:  func(s *tui.SettingsState, _ int) { s.DiscordPresence = !s.DiscordPresence },
	},
	{
		label: "Hide Mature (18+)",
		value: func(s tui.SettingsState) string { return onOff(s.HideMatureContent) },
		step:  func(s *tui.SettingsState, _ int) { s.HideMatureContent = !s.HideMatureContent },
	},
	{
		label: "Hide 18+ Covers",
		value: func(s tui.SettingsState) string { return onOff(s.HideRestrictedCovers) },
		step:  func(s *tui.SettingsState, _ int) { s.HideRestrictedCovers = !s.HideRestrictedCovers },
	},
}

func (m Model) handleSettingsKey(k string) (tea.Model, tea.Cmd) {
	if m.settingsPane == SettingsPaneThemes {
		tCols := 2
		switch k {
		case "right", "l":
			if (m.themeCursor+1)%tCols == 0 || m.themeCursor == len(m.themeNames)-1 {
				m.settingsPane = SettingsPaneOptions
				return m, nil
			}
			if m.themeCursor < len(m.themeNames)-1 {
				m.themeCursor++
			}
		case "left", "h":
			if m.themeCursor > 0 {
				m.themeCursor--
			}
		case "up", "k":
			if m.themeCursor >= tCols {
				m.themeCursor -= tCols
			}
		case "down", "j":
			if m.themeCursor+tCols < len(m.themeNames) {
				m.themeCursor += tCols
			}
		case "enter", " ":
			if m.themeCursor >= 0 && m.themeCursor < len(m.themeNames) {
				m.applyThemeLive(m.themeNames[m.themeCursor])
			}
		}
		return m, nil
	}

	// SettingsPaneOptions
	switch k {
	case "up", "k":
		if m.optCursor > 0 {
			m.optCursor--
		}
	case "down", "j":
		if m.optCursor < len(muiSettingsOpts)-1 {
			m.optCursor++
		}
	case "h":
		m.settingsPane = SettingsPaneThemes
	case "left":
		if m.optCursor >= 0 && m.optCursor < len(muiSettingsOpts) {
			opt := muiSettingsOpts[m.optCursor]
			opt.step(&m.settings, -1)
			m.saveCurrentSettings(fmt.Sprintf("%s → %s", opt.label, opt.value(m.settings)))
		}
	case "right", "enter", " ":
		if m.optCursor >= 0 && m.optCursor < len(muiSettingsOpts) {
			opt := muiSettingsOpts[m.optCursor]
			opt.step(&m.settings, 1)
			m.saveCurrentSettings(fmt.Sprintf("%s → %s", opt.label, opt.value(m.settings)))
		}
	}
	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	// Wheel scrolling
	if msg.Button == tea.MouseButtonWheelUp {
		switch m.page {
		case PageHome:
			if m.gridScrollRow > 0 {
				m.gridScrollRow--
				return m, m.loadVisibleHomeCoversCmd()
			}
		case PageLibrary:
			if m.libScrollRow > 0 {
				m.libScrollRow--
				return m, m.loadVisibleLibraryCoversCmd()
			}
		case PageWatch:
			return m.handleWatchKey("up")
		}
		return m, nil
	}
	if msg.Button == tea.MouseButtonWheelDown {
		switch m.page {
		case PageHome:
			m.gridScrollRow++
			return m, m.loadVisibleHomeCoversCmd()
		case PageLibrary:
			m.libScrollRow++
			return m, m.loadVisibleLibraryCoversCmd()
		case PageWatch:
			return m.handleWatchKey("down")
		}
		return m, nil
	}
	if msg.Button != tea.MouseButtonLeft {
		return m, nil
	}

	// Top nav clicks (row 0..2)
	if msg.Y <= 2 {
		switch {
		case msg.X >= 14 && msg.X <= 22:
			m.page = PageHome
			return m, m.loadVisibleHomeCoversCmd()
		case msg.X >= 23 && msg.X <= 33:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.loadVisibleLibraryCoversCmd()
		case msg.X >= 34 && msg.X <= 46:
			m.page = PageDownloads
		case msg.X >= 47 && msg.X <= 58:
			m.page = PageSettings
		case msg.X >= 59 && msg.X <= m.width-24:
			m.searchFocused = true
			m.searchInput.Focus()
			return m, textinput.Blink
		}
		return m, nil
	}

	// Watch page click on episode tiles
	if m.page == PageWatch && msg.Y >= 15 {
		visEps, startOff := m.watchVisibleEpisodes()
		cols := m.epGridCols()
		tileW := 9
		row := (msg.Y - 15) / 2
		col := (msg.X - 3) / tileW
		if row >= 0 && col >= 0 && col < cols {
			idx := startOff + row*cols + col
			if idx >= startOff && idx < startOff+len(visEps) {
				if idx == m.watchEpCursor {
					return m.handleWatchKey("enter")
				}
				m.watchEpCursor = idx
			}
		}
	}
	return m, nil
}

func cycleList(cur string, list []string, delta int, fallback string) string {
	cur = strings.ToLower(strings.TrimSpace(cur))
	for i, v := range list {
		if v == cur {
			return list[(i+delta+len(list))%len(list)]
		}
	}
	return fallback
}

func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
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
