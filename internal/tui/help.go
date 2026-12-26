package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

func renderHelpOverlay(styles theme.Styles, kb KeyBindings, width, height int) string {
	kb = kb.WithDefaults()

	boxW := 88
	if width-4 < boxW {
		boxW = width - 4
	}
	if boxW < 40 {
		boxW = 40
	}
	innerW := boxW - 6
	if innerW < 30 {
		innerW = 30
	}

	row := func(keys, desc string) string {
		line := fmt.Sprintf("  %-17s %s", keys, desc)
		return truncateDisplayWidth(line, innerW)
	}

	sections := []string{
		styles.PaneTitle.Render("KAIDY — Keyboard Shortcuts"),
		styles.PaneTitle.Render("Global Navigation (when not typing)"),
		row("Tab / Shift+Tab", "Switch tabs (Watch · Library · Downloads · Settings)"),
		row(kb.Help+" / Esc", "Toggle help overlay · close modal / blur search / back"),
		row(kb.Quit+" / Ctrl+C", "Quit Kaidy"),
		"",
		styles.PaneTitle.Render("Library Tab"),
		row("Enter / Click", "Open Action Menu (Watch · Episodes · Edit · Related · Remap)"),
		row(kb.WatchNow+" / "+kb.OpenEpisodes, "Quick-watch next ep via MPV · inspect Sub/Dub episodes"),
		row(kb.EditEntry+" or u", "Open Entry Editor (Episodes +/-, Score, Status, Dates)"),
		row(kb.Related+" / "+kb.RemapProvider, "Browse Related Anime · remap streaming provider"),
		row("h / l or [ / ]", "Switch category (Watching, Planning, Completed, Paused...)"),
		row("↑ / ↓ or j / k", "Navigate list (mouse wheel scrolls) · "+kb.SearchFocus+": filter"),
		row(kb.Download+" / "+kb.RevealCover+" / + / c", "Download ep · reveal 18+ cover · +1 progress · continue last"),
		"",
		styles.PaneTitle.Render("Watch Tab (Search & Episodes)"),
		row("1..5 / ← / →", "Jump panes (Search · Table · Sub · Dub · InfoBox)"),
		row(kb.SearchFocus+" / "+kb.ToggleSource, "Focus search bar (Esc blurs) · toggle AniList vs Providers"),
		row(kb.ActionMenu+" / "+kb.Related+" / "+kb.RevealCover, "Action Menu · Related Anime · view hidden cover"),
		row("Enter / "+kb.Download, "Search / Play selected episode · download Sub or Dub"),
		"",
		styles.PaneTitle.Render("Settings & Post-Playback"),
		row("P / K / D / T / S", "Sources · Keybindings · Discord RPC · Tracker · Setup"),
		row("Enter / ← / →", "Toggle, cycle presets, or edit paths in Settings"),
		row("n / r / b / h", "Post-Play: Next Ep · Replay/Resume · Back · Homepage"),
		"",
		styles.Muted.Render(fmt.Sprintf("Press %s or Esc to close help", kb.Help)),
	}

	// Ensure the modal never exceeds terminal height (preventing top-border clipping).
	maxBodyLines := height - 4
	if maxBodyLines > 6 && len(sections) > maxBodyLines {
		trimmed := make([]string, 0, maxBodyLines)
		trimmed = append(trimmed, sections[:maxBodyLines-1]...)
		trimmed = append(trimmed, sections[len(sections)-1])
		sections = trimmed
	}

	box := styles.ModalBox.Width(boxW).Render(strings.Join(sections, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
