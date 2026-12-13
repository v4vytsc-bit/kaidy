package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type sourcesEditorModal struct {
	state      SourcesState
	cursor     int
	adding     bool
	addField   int // 0=Name, 1=Type(consumet/command), 2=Endpoint(URL or Cmd), 3=Referrer
	addName    textinput.Model
	addType    string
	addTarget  textinput.Model
	addRef     textinput.Model
	notice     string
	noticeErr  bool
}

func newSourcesEditorModal(st SourcesState) *sourcesEditorModal {
	cp := SourcesState{
		OrderMode: st.OrderMode,
		Sources:   append([]SourceEntry(nil), st.Sources...),
	}
	if cp.OrderMode != "manual" {
		cp.OrderMode = "auto"
	}

	makeInput := func(placeholder string, limit int) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = placeholder
		ti.CharLimit = limit
		ti.Width = 44
		return ti
	}
	return &sourcesEditorModal{
		state:     cp,
		addName:   makeInput("e.g. myconsumet", 32),
		addType:   "consumet",
		addTarget: makeInput("https://your-consumet-host/anime/gogoanime", 220),
		addRef:    makeInput("optional referrer URL", 180),
	}
}

func (s *sourcesEditorModal) syncAddFocus() {
	s.addName.Blur()
	s.addTarget.Blur()
	s.addRef.Blur()
	switch s.addField {
	case 0:
		s.addName.Focus()
	case 2:
		s.addTarget.Focus()
	case 3:
		s.addRef.Focus()
	}
}

func (s *sourcesEditorModal) moveCursor(delta int) {
	if len(s.state.Sources) == 0 {
		return
	}
	next := s.cursor + delta
	if next < 0 || next >= len(s.state.Sources) {
		return
	}
	s.state.Sources[s.cursor], s.state.Sources[next] = s.state.Sources[next], s.state.Sources[s.cursor]
	s.cursor = next
	s.state.OrderMode = "manual"
	s.notice = "Switched to Manual order — press s to save"
	s.noticeErr = false
}

// handleKey processes input; returns (saveRequested, resetStatsRequested, closed).
func (s *sourcesEditorModal) handleKey(msg tea.KeyMsg) (save bool, resetStats bool, closeModal bool) {
	key := msg.String()
	if s.adding {
		switch key {
		case "esc":
			s.adding = false
			s.notice = ""
			return false, false, false
		case "tab", "down":
			s.addField = (s.addField + 1) % 4
			s.syncAddFocus()
			return false, false, false
		case "shift+tab", "up":
			s.addField = (s.addField + 3) % 4
			s.syncAddFocus()
			return false, false, false
		case "left", "right", " ":
			if s.addField == 1 {
				if s.addType == "consumet" {
					s.addType = "command"
					s.addTarget.Placeholder = "shell script taking: search|episodes|stream"
				} else {
					s.addType = "consumet"
					s.addTarget.Placeholder = "https://your-consumet-host/anime/gogoanime"
				}
				return false, false, false
			}
		case "enter":
			if s.addField < 3 {
				s.addField++
				s.syncAddFocus()
				return false, false, false
			}
			name := strings.ToLower(strings.TrimSpace(s.addName.Value()))
			name = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(name, " ", ""), "-", ""), "_", "")
			target := strings.TrimSpace(s.addTarget.Value())
			if name == "" || target == "" {
				s.notice = "Name and URL/Command are required"
				s.noticeErr = true
				return false, false, false
			}
			for _, ex := range s.state.Sources {
				if ex.Name == name {
					s.notice = fmt.Sprintf("Source %q already exists", name)
					s.noticeErr = true
					return false, false, false
				}
			}
			entry := SourceEntry{
				Name:     name,
				Enabled:  true,
				Custom:   true,
				Type:     s.addType,
				Referrer: strings.TrimSpace(s.addRef.Value()),
				Healthy:  true,
			}
			if s.addType == "command" {
				entry.Command = target
			} else {
				entry.BaseURL = strings.TrimRight(target, "/")
			}
			s.state.Sources = append([]SourceEntry{entry}, s.state.Sources...)
			s.cursor = 0
			s.adding = false
			s.notice = fmt.Sprintf("Added custom source %q — press s to save", name)
			s.noticeErr = false
			return false, false, false
		}
		var cmd tea.Cmd
		switch s.addField {
		case 0:
			s.addName, cmd = s.addName.Update(msg)
		case 2:
			s.addTarget, cmd = s.addTarget.Update(msg)
		case 3:
			s.addRef, cmd = s.addRef.Update(msg)
		}
		_ = cmd
		return false, false, false
	}

	switch key {
	case "esc":
		return false, false, true
	case "s", "ctrl+s":
		return true, false, true
	case "r":
		return false, true, false
	case "up", "k":
		if s.cursor > 0 {
			s.cursor--
		}
	case "down", "j":
		if s.cursor+1 < len(s.state.Sources) {
			s.cursor++
		}
	case "m", "left", "right":
		if s.state.OrderMode == "auto" {
			s.state.OrderMode = "manual"
		} else {
			s.state.OrderMode = "auto"
		}
		s.notice = ""
	case " ", "enter":
		if s.cursor >= 0 && s.cursor < len(s.state.Sources) {
			s.state.Sources[s.cursor].Enabled = !s.state.Sources[s.cursor].Enabled
		}
	case "[", "K":
		s.moveCursor(-1)
	case "]", "J":
		s.moveCursor(1)
	case "a":
		s.adding = true
		s.addField = 0
		s.addName.SetValue("")
		s.addTarget.SetValue("")
		s.addRef.SetValue("")
		s.syncAddFocus()
		s.notice = ""
	case "x", "delete", "backspace":
		if s.cursor >= 0 && s.cursor < len(s.state.Sources) {
			cur := s.state.Sources[s.cursor]
			if !cur.Custom {
				s.notice = "Built-in sources cannot be deleted (press Space to disable)"
				s.noticeErr = true
				return false, false, false
			}
			s.state.Sources = append(s.state.Sources[:s.cursor], s.state.Sources[s.cursor+1:]...)
			if s.cursor >= len(s.state.Sources) && s.cursor > 0 {
				s.cursor--
			}
			s.notice = fmt.Sprintf("Removed custom source %q — press s to save", cur.Name)
			s.noticeErr = false
		}
	}
	return false, false, false
}

