package mui

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

func (m Model) View() string {
	// Emit wildcard + explicit per-ID Kitty clear sequences on every Kitty frame
	// so Konsole, Kitty, Ghostty, and WezTerm never leave ghosted covers behind.
	clearPrefix := ""
	if m.proto == cover.ProtocolKitty {
		clearPrefix = clearAllMUIGraphics()
	}

	if m.editModal != nil {
		return clearPrefix + m.renderEditModal()
	}
	if m.showActionMenu {
		return clearPrefix + m.renderActionMenuModal()
	}
	if m.showHelp {
		return clearPrefix + m.renderHelpModal()
	}
	if m.showRelated {
		return clearPrefix + m.renderRelatedModal()
	}

	header := m.renderTopBar()
	var body string
	switch m.page {
	case PageHome:
		body = m.renderHomePage()
	case PageWatch:
		body = m.renderWatchPage()
	case PageLibrary:
		body = m.renderLibraryPage()
	case PageDownloads:
		body = m.renderDownloadsPage()
	case PageSettings:
		body = m.renderSettingsPage()
	}
	footer := m.renderFooter()

	bodyLines := strings.Split(body, "\n")
	headerH := lipgloss.Height(header)
	footerH := lipgloss.Height(footer)
	targetBodyH := m.height - headerH - footerH
	if targetBodyH < 5 {
		targetBodyH = 5
	}
	if len(bodyLines) > targetBodyH {
		bodyLines = bodyLines[:targetBodyH]
	} else {
		for len(bodyLines) < targetBodyH {
			bodyLines = append(bodyLines, "")
		}
	}

	return clearPrefix + strings.Join([]string{
		header,
		strings.Join(bodyLines, "\n"),
		footer,
	}, "\n")
}

func (m Model) isRestrictedCoverHidden(item tui.AnimeItem) bool {
	if !m.settings.HideRestrictedCovers || m.watchRevealNSFW {
		return false
	}
	r := strings.ToUpper(item.Rating)
	return item.IsAdult || strings.Contains(r, "R-17") || strings.Contains(r, "18")
}

func (m Model) renderCoverCell(item tui.AnimeItem, fallbackLabel string, coverW, coverH int) string {
	return m.renderCoverCellSlot(item, fallbackLabel, coverW, coverH, cover.DefaultKittyImageID, true)
}

func (m Model) renderCoverCellSlot(item tui.AnimeItem, fallbackLabel string, coverW, coverH int, slotID uint32, borderedFallback bool) string {
	if m.isRestrictedCoverHidden(item) {
		if !borderedFallback {
			return lipgloss.NewStyle().
				Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).
				Foreground(lipgloss.Color(m.styles.Palette.Warning)).
				Width(coverW).
				Height(coverH).
				Align(lipgloss.Center, lipgloss.Center).
				Render("18+")
		}
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(m.styles.Palette.Warning)).
			Width(coverW - 2).
			Height(coverH - 2).
			Align(lipgloss.Center, lipgloss.Center).
			Render(m.styles.Warning.Render("18+ COVER\nHIDDEN\n(v: reveal)"))
	}
	key := coverCacheKey(item.CoverURL, coverW, coverH, slotID)
	if rc, ok := m.covers[key]; ok && strings.TrimSpace(rc.Output) != "" && rc.Protocol != cover.ProtocolASCII {
		if rc.Protocol == cover.ProtocolKitty || rc.Protocol == cover.ProtocolSixel {
			return rc.Output + lipgloss.NewStyle().Width(coverW).Height(coverH).Render("")
		}
		return lipgloss.NewStyle().Width(coverW).Height(coverH).MaxHeight(coverH).Render(rc.Output)
	}
	if !borderedFallback {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).
			Foreground(lipgloss.Color(m.styles.Palette.Muted)).
			Width(coverW).
			Height(coverH).
			Align(lipgloss.Center, lipgloss.Center).
			Render(fallbackLabel)
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderInactive)).
		Width(coverW - 2).
		Height(coverH - 2).
		Align(lipgloss.Center, lipgloss.Center).
		Render(m.styles.AsciiArt.Render(fallbackLabel))
}

func (m Model) renderTopBar() string {
	logo := m.styles.TabActive.Render(" ▶ KAIDY ") + m.styles.PillInactive.Render("MUI")

	navItems := []struct {
		label string
		page  Page
	}{
		{"Home", PageHome},
		{"Library", PageLibrary},
		{"Downloads", PageDownloads},
		{"Settings", PageSettings},
	}
	var navParts []string
	for _, ni := range navItems {
		active := m.page == ni.page || (m.page == PageWatch && ni.page == PageHome)
		if active {
			navParts = append(navParts, m.styles.PillActive.Render(ni.label))
		} else {
			navParts = append(navParts, m.styles.TabInactive.Render(ni.label))
		}
	}
	nav := strings.Join(navParts, " ")

	srcTag := "[AL]"
	if m.searchMode == "providers" {
		srcTag = "[SRC]"
	}
	searchW := maxInt(16, m.width-lipgloss.Width(logo)-lipgloss.Width(nav)-36)
	if searchW > 38 {
		searchW = 38
	}
	m.searchInput.Width = maxInt(10, searchW-9)
	searchBorder := m.styles.Palette.BorderInactive
	if m.searchFocused {
		searchBorder = m.styles.Palette.BorderActive
	}
	searchContent := m.searchInput.View()
	if !m.searchFocused && strings.TrimSpace(m.searchInput.Value()) == "" {
		plainHint := truncateRunes("/ Search anime...", maxInt(8, searchW-len(srcTag)-6))
		searchContent = m.styles.Muted.Render(plainHint+" ") + m.styles.Accent.Render(srcTag)
	}
	searchBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(searchBorder)).
		Padding(0, 1).
		Width(searchW).
		MaxHeight(3).
		Render(searchContent)

	rightChips := []string{
		m.styles.PillInactive.Render("◆ " + m.settings.Theme),
	}
	if m.backend.PrivateMode() {
		rightChips = append(rightChips, lipgloss.NewStyle().
			Foreground(lipgloss.Color(m.styles.Palette.Warning)).
			Bold(true).
			Render("[PRIVATE]"))
	} else if m.updateAvailable != "" {
		rightChips = append(rightChips, m.styles.BadgeNew.Render("v"+m.updateAvailable))
	} else {
		rightChips = append(rightChips, m.styles.Muted.Render("v"+m.backend.Version()))
	}
	right := strings.Join(rightChips, " ")

	leftSide := lipgloss.JoinHorizontal(lipgloss.Center, logo, "  ", nav)
	gapW := m.width - lipgloss.Width(leftSide) - lipgloss.Width(searchBox) - lipgloss.Width(right) - 2
	if gapW < 1 {
		gap2 := maxInt(1, m.width-lipgloss.Width(leftSide)-lipgloss.Width(right)-2)
		row := lipgloss.JoinHorizontal(lipgloss.Center, leftSide, strings.Repeat(" ", gap2), right)
		return lipgloss.NewStyle().
			Width(m.width).
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(m.styles.Palette.BorderInactive)).
			Render(row)
	}
	leftGap := gapW / 2
	rightGap := gapW - leftGap
	row := lipgloss.JoinHorizontal(
		lipgloss.Center,
		leftSide,
		strings.Repeat(" ", maxInt(1, leftGap)),
		searchBox,
		strings.Repeat(" ", maxInt(1, rightGap)),
		right,
	)
	return lipgloss.NewStyle().Width(m.width).Padding(0, 1).Render(row)
}

