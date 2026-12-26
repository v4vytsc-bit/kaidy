package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type playbackStage int

const (
	playbackStageNowPlaying playbackStage = iota
	playbackStageTransition
	playbackStagePostPlay
)

// PlaybackPreparingPostPlayMsg transitions the session UI into a themed closing/loading state
// without leaving alt-screen, preventing any underlying terminal shell flash.
type PlaybackPreparingPostPlayMsg struct {
	Notice string
}

// PlaybackShowPostPlayMsg transitions seamlessly from NowPlaying into the Post-Playback prompt.
type PlaybackShowPostPlayMsg struct {
	Options PostPlayOptions
}

// PlaybackSessionExitMsg closes the unified playback session program with an explicit result.
type PlaybackSessionExitMsg struct {
	Result PostPlayResult
}

// PlaybackSessionModel runs NowPlaying -> transition -> PostPlay inside one alt-screen Bubble Tea program.
type PlaybackSessionModel struct {
	stage      playbackStage
	styles     theme.Styles
	spinner    spinner.Model
	np         NowPlayingModel
	pp         PostPlayModel
	ppResult   PostPlayResult
	notice     string
	width      int
	height     int
}

// NewPlaybackSessionModel creates a unified playback session UI starting in NowPlaying.
func NewPlaybackSessionModel(npOpts NowPlayingOptions) PlaybackSessionModel {
	styles := theme.LoadScaled(npOpts.ThemeConfigDir, npOpts.Theme, npOpts.UIScale)
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = styles.Spinner
	return PlaybackSessionModel{
		stage:    playbackStageNowPlaying,
		styles:   styles,
		spinner:  sp,
		np:       NewNowPlayingModel(npOpts),
		ppResult: PostPlayResult{Action: PostPlayHome},
		notice:   "Closing player...",
		width:    100,
		height:   32,
	}
}

// Init implements tea.Model.
func (m PlaybackSessionModel) Init() tea.Cmd {
	return m.np.Init()
}

// Result returns the final PostPlayResult chosen by the user (or sent by host logic).
func (m PlaybackSessionModel) Result() PostPlayResult {
	if m.stage == playbackStagePostPlay {
		return m.pp.Result()
	}
	return m.ppResult
}

// Update routes lifecycle messages and user input across playback and post-playback stages.
func (m PlaybackSessionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		npNext, npCmd := m.np.Update(msg)
		if npM, ok := npNext.(NowPlayingModel); ok {
			m.np = npM
		}
		if m.stage == playbackStagePostPlay {
			ppNext, ppCmd := m.pp.Update(msg)
			if ppM, ok := ppNext.(PostPlayModel); ok {
				m.pp = ppM
			}
			return m, tea.Batch(npCmd, ppCmd)
		}
		return m, npCmd

	case PlaybackPreparingPostPlayMsg:
		if m.stage == playbackStagePostPlay {
			return m, nil
		}
		m.stage = playbackStageTransition
		if n := strings.TrimSpace(msg.Notice); n != "" {
			m.notice = n
		} else {
			m.notice = "Closing player..."
		}
		return m, m.spinner.Tick

	case PlaybackShowPostPlayMsg:
		m.pp = NewPostPlayModel(msg.Options)
		if m.width > 0 && m.height > 0 {
			m.pp.width = m.width
			m.pp.height = m.height
		}
		m.stage = playbackStagePostPlay
		return m, nil

	case PlaybackSessionExitMsg:
		m.ppResult = msg.Result
		return m, tea.Quit

	case spinner.TickMsg:
		switch m.stage {
		case playbackStageNowPlaying:
			npNext, cmd := m.np.Update(msg)
			if npM, ok := npNext.(NowPlayingModel); ok {
				m.np = npM
			}
			return m, cmd
		case playbackStageTransition:
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		default:
			return m, nil
		}

	case NowPlayingUpdateMsg:
		npNext, cmd := m.np.Update(msg)
		if npM, ok := npNext.(NowPlayingModel); ok {
			m.np = npM
		}
		return m, cmd

	case NowPlayingExitMsg:
		if m.stage == playbackStageNowPlaying {
			m.stage = playbackStageTransition
			m.notice = "Loading options..."
			return m, m.spinner.Tick
		}
		return m, nil
	}

	switch m.stage {
	case playbackStageNowPlaying:
		if keyMsg, ok := msg.(tea.KeyMsg); ok {
			key := keyMsg.String()
			nextKey := strings.TrimSpace(m.np.opts.Keys.NowPlayNext)
			if nextKey == "" {
				nextKey = "n"
			}
			switch {
			case key == "ctrl+c" || key == "q" || key == "esc" || key == "h":
				m.stage = playbackStageTransition
				m.notice = "Stopping player..."
				npNext, cmd := m.np.Update(keyMsg)
				if npM, ok := npNext.(NowPlayingModel); ok {
					m.np = npM
				}
				return m, tea.Batch(cmd, m.spinner.Tick)
			case key == nextKey:
				m.stage = playbackStageTransition
				if m.np.totalEps > 0 && m.np.episode >= m.np.totalEps {
					m.notice = "Loading related anime..."
				} else {
					m.notice = "Loading next episode..."
				}
				npNext, cmd := m.np.Update(keyMsg)
				if npM, ok := npNext.(NowPlayingModel); ok {
					m.np = npM
				}
				return m, tea.Batch(cmd, m.spinner.Tick)
			}
		}
		npNext, cmd := m.np.Update(msg)
		if npM, ok := npNext.(NowPlayingModel); ok {
			m.np = npM
		}
		return m, cmd

	case playbackStageTransition:
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "ctrl+c" {
			m.ppResult = PostPlayResult{Action: PostPlayQuit}
			return m, tea.Quit
		}
		return m, nil

	case playbackStagePostPlay:
		ppNext, cmd := m.pp.Update(msg)
		if ppM, ok := ppNext.(PostPlayModel); ok {
			m.pp = ppM
			m.ppResult = ppM.Result()
		}
		return m, cmd
	}

	return m, nil
}

// View renders whichever playback stage is currently active inside alt-screen.
func (m PlaybackSessionModel) View() string {
	switch m.stage {
	case playbackStagePostPlay:
		return m.pp.View()
	case playbackStageTransition:
		boxW := 52
		if m.width-6 < boxW {
			boxW = m.width - 6
		}
		if boxW < 34 {
			boxW = 34
		}
		innerW := boxW - 6
		body := lipgloss.JoinVertical(
			lipgloss.Left,
			m.styles.PaneTitle.Render("KAIDY"),
			"",
			m.styles.Warning.Render(truncateDisplayWidth(m.spinner.View()+" "+m.notice, innerW)),
		)
		box := m.styles.ModalBox.Width(boxW).Render(body)
		return m.styles.PaintCanvas(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box), m.width, m.height)
	default:
		return m.styles.PaintCanvas(m.np.View(), m.width, m.height)
	}
}
