package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

// PostPlayAction represents the user's choice after closing the player or finishing an episode.
type PostPlayAction int

const (
	PostPlayHome PostPlayAction = iota
	PostPlayBack
	PostPlayNext
	PostPlayReplay
	PostPlayRelated
	PostPlayQuit
)

// PostPlayOptions configures the interactive Post-Playback prompt.
type PostPlayOptions struct {
	ThemeConfigDir  string
	Theme           string
	UIScale         string
	Title           string
	AnimeNameLang   string
	EpisodeNumber   int
	TotalEpisodes   int
	SubOrDub        string
	WatchedSeconds  int
	DurationSeconds int
	Completed       bool
	IsLastEpisode   bool
	Related         []RelatedAnime
	HasBack         bool
	BackLabel       string
}

// PostPlayResult carries the confirmed action and optional related anime selection.
type PostPlayResult struct {
	Action  PostPlayAction
	Related *RelatedAnime
}

type postPlayOption struct {
	action  PostPlayAction
	label   string
	related *RelatedAnime
}

// PostPlayModel is the Bubble Tea model shown after player exit or episode completion.
type PostPlayModel struct {
	opts    PostPlayOptions
	styles  theme.Styles
	options []postPlayOption
	cursor  int
	result  PostPlayResult
	notice  string
	width   int
	height  int
}

