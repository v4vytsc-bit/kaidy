package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) handleActionModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	am := m.actionModal
	if am == nil {
		return m, nil
	}
	key := msg.String()
	switch key {
	case "esc", "q":
		m.actionModal = nil
		return m, nil
	case "up", "k":
		if am.cursor > 0 {
			am.cursor--
		}
		return m, nil
	case "down", "j":
		if am.cursor+1 < len(am.options) {
			am.cursor++
		}
		return m, nil
	case "enter", " ":
		if am.cursor >= 0 && am.cursor < len(am.options) {
			return m.executeActionOption(am.item, am.options[am.cursor].id)
		}
		return m, nil
	default:
		if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
			idx := int(key[0] - '1')
			if key[0] == '0' {
				idx = 9
			}
			if idx >= 0 && idx < len(am.options) {
				am.cursor = idx
				return m.executeActionOption(am.item, am.options[idx].id)
			}
		}
	}
	return m, nil
}

func (m Model) handleEditModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	em := m.editModal
	if em == nil {
		return m, nil
	}
	save, closeModal := em.handleKey(msg)
	if closeModal {
		m.editModal = nil
	}
	if !save {
		return m, nil
	}

	upd := em.toUpdate()
	m.loading = true
	m.loadMsg = fmt.Sprintf("Syncing %s to tracker...", upd.Title)
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := m.backend.SaveTrackerEntry(ctx, upd)
		return entrySavedMsg{title: upd.Title, err: err}
	})
}

func (m Model) executeActionOption(item AnimeItem, optID string) (tea.Model, tea.Cmd) {
	m.actionModal = nil
	switch optID {
	case "watch":
		return m.launchWatchWithMode(item, m.settings.SubOrDub)
	case "watch_alt":
		altMode := "dub"
		if m.settings.SubOrDub == "dub" {
			altMode = "sub"
		}
		return m.launchWatchWithMode(item, altMode)
	case "episodes":
		m.activeTab = TabBrowse
		m.searchResults = []AnimeItem{item}
		m.tableCursor = 0
		m.tableScroll = 0
		m.browseFocus = FocusSubList
		return m, m.selectBrowseRowCmd()
	case "edit":
		m.editModal = newEditModal(item)
		return m, nil
	case "inc_progress":
		if m.backend.PrivateMode() {
			m.setStatus("Private session (-nh): tracker progress updates are disabled", false)
			return m, nil
		}
		if !item.IsTracked {
			m.setStatus("Not a tracked entry — press Edit to add to tracker", false)
			return m, nil
		}
		nextEp := item.Progress + 1
		if item.TotalEpisodes > 0 && nextEp > item.TotalEpisodes {
			nextEp = item.TotalEpisodes
		}
		m.loading = true
		m.loadMsg = fmt.Sprintf("Updating %s to Ep %d...", item.DisplayTitle(), nextEp)
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			err := m.backend.UpdateProgress(ctx, item, nextEp)
			return progressUpdatedMsg{title: item.DisplayTitle(), newProgress: nextEp, err: err}
		})
	case "related":
		if len(item.Related) > 0 {
			m.relatedModal = newRelatedModal(item, m.settings.AnimeNameLanguage)
		} else {
			m.setStatus("No related anime found for this title", false)
		}
		return m, nil
	case "download":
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
		return m, m.enqueueDownload(item, EpisodeItem{
			Number: nextEp,
			Label:  fmt.Sprintf("%d", nextEp),
			Mode:   mode,
		})
	case "remap":
		cp := item
		m.result = ActionResult{Kind: ActionRemapProvider, Anime: &cp}
		return m, tea.Quit
	case "browser":
		return m, func() tea.Msg {
			return browserOpenedMsg{err: m.backend.OpenInBrowser(item)}
		}
	case "toggle_cover":
		if cmd := m.toggleActiveCoverReveal(); cmd != nil {
			return m, cmd
		}
		return m, nil
	case "close":
		return m, nil
	}
	return m, nil
}

