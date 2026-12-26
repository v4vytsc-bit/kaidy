package mui

import (
	"context"
	"fmt"
	"sort"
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

const (
	heroCoverW    = 22
	heroCoverH    = 8
	cardCoverW    = 10
	cardCoverH    = 6
	sideCoverW    = 6
	sideCoverH    = 3
	cardOuterH    = 8 // 6 inner lines + 2 rounded border lines
	epRangeChunk  = 50
)

var libraryCats = []string{"Watching", "Planning", "Completed", "Paused", "Dropped", "Rewatching"}
var trackerStatuses = []string{"CURRENT", "PLANNING", "COMPLETED", "PAUSED", "DROPPED", "REPEATING"}

var allMUISlotIDs = func() []uint32 {
	ids := make([]uint32, 0, 1+16+16)
	ids = append(ids, cover.DefaultKittyImageID)
	for i := uint32(100); i < 116; i++ {
		ids = append(ids, i)
	}
	for i := uint32(200); i < 216; i++ {
		ids = append(ids, i)
	}
	return ids
}()

func clearAllMUIGraphics() string {
	return cover.ClearKitty(0) + cover.ClearKittySlots(allMUISlotIDs...)
}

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

type trackerSavedMsg struct {
	title string
	err   error
}

type browserDoneMsg struct {
	err error
}

type updateNoticeMsg struct {
	version string
}

type dlTickMsg struct{}
type spotlightTickMsg struct{}

// editState tracks the inline Tracker Entry Editor modal (Status / Progress / Score).
type editState struct {
	anime    tui.AnimeItem
	cursor   int // 0=Status, 1=Progress, 2=Score, 3=Save
	status   string
	progress int
	score    float64
}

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
	showActionMenu  bool
	actionTarget    tui.AnimeItem
	actionCursor    int
	editModal       *editState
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
	homeZone        HomeZone
	homeShelf       HomeShelf
	recSource       string
	trending        []tui.AnimeItem
	spotlightIdx    int
	spotlightLocked bool
	gridCursor      int
	gridScrollRow   int
	sidebarWatching bool
	sidebarCursor   int

	// Watch / Detail page (Anikoto Banner + Numbered Episode Grid)
	watchAnime      tui.AnimeItem
	watchSubEps     []tui.EpisodeItem
	watchDubEps     []tui.EpisodeItem
	watchAudioMode  string
	watchEpCursor   int
	watchRangeIdx   int
	watchEpError    string
	watchRevealNSFW bool

	// Inline cover cache (keyed by url|colsxrows|slotID)
	covers         map[string]cover.RenderedCover
	inFlightCovers map[string]bool

	// Library page
	library      tui.LibrarySnapshot
	libCatIdx    int
	libCursor    int
	libScrollRow int
	libFilter    textinput.Model
	libFiltering bool

	// Downloads page
	dlCursor int

	// Settings studio
	settingsPane SettingsPane
	themeCursor  int
	optCursor    int
	themeNames   []string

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
		width:           136,
		height:          38,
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
			fmt.Print(clearAllMUIGraphics())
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

func (m Model) repaintCmd(extra ...tea.Cmd) tea.Cmd {
	var cmds []tea.Cmd
	if m.proto == cover.ProtocolKitty {
		cmds = append(cmds, tea.ClearScreen)
	}
	for _, c := range extra {
		if c != nil {
			cmds = append(cmds, c)
		}
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

// loadVisibleHomeCoversCmd queues cover fetches for the Hero banner, every visible
// card in the Home grid (slots 100..), and every visible sidebar item (slots 200..).
func (m *Model) loadVisibleHomeCoversCmd() tea.Cmd {
	if m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		return nil
	}
	var cmds []tea.Cmd
	if hero, _, _, _, ok := m.activeHeroItem(); ok && !m.isRestrictedCoverHidden(hero) {
		if c := m.loadCoverSlotCmd(hero.CoverURL, heroCoverW, heroCoverH, cover.DefaultKittyImageID); c != nil {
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
				if c := m.loadCoverSlotCmd(items[idx].CoverURL, cardCoverW, cardCoverH, slot); c != nil {
					cmds = append(cmds, c)
				}
			}
			slot++
		}
	}
	if m.homeSidebarWidth() > 0 {
		sideItems := m.activeSidebarItems()
		maxSide := m.sidebarVisibleItems()
		sStart := 0
		if m.sidebarCursor >= maxSide {
			sStart = m.sidebarCursor - maxSide + 1
		}
		sEnd := minInt(len(sideItems), sStart+maxSide)
		sSlot := uint32(200)
		for i := sStart; i < sEnd; i++ {
			if !m.isRestrictedCoverHidden(sideItems[i]) {
				if c := m.loadCoverSlotCmd(sideItems[i].CoverURL, sideCoverW, sideCoverH, sSlot); c != nil {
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
		if c := m.loadCoverSlotCmd(items[selIdx].CoverURL, heroCoverW, heroCoverH, cover.DefaultKittyImageID); c != nil {
			cmds = append(cmds, c)
		}
	}
	cols := m.libGridCols()
	visRows := m.libGridVisibleRows()
	totalRows := (len(items) + cols - 1) / cols
	startRow := minInt(m.libScrollRow, maxInt(0, totalRows-1))
	endRow := minInt(totalRows, startRow+visRows)
	slot := uint32(100)
	for r := startRow; r < endRow; r++ {
		for col := 0; col < cols; col++ {
			idx := r*cols + col
			if idx < len(items) && !m.isRestrictedCoverHidden(items[idx]) {
				if c := m.loadCoverSlotCmd(items[idx].CoverURL, cardCoverW, cardCoverH, slot); c != nil {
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

func (m Model) saveTrackerEntryCmd(upd tui.TrackerEntryUpdate) tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := b.SaveTrackerEntry(ctx, upd)
		return trackerSavedMsg{title: upd.Title, err: err}
	}
}

func (m Model) openBrowserCmd(item tui.AnimeItem) tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		return browserDoneMsg{err: b.OpenInBrowser(item)}
	}
}

func (m *Model) queueDownloadFor(item tui.AnimeItem, epNo int, mode string) {
	dm := m.backend.DownloadManager()
	if dm == nil {
		m.statusMsg = "Download manager unavailable"
		m.statusErr = true
		return
	}
	if epNo < 1 {
		epNo = item.Progress + 1
		if epNo < 1 {
			epNo = 1
		}
		if item.TotalEpisodes > 0 && epNo > item.TotalEpisodes {
			epNo = item.TotalEpisodes
		}
	}
	if mode != "dub" {
		mode = "sub"
	}
	dm.Enqueue(downloader.JobRequest{
		AnimeTitle:    item.DisplayTitle(),
		ProviderID:    item.ProviderID,
		ProviderName:  item.ProviderName,
		MalID:         item.MalID,
		AnilistID:     item.AnilistID,
		EpisodeNumber: epNo,
		EpisodeLabel:  fmt.Sprintf("%d", epNo),
		Mode:          mode,
		Quality:       m.settings.StreamQuality,
	})
	m.statusMsg = fmt.Sprintf("Queued download: %s Ep %d (%s)", item.DisplayTitle(), epNo, strings.ToUpper(mode))
	m.statusErr = false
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

// Spacious card column counts so cover images (10x6) and anime titles stay large and readable.
func (m Model) gridCols() int {
	mainW := m.homeMainWidth()
	switch {
	case mainW >= 126:
		return 3
	case mainW >= 66:
		return 2
	default:
		return 1
	}
}

func (m Model) libGridCols() int {
	w := m.width - 4
	switch {
	case w >= 180:
		return 4
	case w >= 128:
		return 3
	case w >= 72:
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
	if m.width < 96 {
		return maxInt(40, m.width-4)
	}
	sideW := m.homeSidebarWidth()
	return maxInt(54, m.width-sideW-4)
}

func (m Model) homeSidebarWidth() int {
	if m.width < 96 {
		return 0
	}
	w := m.width * 29 / 100
	if w < 32 {
		w = 32
	}
	if w > 44 {
		w = 44
	}
	return w
}

func (m Model) sidebarVisibleItems() int {
	// Each sidebar row is 3 lines tall when thumbnails are shown, or 2 lines otherwise.
	rowH := 3
	if m.proto == cover.ProtocolOff || m.proto == cover.ProtocolASCII {
		rowH = 2
	}
	avail := m.height - 20
	n := avail / rowH
	if n < 3 {
		return 3
	}
	if n > 10 {
		return 10
	}
	return n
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
	ranked := make([]tui.AnimeItem, 0, len(m.trending))
	for _, it := range m.trending {
		if it.CommunityScore > 0 {
			ranked = append(ranked, it)
		}
	}
	if len(ranked) == 0 {
		ranked = append(ranked, m.trending...)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].CommunityScore > ranked[j].CommunityScore
	})
	if len(ranked) > 10 {
		return ranked[:10]
	}
	return ranked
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

func (m Model) currentSelectedAnime() (tui.AnimeItem, bool) {
	switch m.page {
	case PageHome:
		if item, _, _, _, ok := m.activeHeroItem(); ok {
			return item, true
		}
	case PageWatch:
		if m.watchAnime.DisplayTitle() != "" {
			return m.watchAnime, true
		}
	case PageLibrary:
		items := m.filteredLibraryItems()
		if len(items) > 0 {
			idx := minInt(maxInt(0, m.libCursor), len(items)-1)
			return items[idx], true
		}
	}
	return tui.AnimeItem{}, false
}

func (m Model) activeWatchEpisodes() []tui.EpisodeItem {
	if m.watchAudioMode == "dub" {
		return m.watchDubEps
	}
	return m.watchSubEps
}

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
	rIdx := minInt(maxInt(0, m.watchRangeIdx), m.watchRangeCount()-1)
	start := rIdx * epRangeChunk
	end := minInt(len(eps), start+epRangeChunk)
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
	m.showActionMenu = false
	m.editModal = nil
	m.loading = true
	m.loadMsg = "Loading episodes for " + item.DisplayTitle() + "..."
	m.statusMsg = ""
	m.statusErr = false

	return m.repaintCmd(
		m.loadWatchAnimeCmd(item),
		m.loadCoverCmd(item.CoverURL, heroCoverW, heroCoverH),
	)
}

func (m *Model) openEditModal(item tui.AnimeItem) tea.Cmd {
	st := strings.ToUpper(strings.TrimSpace(item.ListStatus))
	if st == "" {
		st = "CURRENT"
	}
	m.editModal = &editState{
		anime:    item,
		cursor:   0,
		status:   st,
		progress: item.Progress,
		score:    item.Score,
	}
	return m.repaintCmd()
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
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		}
		if m.page == PageLibrary {
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		}
		return m, m.repaintCmd()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case dlTickMsg:
		return m, dlTickCmd()

	case spotlightTickMsg:
		if m.page == PageHome && !m.spotlightLocked && !m.searchFocused && !m.anyModalOpen() {
			if spots := m.spotlightItems(); len(spots) > 1 {
				m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
				return m, tea.Batch(spotlightTickCmd(), m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, heroCoverW, heroCoverH))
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
		return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())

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
		return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())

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
		if m.watchAudioMode == "sub" && len(m.watchSubEps) == 0 && len(m.watchDubEps) > 0 {
			m.watchAudioMode = "dub"
		} else if m.watchAudioMode == "dub" && len(m.watchDubEps) == 0 && len(m.watchSubEps) > 0 {
			m.watchAudioMode = "sub"
		}
		eps := m.activeWatchEpisodes()
		targetEp := maxInt(1, m.watchAnime.Progress+1)
		for i, ep := range eps {
			if ep.Number >= targetEp {
				m.watchEpCursor = i
				m.watchRangeIdx = i / epRangeChunk
				break
			}
		}
		return m, m.loadCoverCmd(m.watchAnime.CoverURL, heroCoverW, heroCoverH)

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

	case trackerSavedMsg:
		if msg.err != nil {
			m.statusMsg = "Tracker save failed: " + msg.err.Error()
			m.statusErr = true
		} else {
			m.statusMsg = "Saved tracker entry for " + msg.title
			m.statusErr = false
			m.library = m.backend.LoadLibrary()
		}
		return m, nil

	case browserDoneMsg:
		if msg.err != nil {
			m.statusMsg = msg.err.Error()
			m.statusErr = true
		} else {
			m.statusMsg = "Opened anime page in browser"
			m.statusErr = false
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) anyModalOpen() bool {
	return m.showHelp || m.showRelated || m.showActionMenu || m.editModal != nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()

	if k == "ctrl+c" {
		m.result = tui.ActionResult{Kind: tui.ActionQuit}
		return m, tea.Quit
	}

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

	if m.libFiltering {
		switch k {
		case "esc":
			m.libFiltering = false
			m.libFilter.Blur()
			m.libFilter.SetValue("")
			m.libCursor = 0
			m.libScrollRow = 0
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		case "enter":
			m.libFiltering = false
			m.libFilter.Blur()
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		default:
			var cmd tea.Cmd
			m.libFilter, cmd = m.libFilter.Update(msg)
			m.libCursor = 0
			m.libScrollRow = 0
			return m, tea.Batch(cmd, m.repaintCmd(m.loadVisibleLibraryCoversCmd()))
		}
	}

	if m.editModal != nil {
		return m.handleEditModalKey(k)
	}
	if m.showActionMenu {
		return m.handleActionMenuKey(k)
	}
	if m.showHelp {
		if k == "esc" || k == "?" || k == "q" || k == "enter" {
			m.showHelp = false
			return m, m.repaintCmd()
		}
		return m, nil
	}
	if m.showRelated {
		rels := m.watchAnime.Related
		switch k {
		case "esc", "r", "q":
			m.showRelated = false
			return m, m.repaintCmd()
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
				return m, m.openWatchPage(nextItem)
			}
		}
		return m, nil
	}

	// Global shortcuts
	switch k {
	case "q":
		if m.page == PageWatch {
			m.page = m.prevPage
			if m.page == PageHome {
				return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
			}
			if m.page == PageLibrary {
				return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
			}
			return m, m.repaintCmd()
		}
		m.result = tui.ActionResult{Kind: tui.ActionQuit}
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, m.repaintCmd()
	case "m":
		if target, ok := m.currentSelectedAnime(); ok {
			m.showActionMenu = true
			m.actionTarget = target
			m.actionCursor = 0
			return m, m.repaintCmd()
		}
		return m, nil
	case "e":
		if target, ok := m.currentSelectedAnime(); ok {
			return m, m.openEditModal(target)
		}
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
		if len(m.themeNames) > 0 {
			nextIdx := (m.themeCursor + 1) % len(m.themeNames)
			m.applyThemeLive(m.themeNames[nextIdx])
		}
		return m, m.repaintCmd()
	case "C":
		if item, ep, ok := m.backend.ContinueLast(); ok && item != nil {
			mode := m.watchAudioMode
			if mode != "dub" {
				mode = "sub"
			}
			m.result = tui.ActionResult{
				Kind: tui.ActionPlay,
				Playback: &tui.PlaybackRequest{
					Anime:   *item,
					Episode: tui.EpisodeItem{Number: ep, Label: fmt.Sprintf("%d", ep), Mode: mode},
					Resume:  true,
				},
			}
			return m, tea.Quit
		}
		m.statusMsg = "No recent watching session to continue"
		m.statusErr = false
		return m, nil
	case "1":
		m.page = PageHome
		return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
	case "2":
		m.page = PageLibrary
		m.library = m.backend.LoadLibrary()
		return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
	case "3", "ctrl+d":
		m.page = PageDownloads
		return m, m.repaintCmd()
	case "4":
		m.page = PageSettings
		return m, m.repaintCmd()
	case "tab":
		switch m.page {
		case PageHome:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		case PageLibrary:
			m.page = PageDownloads
			return m, m.repaintCmd()
		case PageDownloads:
			m.page = PageSettings
			return m, m.repaintCmd()
		default:
			m.page = PageHome
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		}
	case "shift+tab":
		switch m.page {
		case PageHome:
			m.page = PageSettings
			return m, m.repaintCmd()
		case PageLibrary:
			m.page = PageHome
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		case PageDownloads:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		default:
			m.page = PageDownloads
			return m, m.repaintCmd()
		}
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

var actionMenuItems = []string{
	"▶ Open Episodes & Stream",
	"⬇ Download Next Episode",
	"+1 Mark Next Episode Watched",
	"✎ Edit Tracker (Status / Progress / Score)",
	"↻ Related Seasons & Sequels",
	"⇄ Remap Streaming Source",
	"↗ Open on AniList / MAL in Browser",
}

func (m Model) handleActionMenuKey(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc", "m", "q":
		m.showActionMenu = false
		return m, m.repaintCmd()
	case "up", "k":
		if m.actionCursor > 0 {
			m.actionCursor--
		}
	case "down", "j":
		if m.actionCursor < len(actionMenuItems)-1 {
			m.actionCursor++
		}
	case "enter":
		target := m.actionTarget
		idx := m.actionCursor
		m.showActionMenu = false
		switch idx {
		case 0:
			return m, m.openWatchPage(target)
		case 1:
			m.queueDownloadFor(target, 0, m.watchAudioMode)
			return m, m.repaintCmd()
		case 2:
			nextEp := target.Progress + 1
			if target.TotalEpisodes > 0 && nextEp > target.TotalEpisodes {
				nextEp = target.TotalEpisodes
			}
			return m, m.repaintCmd(m.updateProgressCmd(target, nextEp))
		case 3:
			return m, m.openEditModal(target)
		case 4:
			if len(target.Related) > 0 {
				m.watchAnime = target
				m.showRelated = true
				m.relatedCursor = 0
				return m, m.repaintCmd()
			}
			return m, m.openWatchPage(target)
		case 5:
			m.result = tui.ActionResult{Kind: tui.ActionRemapProvider, Anime: &target}
			return m, tea.Quit
		case 6:
			return m, m.repaintCmd(m.openBrowserCmd(target))
		}
	}
	return m, nil
}

func (m Model) handleEditModalKey(k string) (tea.Model, tea.Cmd) {
	em := m.editModal
	switch k {
	case "esc", "q":
		m.editModal = nil
		return m, m.repaintCmd()
	case "up", "k":
		if em.cursor > 0 {
			em.cursor--
		}
	case "down", "j":
		if em.cursor < 3 {
			em.cursor++
		}
	case "left", "h":
		switch em.cursor {
		case 0:
			em.status = cycleListUpper(em.status, trackerStatuses, -1)
		case 1:
			if em.progress > 0 {
				em.progress--
			}
		case 2:
			if em.score >= 0.5 {
				em.score -= 0.5
			}
		}
	case "right", "l":
		switch em.cursor {
		case 0:
			em.status = cycleListUpper(em.status, trackerStatuses, 1)
		case 1:
			if em.anime.TotalEpisodes <= 0 || em.progress < em.anime.TotalEpisodes {
				em.progress++
			}
		case 2:
			if em.score <= 9.5 {
				em.score += 0.5
			}
		}
	case "enter":
		if em.cursor < 3 {
			em.cursor++
			return m, nil
		}
		upd := tui.TrackerEntryUpdate{
			AnilistID:     em.anime.AnilistID,
			MalID:         em.anime.MalID,
			Title:         em.anime.DisplayTitle(),
			Status:        em.status,
			Progress:      em.progress,
			TotalEpisodes: em.anime.TotalEpisodes,
			Score:         em.score,
		}
		m.editModal = nil
		return m, m.repaintCmd(m.saveTrackerEntryCmd(upd))
	}
	return m, nil
}

func (m Model) handleHomeKey(k string) (tea.Model, tea.Cmd) {
	spots := m.spotlightItems()
	gridItems := m.activeGridItems()
	sideItems := m.activeSidebarItems()
	cols := m.gridCols()
	prevScroll := m.gridScrollRow

	switch k {
	case "[":
		if len(spots) > 0 {
			m.spotlightLocked = false
			m.spotlightIdx = (m.spotlightIdx - 1 + len(spots)) % len(spots)
			return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, heroCoverW, heroCoverH)
		}
		return m, nil
	case "]":
		if len(spots) > 0 {
			m.spotlightLocked = false
			m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
			return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, heroCoverW, heroCoverH)
		}
		return m, nil
	case "s":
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
		return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
	case "w":
		m.sidebarWatching = !m.sidebarWatching
		m.sidebarCursor = 0
		return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
	case "f":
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
		return m, m.loadVisibleHomeCoversCmd()
	case "d":
		if target, ok := m.currentSelectedAnime(); ok {
			m.queueDownloadFor(target, 0, m.watchAudioMode)
		}
		return m, nil
	case "+":
		if target, ok := m.currentSelectedAnime(); ok {
			nextEp := target.Progress + 1
			if target.TotalEpisodes > 0 && nextEp > target.TotalEpisodes {
				nextEp = target.TotalEpisodes
			}
			return m, m.updateProgressCmd(target, nextEp)
		}
		return m, nil
	}

	switch m.homeZone {
	case ZoneSpotlight:
		switch k {
		case "left", "h":
			if len(spots) > 0 {
				m.spotlightLocked = false
				m.spotlightIdx = (m.spotlightIdx - 1 + len(spots)) % len(spots)
				return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, heroCoverW, heroCoverH)
			}
		case "right", "l":
			if len(spots) > 0 {
				m.spotlightLocked = false
				m.spotlightIdx = (m.spotlightIdx + 1) % len(spots)
				return m, m.loadCoverCmd(spots[m.spotlightIdx].CoverURL, heroCoverW, heroCoverH)
			}
		case "down", "j":
			m.homeZone = ZoneGrid
			m.spotlightLocked = true
			return m, m.loadVisibleHomeCoversCmd()
		case "enter":
			if len(spots) > 0 {
				idx := m.spotlightIdx % len(spots)
				return m, m.openWatchPage(spots[idx])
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
				return m, m.loadVisibleHomeCoversCmd()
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
				return m, m.loadVisibleHomeCoversCmd()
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
				return m, m.openWatchPage(gridItems[m.gridCursor])
			}
		}
		m.ensureGridScrollVisible(cols)
		if m.gridScrollRow != prevScroll {
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		}
		return m, m.loadVisibleHomeCoversCmd()

	case ZoneSidebar:
		switch k {
		case "left", "h":
			m.homeZone = ZoneGrid
			m.spotlightLocked = true
			return m, m.loadVisibleHomeCoversCmd()
		case "up", "k":
			if m.sidebarCursor > 0 {
				m.sidebarCursor--
				m.spotlightLocked = true
			} else {
				m.homeZone = ZoneSpotlight
				m.spotlightLocked = false
			}
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		case "down", "j":
			if m.sidebarCursor < len(sideItems)-1 {
				m.sidebarCursor++
				m.spotlightLocked = true
			}
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		case "enter":
			if m.sidebarCursor >= 0 && m.sidebarCursor < len(sideItems) {
				return m, m.openWatchPage(sideItems[m.sidebarCursor])
			}
		}
	}
	return m, nil
}

// activeHeroItem returns the item currently showcased in the Home Spotlight banner.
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
	// Header(3) + Spotlight(10) + Shelf(1) + Footer(1) = 15
	avail := m.height - 16
	rows := avail / cardOuterH
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) libGridVisibleRows() int {
	avail := m.height - 17
	rows := avail / cardOuterH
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
		if m.page == PageHome {
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		}
		if m.page == PageLibrary {
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		}
		return m, m.repaintCmd()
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
		return m, m.repaintCmd(m.loadCoverCmd(m.watchAnime.CoverURL, heroCoverW, heroCoverH))
	case "r", "R":
		if len(m.watchAnime.Related) > 0 {
			m.showRelated = true
			m.relatedCursor = 0
			return m, m.repaintCmd()
		}
		m.statusMsg = "No related anime entries listed for this title"
		m.statusErr = false
		return m, nil
	case "+":
		nextEp := m.watchAnime.Progress + 1
		if m.watchAnime.TotalEpisodes > 0 && nextEp > m.watchAnime.TotalEpisodes {
			nextEp = m.watchAnime.TotalEpisodes
		}
		return m, m.updateProgressCmd(m.watchAnime, nextEp)
	case "d":
		epNo := m.watchAnime.Progress + 1
		if len(eps) > 0 && m.watchEpCursor >= 0 && m.watchEpCursor < len(eps) {
			epNo = eps[m.watchEpCursor].Number
		}
		m.queueDownloadFor(m.watchAnime, epNo, m.watchAudioMode)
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
			epNo := maxInt(1, m.watchAnime.Progress+1)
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
	prevScroll := m.libScrollRow

	switch k {
	case "[":
		m.libCatIdx = (m.libCatIdx - 1 + len(libraryCats)) % len(libraryCats)
		m.libCursor = 0
		m.libScrollRow = 0
		return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
	case "]":
		m.libCatIdx = (m.libCatIdx + 1) % len(libraryCats)
		m.libCursor = 0
		m.libScrollRow = 0
		return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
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
	case "d":
		if m.libCursor >= 0 && m.libCursor < len(items) {
			m.queueDownloadFor(items[m.libCursor], 0, m.watchAudioMode)
		}
		return m, nil
	case "enter":
		if m.libCursor >= 0 && m.libCursor < len(items) {
			return m, m.openWatchPage(items[m.libCursor])
		}
	}

	curRow := m.libCursor / maxInt(1, cols)
	visRows := m.libGridVisibleRows()
	if curRow < m.libScrollRow {
		m.libScrollRow = curRow
	} else if curRow >= m.libScrollRow+visRows {
		m.libScrollRow = curRow - visRows + 1
	}
	if m.libScrollRow != prevScroll {
		return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
	}
	return m, m.loadVisibleLibraryCoversCmd()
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
		step: func(s *tui.SettingsState, _ int) {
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
		step: func(s *tui.SettingsState, _ int) {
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
	if msg.Button == tea.MouseButtonWheelUp {
		switch m.page {
		case PageHome:
			if m.gridScrollRow > 0 {
				m.gridScrollRow--
				return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
			}
		case PageLibrary:
			if m.libScrollRow > 0 {
				m.libScrollRow--
				return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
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
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		case PageLibrary:
			m.libScrollRow++
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		case PageWatch:
			return m.handleWatchKey("down")
		}
		return m, nil
	}
	if msg.Button != tea.MouseButtonLeft {
		return m, nil
	}

	if msg.Y <= 2 {
		switch {
		case msg.X >= 14 && msg.X <= 22:
			m.page = PageHome
			return m, m.repaintCmd(m.loadVisibleHomeCoversCmd())
		case msg.X >= 23 && msg.X <= 33:
			m.page = PageLibrary
			m.library = m.backend.LoadLibrary()
			return m, m.repaintCmd(m.loadVisibleLibraryCoversCmd())
		case msg.X >= 34 && msg.X <= 46:
			m.page = PageDownloads
			return m, m.repaintCmd()
		case msg.X >= 47 && msg.X <= 58:
			m.page = PageSettings
			return m, m.repaintCmd()
		case msg.X >= 59 && msg.X <= m.width-24:
			m.searchFocused = true
			m.searchInput.Focus()
			return m, textinput.Blink
		}
		return m, nil
	}

	if m.page == PageWatch && msg.Y >= 16 {
		visEps, startOff := m.watchVisibleEpisodes()
		cols := m.epGridCols()
		tileW := 9
		row := (msg.Y - 16) / 2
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

func cycleListUpper(cur string, list []string, delta int) string {
	cur = strings.ToUpper(strings.TrimSpace(cur))
	for i, v := range list {
		if v == cur {
			return list[(i+delta+len(list))%len(list)]
		}
	}
	return list[0]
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