func (m Model) renderHomePage() string {
	hero := m.renderSpotlightHero()

	mainW := m.homeMainWidth()
	sideW := m.homeSidebarWidth()

	leftCol := m.renderHomeGrid(mainW)
	if sideW <= 0 {
		return lipgloss.JoinVertical(lipgloss.Left, hero, leftCol)
	}
	usedLeft := lipgloss.Width(leftCol)
	rightExactW := maxInt(30, (m.width-1)-usedLeft-1)
	rightCol := m.renderRankedSidebar(rightExactW)
	columns := lipgloss.JoinHorizontal(lipgloss.Top, leftCol, " ", rightCol)
	return lipgloss.JoinVertical(lipgloss.Left, hero, columns)
}

func (m Model) renderSpotlightHero() string {
	boxW := maxInt(56, m.width-2)
	spots := m.spotlightItems()
	borderColor := m.styles.Palette.BorderInactive
	if m.homeZone == ZoneSpotlight {
		borderColor = m.styles.Palette.BorderActive
	}

	heroBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(0, 2).
		Width(boxW - 2)

	item, heroBadge, isCarousel, idx, ok := m.activeHeroItem()
	if !ok {
		msg := m.styles.Muted.Render("Loading spotlight anime...")
		if m.loading {
			msg = m.spinner.View() + " " + m.styles.Muted.Render(m.loadMsg)
		}
		return indentBlock(heroBox.Height(heroCoverH).Render("\n  "+msg), 1)
	}

	coverW := 0
	var coverBlock string
	if m.proto != cover.ProtocolOff && boxW >= 80 {
		coverW = heroCoverW
		coverBlock = m.renderCoverCell(item, fmt.Sprintf("KAIDY\n#%d", idx+1), coverW, heroCoverH)
	}

	infoW := maxInt(30, boxW-8-coverW)

	spotPill := m.styles.TabActive.Render(" " + heroBadge + " ")
	metaPills := []string{spotPill}
	if item.Format != "" {
		metaPills = append(metaPills, m.styles.PillInactive.Render(item.Format))
	}
	if item.CommunityScore > 0 {
		metaPills = append(metaPills, m.styles.BadgeNew.Render(fmt.Sprintf("★ %.1f", item.CommunityScore)))
	}
	if item.TotalEpisodes > 0 {
		metaPills = append(metaPills, m.styles.BadgeSub.Render(fmt.Sprintf("SUB %d", item.TotalEpisodes)))
	}
	if item.Year > 0 {
		metaPills = append(metaPills, m.styles.Muted.Render(fmt.Sprintf("%d", item.Year)))
	}
	var pager string
	if isCarousel && len(spots) > 0 {
		var dots []string
		for i := range spots {
			if i == idx {
				dots = append(dots, m.styles.Accent.Render("●"))
			} else {
				dots = append(dots, m.styles.Muted.Render("○"))
			}
		}
		pager = m.styles.Muted.Render("[ ") + strings.Join(dots, " ") + m.styles.Muted.Render(" ]")
	} else {
		pager = m.styles.Muted.Render("[ / ] Spotlight")
	}
	topLeft := strings.Join(metaPills, " ")
	topGap := maxInt(1, infoW-lipgloss.Width(topLeft)-lipgloss.Width(pager))
	row1 := topLeft + strings.Repeat(" ", topGap) + pager

	titleStr := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.styles.Palette.Foreground)).
		Bold(true).
		Render(truncateRunes(item.DisplayTitle(), infoW))
	romaji := ""
	if item.RomajiTitle != "" && !strings.EqualFold(item.RomajiTitle, item.DisplayTitle()) {
		romaji = m.styles.Muted.Render(truncateRunes(item.RomajiTitle, infoW))
	}
	genres := ""
	if len(item.Genres) > 0 {
		genres = m.styles.Accent.Render(strings.Join(item.Genres[:minInt(5, len(item.Genres))], " · "))
	}

	synLines := wrapLines(cleanSynopsis(item.Description), infoW, 3)
	if len(synLines) == 0 {
		synLines = []string{"Press Enter to open the episode grid or m for the full action menu."}
	}
	synStyled := m.styles.Muted.Render(strings.Join(synLines, "\n"))

	watchCTA := m.styles.TabActive.Render(" ▶ Watch Now ")
	if m.homeZone != ZoneSpotlight {
		watchCTA = m.styles.PillActive.Render(" ▶ Watch Now ")
	}
	actionRow := watchCTA + "  " +
		m.styles.PillInactive.Render("m: Actions") + " " +
		m.styles.PillInactive.Render("d: Download") + " " +
		m.styles.PillInactive.Render("C: Continue")

	lines := []string{row1, titleStr}
	if romaji != "" {
		lines = append(lines, romaji)
	}
	if genres != "" {
		lines = append(lines, genres)
	}
	lines = append(lines, synStyled, actionRow)

	rightCol := lipgloss.NewStyle().Width(infoW).Render(strings.Join(lines, "\n"))
	content := rightCol
	if coverBlock != "" {
		content = lipgloss.JoinHorizontal(lipgloss.Top, coverBlock, "  ", rightCol)
	}
	return indentBlock(heroBox.Render(content), 1)
}