func (m Model) launchWatchNext(item AnimeItem) (tea.Model, tea.Cmd) {
	return m.launchWatchWithMode(item, m.settings.SubOrDub)
}

func (m Model) launchWatchWithMode(item AnimeItem, preferredMode string) (tea.Model, tea.Cmd) {
	nextEp := item.Progress + 1
	if item.TotalEpisodes > 0 && nextEp > item.TotalEpisodes {
		nextEp = item.TotalEpisodes
	}
	if nextEp < 1 {
		nextEp = 1
	}
	if item.ResumeEpisode > 0 && item.ResumeSeconds > 5 {
		nextEp = item.ResumeEpisode
	}
	mode := preferredMode
	if mode != "dub" {
		mode = "sub"
	}
	m.result = ActionResult{
		Kind: ActionPlay,
		Playback: &PlaybackRequest{
			Anime: item,
			Episode: EpisodeItem{
				Number: nextEp,
				Label:  fmt.Sprintf("%d", nextEp),
				Mode:   mode,
			},
			Resume:    true,
			Untracked: !item.IsTracked,
		},
	}
	return m, tea.Quit
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Wheel scrolling works cleanly across lists, tables, and InfoBox.
	if msg.Action == tea.MouseActionPress && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown) {
		up := msg.Button == tea.MouseButtonWheelUp
		if m.actionModal != nil {
			if up && m.actionModal.cursor > 0 {
				m.actionModal.cursor--
			} else if !up && m.actionModal.cursor+1 < len(m.actionModal.options) {
				m.actionModal.cursor++
			}
			return m, nil
		}
		if m.relatedModal != nil {
			if up && m.relatedModal.cursor > 0 {
				m.relatedModal.cursor--
			} else if !up && m.relatedModal.cursor+1 < len(m.relatedModal.items) {
				m.relatedModal.cursor++
			}
			return m, nil
		}
		if m.editModal != nil {
			if up && m.editModal.fieldIdx > 0 {
				m.editModal.fieldIdx--
			} else if !up && m.editModal.fieldIdx < 7 {
				m.editModal.fieldIdx++
			}
			return m, nil
		}
		switch m.activeTab {
		case TabLibrary:
			if m.libInfoFocus {
				return m, m.libInfo.Update(msg)
			}
			items := m.filteredLibraryItems()
			if up && m.libCursor > 0 {
				m.libCursor--
				m.syncLibrarySelection()
				return m, m.loadLibrarySelectionCmd()
			} else if !up && m.libCursor+1 < len(items) {
				m.libCursor++
				m.syncLibrarySelection()
				return m, m.loadLibrarySelectionCmd()
			}
		case TabBrowse:
			switch m.browseFocus {
			case FocusInfoBox:
				return m, m.browseInfo.Update(msg)
			case FocusSubList:
				if up && m.subCursor > 0 {
					m.subCursor--
				} else if !up && m.subCursor+1 < len(m.subEpisodes) {
					m.subCursor++
				}
			case FocusDubList:
				if up && m.dubCursor > 0 {
					m.dubCursor--
				} else if !up && m.dubCursor+1 < len(m.dubEpisodes) {
					m.dubCursor++
				}
			default:
				if up && m.tableCursor > 0 {
					m.tableCursor--
					return m, m.selectBrowseRowCmd()
				} else if !up && m.tableCursor+1 < len(m.searchResults) {
					m.tableCursor++
					return m, m.selectBrowseRowCmd()
				}
			}
		case TabDownloads:
			if dm := m.backend.DownloadManager(); dm != nil {
				snaps := dm.Snapshots()
				if up && m.dlCursor > 0 {
					m.dlCursor--
				} else if !up && m.dlCursor+1 < len(snaps) {
					m.dlCursor++
				}
			}
		case TabSettings:
			rows := m.filteredSettingsRows()
			if up && m.settingsCursor > 0 {
				m.settingsCursor--
			} else if !up && m.settingsCursor+1 < len(rows) {
				m.settingsCursor++
			}
		}
		return m, nil
	}

	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}

	// Modal clicks
	if m.discordEditor != nil || m.sourcesEditor != nil || m.keybindingsEditor != nil {
		return m, nil
	}
	if m.actionModal != nil {
		return m.handleActionModalMouse(msg)
	}
	if m.relatedModal != nil {
		return m.handleRelatedModalMouse(msg)
	}
	if m.editModal != nil {
		return m.handleEditModalMouse(msg)
	}
	if m.showHelp {
		m.showHelp = false
		return m, nil
	}

	// Top header tab bar click (row 0)
	if msg.Y == 0 {
		x := lipgloss.Width(m.styles.TitleBanner.Render("KAIDY")) + 1
		if m.backend.PrivateMode() {
			x += lipgloss.Width(m.styles.Warning.Render("[PRIVATE · -nh]")) + 1
		}
		for _, t := range m.visibleTabs() {
			lbl := m.tabDisplayName(t)
			if t == TabDownloads {
				if dm := m.backend.DownloadManager(); dm != nil {
					if n := len(dm.Snapshots()); n > 0 {
						lbl = fmt.Sprintf("%s (%d)", lbl, n)
					}
				}
			}
			w := lipgloss.Width(m.styles.TabInactive.Render(lbl))
			if t == m.activeTab {
				w = lipgloss.Width(m.styles.TabActive.Render(lbl))
			}
			if msg.X >= x && msg.X < x+w {
				m.activeTab = t
				return m, m.onTabEntered()
			}
			x += w
		}
		return m, nil
	}

	switch m.activeTab {
	case TabLibrary:
		return m.handleLibraryMouse(msg)
	case TabBrowse:
		return m.handleBrowseMouse(msg)
	case TabSettings:
		return m.handleSettingsMouse(msg)
	}
	return m, nil
}

