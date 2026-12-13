package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

// NowPlayingAction describes an explicit user exit action from the Now Playing screen.
type NowPlayingAction int

const (
	NowPlayingNone NowPlayingAction = iota
	NowPlayingNext
	NowPlayingStop
)

// NowPlayingOptions configures the live terminal Now Playing card while MPV runs.
type NowPlayingOptions struct {
	ThemeConfigDir string
	Theme          string
	UIScale        string
	Title          string
	Episode        int
	TotalEpisodes  int
	SubOrDub       string
	Quality        string
	Provider       string
	TrackerLabel   string
	DRPStatus      string
	PrivateMode    bool
	SkipOp         bool
	SkipEd         bool
	Keys           KeyBindings

	OnTogglePause func()
	OnSeek        func(deltaSec int)
	OnAdjustSpeed func(delta float64)
	OnSkipSegment func()
	OnUserExit    func(action NowPlayingAction)
}

// NowPlayingUpdateMsg pushes live MPV telemetry or status toasts into NowPlayingModel.
type NowPlayingUpdateMsg struct {
	Episode       int
	TotalEpisodes int
	PositionSec   int
	DurationSec   int
	Paused        bool
	Speed         float64
	Started       bool
	OpStart       int
	OpEnd         int
	EdStart       int
	EdEnd         int
	Provider      string
	StatusText    string
	DRPStatus     string
	Toast         string
	ToastOnly     bool
}

// NowPlayingExitMsg signals that external playback ended (e.g. user closed player window).
type NowPlayingExitMsg struct{}

// NowPlayingResult is returned when the Now Playing Bubble Tea program exits.
type NowPlayingResult struct {
	Action NowPlayingAction
}

// NowPlayingModel renders the centered, theme-matched playback controller UI.
type NowPlayingModel struct {
	opts       NowPlayingOptions
	styles     theme.Styles
	spinner    spinner.Model
	progress   progress.Model
	episode    int
	totalEps   int
	posSec     int
	durSec     int
	paused     bool
	speed      float64
	started    bool
	statusText string
	opStart    int
	opEnd      int
	edStart    int
	edEnd      int
	drpStatus  string
	toast      string
	result     NowPlayingResult
	width      int
	height     int
}

// NewNowPlayingModel constructs a NowPlayingModel seeded with initial episode info.
func NewNowPlayingModel(opts NowPlayingOptions) NowPlayingModel {
	ep := opts.Episode
	if ep < 1 {
		ep = 1
	}
	mode := strings.ToUpper(strings.TrimSpace(opts.SubOrDub))
	if mode != "DUB" {
		mode = "SUB"
	}
	opts.SubOrDub = mode
	opts.Keys = opts.Keys.WithDefaults()
	if strings.TrimSpace(opts.Title) == "" {
		opts.Title = "Kaidy Playback"
	}
	if strings.TrimSpace(opts.DRPStatus) == "" {
		opts.DRPStatus = "OFF"
	}
	if strings.TrimSpace(opts.TrackerLabel) == "" {
		opts.TrackerLabel = "Local"
	}

	styles := theme.LoadScaled(opts.ThemeConfigDir, opts.Theme, opts.UIScale)

	prog := progress.New(progress.WithDefaultGradient())
	prog.ShowPercentage = false
	prog.Width = 52

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.Spinner

	return NowPlayingModel{
		opts:       opts,
		styles:     styles,
		spinner:    sp,
		progress:   prog,
		episode:    ep,
		totalEps:   opts.TotalEpisodes,
		speed:      1.0,
		statusText: "RESOLVING STREAM...",
		drpStatus:  opts.DRPStatus,
		result:     NowPlayingResult{Action: NowPlayingNone},
		width:      100,
		height:     30,
	}
}

// Init implements tea.Model.
func (m NowPlayingModel) Init() tea.Cmd {
	if !m.started {
		return m.spinner.Tick
	}
	return nil
}

// Result returns the user's exit action from NowPlayingModel.
func (m NowPlayingModel) Result() NowPlayingResult { return m.result }