func (m Model) renderHomeGrid(width int) string {
	trendLbl := "Trending Now"
	if m.recSource != "" && !strings.Contains(strings.ToLower(m.recSource), "anilist") {
		trendLbl = m.recSource
	}
	shelves := []struct {
		id    HomeShelf
		label string
	}{
		{ShelfTrending, fmt.Sprintf("%s (%d)", trendLbl, len(m.trending))},
		{ShelfContinue, fmt.Sprintf("Continue Watching (%d)", len(m.library.Watching))},
	}
	if len(m.searchResults) > 0 || m.homeShelf == ShelfSearch {
		shelves = append(shelves, struct {
			id    HomeShelf
			label string
		}{ShelfSearch, fmt.Sprintf("Search: %s (%d)", truncateRunes(m.searchQuery, 16), len(m.searchResults))})
	}
	var pills []string
	for _, sh := range shelves {
		if m.homeShelf == sh.id {
			pills = append(pills, m.styles.PillActive.Render(sh.label))
		} else {
			pills = append(pills, m.styles.PillInactive.Render(sh.label))
		}
	}
	shelfHeader := " " + strings.Join(pills, " ") + "  " + m.styles.Muted.Render("(s: shelf)")

	items := m.activeGridItems()
	if len(items) == 0 {
		empty := "  No titles in this shelf yet. Press / to search or s to switch shelf."
		if m.loading {
			empty = "  " + m.spinner.View() + " " + m.loadMsg
		}
		return lipgloss.JoinVertical(lipgloss.Left, shelfHeader, "\n"+m.styles.Muted.Render(empty))
	}

	cols := m.gridCols()
	cardW := maxInt(30, (width-cols-1)/cols)
	visRows := m.homeGridVisibleRows()
	totalRows := (len(items) + cols - 1) / cols
	startRow := minInt(m.gridScrollRow, maxInt(0, totalRows-1))
	endRow := minInt(totalRows, startRow+visRows)

	var renderedRows []string
	renderedRows = append(renderedRows, shelfHeader)
	slot := uint32(100)
	for r := startRow; r < endRow; r++ {
		var rowCards []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= len(items) {
				rowCards = append(rowCards, lipgloss.NewStyle().Width(cardW).Height(cardOuterH).Render(""))
				slot++
				continue
			}
			selected := m.homeZone == ZoneGrid && idx == m.gridCursor
			rowCards = append(rowCards, m.renderAnimeCard(items[idx], idx+1, cardW, selected, m.homeShelf == ShelfContinue, slot))
			slot++
		}
		renderedRows = append(renderedRows, indentBlock(joinCardsHorizontal(rowCards), 1))
	}

	return lipgloss.JoinVertical(lipgloss.Left, renderedRows...)
}

func (m Model) renderAnimeCard(item tui.AnimeItem, rank, width int, selected, showProgress bool, slotID uint32) string {
	showThumb := m.proto != cover.ProtocolOff && m.proto != cover.ProtocolASCII && width >= 28
	thumbW := 0
	if showThumb {
		thumbW = cardCoverW
	}
	innerW := maxInt(14, width-4-thumbW)
	if showThumb {
		innerW = maxInt(14, width-6-thumbW)
	}
	borderCol := m.styles.Palette.BorderInactive
	titleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.Foreground)).Bold(true)
	if selected {
		borderCol = m.styles.Palette.BorderActive
		titleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.Accent)).Bold(true)
	}

	leftBadge := m.styles.Muted.Render(fmt.Sprintf("#%02d", rank))
	if item.HasNewEpisodes {
		leftBadge = m.styles.BadgeNew.Render("NEW")
	} else if selected {
		leftBadge = m.styles.TabActive.Render(" ▶ ")
	}
	scoreStr := ""
	if item.CommunityScore > 0 {
		scoreStr = m.styles.BadgeNew.Render(fmt.Sprintf("★ %.1f", item.CommunityScore))
	} else if item.Score > 0 {
		scoreStr = m.styles.BadgeNew.Render(fmt.Sprintf("★ %.1f", item.Score))
	}
	topGap := maxInt(1, innerW-lipgloss.Width(leftBadge)-lipgloss.Width(scoreStr))
	topLine := leftBadge + strings.Repeat(" ", topGap) + scoreStr

	// 2 clean lines for full readable anime title
	tLines := wrapLines(item.DisplayTitle(), innerW, 2)
	for len(tLines) < 2 {
		tLines = append(tLines, "")
	}
	titleBlock := titleStyle.Render(tLines[0]) + "\n" + titleStyle.Render(tLines[1])

	// Line 4: genres or studio/status subtitle
	subInfo := ""
	if len(item.Genres) > 0 {
		subInfo = m.styles.Muted.Render(truncateRunes(strings.Join(item.Genres[:minInt(3, len(item.Genres))], " · "), innerW))
	} else if item.Status != "" {
		subInfo = m.styles.Muted.Render(truncateRunes(item.Status, innerW))
	}

	// Line 5-6: episodes/format chip + progress bar (if tracked)
	var metaLine string
	var tags []string
	if item.TotalEpisodes > 0 {
		tags = append(tags, m.styles.BadgeSub.Render(fmt.Sprintf("EP %d", item.TotalEpisodes)))
	} else {
		tags = append(tags, m.styles.BadgeSub.Render("SUB"))
	}
	meta := strings.TrimSpace(item.Format)
	if item.Year > 0 {
		if meta != "" {
			meta += " · "
		}
		meta += fmt.Sprintf("%d", item.Year)
	}
	if meta != "" {
		tags = append(tags, m.styles.Muted.Render(truncateRunes(meta, maxInt(6, innerW-lipgloss.Width(tags[0])-1))))
	}
	metaLine = strings.Join(tags, " ")

	var bottomLine string
	if showProgress || item.Progress > 0 {
		bottomLine = m.renderMiniProgress(item.Progress, item.TotalEpisodes, innerW)
	} else {
		bottomLine = m.styles.Muted.Render(truncateRunes("Enter: Watch · m: Menu", innerW))
	}

	textCol := lipgloss.NewStyle().Width(innerW).Render(strings.Join([]string{
		topLine,
		titleBlock,
		subInfo,
		metaLine,
		bottomLine,
	}, "\n"))

	cardBody := textCol
	if showThumb {
		thumb := m.renderCoverCellSlot(item, fmt.Sprintf("#%02d", rank), thumbW, cardCoverH, slotID, false)
		cardBody = lipgloss.JoinHorizontal(lipgloss.Top, thumb, "  ", textCol)
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderCol)).
		Padding(0, 1).
		Width(width - 2).
		Height(cardCoverH).
		Render(cardBody)
}

