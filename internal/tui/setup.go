package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

// SetupWizardOptions seeds the interactive first-time / re-run Setup Wizard.
type SetupWizardOptions struct {
	ThemeConfigDir       string
	FirstRun             bool
	TrackingRemote       string
	Player               string
	SubOrDub             string
	StreamQuality        string
	AnimeNameLanguage    string
	Theme                string
	UIScale              string
	HideMatureContent    bool
	HideRestrictedCovers bool
	DiscordPresence      bool
	DiscordDisableAdult  bool
	StartMenuIcon        bool
}

// SetupWizardResult holds the choices confirmed by the user in SetupWizard.
type SetupWizardResult struct {
	Saved                bool
	UseDefaults          bool
	Aborted              bool
	TrackingRemote       string
	Player               string
	SubOrDub             string
	StreamQuality        string
	AnimeNameLanguage    string
	Theme                string
	UIScale              string
	HideMatureContent    bool
	HideRestrictedCovers bool
	DiscordPresence      bool
	DiscordDisableAdult  bool
	StartMenuIcon        bool
}

// SetupModel is the Bubble Tea model for Kaidy's interactive setup wizard.
type SetupModel struct {
	themeConfigDir string
	firstRun       bool
	styles         theme.Styles
	state          SetupWizardResult
	cursor         int // 0..9 rows, 10 Save, 11 Secondary
	width          int
	height         int
}

const setupRowCount = 10

func normalizeSetupTracker(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return "anilist+myanimelist"
	case "anilist", "ani-list":
		return "anilist"
	case "myanimelist", "mal", "my-anime-list", "my_anime_list":
		return "myanimelist"
	case "anilist+myanimelist", "both", "dual":
		return "anilist+myanimelist"
	case "none", "local", "off", "disabled":
		return "none"
	default:
		return "anilist+myanimelist"
	}
}

func setupTrackerDisplayName(v string) string {
	switch normalizeSetupTracker(v) {
	case "anilist":
		return "AniList"
	case "myanimelist":
		return "MyAnimeList"
	case "none":
		return "Local Only (No Login)"
	default:
		return "AniList + MyAnimeList"
	}
}

func normalizeSetupQuality(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1080p", "1080", "fhd":
		return "1080p"
	case "720p", "720", "hd":
		return "720p"
	case "480p", "480":
		return "480p"
	case "360p", "360":
		return "360p"
	default:
		return "best"
	}
}

func setupDiscordMode(presence, disableAdult bool) string {
	if !presence {
		return "off"
	}
	if disableAdult {
		return "hide18"
	}
	return "all"
}

func setupDiscordDisplayName(presence, disableAdult bool) string {
	switch setupDiscordMode(presence, disableAdult) {
	case "hide18":
		return "ON (Hide 18+)"
	case "all":
		return "ON (All Anime)"
	default:
		return "OFF"
	}
}

func applySetupDiscordMode(state *SetupWizardResult, mode string) {
	switch mode {
	case "hide18":
		state.DiscordPresence = true
		state.DiscordDisableAdult = true
	case "all":
		state.DiscordPresence = true
		state.DiscordDisableAdult = false
	default:
		state.DiscordPresence = false
	}
}

func normalizeSetupPlayer(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "vlc":
		return "vlc"
	case "iina":
		return "iina"
	default:
		return "mpv"
	}
}

// NewSetupModel constructs an interactive Setup Wizard model seeded with opts.
func NewSetupModel(opts SetupWizardOptions) SetupModel {
	tr := normalizeSetupTracker(opts.TrackingRemote)
	subOrDub := "sub"
	if strings.EqualFold(strings.TrimSpace(opts.SubOrDub), "dub") {
		subOrDub = "dub"
	}
	state := SetupWizardResult{
		TrackingRemote:       tr,
		Player:               normalizeSetupPlayer(opts.Player),
		SubOrDub:             subOrDub,
		StreamQuality:        normalizeSetupQuality(opts.StreamQuality),
		AnimeNameLanguage:    normalizeSettingsAnimeNameLanguage(opts.AnimeNameLanguage),
		Theme:                theme.NormalizePreset(opts.Theme),
		UIScale:              theme.NormalizeScale(opts.UIScale),
		HideMatureContent:    opts.HideMatureContent,
		HideRestrictedCovers: opts.HideRestrictedCovers,
		DiscordPresence:      opts.DiscordPresence,
		DiscordDisableAdult:  opts.DiscordDisableAdult,
		StartMenuIcon:        opts.StartMenuIcon,
	}
	return SetupModel{
		themeConfigDir: opts.ThemeConfigDir,
		firstRun:       opts.FirstRun,
		styles:         theme.LoadScaled(opts.ThemeConfigDir, state.Theme, state.UIScale),
		state:          state,
		width:          100,
		height:         32,
	}
}

