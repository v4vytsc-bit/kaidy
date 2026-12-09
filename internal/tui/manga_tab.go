package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

const (
	mangaFocusSearch   = 0
	mangaFocusList     = 1
	mangaFocusChapters = 2
)

type mangaListLoadedMsg struct {
	items      []MangaItem
	fromSearch bool
	query      string
	err        error
}

type mangaChaptersLoadedMsg struct {
	mangaKey   string
	mangaDexID string
	chapters   []MangaChapter
	err        error
}

type mangaChapterOpenedMsg struct {
	title   string
	chapter string
	dir     string
	synced  bool
	err     error
}

type mangaProgressMsg struct {
	title    string
	progress int
	err      error
}

func (m *Model) loadMangaListCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		items, err := m.backend.LoadMangaList(ctx)
		return mangaListLoadedMsg{items: items, fromSearch: false, err: err}
	}
}

func (m *Model) searchMangaCmd(query string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		items, err := m.backend.SearchManga(ctx, query)
		return mangaListLoadedMsg{items: items, fromSearch: true, query: query, err: err}
	}
}

func (m *Model) loadMangaChaptersCmd(item MangaItem) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		chapters, mdID, err := m.backend.FetchMangaChapters(ctx, item)
		return mangaChaptersLoadedMsg{
			mangaKey:   item.ID,
			mangaDexID: mdID,
			chapters:   chapters,
			err:        err,
		}
	}
}

func (m *Model) openMangaChapterCmd(item MangaItem, ch MangaChapter) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		dir, err := m.backend.ReadMangaChapter(ctx, item, ch)
		return mangaChapterOpenedMsg{
			title:   item.Title,
			chapter: ch.Number,
			dir:     dir,
			synced:  item.AnilistID > 0,
			err:     err,
		}
	}
}

func (m *Model) syncMangaSelection() tea.Cmd {
	if len(m.mangaList) == 0 || m.mangaCursor < 0 || m.mangaCursor >= len(m.mangaList) {
		m.mangaInfo.SetAnime(nil)
		return nil
	}
	it := m.mangaList[m.mangaCursor]
	src := it.Source
	if src == "" {
		src = "MangaDex"
	}
	adapted := AnimeItem{
		ID:             it.ID,
		AnilistID:      it.AnilistID,
		Title:          it.Title,
		RomajiTitle:    it.AltTitle,
		CoverURL:       it.CoverURL,
		Format:         "MANGA",
		Status:         it.Status,
		Rating:         it.ContentRating,
		CommunityScore: it.Score,
		TotalEpisodes:  it.TotalChapters,
		Progress:       it.Progress,
		Genres:         it.Genres,
		Description:    it.Description,
		Year:           it.Year,
		MetaSource:     src,
		DetailsLoaded:  true,
	}
	m.mangaInfo.SetAnime(&adapted)
	return m.fetchCoverCmd(it.CoverURL, &m.mangaInfo)
}

func (m Model) handleMangaTypingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.mangaSearch.Blur()
		if len(m.mangaList) > 0 {
			m.mangaFocus = mangaFocusList
		}
		return m, nil
	case "enter":
		q := strings.TrimSpace(m.mangaSearch.Value())
		if q == "" {
			m.setStatus("Type a manga title to search MangaDex", false)
			return m, nil
		}
		m.loading = true
		m.loadMsg = fmt.Sprintf("Searching MangaDex for %q...", q)
		m.mangaShowingList = false
		return m, tea.Batch(m.spinner.Tick, m.searchMangaCmd(q))
	}
	var cmd tea.Cmd
	m.mangaSearch, cmd = m.mangaSearch.Update(msg)
	return m, cmd
}