func (m Model) renderMiniProgress(prog, total, width int) string {
	lbl := fmt.Sprintf("%d/?", prog)
	if total > 0 {
		lbl = fmt.Sprintf("%d/%d", prog, total)
	}
	barW := width - len(lbl) - 1
	if barW < 4 {
		return m.styles.BadgeSub.Render("Ep " + lbl)
	}
	filled := 0
	if total > 0 && prog > 0 {
		filled = (prog * barW) / total
		if filled > barW {
			filled = barW
		}
	} else if prog > 0 {
		filled = barW / 2
	}
	bar := lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.BorderActive)).Render(strings.Repeat("━", filled)) +
		m.styles.Muted.Render(strings.Repeat("─", barW-filled))
	return bar + " " + m.styles.Muted.Render(lbl)
}

func (m Model) renderRankedSidebar(width int) string {
	borderCol := m.styles.Palette.BorderInactive
	if m.homeZone == ZoneSidebar {
		borderCol = m.styles.Palette.BorderActive
	}
	innerW := maxInt(20, width-4)

	title := "Top Airing"
	if m.sidebarWatching {
		title = "Watching"
	}
	head := m.styles.PaneTitle.Render(" "+title+" ") + " " + m.styles.Muted.Render("(w)")

	items := m.activeSidebarItems()
	maxItems := m.sidebarVisibleItems()
	var rows []string
	rows = append(rows, head, m.styles.Muted.Render(strings.Repeat("─", innerW)))

	if len(items) == 0 {
		rows = append(rows, m.styles.Muted.Render("Empty"))
	} else {
		start := 0
		if m.sidebarCursor >= maxItems {
			start = m.sidebarCursor - maxItems + 1
		}
		end := minInt(len(items), start+maxItems)
		showSideThumb := m.proto != cover.ProtocolOff && m.proto != cover.ProtocolASCII && innerW >= 24
		sSlot := uint32(200)
		for i := start; i < end; i++ {
			it := items[i]
			selected := m.homeZone == ZoneSidebar && i == m.sidebarCursor
			rankStr := lipgloss.NewStyle().
				Foreground(lipgloss.Color(m.styles.Palette.Accent)).
				Bold(true).
				Render(fmt.Sprintf("%02d", i+1))
			if selected {
				rankStr = m.styles.TabActive.Render(fmt.Sprintf("%02d", i+1))
			}
			textW := innerW - 4
			if showSideThumb {
				textW = maxInt(12, innerW-sideCoverW-2)
			}
			tLines := wrapLines(it.DisplayTitle(), maxInt(8, textW-3), 2)
			tLine1 := ""
			if len(tLines) > 0 {
				tLine1 = tLines[0]
			}
			if selected {
				tLine1 = lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.BorderActive)).Bold(true).Render(tLine1)
			} else {
				tLine1 = m.styles.Foreground.Render(tLine1)
			}
			meta := ""
			if it.CommunityScore > 0 {
				meta = fmt.Sprintf("★ %.1f", it.CommunityScore)
			}
			if it.Progress > 0 {
				if meta != "" {
					meta += " · "
				}
				meta += fmt.Sprintf("Ep %d/%d", it.Progress, it.TotalEpisodes)
			} else if it.TotalEpisodes > 0 {
				if meta != "" {
					meta += " · "
				}
				meta += fmt.Sprintf("%d eps", it.TotalEpisodes)
			}
			if showSideThumb {
				thumb := m.renderCoverCellSlot(it, fmt.Sprintf("%02d", i+1), sideCoverW, sideCoverH, sSlot, false)
				line2 := "   " + m.styles.Muted.Render(truncateRunes(meta, maxInt(6, textW-3)))
				line3 := ""
				if len(tLines) > 1 {
					line2 = "   " + m.styles.Foreground.Render(tLines[1])
					line3 = "   " + m.styles.Muted.Render(truncateRunes(meta, maxInt(6, textW-3)))
				}
				info := rankStr + " " + tLine1 + "\n" + line2
				if line3 != "" {
					info += "\n" + line3
				}
				rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, thumb, " ", info))
			} else {
				rows = append(rows,
					rankStr+" "+tLine1,
					"   "+m.styles.Muted.Render(truncateRunes(meta, innerW-3)),
				)
			}
			sSlot++
		}
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderCol)).
		Padding(0, 1).
		Width(width - 2).
		Height(maxInt(12, m.height-16)).
		Render(strings.Join(rows, "\n"))
}