// Init implements tea.Model.
func (m SetupModel) Init() tea.Cmd { return nil }

// Result returns the final wizard result.
func (m SetupModel) Result() SetupWizardResult { return m.state }

func cycleSlice(cur string, vals []string, delta int) string {
	idx := 0
	for i, v := range vals {
		if v == cur {
			idx = i
			break
		}
	}
	next := (idx + delta + len(vals)) % len(vals)
	return vals[next]
}

func (m *SetupModel) stepCurrentRow(delta int) {
	switch m.cursor {
	case 0:
		m.state.TrackingRemote = cycleSlice(m.state.TrackingRemote, []string{"anilist+myanimelist", "anilist", "myanimelist", "none"}, delta)
	case 1:
		m.state.Player = cycleSlice(m.state.Player, []string{"mpv", "vlc", "iina"}, delta)
	case 2:
		if m.state.SubOrDub == "dub" {
			m.state.SubOrDub = "sub"
		} else {
			m.state.SubOrDub = "dub"
		}
	case 3:
		if m.state.AnimeNameLanguage == "romaji" {
			m.state.AnimeNameLanguage = "english"
		} else {
			m.state.AnimeNameLanguage = "romaji"
		}
	case 4:
		m.state.Theme = cycleSlice(m.state.Theme, theme.PresetNames(), delta)
		m.styles = theme.LoadScaled(m.themeConfigDir, m.state.Theme, m.state.UIScale)
	case 5:
		m.state.UIScale = cycleSlice(m.state.UIScale, []string{"normal", "large", "compact"}, delta)
		m.styles = theme.LoadScaled(m.themeConfigDir, m.state.Theme, m.state.UIScale)
	case 6:
		m.state.HideMatureContent = !m.state.HideMatureContent
	case 7:
		m.state.HideRestrictedCovers = !m.state.HideRestrictedCovers
	case 8:
		nextMode := cycleSlice(setupDiscordMode(m.state.DiscordPresence, m.state.DiscordDisableAdult), []string{"hide18", "all", "off"}, delta)
		applySetupDiscordMode(&m.state, nextMode)
	case 9:
		m.state.StartMenuIcon = !m.state.StartMenuIcon
	}
}

func (m SetupModel) focusWalkthrough() string {
	switch m.cursor {
	case 0:
		return "Tracker Account: Sync watchlists with AniList, MyAnimeList, both together, or stay Local Only (sign-in opens after saving)."
	case 1:
		return "Video Player: Choose mpv (recommended for auto-skip & playlists), vlc, or iina (macOS)."
	case 2:
		return "Preferred Audio: Default Subtitled (SUB) or Dubbed (DUB) audio when opening episodes; overridable per anime."
	case 3:
		return "Title Language: Show English or Romaji titles across Library, Related Anime, and InfoBox details."
	case 4:
		return "Theme Preset: Live preview across kaidy, catppuccin, tokyo-night, nord, and dracula (customizable in theme.yaml)."
	case 5:
		return "UI Scale (Layout): Adjusts list row spacing, padding & cover size (compact / normal / large). Terminal font zoom: Ctrl+= / Ctrl+- / Ctrl+0."
	case 6:
		return "Hide Mature Content: Filters 18+ titles from front pages and searches by default (reveal anytime via Settings or -show-mature)."
	case 7:
		return "Hide R-17+/18+ Covers: Masks R-17+, 18+, and Ecchi anime covers until you press v (or View Cover) to reveal them."
	case 8:
		return "Discord Presence: Show watching status on Discord with 18+ suppressed (ON Hide 18+), for all anime (ON All Anime), or disabled (OFF)."
	case 9:
		return "Start Menu / App Icon: Optional desktop launcher entry with Kaidy's icon (OFF by default; toggleable via -install-icon)."
	case setupRowCount:
		return "Save & Continue: Writes choices to kaidy.conf, opens tracker sign-in if selected, and launches Kaidy."
	case setupRowCount + 1:
		if m.firstRun {
			return "Skip Login · Use Defaults: Launches Kaidy immediately in Local Only mode with default settings (login anytime in Settings)."
		}
		return "Cancel / Keep Current: Closes the wizard without changing your saved settings."
	default:
		return ""
	}
}

