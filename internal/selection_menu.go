package internal

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"golang.org/x/term"
)

// Model represents the application state for the themed Bubble Tea selection modal.
type Model struct {
	filter         string
	filterActive   bool // when VimKeys is on: true after "/" enters search mode
	filteredKeys   []SelectionOption
	allOptions     []SelectionOption
	selected       int
	terminalWidth  int
	terminalHeight int
	scrollOffset   int
	addNewOption   bool
	isHomeMenu     bool // If true, ESC quits; if false, ESC goes back
	preserveOrder  bool // skip alphabetical sort (action menus with a fixed priority)
	title          string
	subtitle       string
	styles         theme.Styles
	stylesLoaded   bool
	altScreen      bool
}

type optionsRefreshedMsg struct {
	options []SelectionOption
}

type SelectionRefreshConfig struct {
	Updates      <-chan AnimeList
	BuildOptions func(AnimeList) []SelectionOption
}

type PreviewSelectionRefreshConfig struct {
	Updates      <-chan AnimeList
	BuildOptions func(AnimeList) map[string]RofiSelectPreview
}

var (
	rofiNewEpisodeColor = "#4CAF50"

	promptHeaderMu       sync.Mutex
	pendingPromptTitle   string
	pendingPromptSub     string
	pendingPromptExpires time.Time
	lastBannerText       string
	lastBannerExpires    time.Time
)

// SetNextPromptHeader sets the title and subtitle shown by the next selection modal.
func SetNextPromptHeader(title, subtitle string) {
	promptHeaderMu.Lock()
	pendingPromptTitle = strings.TrimSpace(title)
	pendingPromptSub = strings.TrimSpace(subtitle)
	pendingPromptExpires = time.Now().Add(5 * time.Second)
	promptHeaderMu.Unlock()
}

func recordPromptBanner(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	promptHeaderMu.Lock()
	lastBannerText = msg
	lastBannerExpires = time.Now().Add(3 * time.Second)
	promptHeaderMu.Unlock()
}

func consumeNextPromptHeader() (string, string) {
	promptHeaderMu.Lock()
	defer promptHeaderMu.Unlock()
	now := time.Now()
	title := ""
	sub := ""
	if pendingPromptTitle != "" || pendingPromptSub != "" {
		if now.Before(pendingPromptExpires) {
			title = pendingPromptTitle
			sub = pendingPromptSub
		}
		pendingPromptTitle = ""
		pendingPromptSub = ""
		pendingPromptExpires = time.Time{}
	}
	if sub == "" && lastBannerText != "" && now.Before(lastBannerExpires) {
		sub = lastBannerText
	}
	lastBannerText = ""
	lastBannerExpires = time.Time{}
	if title == "" {
		title = "Select"
	}
	return title, sub
}

func loadActiveThemeStyles() theme.Styles {
	configDir := ""
	if strings.TrimSpace(GlobalConfigPath) != "" {
		configDir = filepath.Dir(os.ExpandEnv(GlobalConfigPath))
	}
	themeName, uiScale := "", ""
	if cfg := GetGlobalConfig(); cfg != nil {
		themeName = cfg.Theme
		uiScale = cfg.UIScale
	}
	return theme.LoadScaled(configDir, themeName, uiScale)
}

func (m *Model) activeStyles() theme.Styles {
	if !m.stylesLoaded {
		m.styles = loadActiveThemeStyles()
		m.stylesLoaded = true
	}
	return m.styles
}

