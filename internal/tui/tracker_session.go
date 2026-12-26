package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

// TrackerSessionOptions seeds the private-session tracker picker.
type TrackerSessionOptions struct {
	ThemeConfigDir string
	Theme          string
	UIScale        string
	Current        string
	Title          string
}

// TrackerSessionResult is the confirmed tracker mode for a -nh session.
type TrackerSessionResult struct {
	Mode      string
	Confirmed bool
}

type trackerSessionChoice struct {
	key   string
	label string
	hint  string
}

var trackerSessionChoices = []trackerSessionChoice{
	{key: "none", label: "No sync (nothing saved)", hint: "Nothing is saved or synced"},
	{key: "anilist", label: "AniList", hint: "Sync progress with AniList"},
	{key: "myanimelist", label: "MyAnimeList", hint: "Sync progress with MyAnimeList"},
	{key: "anilist+myanimelist", label: "AniList + MyAnimeList", hint: "Sync progress with both trackers"},
}

// TrackerSessionModel is the setup-style screen shown once for -nh sessions.
type TrackerSessionModel struct {
	title     string
	styles    theme.Styles
	scale     string
	current   string
	cursor    int
	width     int
	height    int
	confirmed bool
}

func normalizeTrackerSessionMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "anilist", "ani-list":
		return "anilist"
	case "myanimelist", "my-anime-list", "mal":
		return "myanimelist"
	case "anilist+myanimelist", "both", "dual":
		return "anilist+myanimelist"
	default:
		return "none"
	}
}

// NewTrackerSessionModel constructs the private tracker selection screen.
func NewTrackerSessionModel(opts TrackerSessionOptions) TrackerSessionModel {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "Private Session Tracker"
	}
	scale := theme.NormalizeScale(opts.UIScale)
	styles := theme.LoadScaled(opts.ThemeConfigDir, opts.Theme, scale)
	current := normalizeTrackerSessionMode(opts.Current)
	cursor := 0
	for i, choice := range trackerSessionChoices {
		if choice.key == current {
			cursor = i
			break
		}
	}
	return TrackerSessionModel{
		title:   title,
		styles:  styles,
		scale:   scale,
		current: current,
		cursor:  cursor,
		width:   100,
		height:  30,
	}
}

// Init implements tea.Model.
func (m TrackerSessionModel) Init() tea.Cmd { return nil }

// Result returns the confirmed selection; unchanged when cancelled.
func (m TrackerSessionModel) Result() TrackerSessionResult {
	mode := m.current
	if m.confirmed {
		mode = trackerSessionChoices[m.cursor].key
	}
	return TrackerSessionResult{Mode: mode, Confirmed: m.confirmed}
}

func (m TrackerSessionModel) moveCursor(delta int) TrackerSessionModel {
	m.cursor = (m.cursor + delta + len(trackerSessionChoices)) % len(trackerSessionChoices)
	return m
}

// Update handles keyboard input.
func (m TrackerSessionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.confirmed = false
			return m, tea.Quit
		case "up", "k", "shift+tab", "left", "h":
			return m.moveCursor(-1), nil
		case "down", "j", "tab", "right", "l":
			return m.moveCursor(1), nil
		case "enter", " ":
			m.confirmed = true
			return m, tea.Quit
		default:
			if len(msg.String()) == 1 {
				key := msg.String()[0]
				if key >= '1' && key <= '4' {
					m.cursor = int(key - '1')
					m.confirmed = true
					return m, tea.Quit
				}
				if target, ok := map[byte]string{
					'n': "none",
					'a': "anilist",
					'm': "myanimelist",
					'b': "anilist+myanimelist",
				}[key]; ok {
					for i, choice := range trackerSessionChoices {
						if choice.key == target {
							m.cursor = i
							break
						}
					}
					m.confirmed = true
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

// View renders the theme-matched private tracker picker.
func (m TrackerSessionModel) View() string {
	targetW := 78
	switch m.scale {
	case "compact":
		targetW = 66
	case "large":
		targetW = 86
	}
	boxW := minInt(targetW, m.width-4)
	if boxW < 40 {
		boxW = minInt(40, m.width)
	}
	innerW := boxW - m.styles.ModalBox.GetHorizontalPadding() - 2
	if innerW < 20 {
		innerW = 20
	}

	lines := []string{
		m.styles.PaneTitle.Render(truncateDisplayWidth(m.title, innerW)),
		"",
		m.styles.Muted.Render(truncateDisplayWidth("Local history and Discord presence stay off in -nh.", innerW)),
		m.styles.Muted.Render(truncateDisplayWidth("Remembered for future -nh runs. Change in Settings (T).", innerW)),
		"",
	}
	for i, choice := range trackerSessionChoices {
		line := truncateDisplayWidth(fmt.Sprintf(" %d  %-26s  %s", i+1, choice.label, choice.hint), innerW)
		if i == m.cursor {
			lines = append(lines, m.styles.TableSelected.Width(innerW).Render(line))
		} else {
			lines = append(lines, m.styles.Foreground.Width(innerW).Render(line))
		}
	}
	lines = append(lines,
		"",
		m.styles.Muted.Render(strings.Repeat("─", minInt(innerW, 68))),
		m.styles.Warning.Render(truncateDisplayWidth("Remote sync starts only after you confirm a tracker. Esc keeps the current choice.", innerW)),
		"",
		m.styles.Muted.Render(truncateDisplayWidth("↑/↓ choose · 1–4 quick pick · Enter save · Esc cancel", innerW)),
	)
	box := m.styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return m.styles.PaintCanvas(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box), m.width, m.height)
}

// RunTrackerSessionPicker launches the full-screen private tracker picker.
func RunTrackerSessionPicker(opts TrackerSessionOptions) (TrackerSessionResult, error) {
	program := tea.NewProgram(NewTrackerSessionModel(opts), tea.WithAltScreen())
	finalModel, err := program.Run()
	if err != nil {
		return TrackerSessionResult{}, err
	}
	if model, ok := finalModel.(TrackerSessionModel); ok {
		return model.Result(), nil
	}
	return TrackerSessionResult{}, nil
}