func formatSourceMetric(se SourceEntry) string {
	total := se.Successes + se.Failures
	if total == 0 {
		return "unmeasured"
	}
	if se.ConsecFails > 0 {
		return fmt.Sprintf("failing (%d err)", se.ConsecFails)
	}
	return fmt.Sprintf("%dms · %d%% ok", se.AvgLatencyMs, se.SuccessRate)
}

func (s *sourcesEditorModal) render(styles theme.Styles, width, height int) string {
	boxW := 78
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 46 {
		boxW = 46
	}
	innerW := boxW - 6

	if s.adding {
		typeHint := "Consumet HTTP API (/<query>, /info/<id>, /watch/<epId>)"
		if s.addType == "command" {
			typeHint = "Executable Command (args: search|episodes|stream)"
		}
		lines := []string{
			styles.PaneTitle.Render("Add Custom Streaming Source"),
			styles.Muted.Render(truncateDisplayWidth(typeHint, innerW)),
			"",
			styles.Foreground.Render("Name:     ") + s.addName.View(),
			styles.Foreground.Render("Type:     ") + styles.Accent.Render(fmt.Sprintf("◀ %s ▶ (Space to switch)", s.addType)),
			styles.Foreground.Render("Endpoint: ") + s.addTarget.View(),
			styles.Foreground.Render("Referrer: ") + s.addRef.View(),
			"",
		}
		if s.notice != "" {
			st := styles.Success
			if s.noticeErr {
				st = styles.Error
			}
			lines = append(lines, st.Render(truncateDisplayWidth(s.notice, innerW)), "")
		}
		lines = append(lines, styles.Muted.Render(truncateDisplayWidth("Tab/↑/↓: field  •  Enter: next / add source  •  Esc: back", innerW)))
		box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	modeLabel := "Auto (Smart Speed & Health)"
	if s.state.OrderMode == "manual" {
		modeLabel = "Manual (Custom Order)"
	}

	lines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("Streaming Sources — Smart Auto / Manual / Custom", innerW)),
		styles.Accent.Render(truncateDisplayWidth(fmt.Sprintf("Order Mode: ◀  %s  ▶   (m or ←/→ to switch)", modeLabel), innerW)),
		"",
	}

	vis := height - 15
	if vis < 5 {
		vis = 5
	}
	if vis > 14 {
		vis = 14
	}
	if vis > len(s.state.Sources) {
		vis = len(s.state.Sources)
	}
	start := scrollWindow(s.cursor, vis, len(s.state.Sources))
	end := minInt(len(s.state.Sources), start+vis)

	for i := start; i < end; i++ {
		se := s.state.Sources[i]
		chk := "[✓]"
		if !se.Enabled {
			chk = "[ ]"
		}
		tag := ""
		if se.Custom {
			tag = fmt.Sprintf(" [Custom·%s]", se.Type)
		}
		metric := formatSourceMetric(se)
		row := fmt.Sprintf(" %2d. %s %-14s %-18s %s", i+1, chk, se.Name, tag, metric)
		row = truncateDisplayWidth(row, innerW)
		if i == s.cursor {
			lines = append(lines, styles.TableSelected.Width(innerW).Render(row))
		} else if !se.Enabled {
			lines = append(lines, styles.Muted.Width(innerW).Render(row))
		} else {
			lines = append(lines, styles.Foreground.Width(innerW).Render(row))
		}
	}

	if s.notice != "" {
		st := styles.Success
		if s.noticeErr {
			st = styles.Error
		}
		lines = append(lines, "", st.Render(truncateDisplayWidth(s.notice, innerW)))
	}

	footer1 := "Space: toggle  •  [/] or J/K: move order  •  a: add custom  •  x: delete custom"
	footer2 := "m: Auto/Manual  •  r: reset stats  •  s: save & apply  •  Esc: cancel"
	lines = append(lines,
		"",
		styles.Muted.Render(truncateDisplayWidth(footer1, innerW)),
		styles.Muted.Render(truncateDisplayWidth(footer2, innerW)),
	)

	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