func (m Model) renderWatchPage() string {
	boxW := maxInt(56, m.width-2)
	item := m.watchAnime

	coverW := 0
	var coverBlock string
	if m.proto != cover.ProtocolOff && boxW >= 80 {
		coverW = heroCoverW
		coverBlock = m.renderCoverCell(item, "KAIDY\nWATCH", coverW, heroCoverH)
	}

	infoW := maxInt(30, boxW-8-coverW)

	backBadge := m.styles.PillInactive.Render("← Esc Back")
	provName := item.ProviderName
	if provName == "" {
		provName = "Auto Stack"
	}
	provBadge := m.styles.BadgeSub.Render("Source: " + provName)
	badges := []string{backBadge, provBadge}
	if item.CommunityScore > 0 {
		badges = append(badges, m.styles.BadgeNew.Render(fmt.Sprintf("★ %.1f", item.CommunityScore)))
	}
	if item.Format != "" {
		badges = append(badges, m.styles.PillInactive.Render(item.Format))
	}
	if item.Status != "" {
		badges = append(badges, m.styles.Muted.Render(item.Status))
	}

	titleLine := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.styles.Palette.Foreground)).
		Bold(true).
		Render(truncateRunes(item.DisplayTitle(), infoW))

	subMeta := []string{}
	if len(item.Studios) > 0 {
		subMeta = append(subMeta, "Studio: "+item.Studios[0])
	}
	if len(item.Genres) > 0 {
		subMeta = append(subMeta, strings.Join(item.Genres[:minInt(5, len(item.Genres))], ", "))
	}
	if item.Progress > 0 || item.TotalEpisodes > 0 {
		subMeta = append(subMeta, fmt.Sprintf("Progress: %d/%d", item.Progress, item.TotalEpisodes))
	}

	synLines := wrapLines(cleanSynopsis(item.Description), infoW, 3)
	infoParts := []string{strings.Join(badges, " "), titleLine}
	if len(subMeta) > 0 {
		infoParts = append(infoParts, m.styles.Accent.Render(truncateRunes(strings.Join(subMeta, "  ·  "), infoW)))
	}
	if len(synLines) > 0 {
		infoParts = append(infoParts, m.styles.Muted.Render(strings.Join(synLines, "\n")))
	}
	if len(item.Related) > 0 {
		infoParts = append(infoParts, m.styles.BadgeNew.Render(fmt.Sprintf("↻ %d Related Seasons (press r)", len(item.Related))))
	}

	rightInfo := lipgloss.NewStyle().Width(infoW).Render(strings.Join(infoParts, "\n"))
	bannerContent := rightInfo
	if coverBlock != "" {
		bannerContent = lipgloss.JoinHorizontal(lipgloss.Top, coverBlock, "  ", rightInfo)
	}
	banner := indentBlock(lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(0, 2).
		Width(boxW-2).
		Render(bannerContent), 1)

	subPill := m.styles.PillInactive.Render(fmt.Sprintf("SUB (%d)", len(m.watchSubEps)))
	dubPill := m.styles.PillInactive.Render(fmt.Sprintf("DUB (%d)", len(m.watchDubEps)))
	if m.watchAudioMode == "sub" {
		subPill = m.styles.PillActive.Render(fmt.Sprintf("● SUB (%d)", len(m.watchSubEps)))
	} else {
		dubPill = m.styles.PillActive.Render(fmt.Sprintf("● DUB (%d)", len(m.watchDubEps)))
	}

	var rangePills []string
	rc := m.watchRangeCount()
	if rc > 1 {
		totalEps := len(m.activeWatchEpisodes())
		for i := 0; i < rc && i < 6; i++ {
			lo := i*epRangeChunk + 1
			hi := minInt((i+1)*epRangeChunk, totalEps)
			lbl := fmt.Sprintf("%02d-%02d", lo, hi)
			if i == m.watchRangeIdx {
				rangePills = append(rangePills, m.styles.PillActive.Render(lbl))
			} else {
				rangePills = append(rangePills, m.styles.PillInactive.Render(lbl))
			}
		}
	}

	controls := " " + subPill + " " + dubPill + "  " + m.styles.Muted.Render("(a: audio)")
	if len(rangePills) > 0 {
		controls += "   " + strings.Join(rangePills, " ") + " " + m.styles.Muted.Render("[/]")
	}
	controls += "   " + m.styles.TabActive.Render(" ▶ Enter: Play ") + " " + m.styles.PillInactive.Render("d: Download") + " " + m.styles.PillInactive.Render("m: Actions")

	visEps, startOff := m.watchVisibleEpisodes()
	var epBody string
	if m.loading {
		epBody = "\n  " + m.spinner.View() + " " + m.styles.Muted.Render(m.loadMsg)
	} else if len(visEps) == 0 {
		msg := "No episodes loaded for " + strings.ToUpper(m.watchAudioMode) + "."
		if m.watchEpError != "" {
			msg += " (" + m.watchEpError + ")"
		}
		msg += " Press a to try alternate audio or Enter to stream via Auto Stack."
		epBody = "\n  " + m.styles.Muted.Render(msg)
	} else {
		cols := m.epGridCols()
		var tileRows []string
		for i := 0; i < len(visEps); i += cols {
			var row []string
			for c := 0; c < cols && i+c < len(visEps); c++ {
				ep := visEps[i+c]
				absIdx := startOff + i + c
				selected := absIdx == m.watchEpCursor
				watched := m.watchAnime.Progress > 0 && ep.Number <= m.watchAnime.Progress
				row = append(row, m.renderEpisodeTile(ep, selected, watched))
			}
			tileRows = append(tileRows, strings.Join(row, " "))
		}
		epBody = strings.Join(tileRows, "\n\n")
	}

	epPanel := indentBlock(lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderInactive)).
		Padding(0, 1).
		Width(boxW-2).
		Height(maxInt(7, m.height-17)).
		Render(epBody), 1)

	return lipgloss.JoinVertical(lipgloss.Left, banner, controls, epPanel)
}

func (m Model) renderEpisodeTile(ep tui.EpisodeItem, selected, watched bool) string {
	lbl := ep.Label
	if len(lbl) == 1 {
		lbl = "0" + lbl
	}
	if selected {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
			Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
			Bold(true).
			Width(8).
			Align(lipgloss.Center).
			Render("▶ " + truncateRunes(lbl, 5))
	}
	if watched {
		return lipgloss.NewStyle().
			Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).
			Foreground(lipgloss.Color(m.styles.Palette.Success)).
			Width(8).
			Align(lipgloss.Center).
			Render("✓ " + truncateRunes(lbl, 5))
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).
		Foreground(lipgloss.Color(m.styles.Palette.Foreground)).
		Width(8).
		Align(lipgloss.Center).
		Render(truncateRunes(lbl, 6))
}