func formatPostPlayClock(sec int) string {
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

func backOptionLabel(opts PostPlayOptions) string {
	lbl := strings.TrimSpace(opts.BackLabel)
	if lbl == "" {
		return "←  Back"
	}
	return "←  Back (" + lbl + ")"
}

func buildPostPlayOptions(opts PostPlayOptions) []postPlayOption {
	mode := strings.ToUpper(strings.TrimSpace(opts.SubOrDub))
	if mode != "DUB" {
		mode = "SUB"
	}
	ep := opts.EpisodeNumber
	if ep < 1 {
		ep = 1
	}

	replayLabel := fmt.Sprintf("↻  Replay Episode %d", ep)
	if !opts.Completed && opts.WatchedSeconds > 5 {
		replayLabel = fmt.Sprintf("↻  Resume Episode %d (from %s)", ep, formatPostPlayClock(opts.WatchedSeconds))
	}

	var out []postPlayOption
	if opts.IsLastEpisode {
		for i := range opts.Related {
			rel := opts.Related[i]
			var meta []string
			if rel.Format != "" {
				meta = append(meta, rel.Format)
			}
			if rel.TotalEpisodes > 0 {
				meta = append(meta, fmt.Sprintf("%d eps", rel.TotalEpisodes))
			}
			if rel.Year > 0 {
				meta = append(meta, fmt.Sprintf("%d", rel.Year))
			}
			if lbl := UnreleasedStatusLabel(rel.Status); lbl != "" {
				meta = append(meta, "["+lbl+"]")
			}
			suffix := ""
			if len(meta) > 0 {
				suffix = " (" + strings.Join(meta, " · ") + ")"
			}
			out = append(out, postPlayOption{
				action:  PostPlayRelated,
				label:   fmt.Sprintf("◈  [%s] %s%s", rel.RelationType, rel.DisplayTitle(opts.AnimeNameLang), suffix),
				related: &rel,
			})
		}
		if opts.HasBack {
			out = append(out, postPlayOption{action: PostPlayBack, label: backOptionLabel(opts)})
		}
		out = append(out,
			postPlayOption{action: PostPlayHome, label: "⌂  Back to Homepage"},
			postPlayOption{action: PostPlayReplay, label: replayLabel},
			postPlayOption{action: PostPlayQuit, label: "✕  Quit Kaidy"},
		)
		return out
	}

	out = append(out,
		postPlayOption{action: PostPlayNext, label: fmt.Sprintf("▶  Play Next Episode (Ep %d · %s)", ep+1, mode)},
		postPlayOption{action: PostPlayReplay, label: replayLabel},
	)
	if opts.HasBack {
		out = append(out, postPlayOption{action: PostPlayBack, label: backOptionLabel(opts)})
	}
	out = append(out,
		postPlayOption{action: PostPlayHome, label: "⌂  Back to Homepage"},
		postPlayOption{action: PostPlayQuit, label: "✕  Quit Kaidy"},
	)
	return out
}

// NewPostPlayModel constructs the post-playback prompt seeded with opts.
func NewPostPlayModel(opts PostPlayOptions) PostPlayModel {
	if strings.TrimSpace(opts.Title) == "" {
		opts.Title = "Playback Stopped"
	}
	return PostPlayModel{
		opts:    opts,
		styles:  theme.LoadScaled(opts.ThemeConfigDir, opts.Theme, opts.UIScale),
		options: buildPostPlayOptions(opts),
		cursor:  0,
		result:  PostPlayResult{Action: PostPlayHome},
		width:   100,
		height:  32,
	}
}

// Init implements tea.Model.
func (m PostPlayModel) Init() tea.Cmd { return nil }

// Result returns the user's selected post-playback action.
func (m PostPlayModel) Result() PostPlayResult { return m.result }

func (m *PostPlayModel) confirmIndex(idx int) (bool, tea.Cmd) {
	if idx < 0 || idx >= len(m.options) {
		return false, nil
	}
	opt := m.options[idx]
	if opt.action == PostPlayRelated && opt.related != nil && IsUnreleasedStatus(opt.related.Status) {
		m.notice = fmt.Sprintf("%s (%s) is not yet released — pick a released title or press h for Homepage.",
			opt.related.DisplayTitle(m.opts.AnimeNameLang), UnreleasedStatusLabel(opt.related.Status))
		return false, nil
	}
	m.result = PostPlayResult{
		Action:  opt.action,
		Related: opt.related,
	}
	return true, tea.Quit
}

func (m PostPlayModel) visibleCount() int {
	avail := m.height - 12
	if avail < 5 {
		avail = 5
	}
	if avail > 12 {
		avail = 12
	}
	if avail > len(m.options) {
		return len(m.options)
	}
	return avail
}

// Update handles keyboard and mouse input for PostPlayModel.
func (m PostPlayModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.MouseMsg:
		if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
			return m, nil
		}
		boxW := m.boxWidth()
		visible := m.visibleCount()
		start := scrollWindow(m.cursor, visible, len(m.options))
		end := minInt(len(m.options), start+visible)
		rowsShown := end - start
		extraNoRel := 0
		if m.opts.IsLastEpisode && len(m.opts.Related) == 0 {
			extraNoRel = 2
		}
		totalH := 9 + extraNoRel + rowsShown
		if m.notice != "" {
			totalH += 2
		}
		topY := maxInt(0, (m.height-totalH)/2)
		_ = boxW
		// Header borders/padding (2) + title(1) + sub(1) + blank(1) + extraNoRel => list starts at topY + 5 + extraNoRel
		rel := msg.Y - (topY + 5 + extraNoRel)
		if rel >= 0 && rel < rowsShown {
			m.cursor = start + rel
			if _, cmd := m.confirmIndex(m.cursor); cmd != nil {
				return m, cmd
			}
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.result = PostPlayResult{Action: PostPlayQuit}
			return m, tea.Quit
		case "b", "backspace", "esc":
			if m.opts.HasBack {
				m.result = PostPlayResult{Action: PostPlayBack}
			} else {
				m.result = PostPlayResult{Action: PostPlayHome}
			}
			return m, tea.Quit
		case "h":
			m.result = PostPlayResult{Action: PostPlayHome}
			return m, tea.Quit
		case "n":
			if !m.opts.IsLastEpisode {
				m.result = PostPlayResult{Action: PostPlayNext}
				return m, tea.Quit
			}
		case "r":
			m.result = PostPlayResult{Action: PostPlayReplay}
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			} else if len(m.options) > 0 {
				m.cursor = len(m.options) - 1
			}
			m.notice = ""
		case "down", "j", "tab":
			if m.cursor+1 < len(m.options) {
				m.cursor++
			} else {
				m.cursor = 0
			}
			m.notice = ""
		case "enter", " ":
			if _, cmd := m.confirmIndex(m.cursor); cmd != nil {
				return m, cmd
			}
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			idx := int(msg.String()[0]-'1')
			if idx >= 0 && idx < len(m.options) {
				m.cursor = idx
				if _, cmd := m.confirmIndex(idx); cmd != nil {
					return m, cmd
				}
			}
		}
	}
	return m, nil
}

func (m PostPlayModel) boxWidth() int {
	boxW := 74
	if m.width-6 < boxW {
		boxW = m.width - 6
	}
	if boxW < 44 {
		boxW = 44
	}
	return boxW
}