func (m Model) handleSettingsMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Category pills sit on row 2.
	if msg.Y == 2 {
		x := 0
		for i, cat := range settingsCategories {
			cnt := len(m.settingsRowsForCategory(cat))
			lbl := fmt.Sprintf("%s (%d)", cat, cnt)
			w := lipgloss.Width(m.styles.PillInactive.Render(lbl))
			if i == m.settingsCatIdx {
				w = lipgloss.Width(m.styles.PillActive.Render(lbl))
			}
			if msg.X >= x && msg.X < x+w {
				m.settingsCatIdx = i
				m.settingsCursor = 0
				return m, nil
			}
			x += w
		}
		return m, nil
	}

	leftW := m.width / 2
	if m.width < 95 {
		leftW = m.width
	}
	if msg.X >= leftW && m.width >= 95 {
		return m, nil
	}

	rows := m.filteredSettingsRows()
	bodyH := maxInt(10, m.height-5)
	listPaneH := maxInt(8, bodyH-3)
	stride := m.listRowStride()
	rowsVisible := maxInt(2, (listPaneH-4)/stride)
	start := scrollWindow(m.settingsCursor, rowsVisible, len(rows))

	// Rows start at Y == 6 (header=2, pills=1, pane border=1, tableHeader+border=2)
	rowOffset := (msg.Y - 6) / stride
	if rowOffset >= 0 && rowOffset < rowsVisible {
		idx := start + rowOffset
		if idx >= 0 && idx < len(rows) {
			if idx == m.settingsCursor {
				return m.handleSettingsKey(tea.KeyMsg{Type: tea.KeyEnter})
			}
			m.settingsCursor = idx
			return m, nil
		}
	}
	return m, nil
}

