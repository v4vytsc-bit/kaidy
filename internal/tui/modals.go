package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type actionOption struct {
	id    string
	label string
}

type actionModal struct {
	item    AnimeItem
	cursor  int
	options []actionOption
}

// truncateDisplayWidth truncates s cleanly so its rendered cell width never exceeds maxCells.
func truncateDisplayWidth(s string, maxCells int) string {
	if maxCells <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxCells {
		return s
	}
	if maxCells <= 1 {
		return "…"
	}
	var out strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw+1 > maxCells {
			break
		}
		out.WriteRune(r)
		w += rw
	}
	out.WriteRune('…')
	return out.String()
}

func formatListStatusDisplay(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "CURRENT", "WATCHING":
		return "WATCHING"
	case "REPEATING", "REWATCHING":
		return "REWATCHING"
	case "PLANNING":
		return "PLANNING"
	case "COMPLETED":
		return "COMPLETED"
	case "PAUSED":
		return "PAUSED"
	case "DROPPED":
		return "DROPPED"
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func normalizeListStatusAPI(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "WATCHING", "CURRENT":
		return "CURRENT"
	case "REWATCHING", "REPEATING":
		return "REPEATING"
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func formatResumeClock(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func newActionModal(item AnimeItem, defaultMode string) *actionModal {
	nextEp := item.Progress + 1
	if item.TotalEpisodes > 0 && nextEp > item.TotalEpisodes {
		nextEp = item.TotalEpisodes
	}
	if nextEp < 1 {
		nextEp = 1
	}
	if defaultMode != "dub" {
		defaultMode = "sub"
	}
	altMode := "dub"
	if defaultMode == "dub" {
		altMode = "sub"
	}
	modeTag := strings.ToUpper(defaultMode)
	altTag := strings.ToUpper(altMode)

	watchLabel := fmt.Sprintf("▶  Watch Episode 1 (%s)", modeTag)
	targetEp := nextEp
	if item.ResumeEpisode > 0 && item.ResumeSeconds > 5 {
		targetEp = item.ResumeEpisode
		watchLabel = fmt.Sprintf("▶  Continue Ep %d (from %s · %s)", item.ResumeEpisode, formatResumeClock(item.ResumeSeconds), modeTag)
	} else if item.Progress > 0 {
		watchLabel = fmt.Sprintf("▶  Continue Ep %d (%s)", nextEp, modeTag)
	}

	opts := []actionOption{
		{id: "watch", label: watchLabel},
		{id: "episodes", label: "≡  Pick Episode (Sub / Dub)"},
		{id: "edit", label: "✎  Edit Entry (Status, Eps, Score, Dates)"},
		{id: "watch_alt", label: fmt.Sprintf("»  Watch Alternate Audio (Ep %d · %s)", targetEp, altTag)},
		{id: "inc_progress", label: fmt.Sprintf("+  Mark Episode %d Watched (+1 Progress)", nextEp)},
	}
	if len(item.Related) > 0 {
		opts = append(opts, actionOption{
			id:    "related",
			label: fmt.Sprintf("◈  Related Anime (%d)", len(item.Related)),
		})
	}
	opts = append(opts,
		actionOption{id: "download", label: fmt.Sprintf("↓  Download Next Episode (Ep %d · %s)", nextEp, modeTag)},
		actionOption{id: "remap", label: "↻  Remap Streaming Provider"},
		actionOption{id: "browser", label: "↗  Open on AniList / MyAnimeList"},
		actionOption{id: "close", label: "✕  Close"},
	)

	return &actionModal{
		item:    item,
		cursor:  0,
		options: opts,
	}
}

func (m *actionModal) withCoverToggle(restricted, hidden bool) *actionModal {
	if m == nil || !restricted {
		return m
	}
	label := "◎  Hide Restricted Cover (v)"
	if hidden {
		label = "◎  View Hidden Cover (v)"
	}
	opt := actionOption{id: "toggle_cover", label: label}
	if n := len(m.options); n > 0 && m.options[n-1].id == "close" {
		m.options = append(m.options[:n-1], opt, m.options[n-1])
	} else {
		m.options = append(m.options, opt)
	}
	return m
}

func (m *actionModal) visibleCount(height int) int {
	// Outer modal height = 9 chrome lines + visible options.
	avail := height - 11
	if avail < 5 {
		avail = 5
	}
	if avail > len(m.options) {
		return len(m.options)
	}
	return avail
}

func (m *actionModal) render(styles theme.Styles, width, height int) string {
	boxW := 70
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 40 {
		boxW = 40
	}
	innerW := boxW - 6

	epStr := "?"
	if m.item.TotalEpisodes > 0 {
		epStr = fmt.Sprintf("%d", m.item.TotalEpisodes)
	}
	st := formatListStatusDisplay(m.item.ListStatus)
	if strings.TrimSpace(m.item.ListStatus) == "" && strings.TrimSpace(m.item.ListCategory) != "" {
		st = formatListStatusDisplay(m.item.ListCategory)
	}
	scoreStr := "-"
	if m.item.Score > 0 {
		scoreStr = fmt.Sprintf("%.1f/10", m.item.Score)
	}

	titleLine := truncateDisplayWidth(m.item.DisplayTitle(), innerW)
	metaLine := truncateDisplayWidth(fmt.Sprintf("%s  ·  Ep %d / %s  ·  Score %s  ·  Rewatches %d",
		st, m.item.Progress, epStr, scoreStr, m.item.Repeat), innerW)

	lines := []string{
		styles.PaneTitle.Render(titleLine),
		styles.Muted.Render(metaLine),
		"",
	}

	visible := m.visibleCount(height)
	start := scrollWindow(m.cursor, visible, len(m.options))
	end := minInt(len(m.options), start+visible)
	for i := start; i < end; i++ {
		opt := m.options[i]
		numStr := fmt.Sprintf("%2d", i+1)
		if i == 9 {
			numStr = " 0"
		}
		row := truncateDisplayWidth(fmt.Sprintf("%s. %s", numStr, opt.label), innerW)
		if i == m.cursor {
			lines = append(lines, styles.TableSelected.Width(innerW).Render(row))
		} else {
			lines = append(lines, styles.Foreground.Width(innerW).Render(row))
		}
	}

	footer := truncateDisplayWidth("↑/↓ or 1-0: choose  •  Enter/Click: confirm  •  Esc: close", innerW)
	lines = append(lines, "", styles.Muted.Render(footer))
	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

var editStatuses = []string{"WATCHING", "PLANNING", "COMPLETED", "PAUSED", "DROPPED", "REWATCHING"}

type editModal struct {
	item        AnimeItem
	fieldIdx    int // 0=Status, 1=Episodes, 2=Score, 3=Rewatches, 4=StartDate, 5=FinishDate, 6=Save, 7=Cancel
	status      string
	progress    int
	score       float64
	repeat      int
	startedAt   DateValue
	completedAt DateValue
	epBuffer    string
}

func newEditModal(item AnimeItem) *editModal {
	rawStatus := strings.TrimSpace(item.ListStatus)
	if rawStatus == "" {
		rawStatus = strings.TrimSpace(item.ListCategory)
	}
	st := formatListStatusDisplay(rawStatus)
	return &editModal{
		item:        item,
		fieldIdx:    1, // start focused on Episodes Watched for rapid +/-
		status:      st,
		progress:    item.Progress,
		score:       item.Score,
		repeat:      item.Repeat,
		startedAt:   item.StartedAt,
		completedAt: item.CompletedAt,
	}
}

func (e *editModal) toUpdate() TrackerEntryUpdate {
	return TrackerEntryUpdate{
		AnilistID:     e.item.AnilistID,
		MalID:         e.item.MalID,
		Title:         e.item.DisplayTitle(),
		Status:        normalizeListStatusAPI(e.status),
		Progress:      e.progress,
		TotalEpisodes: e.item.TotalEpisodes,
		Score:         e.score,
		Repeat:        e.repeat,
		StartedAt:     e.startedAt,
		CompletedAt:   e.completedAt,
	}
}

func (e *editModal) clampProgress(p int) int {
	if p < 0 {
		p = 0
	}
	if e.item.TotalEpisodes > 0 && p > e.item.TotalEpisodes {
		p = e.item.TotalEpisodes
	}
	return p
}

func (e *editModal) stepProgress(delta int) {
	e.epBuffer = ""
	e.progress = e.clampProgress(e.progress + delta)
	if e.item.TotalEpisodes > 0 && e.progress == e.item.TotalEpisodes && formatListStatusDisplay(e.status) == "WATCHING" {
		e.status = "COMPLETED"
		if e.completedAt.IsZero() {
			e.completedAt = TodayDate()
		}
	}
}

func (e *editModal) stepStatus(delta int) {
	cur := 0
	for i, s := range editStatuses {
		if s == e.status {
			cur = i
			break
		}
	}
	next := (cur + delta + len(editStatuses)) % len(editStatuses)
	e.status = editStatuses[next]
}

func (e *editModal) stepScore(delta float64) {
	s := e.score + delta
	if s < 0 {
		s = 0
	}
	if s > 10 {
		s = 10
	}
	// Keep clean 0.5 increments.
	e.score = float64(int(s*2+0.5)) / 2
}

func (e *editModal) stepRepeat(delta int) {
	r := e.repeat + delta
	if r < 0 {
		r = 0
	}
	e.repeat = r
}

func stepDate(d DateValue, deltaDays int) DateValue {
	if d.IsZero() {
		return TodayDate()
	}
	t := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.Local).AddDate(0, 0, deltaDays)
	return DateValue{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
}

// handleKey processes keyboard input for editModal; returns (saveRequested, closed).
func (e *editModal) handleKey(msg tea.KeyMsg) (save bool, closeModal bool) {
	key := msg.String()
	switch key {
	case "esc":
		return false, true
	case "ctrl+s", "s":
		return true, true
	case "up", "k":
		e.epBuffer = ""
		if e.fieldIdx > 0 {
			e.fieldIdx--
		}
		return false, false
	case "down", "j", "tab":
		e.epBuffer = ""
		if e.fieldIdx < 7 {
			e.fieldIdx++
		} else {
			e.fieldIdx = 0
		}
		return false, false
	case "shift+tab":
		e.epBuffer = ""
		if e.fieldIdx > 0 {
			e.fieldIdx--
		} else {
			e.fieldIdx = 7
		}
		return false, false
	case "enter":
		switch e.fieldIdx {
		case 6: // Save button
			return true, true
		case 7: // Cancel button
			return false, true
		case 0:
			e.stepStatus(1)
		case 4:
			if e.startedAt.IsZero() {
				e.startedAt = TodayDate()
			}
		case 5:
			if e.completedAt.IsZero() {
				e.completedAt = TodayDate()
			}
		default:
			if e.fieldIdx < 6 {
				e.fieldIdx++
			}
		}
		return false, false
	}

	switch e.fieldIdx {
	case 0: // Status
		switch key {
		case "left", "h", "-":
			e.stepStatus(-1)
		case "right", "l", "+", "=", " ":
			e.stepStatus(1)
		}
	case 1: // Episodes Watched
		switch key {
		case "left", "h", "-":
			e.stepProgress(-1)
		case "right", "l", "+", "=":
			e.stepProgress(1)
		case "[":
			e.stepProgress(-5)
		case "]":
			e.stepProgress(5)
		case "backspace":
			if len(e.epBuffer) > 0 {
				e.epBuffer = e.epBuffer[:len(e.epBuffer)-1]
				if e.epBuffer == "" {
					e.progress = 0
				} else {
					var v int
					fmt.Sscanf(e.epBuffer, "%d", &v)
					e.progress = e.clampProgress(v)
				}
			} else {
				e.progress = 0
			}
		default:
			if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
				if len(e.epBuffer) < 5 {
					e.epBuffer += key
					var v int
					fmt.Sscanf(e.epBuffer, "%d", &v)
					e.progress = e.clampProgress(v)
				}
			}
		}
	case 2: // Score
		switch key {
		case "left", "h", "-":
			e.stepScore(-0.5)
		case "right", "l", "+", "=":
			e.stepScore(0.5)
		case "0", "backspace", "c":
			e.score = 0
		}
	case 3: // Rewatches
		switch key {
		case "left", "h", "-":
			e.stepRepeat(-1)
		case "right", "l", "+", "=":
			e.stepRepeat(1)
		case "0", "backspace", "c":
			e.repeat = 0
		}
	case 4: // Start Date
		switch key {
		case "t":
			e.startedAt = TodayDate()
		case "left", "h", "-":
			e.startedAt = stepDate(e.startedAt, -1)
		case "right", "l", "+", "=":
			e.startedAt = stepDate(e.startedAt, 1)
		case "backspace", "c":
			e.startedAt = DateValue{}
		}
	case 5: // Finish Date
		switch key {
		case "t":
			e.completedAt = TodayDate()
		case "left", "h", "-":
			e.completedAt = stepDate(e.completedAt, -1)
		case "right", "l", "+", "=":
			e.completedAt = stepDate(e.completedAt, 1)
		case "backspace", "c":
			e.completedAt = DateValue{}
		}
	}

	return false, false
}

func (e *editModal) render(styles theme.Styles, width, height int) string {
	boxW := 70
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 42 {
		boxW = 42
	}
	innerW := boxW - 6

	epTotal := "?"
	if e.item.TotalEpisodes > 0 {
		epTotal = fmt.Sprintf("%d", e.item.TotalEpisodes)
	}
	scoreVal := "Not scored"
	if e.score > 0 {
		scoreVal = fmt.Sprintf("%.1f / 10", e.score)
	}

	rows := []struct {
		label string
		val   string
		hint  string
	}{
		{"Status", fmt.Sprintf("◀  %s  ▶", formatListStatusDisplay(e.status)), "←/→ cycle"},
		{"Episodes", fmt.Sprintf("−  %d / %s  +", e.progress, epTotal), "+/- or type number"},
		{"Score", fmt.Sprintf("−  %s  +", scoreVal), "+/- (0.5 step), 0 clear"},
		{"Rewatches", fmt.Sprintf("−  %d  +", e.repeat), "+/- count"},
		{"Start Date", e.startedAt.String(), "t: today • ←/→ day • c: clear"},
		{"Finish Date", e.completedAt.String(), "t: today • ←/→ day • c: clear"},
	}

	lines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("Edit Tracker Entry — "+e.item.DisplayTitle(), innerW)),
		styles.Muted.Render(truncateDisplayWidth("Changes sync directly to AniList / MyAnimeList", innerW)),
		"",
	}

	for i, r := range rows {
		line := truncateDisplayWidth(fmt.Sprintf(" %-12s  %-22s  %s", r.label+":", r.val, r.hint), innerW)
		if i == e.fieldIdx {
			lines = append(lines, styles.TableSelected.Width(innerW).Render(line))
		} else {
			lines = append(lines, styles.Foreground.Width(innerW).Render(line))
		}
	}

	lines = append(lines, "")
	saveBtn := " [ Save & Sync to Tracker ] "
	cancelBtn := " [ Cancel ] "
	if e.fieldIdx == 6 {
		saveBtn = styles.TableSelected.Render(saveBtn)
	} else {
		saveBtn = styles.Success.Render(saveBtn)
	}
	if e.fieldIdx == 7 {
		cancelBtn = styles.TableSelected.Render(cancelBtn)
	} else {
		cancelBtn = styles.Muted.Render(cancelBtn)
	}
	lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, " ", saveBtn, "   ", cancelBtn))
	lines = append(lines, "", styles.Muted.Render("↑/↓: field  •  ←/→ or +/-: adjust  •  s: save  •  Esc: cancel"))

	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

