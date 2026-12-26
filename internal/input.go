package internal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"golang.org/x/term"
)

// ErrInputCancelled is returned when a user cancels an interactive terminal text prompt (Esc / Ctrl+C).
var ErrInputCancelled = errors.New("input cancelled")

// IsInputCancelled reports whether err represents a user-initiated cancellation from either
// the terminal text prompt or a Rofi input dialog.
func IsInputCancelled(err error) bool {
	return errors.Is(err, ErrInputCancelled) || errors.Is(err, ErrRofiCancelled)
}

func readTrimmedStdinLine() (string, error) {
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimSpace(input), nil
}

type themedTextPromptModel struct {
	title      string
	subtitle   string
	allowEmpty bool
	input      textinput.Model
	styles     theme.Styles
	notice     string
	value      string
	cancelled  bool
	width      int
	height     int
}

func newThemedTextPromptModel(title, subtitle, placeholder string, allowEmpty bool) themedTextPromptModel {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.Focus()
	ti.CharLimit = 512
	ti.Width = 58
	if strings.TrimSpace(title) == "" {
		title = "Input"
	}
	return themedTextPromptModel{
		title:      title,
		subtitle:   strings.TrimSpace(subtitle),
		allowEmpty: allowEmpty,
		input:      ti,
		styles:     loadActiveThemeStyles(),
		width:      100,
		height:     30,
	}
}

func (m themedTextPromptModel) Init() tea.Cmd { return textinput.Blink }

func (m themedTextPromptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.cancelled = true
			return m, tea.Quit
		case "enter":
			val := strings.TrimSpace(m.input.Value())
			if val == "" && !m.allowEmpty {
				m.notice = "Input cannot be empty."
				return m, nil
			}
			m.value = val
			return m, tea.Quit
		}
	}
	m.notice = ""
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m themedTextPromptModel) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	boxW := min(74, max(44, w-6))
	innerW := max(20, boxW-6)
	m.input.Width = max(16, innerW-4)

	lines := []string{
		m.styles.PaneTitle.Render(truncateModalCells("KAIDY · "+m.title, innerW)),
	}
	if m.subtitle != "" {
		for _, sl := range wrapPlainLines(m.subtitle, innerW, 5) {
			lines = append(lines, m.styles.Foreground.Render(sl))
		}
	}
	lines = append(lines, "", m.input.View())
	if m.notice != "" {
		lines = append(lines, "", m.styles.Warning.Render(m.notice))
	}
	lines = append(lines, "", m.styles.Muted.Render(truncateModalCells("Enter: submit  •  Esc / Ctrl+C: cancel", innerW)))
	box := m.styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return m.styles.PaintCanvas(lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box), w, h)
}

func runThemedTextPrompt(title, subtitle, placeholder string, allowEmpty bool) (string, error) {
	m := newThemedTextPromptModel(title, subtitle, placeholder, allowEmpty)
	var finalModel tea.Model
	var err error
	runWithInteractivePromptGuard(func() {
		p := tea.NewProgram(m, tea.WithAltScreen())
		finalModel, err = p.Run()
	})
	if err != nil {
		return "", err
	}
	res, ok := finalModel.(themedTextPromptModel)
	if !ok {
		return "", fmt.Errorf("unexpected text prompt model")
	}
	if res.cancelled {
		return "", ErrInputCancelled
	}
	return res.value, nil
}

func promptText(config *KaidyConfig, prompt string, allowEmpty bool) (string, error) {
	var input string
	var err error
	switch {
	case config != nil && config.RofiSelection:
		input, err = GetUserInputFromRofi(prompt)
	case term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())):
		input, err = runThemedTextPrompt("Input", prompt, "Type here...", allowEmpty)
	default:
		KaidyOut(prompt)
		input, err = readTrimmedStdinLine()
	}
	if err != nil {
		return "", err
	}
	input = strings.TrimSpace(input)
	if input == "" && !allowEmpty {
		return "", fmt.Errorf("input cannot be empty")
	}
	return input, nil
}

func parseNonNegativeIntInput(input, label string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(input))
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", label, err)
	}
	if value < 0 {
		return 0, fmt.Errorf("%s cannot be negative", label)
	}
	return value, nil
}

func parsePositiveIntInput(input, label string) (int, error) {
	value, err := parseNonNegativeIntInput(input, label)
	if err != nil {
		return 0, err
	}
	if value == 0 {
		return 0, fmt.Errorf("%s must be greater than zero", label)
	}
	return value, nil
}

func promptPositiveEpisodeNumber(config *KaidyConfig, prompt string) (int, error) {
	input, err := promptText(config, prompt, false)
	if err != nil {
		return 0, err
	}
	return parsePositiveIntInput(input, "episode number")
}

func isAffirmativeAnswer(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	default:
		return false
	}
}