type setupLayout struct {
	boxW         int
	innerW       int
	padY         int
	extraGap     bool
	rowsStartRel int
	buttonRel    int
	totalH       int
}

func (m SetupModel) layoutMetrics() setupLayout {
	scale := theme.NormalizeScale(m.state.UIScale)
	targetW := 74
	padX := 2
	padY := 1
	extraGap := false
	switch scale {
	case "compact":
		targetW = 62
		padX = 1
		padY = 0
	case "large":
		targetW = 84
		padX = 3
		padY = 1
		if m.height >= 34 {
			extraGap = true
		}
	}
	boxW := targetW
	if m.width-4 < boxW {
		boxW = m.width - 4
	}
	if boxW < 46 {
		boxW = 46
	}
	innerW := boxW - 2 - padX*2
	if innerW < 36 {
		innerW = 36
	}
	// Header(1) + Intro(2) + blank(1) => rows start at relY = padY + 1(border) + 4
	rowsStartRel := 1 + padY + 4
	if extraGap {
		rowsStartRel++
	}
	// Divider(1) + info(2) + blank(1) before buttons; plus optional blank before divider
	preInfoGap := 0
	if scale != "compact" {
		preInfoGap = 1
	}
	buttonRel := rowsStartRel + setupRowCount + preInfoGap + 4
	if extraGap {
		buttonRel++
	}
	// +1(buttons) +1(blank) +1(footer) +padY +1(bottom border)
	totalH := buttonRel + 3 + padY + 1
	return setupLayout{
		boxW:         boxW,
		innerW:       innerW,
		padY:         padY,
		extraGap:     extraGap,
		rowsStartRel: rowsStartRel,
		buttonRel:    buttonRel,
		totalH:       totalH,
	}
}

func (m *SetupModel) applySecondaryAction() {
	m.state.Saved = false
	m.state.Aborted = false
	m.state.UseDefaults = m.firstRun
}

// Update handles keyboard and mouse input for the Setup Wizard.
func (m SetupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.MouseMsg:
		if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
			return m, nil
		}
		lay := m.layoutMetrics()
		topY := maxInt(0, (m.height-lay.totalH)/2)
		rowOffset := msg.Y - (topY + lay.rowsStartRel)
		if rowOffset >= 0 && rowOffset < setupRowCount {
			m.cursor = rowOffset
			m.stepCurrentRow(1)
			return m, nil
		}
		if msg.Y == topY+lay.buttonRel {
			if msg.X < m.width/2+2 {
				m.state.Saved = true
				return m, tea.Quit
			}
			m.applySecondaryAction()
			return m, tea.Quit
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.state.Saved = false
			m.state.UseDefaults = false
			m.state.Aborted = m.firstRun
			return m, tea.Quit
		case "ctrl+s", "s":
			m.state.Saved = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			} else {
				m.cursor = setupRowCount + 1
			}
		case "down", "j", "tab":
			if m.cursor < setupRowCount+1 {
				m.cursor++
			} else {
				m.cursor = 0
			}
		case "shift+tab":
			if m.cursor > 0 {
				m.cursor--
			} else {
				m.cursor = setupRowCount + 1
			}
		case "left", "h":
			if m.cursor < setupRowCount {
				m.stepCurrentRow(-1)
			} else if m.cursor == setupRowCount+1 {
				m.cursor = setupRowCount
			}
		case "right", "l", " ":
			if m.cursor < setupRowCount {
				m.stepCurrentRow(1)
			} else if m.cursor == setupRowCount {
				m.cursor = setupRowCount + 1
			} else if msg.String() == " " {
				m.applySecondaryAction()
				return m, tea.Quit
			}
		case "enter":
			switch m.cursor {
			case setupRowCount:
				m.state.Saved = true
				return m, tea.Quit
			case setupRowCount + 1:
				m.applySecondaryAction()
				return m, tea.Quit
			default:
				m.stepCurrentRow(1)
			}
		}
	}
	return m, nil
}