type relatedModal struct {
	parentTitle string
	nameLang    string
	items       []RelatedAnime
	cursor      int
}

func newRelatedModal(item AnimeItem, nameLang string) *relatedModal {
	return &relatedModal{
		parentTitle: item.DisplayTitleFor(nameLang),
		nameLang:    nameLang,
		items:       append([]RelatedAnime(nil), item.Related...),
		cursor:      0,
	}
}

func (r *relatedModal) visibleCount() int {
	return minInt(10, len(r.items))
}

func (r *relatedModal) render(styles theme.Styles, width, height int) string {
	boxW := 76
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 42 {
		boxW = 42
	}
	innerW := boxW - 6

	visible := r.visibleCount()
	start := scrollWindow(r.cursor, visible, len(r.items))
	end := minInt(len(r.items), start+visible)

	sub := "Select a sequel, prequel, movie, or spin-off to load episodes & details"
	if len(r.items) > visible {
		sub = fmt.Sprintf("Showing %d-%d of %d related titles — select to open in Browse", start+1, end, len(r.items))
	}
	lines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("Related Anime — "+r.parentTitle, innerW)),
		styles.Muted.Render(truncateDisplayWidth(sub, innerW)),
		"",
	}

	for i := start; i < end; i++ {
		rel := r.items[i]
		var meta []string
		if rel.Format != "" {
			meta = append(meta, rel.Format)
		}
		if lbl := UnreleasedStatusLabel(rel.Status); lbl != "" {
			meta = append(meta, lbl)
		}
		if rel.Year > 0 {
			meta = append(meta, fmt.Sprintf("%d", rel.Year))
		}
		if rel.Score > 0 {
			meta = append(meta, fmt.Sprintf("★ %.1f", rel.Score))
		}
		suffix := ""
		if len(meta) > 0 {
			suffix = " (" + strings.Join(meta, " · ") + ")"
		}
		row := truncateDisplayWidth(fmt.Sprintf(" %d. [%s] %s%s", i+1, rel.RelationType, rel.DisplayTitle(r.nameLang), suffix), innerW)
		if i == r.cursor {
			lines = append(lines, styles.TableSelected.Width(innerW).Render(row))
		} else {
			lines = append(lines, styles.Foreground.Width(innerW).Render(row))
		}
	}

	lines = append(lines, "", styles.Muted.Render(truncateDisplayWidth("↑/↓ or 1-9: select  •  Enter / Click: open in Browse  •  Esc: close", innerW)))
	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
