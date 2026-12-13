package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type discordEditorResult struct {
	Saved        bool
	Enabled      bool
	DisableAdult bool
	ClientID     string
	RPC          DiscordRPCConfig
}

type discordEditorModal struct {
	rpc           DiscordRPCConfig
	enabled       bool
	disableAdult  bool
	clientID      string
	cursor        int
	editing       bool
	input         textinput.Model
	previewPaused bool
	notice        string
}

type discordEditorRow struct {
	label  string
	isText bool
	value  func(*discordEditorModal) string
	get    func(*discordEditorModal) string
	set    func(*discordEditorModal, string)
	step   func(*discordEditorModal, int)
}

func discordPresetDisplayName(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "minimal":
		return "Minimal"
	case "private":
		return "Private"
	default:
		return "Full"
	}
}

func discordStatusLineLabel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "app":
		return "Kaidy"
	case "episode":
		return "Episode"
	default:
		return "Anime Title"
	}
}

func discordLine1Label(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "title_ep":
		return "Title + Ep"
	case "episode":
		return "Episode"
	case "custom":
		return "Custom"
	default:
		return "Title"
	}
}

func discordLine2Label(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "episode":
		return "Episode X"
	case "audio_quality":
		return "Audio & Quality"
	case "title":
		return "Title"
	case "off":
		return "Off"
	case "custom":
		return "Custom"
	default:
		return "Ep X / Y"
	}
}

func discordLine3Label(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "audio_ep":
		return "Audio + Ep"
	case "app":
		return "Kaidy"
	case "off":
		return "Off"
	case "custom":
		return "Custom"
	default:
		return "Title"
	}
}

func discordTimestampLabel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "session":
		return "Session Timer"
	case "off":
		return "Off"
	default:
		return "Episode Progress"
	}
}

func discordButtonLabel(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "anilist":
		return "View on AniList"
	case "mal":
		return "View on MAL"
	case "app":
		return "Get Kaidy"
	case "custom":
		return "Custom"
	default:
		return "Off"
	}
}