func (m Model) renderLibraryPage() string {
	var catPills []string
	for i, cat := range libraryCats {
		cnt := len(m.library.CategoryList(cat))
		lbl := fmt.Sprintf("%s (%d)", cat, cnt)
		if i == m.libCatIdx {
			catPills = append(catPills, m.styles.PillActive.Render(lbl))
		} else {
			catPills = append(catPills, m.styles.PillInactive.Render(lbl))
		}
	}
	bar := " " + strings.Join(catPills, " ") + "  " + m.styles.Muted.Render("[ / ]")
	if m.libFiltering || m.libFilter.Value() != "" {
		bar += "   " + m.libFilter.View()
	}

	items := m.filteredLibraryItems()
	if len(items) == 0 {
		return bar + "\n\n  " + m.styles.Muted.Render("No anime in this category. Press [ / ] to switch or / to search new anime.")
	}

	selIdx := minInt(maxInt(0, m.libCursor), len(items)-1)
	sel := items[selIdx]
	boxW := maxInt(56, m.width-2)
	coverW := 0
	var coverBlock string
	if m.proto != cover.ProtocolOff && boxW >= 80 {
		coverW = heroCoverW
		coverBlock = m.renderCoverCell(sel, "KAIDY\nLIB", coverW, heroCoverH)
	}
	infoW := maxInt(28, boxW-8-coverW)
	catName := libraryCats[m.libCatIdx%len(libraryCats)]
	metaChips := []string{m.styles.TabActive.Render(" " + strings.ToUpper(catName) + " ")}
	if sel.Score > 0 {
		metaChips = append(metaChips, m.styles.BadgeNew.Render(fmt.Sprintf("Your ★ %.1f", sel.Score)))
	} else if sel.CommunityScore > 0 {
		metaChips = append(metaChips, m.styles.BadgeNew.Render(fmt.Sprintf("★ %.1f", sel.CommunityScore)))
	}
	if sel.Format != "" {
		metaChips = append(metaChips, m.styles.PillInactive.Render(sel.Format))
	}
	progLine := m.renderMiniProgress(sel.Progress, sel.TotalEpisodes, minInt(42, infoW))
	synLines := wrapLines(cleanSynopsis(sel.Description), infoW, 3)
	previewParts := []string{
		strings.Join(metaChips, " "),
		lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.Foreground)).Bold(true).Render(truncateRunes(sel.DisplayTitle(), infoW)),
		progLine,
	}
	if len(synLines) > 0 {
		previewParts = append(previewParts, m.styles.Muted.Render(strings.Join(synLines, "\n")))
	}
	previewParts = append(previewParts,
		m.styles.TabActive.Render(" ▶ Enter: Episodes ")+"  "+
			m.styles.PillInactive.Render("m: Actions")+" "+
			m.styles.PillInactive.Render("e: Edit")+" "+
			m.styles.PillInactive.Render("d: Download")+" "+
			m.styles.PillInactive.Render("+: +1 Ep"))
	rightPreview := lipgloss.NewStyle().Width(infoW).Render(strings.Join(previewParts, "\n"))
	prevContent := rightPreview
	if coverBlock != "" {
		prevContent = lipgloss.JoinHorizontal(lipgloss.Top, coverBlock, "  ", rightPreview)
	}
	previewBanner := indentBlock(lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(0, 2).
		Width(boxW-2).
		Render(prevContent), 1)

	cols := m.libGridCols()
	cardW := maxInt(30, (m.width-cols-3)/cols)
	visRows := m.libGridVisibleRows()
	totalRows := (len(items) + cols - 1) / cols
	startRow := minInt(m.libScrollRow, maxInt(0, totalRows-1))
	endRow := minInt(totalRows, startRow+visRows)

	rows := []string{bar, previewBanner}
	slot := uint32(100)
	for r := startRow; r < endRow; r++ {
		var rowCards []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= len(items) {
				rowCards = append(rowCards, lipgloss.NewStyle().Width(cardW).Height(cardOuterH).Render(""))
				slot++
				continue
			}
			rowCards = append(rowCards, m.renderAnimeCard(items[idx], idx+1, cardW, idx == m.libCursor, true, slot))
			slot++
		}
		rows = append(rows, indentBlock(joinCardsHorizontal(rowCards), 1))
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func (m Model) renderDownloadsPage() string {
	dm := m.backend.DownloadManager()
	boxW := maxInt(56, m.width-2)
	head := " " + m.styles.PaneTitle.Render(" Download Queue ") + "  " +
		m.styles.Muted.Render("Save Dir: "+m.settings.DownloadDir) + "  " +
		m.styles.Muted.Render("(p: pause/resume · x: cancel · C: clear finished)")

	if dm == nil {
		return head + "\n\n  " + m.styles.Muted.Render("Download manager unavailable.")
	}
	jobs := dm.Snapshots()
	if len(jobs) == 0 {
		empty := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(m.styles.Palette.BorderInactive)).
			Padding(2, 3).
			Width(boxW - 2).
			Render(m.styles.Muted.Render("No downloads queued.\nPress 'd' on any anime card or episode tile to start downloading MP4 / HLS."))
		return head + "\n" + indentBlock(empty, 1)
	}

	var cards []string
	cards = append(cards, head)
	for i, j := range jobs {
		borderCol := m.styles.Palette.BorderInactive
		if i == m.dlCursor {
			borderCol = m.styles.Palette.BorderActive
		}
		barW := maxInt(12, boxW-38)
		filled := minInt(barW, maxInt(0, int((j.Percent/100.0)*float64(barW))))
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(m.styles.Palette.DownloadAccent)).Render(strings.Repeat("█", filled)) +
			m.styles.Muted.Render(strings.Repeat("░", barW-filled))
		line1 := fmt.Sprintf("%s  ·  Ep %s (%s)  [%s]",
			lipgloss.NewStyle().Bold(true).Render(truncateRunes(j.AnimeTitle, boxW-36)),
			j.EpisodeLabel, strings.ToUpper(j.Mode), j.Status)
		speedStr := ""
		if j.SpeedBPS > 0 {
			speedStr = fmt.Sprintf("  %.1f MB/s", j.SpeedBPS/(1024*1024))
		}
		line2 := fmt.Sprintf("%s  %5.1f%%%s", bar, j.Percent, speedStr)
		if j.Error != "" {
			line2 += "  " + m.styles.Error.Render(truncateRunes(j.Error, 32))
		}
		cards = append(cards, indentBlock(lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(borderCol)).
			Padding(0, 2).
			Width(boxW-2).
			Render(line1+"\n"+line2), 1))
	}
	return lipgloss.JoinVertical(lipgloss.Left, cards...)
}