func (m Model) handleMangaKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "/", "1":
		m.mangaFocus = mangaFocusSearch
		m.mangaSearch.Focus()
		return m, textinput.Blink
	case "2":
		m.mangaFocus = mangaFocusList
		return m, nil
	case "3":
		m.mangaFocus = mangaFocusChapters
		return m, nil
	case "t":
		m.mangaShowingList = !m.mangaShowingList
		if m.mangaShowingList {
			m.loading = true
			m.loadMsg = "Loading AniList Manga List..."
			m.mangaFocus = mangaFocusList
			return m, tea.Batch(m.spinner.Tick, m.loadMangaListCmd())
		}
		m.mangaFocus = mangaFocusSearch
		m.mangaSearch.Focus()
		m.setStatus("Switched to "+mangaProviderDisplayName(m.settings.MangaProvider)+" Search (type title & press Enter)", false)
		return m, textinput.Blink
	case "p":
		m.settings.MangaProvider = nextSettingsMangaProvider(m.settings.MangaProvider)
		if err := m.backend.SaveSettings(m.settings); err != nil {
			m.setStatus("Failed to save manga source: "+err.Error(), true)
		} else {
			m.setStatus("Manga source: "+mangaProviderDisplayName(m.settings.MangaProvider), false)
		}
		return m, nil
	}

	switch m.mangaFocus {
	case mangaFocusSearch:
		if key == "enter" || key == "i" {
			m.mangaSearch.Focus()
			return m, textinput.Blink
		}
		if (key == "down" || key == "j") && len(m.mangaList) > 0 {
			m.mangaFocus = mangaFocusList
		}
	case mangaFocusList:
		switch key {
		case "up", "k":
			if m.mangaCursor > 0 {
				m.mangaCursor--
				return m, m.syncMangaSelection()
			}
		case "down", "j":
			if m.mangaCursor+1 < len(m.mangaList) {
				m.mangaCursor++
				return m, m.syncMangaSelection()
			}
		case "enter", "right", "l":
			if m.mangaCursor >= 0 && m.mangaCursor < len(m.mangaList) {
				sel := m.mangaList[m.mangaCursor]
				m.loading = true
				m.loadMsg = fmt.Sprintf("Loading chapters for %s...", sel.Title)
				m.mangaChapters = nil
				m.chapterCursor = 0
				m.mangaFocus = mangaFocusChapters
				return m, tea.Batch(m.spinner.Tick, m.loadMangaChaptersCmd(sel))
			}
		case "+":
			if m.backend.PrivateMode() {
				m.setStatus("Private session (-nh): progress is not synced to AniList", false)
				return m, nil
			}
			if m.mangaCursor >= 0 && m.mangaCursor < len(m.mangaList) {
				sel := &m.mangaList[m.mangaCursor]
				if sel.AnilistID <= 0 {
					m.setStatus("Search results must be on your AniList list to increment progress", false)
					return m, nil
				}
				nextProg := sel.Progress + 1
				sel.Progress = nextProg
				cmd := m.syncMangaSelection()
				itemCopy := *sel
				progCmd := func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
					defer cancel()
					err := m.backend.UpdateMangaProgress(ctx, itemCopy, nextProg)
					return mangaProgressMsg{title: itemCopy.Title, progress: nextProg, err: err}
				}
				return m, tea.Batch(cmd, progCmd)
			}
		}
	case mangaFocusChapters:
		switch key {
		case "up", "k":
			if m.chapterCursor > 0 {
				m.chapterCursor--
			}
		case "down", "j":
			if m.chapterCursor+1 < len(m.mangaChapters) {
				m.chapterCursor++
			}
		case "left", "h", "esc":
			m.mangaFocus = mangaFocusList
		case "enter":
			if m.mangaCursor < len(m.mangaList) && m.chapterCursor < len(m.mangaChapters) {
				sel := m.mangaList[m.mangaCursor]
				ch := m.mangaChapters[m.chapterCursor]
				m.loading = true
				m.loadMsg = fmt.Sprintf("Downloading %s Ch. %s...", sel.Title, ch.Number)
				return m, tea.Batch(m.spinner.Tick, m.openMangaChapterCmd(sel, ch))
			}
		}
	}
	return m, nil
}