func previewTextValue(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

var discordEditorRows = []discordEditorRow{
	{
		label: "Discord Rich Presence",
		value: func(e *discordEditorModal) string { return boolBadge(e.enabled) },
		step:  func(e *discordEditorModal, _ int) { e.enabled = !e.enabled },
	},
	{
		label: "Disable DRP for 18+ Anime",
		value: func(e *discordEditorModal) string { return boolBadge(e.disableAdult) },
		step:  func(e *discordEditorModal, _ int) { e.disableAdult = !e.disableAdult },
	},
	{
		label: "Preset",
		value: func(e *discordEditorModal) string { return discordPresetDisplayName(e.rpc.Preset) },
		step: func(e *discordEditorModal, delta int) {
			next := cycleSlice(e.rpc.Preset, []string{"full", "minimal", "private"}, delta)
			// Preserve private title keywords & custom buttons across preset switches.
			privTitles := e.rpc.PrivateTitles
			cb1, cb2 := e.rpc.CustomButton1, e.rpc.CustomButton2
			e.rpc = DiscordPresetDefaults(next)
			e.rpc.PrivateTitles = privTitles
			e.rpc.CustomButton1 = cb1
			e.rpc.CustomButton2 = cb2
			e.notice = "Applied preset: " + discordPresetDisplayName(next)
		},
	},
	{
		label: "Hide Details (Private Card)",
		value: func(e *discordEditorModal) string { return boolBadge(e.rpc.HideDetails) },
		step:  func(e *discordEditorModal, _ int) { e.rpc.HideDetails = !e.rpc.HideDetails },
	},
	{
		label: "Status Line (\"Watching ...\")",
		value: func(e *discordEditorModal) string { return discordStatusLineLabel(e.rpc.StatusLine) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.StatusLine = cycleSlice(e.rpc.StatusLine, []string{"title", "app", "episode"}, delta)
		},
	},
	{
		label: "Line 1 (Bold Details)",
		value: func(e *discordEditorModal) string { return discordLine1Label(e.rpc.Line1) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Line1 = cycleSlice(e.rpc.Line1, []string{"title", "title_ep", "episode", "custom"}, delta)
		},
	},
	{
		label: "Line 2 (State)",
		value: func(e *discordEditorModal) string { return discordLine2Label(e.rpc.Line2) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Line2 = cycleSlice(e.rpc.Line2, []string{"episode_total", "episode", "audio_quality", "title", "off", "custom"}, delta)
		},
	},
	{
		label: "Line 3 (Cover Subtext)",
		value: func(e *discordEditorModal) string { return discordLine3Label(e.rpc.Line3) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Line3 = cycleSlice(e.rpc.Line3, []string{"title", "audio_ep", "app", "off", "custom"}, delta)
		},
	},
	{
		label: "Show Cover Artwork",
		value: func(e *discordEditorModal) string { return boolBadge(e.rpc.Cover) },
		step:  func(e *discordEditorModal, _ int) { e.rpc.Cover = !e.rpc.Cover },
	},
	{
		label: "Timestamps",
		value: func(e *discordEditorModal) string { return discordTimestampLabel(e.rpc.Timestamps) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Timestamps = cycleSlice(e.rpc.Timestamps, []string{"episode", "session", "off"}, delta)
		},
	},
	{
		label: "Show While Paused",
		value: func(e *discordEditorModal) string { return boolBadge(e.rpc.ShowPaused) },
		step:  func(e *discordEditorModal, _ int) { e.rpc.ShowPaused = !e.rpc.ShowPaused },
	},
	{
		label: "Pause Badge Icon",
		value: func(e *discordEditorModal) string { return boolBadge(e.rpc.PauseBadge) },
		step:  func(e *discordEditorModal, _ int) { e.rpc.PauseBadge = !e.rpc.PauseBadge },
	},
	{
		label: "Button 1",
		value: func(e *discordEditorModal) string { return discordButtonLabel(e.rpc.Button1) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Button1 = cycleSlice(e.rpc.Button1, []string{"anilist", "mal", "app", "custom", "off"}, delta)
		},
	},
	{
		label: "Button 2",
		value: func(e *discordEditorModal) string { return discordButtonLabel(e.rpc.Button2) },
		step: func(e *discordEditorModal, delta int) {
			e.rpc.Button2 = cycleSlice(e.rpc.Button2, []string{"mal", "anilist", "app", "custom", "off"}, delta)
		},
	},
	{
		label:  "Line 1 Template",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.Line1Template, "(none)") },
		get:    func(e *discordEditorModal) string { return e.rpc.Line1Template },
		set:    func(e *discordEditorModal, v string) { e.rpc.Line1Template = v },
	},
	{
		label:  "Line 2 Template",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.Line2Template, "(none)") },
		get:    func(e *discordEditorModal) string { return e.rpc.Line2Template },
		set:    func(e *discordEditorModal, v string) { e.rpc.Line2Template = v },
	},
	{
		label:  "Paused Text Template",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.PausedTemplate, "Paused · Episode {ep}") },
		get:    func(e *discordEditorModal) string { return e.rpc.PausedTemplate },
		set:    func(e *discordEditorModal, v string) { e.rpc.PausedTemplate = v },
	},
	{
		label:  "Custom Button 1 Label",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.CustomButton1.Label, "(empty)") },
		get:    func(e *discordEditorModal) string { return e.rpc.CustomButton1.Label },
		set:    func(e *discordEditorModal, v string) { e.rpc.CustomButton1.Label = v },
	},
	{
		label:  "Custom Button 1 URL",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.CustomButton1.URL, "(empty)") },
		get:    func(e *discordEditorModal) string { return e.rpc.CustomButton1.URL },
		set:    func(e *discordEditorModal, v string) { e.rpc.CustomButton1.URL = v },
	},
	{
		label:  "Custom Button 2 Label",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.CustomButton2.Label, "(empty)") },
		get:    func(e *discordEditorModal) string { return e.rpc.CustomButton2.Label },
		set:    func(e *discordEditorModal, v string) { e.rpc.CustomButton2.Label = v },
	},
	{
		label:  "Custom Button 2 URL",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.CustomButton2.URL, "(empty)") },
		get:    func(e *discordEditorModal) string { return e.rpc.CustomButton2.URL },
		set:    func(e *discordEditorModal, v string) { e.rpc.CustomButton2.URL = v },
	},
	{
		label:  "Private Titles (comma list)",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.rpc.PrivateTitles, "(none)") },
		get:    func(e *discordEditorModal) string { return e.rpc.PrivateTitles },
		set:    func(e *discordEditorModal, v string) { e.rpc.PrivateTitles = v },
	},
	{
		label:  "Discord Client ID",
		isText: true,
		value:  func(e *discordEditorModal) string { return previewTextValue(e.clientID, "(default)") },
		get:    func(e *discordEditorModal) string { return e.clientID },
		set:    func(e *discordEditorModal, v string) { e.clientID = strings.TrimSpace(v) },
	},
}