func truncateModalCells(s string, maxCells int) string {
	if maxCells <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxCells {
		return s
	}
	if maxCells == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw+1 > maxCells {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

func wrapPlainLines(text string, width, maxLines int) []string {
	text = strings.TrimSpace(ansiStrip.ReplaceAllString(text, ""))
	if text == "" || width <= 0 {
		return nil
	}
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		words := strings.Fields(para)
		cur := ""
		for _, w := range words {
			if cur == "" {
				cur = truncateModalCells(w, width)
				continue
			}
			cand := cur + " " + w
			if lipgloss.Width(cand) <= width {
				cur = cand
			} else {
				lines = append(lines, cur)
				cur = truncateModalCells(w, width)
			}
		}
		if cur != "" {
			lines = append(lines, cur)
		}
	}
	if maxLines > 0 && len(lines) > maxLines {
		trimmed := append([]string(nil), lines[:maxLines]...)
		trimmed[maxLines-1] = truncateModalCells(trimmed[maxLines-1]+" …", width)
		return trimmed
	}
	return lines
}

// Init initializes the model
func (m Model) Init() tea.Cmd {
	return nil
}

func (m *Model) moveSelectionDown() {
	if m.selected < len(m.filteredKeys)-1 {
		m.selected++
	}
	if m.selected >= m.scrollOffset+m.visibleItemsCount() {
		m.scrollOffset++
	}
}

func (m *Model) moveSelectionUp() {
	if m.selected > 0 {
		m.selected--
	}
	if m.selected < m.scrollOffset {
		m.scrollOffset--
	}
}

func (m *Model) confirmSelection() tea.Cmd {
	if len(m.filteredKeys) == 0 {
		return nil
	}
	if m.filteredKeys[m.selected].Key == "add_new" {
		KaidyOut("Adding a new anime...")
		m.filteredKeys[m.selected] = SelectionOption{Label: "add_new", Key: "0"}
	}
	return tea.Quit
}

func (m *Model) exitMenu() tea.Cmd {
	if m.isHomeMenu {
		m.filteredKeys = []SelectionOption{{Key: "-1", Label: "Quit"}}
	} else {
		m.filteredKeys = []SelectionOption{{Key: "-2", Label: "Back"}}
	}
	m.selected = 0
	return tea.Quit
}

// Update handles user input and updates the model
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle terminal resize messages
	if wsm, ok := msg.(tea.WindowSizeMsg); ok {
		m.terminalWidth = wsm.Width
		m.terminalHeight = wsm.Height
	}

	updateFilter := false
	vimKeys := VimKeysEnabled(nil)

	switch msg := msg.(type) {
	case optionsRefreshedMsg:
		m.replaceOptions(msg.options)
		return m, nil
	case tea.MouseMsg:
		return m, m.handleMouse(msg)
	case tea.KeyMsg:
		key := msg.String()

		switch key {
		case "ctrl+c":
			m.filteredKeys = []SelectionOption{{Key: "-1", Label: "Quit"}}
			m.selected = 0
			return m, tea.Quit
		}

		// --- Vim-enabled selection: normal mode vs search mode ---
		// Normal: hjkl/arrows move. Search (after /): like vim's / — every
		// printable key including hjkl is part of the query; arrows/tab still move.
		if vimKeys {
			if m.filterActive {
				switch key {
				case "esc":
					// Leave search mode but keep the current filter applied.
					m.filterActive = false
					return m, nil
				case "enter":
					return m, m.confirmSelection()
				case "backspace":
					if len(m.filter) > 0 {
						m.filter = m.filter[:len(m.filter)-1]
						updateFilter = true
					}
				case "down", "tab", "ctrl+n":
					m.moveSelectionDown()
				case "up", "shift+tab", "ctrl+p":
					m.moveSelectionUp()
				// left/right: optional result navigation without stealing hjkl
				case "left":
					m.moveSelectionUp()
				case "right":
					m.moveSelectionDown()
				default:
					// hjkl and all other printables (including pasted multi-char text) go into the search query.
					if added := printableFilterInput(msg); added != "" {
						m.filter += added
						updateFilter = true
					}
				}
				break
			}

			// Normal mode: motions only; "/" or "?" starts search.
			switch key {
			case "/", "?":
				m.filterActive = true
				return m, nil
			case "esc":
				return m, m.exitMenu()
			case "enter":
				return m, m.confirmSelection()
			case "down", "j", "tab", "ctrl+n", "l", "right":
				m.moveSelectionDown()
			case "up", "k", "shift+tab", "ctrl+p", "h", "left":
				m.moveSelectionUp()
			case "backspace":
				// Ignore — filter is only edited in search mode.
			default:
				// Do not type into filter in normal mode.
			}
			break
		}

		// --- Legacy behavior: every printable key filters immediately ---
		switch key {
		case "esc":
			return m, m.exitMenu()
		case "backspace":
			if len(m.filter) > 0 {
				m.filter = m.filter[:len(m.filter)-1]
				updateFilter = true
			}
		case "down", "tab", "ctrl+n":
			m.moveSelectionDown()
		case "up", "shift+tab", "ctrl+p":
			m.moveSelectionUp()
		case "enter":
			return m, m.confirmSelection()
		default:
			if added := printableFilterInput(msg); added != "" {
				m.filter += added
				updateFilter = true
			}
		}
	}

	if updateFilter {
		m.filterOptions()
		m.selected = 0     // Reset selection to the first item after filtering
		m.scrollOffset = 0 // Reset scrolling
	}

	return m, nil
}

func printableFilterInput(msg tea.KeyMsg) string {
	switch msg.Type {
	case tea.KeySpace:
		return " "
	case tea.KeyRunes:
		var b strings.Builder
		for _, r := range msg.Runes {
			if r >= 0x20 && r != 0x7f {
				b.WriteRune(r)
			}
		}
		return b.String()
	default:
		return ""
	}
}