func (m NowPlayingModel) runCallback(fn func()) tea.Cmd {
	if fn == nil {
		return nil
	}
	return func() tea.Msg {
		fn()
		return nil
	}
}

// Update handles live MPV telemetry updates and playback control keybindings.
func (m NowPlayingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case spinner.TickMsg:
		if m.started {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case NowPlayingExitMsg:
		m.result = NowPlayingResult{Action: NowPlayingNone}
		return m, tea.Quit
	case NowPlayingUpdateMsg:
		if msg.Toast != "" {
			m.toast = msg.Toast
		}
		if st := strings.TrimSpace(msg.StatusText); st != "" {
			m.statusText = st
		}
		if prov := strings.TrimSpace(msg.Provider); prov != "" {
			m.opts.Provider = prov
		}
		if msg.ToastOnly {
			return m, nil
		}
		if msg.Episode > 0 {
			m.episode = msg.Episode
		}
		if msg.TotalEpisodes > 0 {
			m.totalEps = msg.TotalEpisodes
		}
		if msg.PositionSec >= 0 {
			m.posSec = msg.PositionSec
		}
		if msg.DurationSec >= 0 {
			m.durSec = msg.DurationSec
		}
		m.paused = msg.Paused
		if msg.Speed > 0 {
			m.speed = msg.Speed
		}
		m.started = msg.Started
		m.opStart = msg.OpStart
		m.opEnd = msg.OpEnd
		m.edStart = msg.EdStart
		m.edEnd = msg.EdEnd
		if strings.TrimSpace(msg.DRPStatus) != "" {
			m.drpStatus = msg.DRPStatus
		}
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		switch {
		case key == "ctrl+c" || key == "q" || key == "esc" || key == "h":
			m.result = NowPlayingResult{Action: NowPlayingStop}
			if m.opts.OnUserExit != nil {
				act := m.result.Action
				return m, func() tea.Msg {
					m.opts.OnUserExit(act)
					return nil
				}
			}
			return m, tea.Quit
		case key == m.opts.Keys.NowPlayNext:
			m.result = NowPlayingResult{Action: NowPlayingNext}
			if m.opts.OnUserExit != nil {
				act := m.result.Action
				return m, func() tea.Msg {
					m.opts.OnUserExit(act)
					return nil
				}
			}
			return m, tea.Quit
		case key == " " || key == m.opts.Keys.NowPlayPause:
			m.paused = !m.paused
			if m.paused {
				m.toast = "Paused"
			} else {
				m.toast = "Resumed"
			}
			return m, m.runCallback(m.opts.OnTogglePause)
		case key == "left":
			m.toast = "Seek -10s"
			if m.opts.OnSeek != nil {
				return m, m.runCallback(func() { m.opts.OnSeek(-10) })
			}
		case key == "right":
			m.toast = "Seek +10s"
			if m.opts.OnSeek != nil {
				return m, m.runCallback(func() { m.opts.OnSeek(10) })
			}
		case key == "[":
			m.toast = "Speed -0.25x"
			if m.opts.OnAdjustSpeed != nil {
				return m, m.runCallback(func() { m.opts.OnAdjustSpeed(-0.25) })
			}
		case key == "]":
			m.toast = "Speed +0.25x"
			if m.opts.OnAdjustSpeed != nil {
				return m, m.runCallback(func() { m.opts.OnAdjustSpeed(0.25) })
			}
		case key == m.opts.Keys.NowPlaySkip:
			m.toast = "Skipped segment"
			return m, m.runCallback(m.opts.OnSkipSegment)
		}
	}
	return m, nil
}