func newDiscordEditorModal(settings SettingsState, rpc DiscordRPCConfig) *discordEditorModal {
	ti := textinput.New()
	ti.CharLimit = 180
	ti.Width = 34
	cid := strings.TrimSpace(settings.DiscordClientId)
	return &discordEditorModal{
		rpc:          NormalizeDiscordRPCConfig(rpc),
		enabled:      settings.DiscordPresence,
		disableAdult: settings.DiscordDisableAdult,
		clientID:     cid,
		input:        ti,
	}
}

func (e *discordEditorModal) beginEdit() {
	if e.cursor < 0 || e.cursor >= len(discordEditorRows) {
		return
	}
	row := discordEditorRows[e.cursor]
	if !row.isText || row.get == nil {
		return
	}
	e.editing = true
	e.input.SetValue(row.get(e))
	e.input.CursorEnd()
	e.input.Focus()
}

func (e *discordEditorModal) commitEdit() {
	if !e.editing {
		return
	}
	if e.cursor >= 0 && e.cursor < len(discordEditorRows) {
		row := discordEditorRows[e.cursor]
		if row.set != nil {
			row.set(e, e.input.Value())
		}
	}
	e.editing = false
	e.input.Blur()
}

func (e *discordEditorModal) handleKey(msg tea.KeyMsg) (closed bool, res discordEditorResult, cmd tea.Cmd) {
	if e.editing {
		switch msg.String() {
		case "enter":
			e.commitEdit()
			e.notice = "Updated field (press s to save all)"
			return false, discordEditorResult{}, nil
		case "esc":
			e.editing = false
			e.input.Blur()
			return false, discordEditorResult{}, nil
		}
		e.input, cmd = e.input.Update(msg)
		return false, discordEditorResult{}, cmd
	}

	switch msg.String() {
	case "esc", "q":
		return true, discordEditorResult{Saved: false}, nil
	case "s", "ctrl+s":
		cid := strings.TrimSpace(e.clientID)
		if cid == "" {
			cid = DefaultDiscordClientID
		}
		return true, discordEditorResult{
			Saved:        true,
			Enabled:      e.enabled,
			DisableAdult: e.disableAdult,
			ClientID:     cid,
			RPC:          NormalizeDiscordRPCConfig(e.rpc),
		}, nil
	case "tab":
		e.previewPaused = !e.previewPaused
	case "r":
		e.rpc = DiscordPresetDefaults(e.rpc.Preset)
		e.notice = "Reset to " + discordPresetDisplayName(e.rpc.Preset) + " defaults"
	case "up", "k":
		if e.cursor > 0 {
			e.cursor--
		} else {
			e.cursor = len(discordEditorRows) - 1
		}
	case "down", "j":
		if e.cursor+1 < len(discordEditorRows) {
			e.cursor++
		} else {
			e.cursor = 0
		}
	case "left", "h":
		row := discordEditorRows[e.cursor]
		if !row.isText && row.step != nil {
			row.step(e, -1)
		}
	case "right", "l":
		row := discordEditorRows[e.cursor]
		if row.isText {
			e.beginEdit()
			return false, discordEditorResult{}, textinput.Blink
		}
		if row.step != nil {
			row.step(e, 1)
		}
	case "enter", " ":
		row := discordEditorRows[e.cursor]
		if row.isText {
			e.beginEdit()
			return false, discordEditorResult{}, textinput.Blink
		}
		if row.step != nil {
			row.step(e, 1)
		}
	}
	return false, discordEditorResult{}, nil
}

