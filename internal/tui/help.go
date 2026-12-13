package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

func renderHelpOverlay(styles theme.Styles, kb KeyBindings, width, height int) string {
	kb = kb.WithDefaults()
	sections := []string{
		styles.PaneTitle.Render("KAIDY — Keyboard Shortcuts"),
		"",
		styles.PaneTitle.Render("Global Navigation (when not typing)"),
		"  Tab / Shift+Tab   Switch tabs (Watch · Library · Downloads · Settings)",
		fmt.Sprintf("  %-17s Toggle this help overlay", kb.Help),
		fmt.Sprintf("  %-17s Quit Kaidy", kb.Quit+" / Ctrl+C"),
		"  Esc               Close overlay / blur search / back",
		"",
		styles.PaneTitle.Render("Library Tab"),
		"  Enter / Click     Open Anime Action Menu (Continue · Pick Ep · Edit · Related · Remap)",
		fmt.Sprintf("  %-17s Continue / Quick-watch via MPV", kb.WatchNow),
		fmt.Sprintf("  %-17s Open Entry Editor directly (Episodes +/-, Score, Status, Dates)", kb.EditEntry+" or u"),
		fmt.Sprintf("  %-17s Browse Related Anime (Sequel, Prequel, Movie, OVA, Spin-off)", kb.Related),
		"  h / l or [ / ]    Switch tracker category (Watching, Planning, Completed...)",
		"  ↑ / ↓ or j / k    Navigate anime list (mouse wheel also scrolls)",
		fmt.Sprintf("  %-17s Filter current list", kb.SearchFocus),
		fmt.Sprintf("  %-17s Inspect Sub/Dub episodes in Watch tab", kb.OpenEpisodes),
		fmt.Sprintf("  %-17s View / hide restricted R-17+/18+ cover", kb.RevealCover),
		fmt.Sprintf("  %-17s Queue next episode to Download Manager", kb.Download),
		"  +                 Increment watched progress by 1",
		"  c                 Continue last watched anime",
		fmt.Sprintf("  %-17s Remap streaming provider", kb.RemapProvider),
		"",
		styles.PaneTitle.Render("Watch Tab (Search & Episodes)"),
		"  1..5              Jump panes (Search · Table · Sub · Dub · InfoBox)",
		fmt.Sprintf("  %-17s Focus search bar (all characters type normally; Esc blurs)", kb.SearchFocus),
		fmt.Sprintf("  %-17s Toggle AniList Search vs Direct Provider Stack", kb.ToggleSource),
		fmt.Sprintf("  %-17s Action Menu / Related Anime / View hidden cover", kb.ActionMenu+" / "+kb.Related+" / "+kb.RevealCover),
		"  Enter             Search / Select / Play episode",
		fmt.Sprintf("  %-17s Download selected episode (Sub or Dub)", kb.Download),
		"",
		styles.PaneTitle.Render("Settings & Post-Playback"),
		"  P / K / D / T / S Sources (Smart/Custom) · Keybindings · DRP · Tracker · Setup",
		"  Enter / ← / →     Toggle, step values, or edit text paths in Settings",
		"  n / r / b / h     Post-Play: Next Ep · Replay/Resume · Back · Homepage",
		"",
		styles.Muted.Render(fmt.Sprintf("Press %s or Esc to close help", kb.Help)),
	}

	boxW := 78
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 40 {
		boxW = 40
	}

	box := styles.ModalBox.Width(boxW).Render(strings.Join(sections, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