// View renders the theme-matched interactive Setup Wizard.
func (m SetupModel) View() string {
	lay := m.layoutMetrics()
	innerW := lay.innerW
	scale := theme.NormalizeScale(m.state.UIScale)

	rows := []struct {
		label string
		val   string
	}{
		{"Tracker Account", setupTrackerDisplayName(m.state.TrackingRemote)},
		{"Video Player", m.state.Player},
		{"Preferred Audio", strings.ToUpper(m.state.SubOrDub)},
		{"Title Language", m.state.AnimeNameLanguage},
		{"Theme Preset", m.state.Theme},
		{"UI Scale (Layout)", m.state.UIScale},
		{"Hide Mature Content", boolBadge(m.state.HideMatureContent)},
		{"Hide R-17+/18+ Covers", boolBadge(m.state.HideRestrictedCovers)},
		{"Discord Presence", setupDiscordDisplayName(m.state.DiscordPresence, m.state.DiscordDisableAdult)},
		{"Start Menu / App Icon", boolBadge(m.state.StartMenuIcon)},
	}

	lines := []string{
		m.styles.PaneTitle.Render(truncateDisplayWidth("Welcome to Kaidy — First-Time Setup", innerW)),
		m.styles.Muted.Render(truncateDisplayWidth("Choose tracker sync, player & theme before launching.", innerW)),
		m.styles.Muted.Render(truncateDisplayWidth("More settings (quality, skips, providers) live in Settings.", innerW)),
		"",
	}
	if lay.extraGap {
		lines = append(lines, "")
	}

	labelW := 23
	valW := 22
	if innerW < 54 {
		labelW = 20
		valW = 19
	}
	for i, r := range rows {
		line := truncateDisplayWidth(fmt.Sprintf(" %-*s  ◀  %-*s  ▶", labelW, r.label+":", valW, r.val), innerW)
		if i == m.cursor {
			lines = append(lines, m.styles.TableSelected.Width(innerW).Render(line))
		} else {
			lines = append(lines, m.styles.Foreground.Width(innerW).Render(line))
		}
	}

	if scale != "compact" {
		lines = append(lines, "")
	}
	lines = append(lines, m.styles.Muted.Render(strings.Repeat("─", minInt(innerW, 68))))

	wrapped := strings.Split(wrapText(m.focusWalkthrough(), innerW), "\n")
	for idx := 0; idx < 2; idx++ {
		txt := ""
		if idx < len(wrapped) {
			txt = wrapped[idx]
		}
		lines = append(lines, m.styles.Muted.Render(truncateDisplayWidth(txt, innerW)))
	}
	lines = append(lines, "")
	if lay.extraGap {
		lines = append(lines, "")
	}

	saveBtn := " [ Save & Continue ] "
	cancelBtn := " [ Cancel / Keep Current ] "
	if m.firstRun {
		cancelBtn = " [ Skip Login · Use Defaults ] "
	}
	if m.cursor == setupRowCount {
		saveBtn = m.styles.TableSelected.Render(saveBtn)
	} else {
		saveBtn = m.styles.Success.Render(saveBtn)
	}
	if m.cursor == setupRowCount+1 {
		cancelBtn = m.styles.TableSelected.Render(cancelBtn)
	} else {
		cancelBtn = m.styles.Muted.Render(cancelBtn)
	}
	lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Center, " ", saveBtn, "   ", cancelBtn))
	lines = append(lines, "", m.styles.Muted.Render(truncateDisplayWidth("↑/↓: move · ←/→/Enter: change · s: save · Esc: cancel", innerW)))

	box := m.styles.ModalBox.Width(lay.boxW).Render(strings.Join(lines, "\n"))
	return m.styles.PaintCanvas(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box), m.width, m.height)
}

// RunSetupWizard launches the interactive terminal Setup Wizard.
func RunSetupWizard(opts SetupWizardOptions) (SetupWizardResult, error) {
	p := tea.NewProgram(NewSetupModel(opts), tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if err != nil {
		return SetupWizardResult{}, err
	}
	if sm, ok := finalModel.(SetupModel); ok {
		return sm.Result(), nil
	}
	return SetupWizardResult{}, nil
}