func (m Model) handleActionModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	am := m.actionModal
	if am == nil {
		return m, nil
	}
	visible := am.visibleCount(m.height)
	// Modal height = 2 (double border) + 2 (padding) + 3 (header+blank) + visible + 2 (blank+footer)
	totalH := 9 + visible
	topY := maxInt(0, (m.height-totalH)/2)
	// First option starts after border(1) + pad(1) + header(2) + blank(1) = +5
	rowOffset := msg.Y - (topY + 5)
	if rowOffset >= 0 && rowOffset < visible {
		start := scrollWindow(am.cursor, visible, len(am.options))
		optIdx := start + rowOffset
		if optIdx >= 0 && optIdx < len(am.options) {
			am.cursor = optIdx
			return m.executeActionOption(am.item, am.options[optIdx].id)
		}
	}
	return m, nil
}

func (m Model) handleRelatedModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	rm := m.relatedModal
	if rm == nil {
		return m, nil
	}
	key := msg.String()
	switch key {
	case "esc", "q":
		m.relatedModal = nil
		return m, nil
	case "up", "k":
		if rm.cursor > 0 {
			rm.cursor--
		}
		return m, nil
	case "down", "j":
		if rm.cursor+1 < len(rm.items) {
			rm.cursor++
		}
		return m, nil
	case "enter", " ":
		if rm.cursor >= 0 && rm.cursor < len(rm.items) {
			return m.openRelatedAnime(rm.items[rm.cursor])
		}
		return m, nil
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			idx := int(key[0] - '1')
			if idx >= 0 && idx < len(rm.items) {
				rm.cursor = idx
				return m.openRelatedAnime(rm.items[idx])
			}
		}
	}
	return m, nil
}

func (m Model) handleRelatedModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	rm := m.relatedModal
	if rm == nil {
		return m, nil
	}
	visible := rm.visibleCount()
	totalH := 9 + visible
	topY := maxInt(0, (m.height-totalH)/2)
	rowOffset := msg.Y - (topY + 5)
	if rowOffset >= 0 && rowOffset < visible {
		start := scrollWindow(rm.cursor, visible, len(rm.items))
		idx := start + rowOffset
		if idx >= 0 && idx < len(rm.items) {
			rm.cursor = idx
			return m.openRelatedAnime(rm.items[idx])
		}
	}
	return m, nil
}

func (m Model) openRelatedAnime(rel RelatedAnime) (tea.Model, tea.Cmd) {
	m.relatedModal = nil

	var target *AnimeItem
	lists := [][]AnimeItem{
		m.library.Watching,
		m.library.Planning,
		m.library.Completed,
		m.library.Paused,
		m.library.Dropped,
		m.library.Rewatching,
	}
	for _, list := range lists {
		for _, it := range list {
			if (rel.AnilistID > 0 && it.AnilistID == rel.AnilistID) ||
				(rel.MalID > 0 && it.MalID == rel.MalID) {
				cp := it
				target = &cp
				break
			}
		}
		if target != nil {
			break
		}
	}

	var chosen AnimeItem
	if target != nil {
		chosen = *target
		if chosen.CoverURL == "" && rel.CoverURL != "" {
			chosen.CoverURL = rel.CoverURL
		}
		if chosen.CommunityScore <= 0 && rel.Score > 0 {
			chosen.CommunityScore = rel.Score
		}
		if chosen.Year == 0 && rel.Year > 0 {
			chosen.Year = rel.Year
		}
		if chosen.Format == "" && rel.Format != "" {
			chosen.Format = rel.Format
		}
		if chosen.TotalEpisodes == 0 && rel.TotalEpisodes > 0 {
			chosen.TotalEpisodes = rel.TotalEpisodes
		}
	} else {
		id := fmt.Sprintf("al:%d", rel.AnilistID)
		if rel.AnilistID <= 0 && rel.MalID > 0 {
			id = fmt.Sprintf("mal:%d", rel.MalID)
		}
		chosen = AnimeItem{
			ID:             id,
			AnilistID:      rel.AnilistID,
			MalID:          rel.MalID,
			Title:          rel.DisplayTitle(m.settings.AnimeNameLanguage),
			EnglishTitle:   rel.EnglishTitle,
			RomajiTitle:    rel.RomajiTitle,
			CoverURL:       rel.CoverURL,
			Format:         rel.Format,
			Status:         rel.Status,
			TotalEpisodes:  rel.TotalEpisodes,
			Year:           rel.Year,
			CommunityScore: rel.Score,
			IsTracked:      rel.AnilistID > 0 || rel.MalID > 0,
		}
	}

	m.activeTab = TabBrowse
	m.searchResults = []AnimeItem{chosen}
	m.tableCursor = 0
	m.tableScroll = 0
	cmd := m.selectBrowseRowCmd()
	if IsUnreleasedStatus(chosen.Status) {
		m.browseFocus = FocusInfoBox
		m.browseInfo.Focus()
		m.setStatus(fmt.Sprintf("Upcoming related anime (not yet released): %s — press m to add to Planning", chosen.DisplayTitle()), false)
	} else {
		m.browseFocus = FocusSubList
		m.setStatus(fmt.Sprintf("Opened related anime: %s", chosen.DisplayTitle()), false)
	}
	return m, cmd
}