func (m PostPlayModel) subtitleText() string {
	ep := m.opts.EpisodeNumber
	if ep < 1 {
		ep = 1
	}
	if m.opts.IsLastEpisode {
		if m.opts.Completed {
			if m.opts.TotalEpisodes > 0 {
				return fmt.Sprintf("Finished Episode %d / %d · Series Complete!", ep, m.opts.TotalEpisodes)
			}
			return fmt.Sprintf("Finished Episode %d · Series Complete!", ep)
		}
		if m.opts.DurationSeconds > 0 {
			return fmt.Sprintf("Stopped Final Episode %d at %s / %s", ep, formatPostPlayClock(m.opts.WatchedSeconds), formatPostPlayClock(m.opts.DurationSeconds))
		}
		return fmt.Sprintf("Stopped Final Episode %d at %s", ep, formatPostPlayClock(m.opts.WatchedSeconds))
	}

	if m.opts.Completed {
		if m.opts.TotalEpisodes > 0 {
			return fmt.Sprintf("Finished Episode %d / %d · Ready for next episode", ep, m.opts.TotalEpisodes)
		}
		return fmt.Sprintf("Finished Episode %d · Ready for next episode", ep)
	}
	if m.opts.DurationSeconds > 0 {
		return fmt.Sprintf("Stopped Episode %d at %s / %s", ep, formatPostPlayClock(m.opts.WatchedSeconds), formatPostPlayClock(m.opts.DurationSeconds))
	}
	return fmt.Sprintf("Stopped Episode %d at %s", ep, formatPostPlayClock(m.opts.WatchedSeconds))
}

// View renders the theme-matched post-playback modal.
func (m PostPlayModel) View() string {
	boxW := m.boxWidth()
	innerW := boxW - 6

	lines := []string{
		m.styles.PaneTitle.Render(truncateDisplayWidth(m.opts.Title, innerW)),
		m.styles.Muted.Render(truncateDisplayWidth(m.subtitleText(), innerW)),
		"",
	}

	if m.opts.IsLastEpisode && len(m.opts.Related) == 0 {
		lines = append(lines,
			m.styles.Muted.Render(truncateDisplayWidth("No related anime found.", innerW)),
			"",
		)
	}

	visible := m.visibleCount()
	start := scrollWindow(m.cursor, visible, len(m.options))
	end := minInt(len(m.options), start+visible)
	for i := start; i < end; i++ {
		opt := m.options[i]
		prefix := "   "
		if i < 9 {
			prefix = fmt.Sprintf("%d. ", i+1)
		}
		row := truncateDisplayWidth(" "+prefix+opt.label, innerW)
		if i == m.cursor {
			lines = append(lines, m.styles.TableSelected.Width(innerW).Render(row))
		} else if opt.action == PostPlayRelated && opt.related != nil && IsUnreleasedStatus(opt.related.Status) {
			lines = append(lines, m.styles.Muted.Width(innerW).Render(row))
		} else {
			lines = append(lines, m.styles.Foreground.Width(innerW).Render(row))
		}
	}

	if m.notice != "" {
		lines = append(lines, "", m.styles.Warning.Render(truncateDisplayWidth(m.notice, innerW)))
	}

	navHint := "h/Esc: homepage"
	if m.opts.HasBack {
		navHint = "b/Esc: back · h: homepage"
	}
	footerHint := fmt.Sprintf("↑/↓ or 1-9: choose · n: next ep · r: replay · %s · q: quit", navHint)
	if m.opts.IsLastEpisode {
		footerHint = fmt.Sprintf("↑/↓ or 1-9: choose · r: replay · %s · q: quit", navHint)
	}
	lines = append(lines, "", m.styles.Muted.Render(truncateDisplayWidth(footerHint, innerW)))

	box := m.styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return m.styles.PaintCanvas(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box), m.width, m.height)
}

// RunPostPlayPrompt launches the interactive post-playback prompt.
func RunPostPlayPrompt(opts PostPlayOptions) (PostPlayResult, error) {
	p := tea.NewProgram(NewPostPlayModel(opts), tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if err != nil {
		return PostPlayResult{Action: PostPlayHome}, err
	}
	if pm, ok := finalModel.(PostPlayModel); ok {
		return pm.Result(), nil
	}
	return PostPlayResult{Action: PostPlayHome}, nil
}