func (m Model) renderSettingsPage() string {
	totalW := maxInt(60, m.width-2)
	leftW := totalW * 48 / 100
	rightW := totalW - leftW - 1

	leftBorder := m.styles.Palette.BorderInactive
	if m.settingsPane == SettingsPaneThemes {
		leftBorder = m.styles.Palette.BorderActive
	}
	tCols := 2
	swatchW := maxInt(16, (leftW-7)/tCols)
	var themeRows []string
	themeRows = append(themeRows, m.styles.PaneTitle.Render(" 18 Built-in Themes ")+" "+m.styles.Muted.Render("(Enter: apply live)"))
	themeRows = append(themeRows, "")
	for i := 0; i < len(m.themeNames); i += tCols {
		var row []string
		for c := 0; c < tCols && i+c < len(m.themeNames); c++ {
			idx := i + c
			name := m.themeNames[idx]
			pal := theme.Preset(name)
			dot := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.BorderActive)).Render("●") +
				lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Accent)).Render("●")
			activeMark := " "
			if name == m.settings.Theme {
				activeMark = "✓"
			}
			lbl := fmt.Sprintf("%s %s %s", dot, activeMark, truncateRunes(name, swatchW-7))
			st := lipgloss.NewStyle().Width(swatchW).Padding(0, 1).Foreground(lipgloss.Color(m.styles.Palette.Foreground))
			if m.settingsPane == SettingsPaneThemes && idx == m.themeCursor {
				st = st.Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
					Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
					Bold(true)
			} else if name == m.settings.Theme {
				st = st.Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).Bold(true)
			}
			row = append(row, st.Render(lbl))
		}
		themeRows = append(themeRows, strings.Join(row, " "))
	}

	leftPane := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(leftBorder)).
		Padding(0, 1).
		Width(leftW - 2).
		Height(maxInt(16, m.height-7)).
		Render(strings.Join(themeRows, "\n"))

	rightBorder := m.styles.Palette.BorderInactive
	if m.settingsPane == SettingsPaneOptions {
		rightBorder = m.styles.Palette.BorderActive
	}
	optInnerW := maxInt(24, rightW-6)
	var optRows []string
	optRows = append(optRows, m.styles.PaneTitle.Render(" Preferences ")+" "+m.styles.Muted.Render("(←/→/Enter · h: themes)"))
	optRows = append(optRows, "")
	for i, opt := range muiSettingsOpts {
		val := opt.value(m.settings)
		selected := m.settingsPane == SettingsPaneOptions && i == m.optCursor
		gap := maxInt(1, optInnerW-len(opt.label)-len(val)-4)
		line := fmt.Sprintf(" %s%s%s ", opt.label, strings.Repeat(" ", gap), val)
		if selected {
			optRows = append(optRows, lipgloss.NewStyle().
				Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
				Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
				Bold(true).
				Width(optInnerW).
				Render(truncateRunes(line, optInnerW)))
		} else {
			optRows = append(optRows, m.styles.Foreground.Render(" "+opt.label)+
				strings.Repeat(" ", gap)+
				m.styles.Accent.Render(val+" "))
		}
	}
	optRows = append(optRows, "", m.styles.Muted.Render("T: Tracker Account & Sync  ·  S: Setup Wizard"))
	optRows = append(optRows, m.styles.Muted.Render("CLI: kaidy -tui | -mui | -web | -rofi | -classic"))

	rightPane := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(rightBorder)).
		Padding(0, 1).
		Width(rightW - 2).
		Height(maxInt(16, m.height-7)).
		Render(strings.Join(optRows, "\n"))

	return indentBlock(lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane), 1)
}

func (m Model) renderFooter() string {
	var hints string
	switch m.page {
	case PageHome:
		hints = "←/→/↑/↓: browse • Enter: open • m: actions • e: edit • d: download • /: search • s: shelf • C: continue • c: theme • ?: help"
	case PageWatch:
		hints = "←/→/↑/↓: episode • Enter: play • a: sub/dub • d: download • m: actions • e: edit • +: +1 ep • r: related • Esc: back"
	case PageLibrary:
		hints = "←/→/↑/↓: browse • Enter: watch • m: actions • e: edit • d: download • +: +1 ep • [/]: category • /: filter • c: theme"
	case PageDownloads:
		hints = "↑/↓: select • p: pause/resume • x: cancel • C: clear finished • Tab: tabs • q: quit"
	case PageSettings:
		hints = "←/→/↑/↓: navigate • Enter: apply/toggle • T: tracker • S: setup • Tab: tabs • q: quit"
	}

	status := ""
	if m.statusMsg != "" {
		if m.statusErr {
			status = m.styles.Error.Render("  •  " + m.statusMsg)
		} else {
			status = m.styles.Success.Render("  •  " + m.statusMsg)
		}
	}
	line := m.styles.Muted.Render(truncateRunes(hints, maxInt(20, m.width-lipgloss.Width(status)-4))) + status
	return lipgloss.NewStyle().
		Width(m.width).
		Background(lipgloss.Color(m.styles.Palette.StatusBarBg)).
		Padding(0, 1).
		Render(line)
}