func (m Model) handleMangaMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Search bar sits at Y = 2..4
	if msg.Y >= 2 && msg.Y <= 4 {
		m.mangaFocus = mangaFocusSearch
		m.mangaSearch.Focus()
		return m, textinput.Blink
	}

	leftW := m.width / 2
	if m.width < 95 {
		leftW = m.width
	}
	bodyH := maxInt(10, m.height-5)
	mainH := maxInt(8, bodyH-3)
	topListH := mainH / 2

	// Manga list pane sits above chapters on left side (rows start around Y == 7).
	if msg.X < leftW && msg.Y < 5+topListH {
		m.mangaFocus = mangaFocusList
		m.mangaSearch.Blur()
		rowsVisible := maxInt(2, topListH-4)
		start := scrollWindow(m.mangaCursor, rowsVisible, len(m.mangaList))
		rowOffset := msg.Y - 7
		if rowOffset >= 0 && rowOffset < rowsVisible {
			idx := start + rowOffset
			if idx >= 0 && idx < len(m.mangaList) {
				if idx == m.mangaCursor {
					sel := m.mangaList[idx]
					m.loading = true
					m.loadMsg = fmt.Sprintf("Loading chapters for %s...", sel.Title)
					m.mangaFocus = mangaFocusChapters
					return m, tea.Batch(m.spinner.Tick, m.loadMangaChaptersCmd(sel))
				}
				m.mangaCursor = idx
				return m, m.syncMangaSelection()
			}
		}
		return m, nil
	}

	// Chapter list pane sits below manga list on left side.
	if msg.X < leftW {
		m.mangaFocus = mangaFocusChapters
		m.mangaSearch.Blur()
		chapH := maxInt(4, mainH-topListH)
		rowsVisible := maxInt(2, chapH-4)
		start := scrollWindow(m.chapterCursor, rowsVisible, len(m.mangaChapters))
		rowOffset := msg.Y - (5 + topListH + 2)
		if rowOffset >= 0 && rowOffset < rowsVisible {
			idx := start + rowOffset
			if idx >= 0 && idx < len(m.mangaChapters) {
				if idx == m.chapterCursor && m.mangaCursor < len(m.mangaList) {
					sel := m.mangaList[m.mangaCursor]
					ch := m.mangaChapters[idx]
					m.loading = true
					m.loadMsg = fmt.Sprintf("Downloading %s Ch. %s...", sel.Title, ch.Number)
					return m, tea.Batch(m.spinner.Tick, m.openMangaChapterCmd(sel, ch))
				}
				m.chapterCursor = idx
			}
		}
		return m, nil
	}
	return m, nil
}

func normalizeSettingsMangaProvider(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "mangadex", "md":
		return "mangadex"
	case "weebcentral", "weeb-central", "wc":
		return "weebcentral"
	case "mangadot", "mangadot.net", "mangadot.to", "mdot":
		return "mangadot"
	case "comix", "comix.li", "comix.st", "comix.ws", "comix.to", "cx":
		return "comix"
	default:
		return "stacked"
	}
}

func nextSettingsMangaProvider(cur string) string {
	order := []string{"stacked", "mangadex", "weebcentral", "mangadot", "comix"}
	norm := normalizeSettingsMangaProvider(cur)
	for i, v := range order {
		if v == norm {
			return order[(i+1)%len(order)]
		}
	}
	return "stacked"
}

func mangaProviderDisplayName(prov string) string {
	switch normalizeSettingsMangaProvider(prov) {
	case "mangadex":
		return "MangaDex (en)"
	case "weebcentral":
		return "WeebCentral"
	case "mangadot":
		return "MangaDot"
	case "comix":
		return "Comix"
	default:
		return "Auto: MD→WC→MDot→Comix"
	}
}