func (m *Model) replaceOptions(options []SelectionOption) {
	previousIndex := m.selected
	previousKey := ""
	previousLabel := ""

	if m.selected >= 0 && m.selected < len(m.filteredKeys) {
		previousKey = m.filteredKeys[m.selected].Key
		previousLabel = m.filteredKeys[m.selected].Label
	}

	m.allOptions = options
	m.filterOptions()

	if len(m.filteredKeys) == 0 {
		m.selected = 0
		m.scrollOffset = 0
		return
	}

	m.selected = findSelectionIndex(m.filteredKeys, previousKey, previousLabel, previousIndex)
	if m.selected < 0 {
		m.selected = 0
	}

	if m.selected < m.scrollOffset {
		m.scrollOffset = m.selected
	}

	visibleCount := m.visibleItemsCount()
	if visibleCount <= 0 {
		m.scrollOffset = 0
		return
	}

	if m.selected >= m.scrollOffset+visibleCount {
		m.scrollOffset = m.selected - visibleCount + 1
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

type modalLayoutInfo struct {
	width          int
	height         int
	boxW           int
	innerW         int
	subLines       []string
	listLineOffset int // index inside rendered content lines where option start row sits
	start          int
	end            int
}

func (m *Model) layoutInfo() modalLayoutInfo {
	w := m.terminalWidth
	if w <= 0 {
		w = 100
	}
	h := m.terminalHeight
	if h <= 0 {
		h = 30
	}
	boxW := 78
	if w-6 < boxW {
		boxW = w - 6
	}
	if boxW < 42 {
		boxW = 42
	}
	innerW := boxW - 6
	if innerW < 20 {
		innerW = 20
	}

	maxSub := 4
	if h >= 28 {
		maxSub = 6
	}
	subLines := wrapPlainLines(m.subtitle, innerW, maxSub)

	// Header(1) + subLines + blank(1 when subLines) + Filter(1) + blank(1)
	listOffset := 1 + len(subLines) + 2
	if len(subLines) > 0 {
		listOffset++
	}

	visible := m.visibleItemsCount()
	if m.terminalHeight <= 0 {
		visible = 12
	}
	start := m.scrollOffset
	if start < 0 {
		start = 0
	}
	end := start + visible
	if end > len(m.filteredKeys) {
		end = len(m.filteredKeys)
	}

	return modalLayoutInfo{
		width:          w,
		height:         h,
		boxW:           boxW,
		innerW:         innerW,
		subLines:       subLines,
		listLineOffset: listOffset,
		start:          start,
		end:            end,
	}
}

func (m *Model) renderBoxContent(styles theme.Styles, layout modalLayoutInfo) (string, int) {
	titleText := strings.TrimSpace(m.title)
	if titleText == "" {
		titleText = "Select"
	}
	header := "KAIDY · " + titleText
	lines := []string{
		styles.PaneTitle.Render(truncateModalCells(header, layout.innerW)),
	}
	if len(layout.subLines) > 0 {
		for _, sl := range layout.subLines {
			lines = append(lines, styles.Muted.Render(sl))
		}
		lines = append(lines, "")
	}

	if VimKeysEnabled(nil) {
		if m.filterActive {
			lines = append(lines, styles.Accent.Render("/ "+truncateModalCells(m.filter+"▌", layout.innerW-2)))
		} else if m.filter != "" {
			lines = append(lines, styles.Muted.Render("Filter: ")+styles.Foreground.Render(truncateModalCells(m.filter, layout.innerW-8)))
		} else {
			lines = append(lines, styles.Muted.Render("Press / to filter"))
		}
	} else {
		if m.filter != "" {
			lines = append(lines, styles.Accent.Render("Filter: ")+styles.Foreground.Render(truncateModalCells(m.filter+"▌", layout.innerW-8)))
		} else {
			lines = append(lines, styles.Muted.Render("Type to filter options..."))
		}
	}
	lines = append(lines, "")

	rowsShown := 0
	if len(m.filteredKeys) == 0 {
		lines = append(lines, styles.Warning.Render("No matches found."))
		rowsShown = 1
	} else {
		for i := layout.start; i < layout.end; i++ {
			opt := m.filteredKeys[i]
			prefix := " "
			if i == m.selected {
				prefix = "▸"
			}
			newTag := ""
			if opt.HasNewEpisodes {
				newTag = "[NEW] "
			}
			labelText := truncateModalCells(fmt.Sprintf("%s %s%s", prefix, newTag, opt.Label), layout.innerW)
			switch {
			case i == m.selected:
				lines = append(lines, styles.TableSelected.Width(layout.innerW).Render(labelText))
			case opt.HasNewEpisodes:
				lines = append(lines, styles.BadgeNew.Width(layout.innerW).Render(labelText))
			default:
				lines = append(lines, styles.Foreground.Width(layout.innerW).Render(labelText))
			}
			rowsShown++
		}
	}

	footerParts := []string{}
	if len(m.filteredKeys) > rowsShown && rowsShown > 0 {
		footerParts = append(footerParts, fmt.Sprintf("%d–%d of %d", layout.start+1, layout.end, len(m.filteredKeys)))
	}
	if VimKeysEnabled(nil) {
		footerParts = append(footerParts, "↑/↓ or j/k: move", "/: filter", "Enter/Click: select", "Esc: back")
	} else {
		footerParts = append(footerParts, "↑/↓ or scroll: move", "Enter/Click: select", "Esc: back")
	}
	lines = append(lines, "", styles.Muted.Render(truncateModalCells(strings.Join(footerParts, "  •  "), layout.innerW)))

	box := styles.ModalBox.Width(layout.boxW).Render(strings.Join(lines, "\n"))
	return box, lipgloss.Height(box)
}

func (m *Model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if msg.Action != tea.MouseActionPress {
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.moveSelectionUp()
		return nil
	case tea.MouseButtonWheelDown:
		m.moveSelectionDown()
		return nil
	case tea.MouseButtonLeft:
		styles := m.activeStyles()
		layout := m.layoutInfo()
		_, boxH := m.renderBoxContent(styles, layout)
		topY := max(0, (layout.height-boxH)/2)
		frameTop := styles.ModalBox.GetBorderTopSize() + styles.ModalBox.GetPaddingTop()
		firstOptionY := topY + frameTop + layout.listLineOffset
		rel := msg.Y - firstOptionY
		if rel >= 0 && layout.start+rel < layout.end {
			m.selected = layout.start + rel
			return m.confirmSelection()
		}
	}
	return nil
}

// View renders Kaidy's centered, theme-matched modal selection prompt.
func (m Model) View() string {
	styles := (&m).activeStyles()
	layout := (&m).layoutInfo()
	box, _ := (&m).renderBoxContent(styles, layout)
	h := 0
	if m.altScreen {
		h = layout.height
	}
	return styles.PaintCanvas(lipgloss.Place(layout.width, layout.height, lipgloss.Center, lipgloss.Center, box), layout.width, h)
}

// visibleItemsCount calculates how many options fit inside the modal box.
func (m Model) visibleItemsCount() int {
	if m.terminalHeight <= 0 {
		return 1
	}
	count := m.terminalHeight - 14
	if count < 1 {
		return 1
	}
	if count > 14 {
		return 14
	}
	return count
}

func displayLabel(opt SelectionOption) string {
	if opt.HasNewEpisodes {
		return "[NEW]" + opt.Label
	}
	return opt.Label
}

// filterOptions filters and sorts options based on the search term
func (m *Model) filterOptions() {
	m.filteredKeys = nil
	for _, opt := range m.allOptions {
		// Small function to also consider new episode from list
		if strings.Contains(strings.ToLower(displayLabel(opt)), strings.ToLower(m.filter)) {
			m.filteredKeys = append(m.filteredKeys, opt)
		}
	}

	// Sort alphabetically unless this is a home menu or an ordered action list.
	isMenu := m.preserveOrder
	if !isMenu {
		for _, opt := range m.allOptions {
			if opt.Key == "ALL" || opt.Key == "CURRENT" {
				isMenu = true
				break
			}
		}
	}

	if !isMenu {
		sort.Slice(m.filteredKeys, func(i, j int) bool {
			return m.filteredKeys[i].Label < m.filteredKeys[j].Label
		})
	}

	// Pin Back / Add new / Quit only when the filter is empty or matches their labels.
	// Previously Quit/Back were always forced visible, so "/quit" still showed Back first
	// and Enter could select the wrong row.
	filterLower := strings.ToLower(strings.TrimSpace(m.filter))
	pinMatches := func(label string) bool {
		if filterLower == "" {
			return true
		}
		return strings.Contains(strings.ToLower(label), filterLower)
	}
	backMatchesFilter := filterLower != "" && strings.Contains("back", filterLower)

	// If filter targets "back", pin it above Add new anime
	if !m.isHomeMenu && backMatchesFilter {
		m.filteredKeys = append(m.filteredKeys, SelectionOption{Label: "Back", Key: "-2"})
	}

	// Add new anime when unfiltered or filter matches
	if m.addNewOption && pinMatches("Add new anime") {
		m.filteredKeys = append(m.filteredKeys, SelectionOption{Label: "Add new anime", Key: "add_new"})
	}

	// Back in its default position when unfiltered (or filter matches "back" handled above)
	if !m.isHomeMenu && !backMatchesFilter && pinMatches("Back") {
		m.filteredKeys = append(m.filteredKeys, SelectionOption{Label: "Back", Key: "-2"})
	}

	// Quit last — only when unfiltered or filter matches "quit"
	if pinMatches("Quit") {
		m.filteredKeys = append(m.filteredKeys, SelectionOption{Label: "Quit", Key: "-1"})
	}
}

func detectHomeMenu(options []SelectionOption) bool {
	for _, opt := range options {
		if opt.Key == "ALL" || opt.Key == "CURRENT" {
			return true
		}
	}
	return false
}

// SelectionMeansQuit reports whether the user chose Quit (by key or label).
func SelectionMeansQuit(opt SelectionOption) bool {
	if opt.Key == "-1" {
		return true
	}
	label := strings.TrimSpace(opt.Label)
	return strings.EqualFold(label, "Quit") || strings.EqualFold(label, "quit")
}

// SelectionMeansBack reports whether the user chose Back / dismiss (by key or label).
func SelectionMeansBack(opt SelectionOption) bool {
	if opt.Key == "-2" || strings.EqualFold(opt.Key, "back") {
		return true
	}
	label := strings.ToLower(strings.TrimSpace(opt.Label))
	return label == "back" || label == "back to menu" || label == "back to list"
}

// NormalizeSelectionKey forces Quit/Back labels onto the canonical keys used by callers.
func NormalizeSelectionKey(opt SelectionOption) SelectionOption {
	if SelectionMeansQuit(opt) {
		return SelectionOption{Key: "-1", Label: "Quit"}
	}
	if SelectionMeansBack(opt) {
		return SelectionOption{Key: "-2", Label: "Back"}
	}
	return opt
}

func findSelectionIndex(options []SelectionOption, previousKey string, previousLabel string, fallbackIndex int) int {
	if previousKey != "" {
		for idx, option := range options {
			if option.Key == previousKey {
				return idx
			}
		}
	}

	if previousLabel != "" {
		for idx, option := range options {
			if option.Label == previousLabel {
				return idx
			}
		}
	}

	if fallbackIndex >= 0 && fallbackIndex < len(options) {
		return fallbackIndex
	}

	if len(options) == 0 {
		return -1
	}

	return min(fallbackIndex, len(options)-1)
}

func sortHomeMenuOptions(options []SelectionOption) []SelectionOption {
	config := GetGlobalConfig()
	if config == nil || strings.TrimSpace(config.MenuOrder) == "" {
		return options
	}

	menuOrder := strings.Split(config.MenuOrder, ",")
	optMap := make(map[string]SelectionOption)
	for _, opt := range options {
		optMap[opt.Key] = opt
	}

	sorted := make([]SelectionOption, 0, len(options))
	for _, key := range menuOrder {
		if opt, exists := optMap[key]; exists {
			sorted = append(sorted, opt)
			delete(optMap, key)
		}
	}

	for _, opt := range options {
		if _, exists := optMap[opt.Key]; exists {
			sorted = append(sorted, opt)
			delete(optMap, opt.Key)
		}
	}

	return sorted
}

func previewOptionsToSortedSelection(options map[string]RofiSelectPreview) []SelectionOption {
	selectionOptions := make([]SelectionOption, 0, len(options))
	for id, opt := range options {
		selectionOptions = append(selectionOptions, SelectionOption{
			Label:          opt.Title,
			Key:            id,
			HasNewEpisodes: opt.HasNewEpisodes,
		})
	}

	sort.Slice(selectionOptions, func(i, j int) bool {
		return selectionOptions[i].Label < selectionOptions[j].Label
	})

	return selectionOptions
}

func DynamicSelectPreview(options map[string]RofiSelectPreview, addnewoption bool) (SelectionOption, error) {
	return DynamicSelectPreviewWithRefresh(options, addnewoption, nil)
}

func DynamicSelectPreviewWithRefresh(options map[string]RofiSelectPreview, addnewoption bool, refreshConfig *PreviewSelectionRefreshConfig) (SelectionOption, error) {
	parkIfExiting()
	go preDownloadImages(options, 14)

	// Removed boilerplate check

	currentOptions := options

	for {
		var rofiInput strings.Builder
		selectionOptions := previewOptionsToSortedSelection(currentOptions)

		// Covers download in parallel under one budget: the menu used to
		// wait for every image sequentially (15s timeout each) and silently
		// dropped any show whose image failed. Now a slow or missing cover
		// costs nothing — the row shows without art, never disappears.
		coverURLs := make([]string, 0, len(selectionOptions))
		for _, opt := range selectionOptions {
			coverURLs = append(coverURLs, currentOptions[opt.Key].CoverImage)
		}
		cachedCovers := cacheImagesWithin(coverURLs, previewImageBudget)

		newBadgeColor := rofiNewEpisodeColorForTheme()
		for _, opt := range selectionOptions {
			escapedLabel := escapeRofiPango(opt.Label)
			label := escapedLabel
			if opt.HasNewEpisodes {
				label = fmt.Sprintf("<span foreground=\"%s\">[NEW]</span> %s", newBadgeColor, escapedLabel)
			}
			if cachePath := cachedCovers[currentOptions[opt.Key].CoverImage]; cachePath != "" {
				rofiInput.WriteString(fmt.Sprintf("%s\x00icon\x1f%s\n", label, cachePath))
			} else {
				rofiInput.WriteString(label + "\n")
			}
		}

		if addnewoption {
			rofiInput.WriteString("Add new anime\x00icon\x1flist-add\n")
		}
		rofiInput.WriteString("Back\x00icon\x1fgo-previous\n")
		rofiInput.WriteString("Quit\x00icon\x1fapplication-exit\n")

		configPath := filepath.Join(GetStoragePath(), "selectanimepreview.rasi")
		// NOTE: Need `-markup-rows` to enable pango
		args := rofiBaseArgs(
			configPath,
			"-show-icons", "-markup-rows", "-p", "Select Anime", "-i", "-no-custom",
		)
		cmd := exec.Command("rofi", args...)
		cmd.Stdin = strings.NewReader(rofiInput.String())
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if refreshConfig == nil || refreshConfig.Updates == nil {
			if err := cmd.Run(); err != nil {
				Log(fmt.Sprintf("Rofi stderr: %s", stderr.String()))
				Log(fmt.Sprintf("Rofi stdout: %s", stdout.String()))
				return SelectionOption{Key: "-2", Label: "Back"}, nil
			}
			return parsePreviewSelection(stdout.String(), selectionOptions)
		}

		if err := cmd.Start(); err != nil {
			return SelectionOption{}, fmt.Errorf("failed to run Rofi preview menu: %w", err)
		}

		waitCh := make(chan error, 1)
		go func() {
			waitCh <- cmd.Wait()
		}()

		restartMenu := false

		for !restartMenu {
			select {
			case err := <-waitCh:
				if err != nil {
					Log(fmt.Sprintf("Rofi stderr: %s", stderr.String()))
					Log(fmt.Sprintf("Rofi stdout: %s", stdout.String()))
					return SelectionOption{Key: "-2", Label: "Back"}, nil
				}
				return parsePreviewSelection(stdout.String(), selectionOptions)
			case updatedList, ok := <-refreshConfig.Updates:
				if !ok {
					refreshConfig = nil
					continue
				}

				updatedOptions := refreshConfig.BuildOptions(updatedList)
				if reflect.DeepEqual(currentOptions, updatedOptions) {
					continue
				}

				currentOptions = updatedOptions
				restartMenu = true

				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
				<-waitCh
			}
		}
	}
}

func preDownloadImages(options map[string]RofiSelectPreview, count int) {
	i := 0
	for _, option := range options {
		if i >= count {
			break
		}
		downloadToCache(option.CoverImage)
		i++
	}
}

func parsePreviewSelection(rawSelection string, selectionOptions []SelectionOption) (SelectionOption, error) {
	selected := strings.TrimSpace(rawSelection)
	selected = strings.TrimSpace(pangoStrip.ReplaceAllString(selected, ""))
	selected = unescapeRofiPango(selected)
	selected = strings.TrimPrefix(selected, "[NEW] ")
	selected = strings.TrimSpace(selected)

	switch selected {
	case "":
		return SelectionOption{Key: "-2", Label: "Back"}, nil
	case "Add new anime":
		return SelectionOption{Label: "Add new anime", Key: "add_new"}, nil

	case "Back":
		return SelectionOption{Label: "Back", Key: "-2"}, nil
	case "Quit":
		return SelectionOption{Label: "Quit", Key: "-1"}, nil
	}

	for _, opt := range selectionOptions {
		if opt.Label == selected || strings.EqualFold(opt.Label, selected) {
			return opt, nil
		}
		if strings.EqualFold(strings.Join(strings.Fields(opt.Label), " "), strings.Join(strings.Fields(selected), " ")) {
			return opt, nil
		}
	}

	return SelectionOption{}, fmt.Errorf("selection not found in options")
}

func downloadToCache(imageURL string) (string, error) {
	if strings.TrimSpace(imageURL) == "" {
		return "", fmt.Errorf("image URL is empty")
	}

	cacheDir := os.ExpandEnv("${HOME}/.cache/kaidy/images")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create cache directory: %w", err)
	}
	sweepStaleImageParts(cacheDir)

	// Create a hash of the URL to use as filename
	filename := fmt.Sprintf("%x.jpg", md5.Sum([]byte(imageURL)))
	cachePath := filepath.Join(cacheDir, filename)

	// Check if file already exists in cache
	if info, err := os.Stat(cachePath); err == nil {
		if info.Size() > 0 {
			return cachePath, nil
		}
		_ = os.Remove(cachePath)
	}

	// Download the image
	resp, err := sharedHTTPClient.Get(imageURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download image: status %d", resp.StatusCode)
	}

	// Write to a unique temp file and rename: the background pre-download
	// and the menu can fetch the same cover concurrently, and a shared
	// os.Create on the final path interleaved their bytes.
	file, err := os.CreateTemp(cacheDir, filename+".*.part")
	if err != nil {
		return "", err
	}
	tmpPath := file.Name()

	_, err = io.Copy(file, io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		file.Close()
		os.Remove(tmpPath)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		os.Remove(tmpPath)
		return "", err
	}

	return cachePath, nil
}

var imagePartSweep sync.Once

// sweepStaleImageParts removes temp downloads abandoned by a previous
// process that exited mid-download (once per process).
func sweepStaleImageParts(cacheDir string) {
	imagePartSweep.Do(func() {
		parts, _ := filepath.Glob(filepath.Join(cacheDir, "*.part"))
		for _, p := range parts {
			if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > 10*time.Minute {
				_ = os.Remove(p)
			}
		}
	})
}

// previewImageBudget caps how long the picker waits for cover art before
// opening. Cached covers are instant; uncached ones keep downloading in
// the background and appear next time the menu opens.
var previewImageBudget = 2500 * time.Millisecond

const previewImageWorkers = 8

// cacheImagesWithin downloads covers with bounded parallelism and returns
// the url→path map of those ready within budget. Downloads still running
// at the deadline continue in the background to warm the cache.
func cacheImagesWithin(urls []string, budget time.Duration) map[string]string {
	result := make(map[string]string, len(urls))
	var mu sync.Mutex
	unique := make([]string, 0, len(urls))
	seen := make(map[string]bool, len(urls))
	for _, u := range urls {
		if strings.TrimSpace(u) == "" || seen[u] {
			continue
		}
		seen[u] = true
		unique = append(unique, u)
	}
	if len(unique) == 0 {
		return result
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	workers := previewImageWorkers
	if workers > len(unique) {
		workers = len(unique)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for u := range jobs {
				path, err := downloadToCache(u)
				if err != nil {
					Log(fmt.Sprintf("Error caching image: %v", err))
					continue
				}
				mu.Lock()
				result[u] = path
				mu.Unlock()
			}
		}()
	}
	go func() {
		for _, u := range unique {
			jobs <- u
		}
		close(jobs)
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(budget):
	}

	mu.Lock()
	defer mu.Unlock()
	snapshot := make(map[string]string, len(result))
	for k, v := range result {
		snapshot[k] = v
	}
	return snapshot
}

func showCachedImagePreview(imageURL string) error {
	cachePath, err := downloadToCache(imageURL)
	if err != nil {
		return err
	}

	// Display the image with ueberzugpp
	cmd := exec.Command("ueberzugpp", "layer", "--silent", "add", "preview", "--path", cachePath)
	err = cmd.Start()
	if err != nil {
		return fmt.Errorf("failed to start image preview: %w", err)
	}
	time.Sleep(2 * time.Second) // Allow image to load for a moment
	return nil
}

func RofiSelect(options []SelectionOption, isHomeMenu bool) (SelectionOption, error) {
	return RofiSelectWithRefresh(options, isHomeMenu, nil)
}

// RofiSelectWithMessage shows a Rofi dmenu with an optional -mesg banner (for
// release notes, error diagnosis, etc.) so callers do not need notify-send spam.
func RofiSelectWithMessage(options []SelectionOption, isHomeMenu bool, prompt, message string) (SelectionOption, error) {
	return rofiSelectInternal(options, isHomeMenu, nil, prompt, message)
}

func RofiSelectWithRefresh(options []SelectionOption, isHomeMenu bool, refreshConfig *SelectionRefreshConfig) (SelectionOption, error) {
	prompt := "Select"
	if isHomeMenu {
		prompt = "Kaidy"
	}
	return rofiSelectInternal(options, isHomeMenu, refreshConfig, prompt, "")
}

func rofiSelectInternal(options []SelectionOption, isHomeMenu bool, refreshConfig *SelectionRefreshConfig, prompt, message string) (SelectionOption, error) {
	currentOptions := options
	if strings.TrimSpace(prompt) == "" {
		if isHomeMenu {
			prompt = "Kaidy"
		} else {
			prompt = "Select"
		}
	}

	for {
		optionsString := buildRofiOptionsString(currentOptions, isHomeMenu)
		configPath := filepath.Join(GetStoragePath(), "selectanime.rasi")
		args := rofiBaseArgs(configPath, "-i", "-markup", "-markup-rows", "-p", prompt)
		if msg := strings.TrimSpace(message); msg != "" {
			args = append(args, "-mesg", escapeRofiPango(msg))
		}
		cmd := exec.Command("rofi", args...)
		cmd.Stdin = strings.NewReader(optionsString)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if refreshConfig == nil || refreshConfig.Updates == nil {
			err := cmd.Run()
			return parseRofiSelection(err, stdout.String(), currentOptions, isHomeMenu)
		}

		if err := cmd.Start(); err != nil {
			return SelectionOption{}, fmt.Errorf("failed to run Rofi: %w", err)
		}

		waitCh := make(chan error, 1)
		go func() {
			waitCh <- cmd.Wait()
		}()

		restartMenu := false

		for !restartMenu {
			select {
			case err := <-waitCh:
				if err != nil {
					Log(fmt.Sprintf("Rofi stderr: %s", stderr.String()))
				}
				return parseRofiSelection(err, stdout.String(), currentOptions, isHomeMenu)
			case updatedList, ok := <-refreshConfig.Updates:
				if !ok {
					refreshConfig = nil
					continue
				}

				updatedOptions := refreshConfig.BuildOptions(updatedList)
				if reflect.DeepEqual(currentOptions, updatedOptions) {
					continue
				}

				currentOptions = updatedOptions
				restartMenu = true

				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
				<-waitCh
			}
		}
	}
}

func DynamicSelectFromSlice(options []SelectionOption) (SelectionOption, error) {
	return dynamicSelectInternal(options, nil, false)
}

// DynamicSelect displays a simple selection prompt without extra features
func DynamicSelect(options []SelectionOption) (SelectionOption, error) {
	parkIfExiting()
	return dynamicSelectInternal(options, nil, false)
}

// DynamicSelectPreserveOrder is like DynamicSelect but keeps the caller's option order
// (no alphabetical sort). Use for action menus where the first item is the primary action.
func DynamicSelectPreserveOrder(options []SelectionOption) (SelectionOption, error) {
	return dynamicSelectInternal(options, nil, true)
}

var promptSelect = DynamicSelect

// promptSelectOrdered is used for action menus where option order matters.
// Tests may replace this the same way as promptSelect.
var promptSelectOrdered = DynamicSelectPreserveOrder

var (
	interactivePromptGuardMu sync.RWMutex
	interactivePromptGuard   func(run func())
)

// SetInteractivePromptGuard registers an optional wrapper (e.g. Bubble Tea ReleaseTerminal/RestoreTerminal)
// around blocking interactive prompts invoked while another TUI program owns the terminal.
func SetInteractivePromptGuard(fn func(run func())) {
	interactivePromptGuardMu.Lock()
	interactivePromptGuard = fn
	interactivePromptGuardMu.Unlock()
}

func runWithInteractivePromptGuard(fn func()) {
	interactivePromptGuardMu.RLock()
	guard := interactivePromptGuard
	interactivePromptGuardMu.RUnlock()
	if guard != nil {
		guard(fn)
		return
	}
	fn()
}

func DynamicSelectWithRefresh(options []SelectionOption, refreshConfig *SelectionRefreshConfig) (SelectionOption, error) {
	return dynamicSelectInternal(options, refreshConfig, false)
}

func dynamicSelectInternal(options []SelectionOption, refreshConfig *SelectionRefreshConfig, preserveOrder bool) (SelectionOption, error) {
	isHomeMenu := detectHomeMenu(options)

	if isHomeMenu {
		options = sortHomeMenuOptions(options)
	}

	if config := GetGlobalConfig(); config != nil && config.RofiSelection {
		return RofiSelectWithRefresh(options, isHomeMenu, refreshConfig)
	}

	// Separate out the "add_new" sentinel so it is never sorted alphabetically.
	// The addNewOption flag causes filterOptions() to append it after the sort.
	hasAddNew := false
	cleanOptions := make([]SelectionOption, 0, len(options))
	for _, opt := range options {
		if opt.Key == "add_new" {
			hasAddNew = true
		} else {
			cleanOptions = append(cleanOptions, opt)
		}
	}

	title, subtitle := consumeNextPromptHeader()
	model := &Model{
		allOptions:     cleanOptions,
		isHomeMenu:     isHomeMenu,
		addNewOption:   hasAddNew,
		preserveOrder:  preserveOrder,
		title:          title,
		subtitle:       subtitle,
		styles:         loadActiveThemeStyles(),
		stylesLoaded:   true,
		terminalWidth:  100,
		terminalHeight: 30,
	}
	model.filterOptions()

	isTTY := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
	model.altScreen = isTTY
	var p *tea.Program
	if isTTY {
		p = tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	} else {
		p = tea.NewProgram(model)
	}
	stopRefresh := make(chan struct{})

	if refreshConfig != nil && refreshConfig.Updates != nil {
		go func(lastOptions []SelectionOption) {
			currentOptions := lastOptions
			for {
				select {
				case <-stopRefresh:
					return
				case updatedList, ok := <-refreshConfig.Updates:
					if !ok {
						return
					}

					updatedOptions := refreshConfig.BuildOptions(updatedList)
					if reflect.DeepEqual(currentOptions, updatedOptions) {
						continue
					}

					currentOptions = updatedOptions
					p.Send(optionsRefreshedMsg{options: updatedOptions})
				}
			}
		}(append([]SelectionOption(nil), options...))
	}

	var (
		finalModel tea.Model
		err        error
	)
	runWithInteractivePromptGuard(func() {
		finalModel, err = p.Run()
	})
	close(stopRefresh)

	// Bubbletea may leave the terminal in raw mode; always reset cursor state.
	fmt.Print("\033[?25h")
	fmt.Print("\033[?7h")
	if err != nil {
		RestoreScreen()
		return SelectionOption{}, err
	}

	finalSelectionModel, ok := finalModel.(*Model)
	if !ok {
		return SelectionOption{}, fmt.Errorf("unexpected model type")
	}

	if finalSelectionModel.selected >= 0 && finalSelectionModel.selected < len(finalSelectionModel.filteredKeys) {
		return NormalizeSelectionKey(finalSelectionModel.filteredKeys[finalSelectionModel.selected]), nil
	}
	// Empty list / out of range — treat as cancel (Back for submenus, Quit on home).
	if finalSelectionModel.isHomeMenu {
		return SelectionOption{Key: "-1", Label: "Quit"}, nil
	}
	return SelectionOption{Key: "-2", Label: "Back"}, nil
}

func buildRofiOptionsString(options []SelectionOption, isHomeMenu bool) string {
	optionsList := make([]string, 0, len(options)+2)
	newBadgeColor := rofiNewEpisodeColorForTheme()
	for _, opt := range options {
		escapedLabel := escapeRofiPango(opt.Label)
		if opt.HasNewEpisodes {
			optionsList = append(optionsList, fmt.Sprintf("<span foreground=\"%s\">[NEW]</span> %s", newBadgeColor, escapedLabel))
		} else {
			optionsList = append(optionsList, escapedLabel)
		}
	}

	if !isHomeMenu {
		optionsList = append(optionsList, "Back")
	}
	optionsList = append(optionsList, "Quit")

	return strings.Join(optionsList, "\n")
}

func parseRofiSelection(err error, rawSelection string, options []SelectionOption, isHomeMenu bool) (SelectionOption, error) {
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok && exitError.ExitCode() == 1 {
			if isHomeMenu {
				return SelectionOption{Key: "-1", Label: "Quit"}, nil
			}
			return SelectionOption{Key: "-2", Label: "Back"}, nil
		}
		return SelectionOption{}, fmt.Errorf("failed to run Rofi: %v", err)
	}

	selected := strings.TrimSpace(rawSelection)
	// strip accidental pango noise if a theme echoes it.
	selected = strings.TrimSpace(pangoStrip.ReplaceAllString(
		ansiStrip.ReplaceAllString(selected, ""), "",
	))
	selected = unescapeRofiPango(selected)
	selected = strings.TrimPrefix(selected, "[NEW] ")
	selected = strings.TrimSpace(selected)
	switch {
	case selected == "":
		if isHomeMenu {
			return SelectionOption{Key: "-1", Label: "Quit"}, nil
		}
		return SelectionOption{Key: "-2", Label: "Back"}, nil
	case strings.EqualFold(selected, "Back"), strings.EqualFold(selected, "Back to menu"), strings.EqualFold(selected, "Back to list"):
		return SelectionOption{Label: "Back", Key: "-2"}, nil
	case strings.EqualFold(selected, "Quit"):
		return SelectionOption{Label: "Quit", Key: "-1"}, nil
	}

	for _, opt := range options {
		if opt.Label == selected || strings.EqualFold(opt.Label, selected) {
			return NormalizeSelectionKey(opt), nil
		}
		// Match when emoji/spacing differs slightly (e.g. double-space after emoji).
		if strings.EqualFold(strings.Join(strings.Fields(opt.Label), " "), strings.Join(strings.Fields(selected), " ")) {
			return NormalizeSelectionKey(opt), nil
		}
	}

	return SelectionOption{}, fmt.Errorf("selected option not found in original list")
}