func (m Model) handleEditModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	em := m.editModal
	if em == nil {
		return m, nil
	}
	// Modal height = 2 (border) + 2 (pad) + 3 (header+blank) + 6 (fields) + 2 (blank+buttons) + 2 (blank+footer) = 17
	totalH := 17
	topY := maxInt(0, (m.height-totalH)/2)
	relY := msg.Y - (topY + 5)
	if relY >= 0 && relY < 6 {
		em.fieldIdx = relY
		return m, nil
	}
	// Buttons row at relY == 7
	if relY == 7 {
		if msg.X < m.width/2+4 {
			em.fieldIdx = 6
			return m.handleEditModalKey(tea.KeyMsg{Type: tea.KeyEnter})
		}
		em.fieldIdx = 7
		return m.handleEditModalKey(tea.KeyMsg{Type: tea.KeyEnter})
	}
	return m, nil
}

func (m Model) handleLibraryMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Category pills sit on row 2.
	if msg.Y == 2 {
		x := 0
		for i, cat := range libraryCategories {
			cnt := len(m.library.CategoryList(cat))
			lbl := fmt.Sprintf("%s (%d)", cat, cnt)
			w := lipgloss.Width(m.styles.PillInactive.Render(lbl))
			if i == m.libCatIdx {
				w = lipgloss.Width(m.styles.PillActive.Render(lbl))
			}
			if msg.X >= x && msg.X < x+w {
				m.libCatIdx = i
				m.libCursor = 0
				m.libScroll = 0
				m.syncLibrarySelection()
				return m, m.loadLibrarySelectionCmd()
			}
			x += w
		}
		return m, nil
	}

	leftW := m.width / 2
	if m.width < 95 {
		leftW = m.width
	}

	// Click inside InfoBox area on the right focuses InfoBox (or opens action menu on button line).
	if msg.X >= leftW && m.width >= 95 {
		m.libInfoFocus = true
		m.libInfo.Focus()
		return m, nil
	}

	m.libInfoFocus = false
	m.libInfo.Blur()

	bodyH := maxInt(10, m.height-5)
	listPaneH := maxInt(8, bodyH-3)
	stride := m.listRowStride()
	rowsVisible := maxInt(2, (listPaneH-4)/stride)
	items := m.filteredLibraryItems()
	start := scrollWindow(m.libCursor, rowsVisible, len(items))

	// Rows start at Y == 6 (header=2, pills=1, pane border=1, tableHeader+border=2)
	rowOffset := (msg.Y - 6) / stride
	if rowOffset >= 0 && rowOffset < rowsVisible {
		idx := start + rowOffset
		if idx >= 0 && idx < len(items) {
			if idx == m.libCursor {
				// Clicking the selected anime opens the interactive Action Menu (Watch / Edit / Download / etc.)
				m.actionModal = newActionModal(items[idx], m.settings.SubOrDub).withCoverToggle(m.libInfo.IsCoverRestricted(), m.libInfo.IsCoverHidden())
				return m, nil
			}
			m.libCursor = idx
			m.syncLibrarySelection()
			return m, m.loadLibrarySelectionCmd()
		}
	}
	return m, nil
}