func (e *discordEditorModal) renderPreview(styles theme.Styles, width int) string {
	stateLabel := "Playing"
	if e.previewPaused {
		stateLabel = "Paused"
	}
	in := DiscordCardInput{
		Title:         "Frieren: Beyond Journey's End",
		Episode:       10,
		TotalEpisodes: 28,
		Mode:          "SUB",
		Quality:       "1080p",
		CoverURL:      "https://anilist.co/img/icons/icon.svg",
		AnilistID:     154587,
		MalID:         52991,
		IsPaused:      e.previewPaused,
		PositionSec:   504,
		DurationSec:   1420,
		Enabled:       e.enabled,
		DisableAdult:  e.disableAdult,
	}
	card, ok := BuildDiscordCard(e.rpc, in)

	lines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("LIVE DISCORD PREVIEW · "+stateLabel, width)),
		styles.Muted.Render(truncateDisplayWidth("Tab: toggle Playing / Paused preview", width)),
		"",
	}

	var cardLines []string
	if !ok {
		cardLines = append(cardLines,
			styles.Warning.Render(truncateDisplayWidth("Activity Hidden", width-4)),
			styles.Muted.Render(truncateDisplayWidth(card.HiddenReason, width-4)),
		)
	} else {
		header := "WATCHING " + strings.ToUpper(card.Name)
		cardLines = append(cardLines, styles.BadgeNew.Render(truncateDisplayWidth(header, width-4)), "")

		artTag := ""
		if card.LargeImage != "" {
			if card.SmallImage != "" {
				artTag = "[ART ⏸] "
			} else {
				artTag = "[ART] "
			}
		}
		cardLines = append(cardLines, styles.Foreground.Bold(true).Render(truncateDisplayWidth(artTag+card.Details, width-4)))
		if card.State != "" {
			cardLines = append(cardLines, styles.Foreground.Render(truncateDisplayWidth(card.State, width-4)))
		}
		if card.LargeText != "" {
			cardLines = append(cardLines, styles.Muted.Render(truncateDisplayWidth(card.LargeText, width-4)))
		}

		switch card.TimestampMode {
		case "episode":
			if e.previewPaused {
				cardLines = append(cardLines, "", styles.Accent.Render("08:24 elapsed"))
			} else {
				cardLines = append(cardLines, "", styles.Accent.Render("08:24 ━━━━━─────── 23:40"))
			}
		case "session":
			cardLines = append(cardLines, "", styles.Accent.Render("08:24 elapsed"))
		}

		if len(card.Buttons) > 0 {
			var btns []string
			for _, b := range card.Buttons {
				btns = append(btns, fmt.Sprintf("[ %s ]", b.Label))
			}
			cardLines = append(cardLines, "", styles.TableHeader.Render(truncateDisplayWidth(strings.Join(btns, "  "), width-4)))
		}
	}

	previewCard := styles.PaneInactive.Width(maxInt(20, width-2)).Render(strings.Join(cardLines, "\n"))
	lines = append(lines, previewCard, "", styles.Muted.Render(truncateDisplayWidth("Tokens: {title} {ep} {total} {mode} {quality}", width)))
	if e.notice != "" {
		lines = append(lines, styles.Success.Render(truncateDisplayWidth(e.notice, width)))
	}
	return lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
}

func (e *discordEditorModal) render(styles theme.Styles, width, height int) string {
	boxW := 104
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 44 {
		boxW = 44
	}
	innerW := boxW - 6

	rowsVisible := maxInt(6, height-14)
	if rowsVisible > 16 {
		rowsVisible = 16
	}

	showPreview := innerW >= 78
	leftW := innerW
	rightW := 0
	if showPreview {
		leftW = (innerW * 55) / 100
		rightW = innerW - leftW - 3
	}

	start := scrollWindow(e.cursor, rowsVisible, len(discordEditorRows))
	end := minInt(len(discordEditorRows), start+rowsVisible)

	leftLines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("Discord Rich Presence (DRP) Settings", leftW)),
		styles.Muted.Render(truncateDisplayWidth(fmt.Sprintf("Items %d–%d of %d", start+1, end, len(discordEditorRows)), leftW)),
		"",
	}

	labelW := minInt(27, leftW/2+4)
	valW := maxInt(8, leftW-labelW-4)
	for i := start; i < end; i++ {
		r := discordEditorRows[i]
		val := r.value(e)
		if !r.isText {
			val = "◀ " + val + " ▶"
		}
		var line string
		if e.editing && i == e.cursor {
			line = fmt.Sprintf(" %-*s %s", labelW, r.label+":", e.input.View())
		} else {
			line = truncateDisplayWidth(fmt.Sprintf(" %-*s %-*s", labelW, r.label+":", valW, truncateDisplayWidth(val, valW)), leftW)
		}
		if i == e.cursor {
			leftLines = append(leftLines, styles.TableSelected.Width(leftW).Render(line))
		} else {
			leftLines = append(leftLines, styles.Foreground.Width(leftW).Render(line))
		}
	}

	leftCol := lipgloss.NewStyle().Width(leftW).Render(strings.Join(leftLines, "\n"))
	var body string
	if showPreview {
		rightCol := e.renderPreview(styles, rightW)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftCol, "   ", rightCol)
	} else {
		body = leftCol
	}

	footer := "↑/↓: select · ←/→/Enter: edit/cycle · Tab: Playing/Paused preview · r: reset · s: save · Esc: cancel"
	if e.editing {
		footer = "Editing template/text · Enter: apply · Esc: cancel edit"
	}
	content := lipgloss.JoinVertical(lipgloss.Left, body, "", styles.Muted.Render(truncateDisplayWidth(footer, innerW)))
	box := styles.ModalBox.Width(boxW).Render(content)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