// View renders the themed centered Now Playing terminal dashboard.
func (m NowPlayingModel) View() string {
	boxW := 74
	if m.width-6 < boxW {
		boxW = m.width - 6
	}
	if boxW < 42 {
		boxW = 42
	}
	innerW := boxW - 6

	statusBadge := m.styles.BadgeNew.Render("▶ PLAYING")
	if !m.started {
		lbl := strings.TrimSpace(m.statusText)
		if lbl == "" {
			lbl = "BUFFERING..."
		}
		statusBadge = m.styles.Warning.Render(m.spinner.View() + " " + lbl)
	} else if m.paused {
		statusBadge = m.styles.Accent.Render("⏸ PAUSED")
	}

	headerLeft := m.styles.PaneTitle.Render("KAIDY · NOW PLAYING")
	if m.opts.PrivateMode {
		headerLeft = lipgloss.JoinHorizontal(lipgloss.Center, headerLeft, " ", m.styles.Warning.Render("[PRIVATE · -nh]"))
	}
	gap := innerW - lipgloss.Width(headerLeft) - lipgloss.Width(statusBadge)
	if gap < 1 {
		gap = 1
	}
	headerRow := headerLeft + strings.Repeat(" ", gap) + statusBadge

	epLabel := fmt.Sprintf("Episode %d", m.episode)
	if m.totalEps > 0 {
		epLabel = fmt.Sprintf("Episode %d / %d", m.episode, m.totalEps)
	}
	var subParts []string
	subParts = append(subParts, epLabel, m.opts.SubOrDub)
	if q := strings.TrimSpace(m.opts.Quality); q != "" {
		subParts = append(subParts, q)
	}
	if p := strings.TrimSpace(m.opts.Provider); p != "" {
		subParts = append(subParts, p)
	}

	ratio := 0.0
	pctInt := 0
	if m.durSec > 0 && m.posSec >= 0 {
		ratio = float64(m.posSec) / float64(m.durSec)
		if ratio < 0 {
			ratio = 0
		} else if ratio > 1 {
			ratio = 1
		}
		pctInt = int(ratio*100 + 0.5)
	}
	m.progress.Width = maxInt(20, innerW-2)

	durClock := "--:--"
	if m.durSec > 0 {
		durClock = formatPostPlayClock(m.durSec)
	}
	timeRow := fmt.Sprintf("%s / %s  (%d%%)   ·   Speed %.2fx",
		formatPostPlayClock(m.posSec), durClock, pctInt, m.speed)

	skipStr := "OFF"
	if m.opts.SkipOp || m.opts.SkipEd {
		var parts []string
		if m.opts.SkipOp {
			if m.opEnd > m.opStart {
				parts = append(parts, fmt.Sprintf("OP %s-%s", formatPostPlayClock(m.opStart), formatPostPlayClock(m.opEnd)))
			} else {
				parts = append(parts, "OP")
			}
		}
		if m.opts.SkipEd {
			if m.edEnd > m.edStart {
				parts = append(parts, fmt.Sprintf("ED %s-%s", formatPostPlayClock(m.edStart), formatPostPlayClock(m.edEnd)))
			} else {
				parts = append(parts, "ED")
			}
		}
		skipStr = strings.Join(parts, " · ")
	}

	metaRow := fmt.Sprintf("Discord RPC: %s   ·   Tracker: %s", m.drpStatus, m.opts.TrackerLabel)
	skipRow := fmt.Sprintf("AniSkip: %s", skipStr)

	lines := []string{
		headerRow,
		"",
		m.styles.Foreground.Bold(true).Render(truncateDisplayWidth(m.opts.Title, innerW)),
		m.styles.Accent.Render(truncateDisplayWidth(strings.Join(subParts, " · "), innerW)),
		"",
		m.progress.ViewAs(ratio),
		m.styles.Foreground.Render(truncateDisplayWidth(timeRow, innerW)),
		"",
		m.styles.Muted.Render(truncateDisplayWidth(metaRow, innerW)),
		m.styles.Muted.Render(truncateDisplayWidth(skipRow, innerW)),
	}

	if strings.TrimSpace(m.toast) != "" {
		lines = append(lines, "", m.styles.Download.Render(truncateDisplayWidth("› "+m.toast, innerW)))
	}

	controls := fmt.Sprintf("Space/%s: pause · ←/→: ±10s · [/]: speed · %s: skip · %s: next · Esc/q: menu",
		m.opts.Keys.NowPlayPause, m.opts.Keys.NowPlaySkip, m.opts.Keys.NowPlayNext)
	lines = append(lines, "", m.styles.Muted.Render(truncateDisplayWidth(controls, innerW)))

	box := m.styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}