func (m Model) handleBrowseMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	bodyH := maxInt(12, m.height-5)
	tableH := maxInt(6, (bodyH-4)/2)

	// Search bar sits at Y = 2..4
	if msg.Y >= 2 && msg.Y <= 4 {
		m.browseFocus = FocusSearch
		m.browseInfo.Blur()
		m.searchInput.Focus()
		return m, textinput.Blink
	}

	// Results table sits at Y = 5 .. 5+tableH-1; rows start at Y = 8
	if msg.Y >= 5 && msg.Y < 5+tableH {
		m.browseFocus = FocusTable
		m.searchInput.Blur()
		m.browseInfo.Blur()
		stride := m.listRowStride()
		tableRowsVisible := maxInt(2, (tableH-4)/stride)
		tStart := scrollWindow(m.tableCursor, tableRowsVisible, len(m.searchResults))
		rowOffset := (msg.Y - 8) / stride
		if rowOffset >= 0 && rowOffset < tableRowsVisible {
			idx := tStart + rowOffset
			if idx >= 0 && idx < len(m.searchResults) {
				if idx == m.tableCursor && m.selectedAnime != nil {
					m.actionModal = newActionModal(*m.selectedAnime, m.settings.SubOrDub).withCoverToggle(m.browseInfo.IsCoverRestricted(), m.browseInfo.IsCoverHidden())
					return m, nil
				}
				m.tableCursor = idx
				return m, m.selectBrowseRowCmd()
			}
		}
		return m, nil
	}

	// Bottom row: Sub | Dub | InfoBox
	epW := 22
	if m.width < 110 {
		epW = 18
	}
	if m.width < 80 {
		epW = m.width / 2
	}
	bottomStartY := 5 + tableH
	bottomH := maxInt(8, bodyH-tableH-3)
	epRowsVisible := maxInt(2, bottomH-4)
	epRowOffset := msg.Y - (bottomStartY + 2)

	switch {
	case msg.X < epW:
		m.browseFocus = FocusSubList
		m.searchInput.Blur()
		m.browseInfo.Blur()
		subStart := scrollWindow(m.subCursor, epRowsVisible, len(m.subEpisodes))
		if epRowOffset >= 0 && epRowOffset < epRowsVisible {
			idx := subStart + epRowOffset
			if idx >= 0 && idx < len(m.subEpisodes) {
				if idx == m.subCursor && m.selectedAnime != nil {
					m.result = ActionResult{
						Kind: ActionPlay,
						Playback: &PlaybackRequest{
							Anime:     *m.selectedAnime,
							Episode:   m.subEpisodes[idx],
							Untracked: m.searchProvider,
						},
					}
					return m, tea.Quit
				}
				m.subCursor = idx
			}
		}
	case msg.X < epW*2:
		m.browseFocus = FocusDubList
		m.searchInput.Blur()
		m.browseInfo.Blur()
		dubStart := scrollWindow(m.dubCursor, epRowsVisible, len(m.dubEpisodes))
		if epRowOffset >= 0 && epRowOffset < epRowsVisible {
			idx := dubStart + epRowOffset
			if idx >= 0 && idx < len(m.dubEpisodes) {
				if idx == m.dubCursor && m.selectedAnime != nil {
					m.result = ActionResult{
						Kind: ActionPlay,
						Playback: &PlaybackRequest{
							Anime:     *m.selectedAnime,
							Episode:   m.dubEpisodes[idx],
							Untracked: m.searchProvider,
						},
					}
					return m, tea.Quit
				}
				m.dubCursor = idx
			}
		}
	default:
		m.browseFocus = FocusInfoBox
		m.searchInput.Blur()
		m.browseInfo.Focus()
	}
	return m, nil
}