func (m Model) renderMangaTab() string {
	bodyH := maxInt(10, m.height-5)

	provLabel := mangaProviderDisplayName(m.settings.MangaProvider)
	sourceBadge := m.styles.BadgeSub.Render(fmt.Sprintf("[AniList · %s]", provLabel))
	if !m.mangaShowingList {
		sourceBadge = m.styles.BadgeDub.Render(fmt.Sprintf("[%s]", provLabel))
	}
	searchBorder := m.styles.PaneInactive
	if m.mangaFocus == mangaFocusSearch {
		searchBorder = m.styles.PaneActive
	}
	searchRow := lipgloss.JoinHorizontal(lipgloss.Center, m.styles.PaneTitle.Render("1 "), m.mangaSearch.View(), " ", sourceBadge)
	searchPane := searchBorder.Width(m.width - 2).Render(searchRow)

	mainH := maxInt(8, bodyH-3)
	leftW := m.width / 2
	if m.width < 95 {
		leftW = m.width
	}
	rightW := m.width - leftW

	topH := mainH / 2
	if topH < 6 {
		topH = 6
	}
	chapH := maxInt(4, mainH-topH)

	// Top-left: Manga List / Search Results
	listTitleW := maxInt(16, leftW-24)
	listHeader := m.styles.TableHeader.Width(leftW - 4).Render(
		fmt.Sprintf("%-3s %-*s %7s %6s", "#", listTitleW, "2 Manga Title", "Ch", "Rating"),
	)
	listRowsVisible := maxInt(2, topH-4)
	lStart := scrollWindow(m.mangaCursor, listRowsVisible, len(m.mangaList))
	lEnd := minInt(len(m.mangaList), lStart+listRowsVisible)

	listLines := []string{listHeader}
	if len(m.mangaList) == 0 {
		listLines = append(listLines, m.styles.Muted.Render("  Press / to search MangaDex, or t to load your AniList Manga List"))
	} else {
		for i := lStart; i < lEnd; i++ {
			it := m.mangaList[i]
			chTotal := "?"
			if it.TotalChapters > 0 {
				chTotal = fmt.Sprintf("%d", it.TotalChapters)
			}
			chStr := chTotal
			if it.Progress > 0 {
				chStr = fmt.Sprintf("%d/%s", it.Progress, chTotal)
			}
			rat := it.ContentRating
			if rat == "" {
				rat = "-"
			}
			row := fmt.Sprintf("%-3d %-*s %7s %6s", i+1, listTitleW, truncateRunes(it.Title, listTitleW), chStr, truncateRunes(rat, 6))
			if i == m.mangaCursor {
				listLines = append(listLines, m.styles.TableSelected.Width(leftW-4).Render(row))
			} else {
				listLines = append(listLines, m.styles.Foreground.Render(row))
			}
		}
	}
	listBorder := m.styles.PaneInactive
	if m.mangaFocus == mangaFocusList {
		listBorder = m.styles.PaneActive
	}
	listPane := listBorder.Width(leftW - 2).Height(topH - 2).Render(strings.Join(listLines, "\n"))

	// Bottom-left: Chapters (MangaDex / WeebCentral / MangaDot / Comix)
	chapSrc := "MangaDex/Fallback"
	if len(m.mangaChapters) > 0 && strings.TrimSpace(m.mangaChapters[0].Source) != "" {
		chapSrc = mangaProviderDisplayName(m.mangaChapters[0].Source)
	}
	chapHeader := m.styles.BadgeSub.Render(fmt.Sprintf("3 Chapters (%s) (%d)", chapSrc, len(m.mangaChapters)))
	chapRowsVisible := maxInt(2, chapH-4)
	cStart := scrollWindow(m.chapterCursor, chapRowsVisible, len(m.mangaChapters))
	cEnd := minInt(len(m.mangaChapters), cStart+chapRowsVisible)
	chapLines := []string{chapHeader}
	if len(m.mangaChapters) == 0 {
		chapLines = append(chapLines, m.styles.Muted.Render("  Select a manga and press Enter to load chapters"))
	} else {
		for i := cStart; i < cEnd; i++ {
			lbl := truncateRunes(m.mangaChapters[i].DisplayLabel(), leftW-6)
			if i == m.chapterCursor && m.mangaFocus == mangaFocusChapters {
				chapLines = append(chapLines, m.styles.TableSelected.Width(leftW-4).Render(lbl))
			} else if i == m.chapterCursor {
				chapLines = append(chapLines, m.styles.Accent.Render("▸ "+lbl))
			} else {
				chapLines = append(chapLines, m.styles.Foreground.Render("  "+lbl))
			}
		}
	}
	chapBorder := m.styles.PaneInactive
	if m.mangaFocus == mangaFocusChapters {
		chapBorder = m.styles.PaneActive
	}
	chapPane := chapBorder.Width(leftW - 2).Height(chapH - 2).Render(strings.Join(chapLines, "\n"))
	leftCol := lipgloss.JoinVertical(lipgloss.Left, listPane, chapPane)

	if m.width < 95 {
		return lipgloss.JoinVertical(lipgloss.Left, searchPane, leftCol)
	}
	m.mangaInfo.SetSize(rightW, mainH)
	rightPane := m.mangaInfo.View(cover.Protocol(m.proto))
	return lipgloss.JoinVertical(lipgloss.Left, searchPane, lipgloss.JoinHorizontal(lipgloss.Top, leftCol, rightPane))
}