func (m Model) renderActionMenuModal() string {
	boxW := minInt(62, maxInt(44, m.width-12))
	rows := []string{
		m.styles.PaneTitle.Render(" Actions — " + truncateRunes(m.actionTarget.DisplayTitle(), boxW-18)),
		"",
	}
	for i, lbl := range actionMenuItems {
		if i == m.actionCursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
				Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
				Bold(true).
				Width(boxW-6).
				Render(" "+lbl))
		} else {
			rows = append(rows, m.styles.Foreground.Render("  "+lbl))
		}
	}
	rows = append(rows, "", m.styles.Muted.Render("↑/↓: move • Enter: run • Esc: close"))
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(rows, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderEditModal() string {
	em := m.editModal
	boxW := minInt(58, maxInt(42, m.width-14))
	progStr := fmt.Sprintf("%d", em.progress)
	if em.anime.TotalEpisodes > 0 {
		progStr = fmt.Sprintf("%d / %d", em.progress, em.anime.TotalEpisodes)
	}
	fields := []struct {
		label string
		val   string
	}{
		{"List Status", em.status},
		{"Progress", progStr},
		{"Score", fmt.Sprintf("%.1f / 10", em.score)},
		{"Save Changes", "[ Enter to Save ]"},
	}
	rows := []string{
		m.styles.PaneTitle.Render(" Edit Tracker — " + truncateRunes(em.anime.DisplayTitle(), boxW-22)),
		"",
	}
	for i, f := range fields {
		gap := maxInt(1, boxW-10-len(f.label)-len(f.val))
		line := fmt.Sprintf(" %s%s%s ", f.label, strings.Repeat(" ", gap), f.val)
		if i == em.cursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
				Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
				Bold(true).
				Width(boxW-6).
				Render(line))
		} else {
			rows = append(rows, m.styles.Foreground.Render(" "+f.label)+strings.Repeat(" ", gap)+m.styles.Accent.Render(f.val))
		}
	}
	rows = append(rows, "", m.styles.Muted.Render("↑/↓: field • ←/→: adjust • Enter: save • Esc: cancel"))
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(rows, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderRelatedModal() string {
	boxW := minInt(76, maxInt(44, m.width-10))
	rows := []string{
		m.styles.PaneTitle.Render(" Related Anime — " + truncateRunes(m.watchAnime.DisplayTitle(), boxW-24)),
		"",
	}
	for i, rel := range m.watchAnime.Related {
		line := fmt.Sprintf("[%s] %s (%s)", rel.RelationType, rel.DisplayTitle(m.settings.AnimeNameLanguage), rel.Format)
		if i == m.relatedCursor {
			rows = append(rows, lipgloss.NewStyle().
				Background(lipgloss.Color(m.styles.Palette.TableSelectedBg)).
				Foreground(lipgloss.Color(m.styles.Palette.TableSelectedFg)).
				Bold(true).
				Width(boxW-6).
				Render(" ▶ "+truncateRunes(line, boxW-10)))
		} else {
			rows = append(rows, m.styles.Foreground.Render("   "+truncateRunes(line, boxW-10)))
		}
	}
	rows = append(rows, "", m.styles.Muted.Render("↑/↓: select • Enter: open • Esc: close"))
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(rows, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderHelpModal() string {
	boxW := minInt(74, maxInt(46, m.width-10))
	lines := []string{
		m.styles.PaneTitle.Render(" Kaidy Modern UI (-mui) Shortcuts "),
		"",
		m.styles.Accent.Render("Navigation"),
		"  1-4 / Tab        Switch Home, Library, Downloads, Settings",
		"  ←/→/↑/↓ (hjkl)   Navigate Spotlight, Poster Cards & Episode Grid",
		"  f                Cycle Home focus (Spotlight / Grid / Sidebar)",
		"  [ / ]            Slide Spotlight, Library Category, or Episode Range",
		"  s / w            Switch Home Shelf / Toggle Sidebar (Top vs Watching)",
		"",
		m.styles.Accent.Render("Watch & Tracker Actions"),
		"  /                Search anime (t toggles AniList vs 10-Provider Stack)",
		"  Enter            Open Anime / Play selected Episode tile",
		"  m / e            Open Action Menu / Edit Tracker (Status, Ep, Score)",
		"  a / d / + / r    Toggle SUB-DUB / Download / +1 Ep / Related seasons",
		"  C / c            Continue Last Session / Cycle all 18 Kaidy themes",
		"  T / S / q        Tracker Sync / Setup Wizard / Back or Quit",
		"",
		m.styles.Muted.Render("Press Esc, Enter, or ? to close"),
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.Palette.BorderActive)).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)
var brTagRe = regexp.MustCompile(`(?i)<br\s*/?>`)

func cleanSynopsis(raw string) string {
	s := brTagRe.ReplaceAllString(raw, " ")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

func wrapLines(text string, width, maxLines int) []string {
	text = strings.TrimSpace(text)
	if text == "" || width <= 4 || maxLines <= 0 {
		return nil
	}
	words := strings.Fields(text)
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = truncateRunes(w, width)
			continue
		}
		if len([]rune(cur))+1+len([]rune(w)) <= width {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			if len(lines) == maxLines {
				trimmed := strings.TrimSuffix(truncateRunes(lines[maxLines-1], maxInt(1, width-1)), "…")
				lines[maxLines-1] = trimmed + "…"
				return lines
			}
			cur = truncateRunes(w, width)
		}
	}
	if cur != "" && len(lines) < maxLines {
		lines = append(lines, cur)
	}
	return lines
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen == 1 {
		return "…"
	}
	return string(r[:maxLen-1]) + "…"
}

func indentBlock(block string, spaces int) string {
	if spaces <= 0 || block == "" {
		return block
	}
	return lipgloss.NewStyle().PaddingLeft(spaces).Render(block)
}

func joinCardsHorizontal(cards []string) string {
	if len(cards) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cards)*2-1)
	for i, c := range cards {
		if i > 0 {
			parts = append(parts, " ")
		}
		parts = append(parts, c)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}
