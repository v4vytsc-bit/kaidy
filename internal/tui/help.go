package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

func renderHelpOverlay(styles theme.Styles, width, height int) string {
	sections := []string{
		styles.Accent.Render("KAIDY — Keyboard Shortcuts"),
		"",
		styles.PaneTitle.Render("Global Navigation (when not typing)"),
		"  Tab / Shift+Tab   Switch tabs (Library · Browse · Downloads · Settings)",
		"  ?                 Toggle this help overlay",
		"  q / Ctrl+C        Quit Kaidy",
		"  Esc               Close overlay / blur search / back",
		"",
		styles.PaneTitle.Render("Library Tab"),
		"  Enter / Click     Open Anime Action Menu (Watch · Pick Ep · Edit · Related · Browser)",
		"  w                 Quick-watch next episode via MPV",
		"  E or u            Open Entry Editor directly (Episodes +/-, Score, Status, Rewatches, Dates)",
		"  R                 Browse Related Anime (Sequel, Prequel, Movie, OVA, Spin-off)",
		"  h / l or [ / ]    Switch tracker category (Watching, Planning, Completed...)",
		"  ↑ / ↓ or j / k    Navigate anime list (mouse wheel also scrolls)",
		"  /                 Filter current list",
		"  e                 Inspect Sub/Dub episodes in Browse tab",
		"  d                 Queue next episode to Download Manager",
		"  +                 Increment watched progress by 1",
		"  c                 Continue last watched anime",
		"  r                 Remap streaming provider",
		"",
		styles.PaneTitle.Render("Browse Tab (Kaizen Multi-Pane)"),
		"  1..5              Jump focus: 1 Search · 2 Table · 3 Sub · 4 Dub · 5 InfoBox",
		"  /                 Focus search bar (all characters type normally; Esc blurs)",
		"  t                 Toggle search source (AniList tracked vs 10-Provider stack)",
		"  m                 Open Anime Action Menu (Watch / Edit / Download / Browser)",
		"  R                 Browse Related Anime (Sequel, Prequel, Movie, OVA, Spin-off)",
		"  Enter             Search / Select anime / Watch selected episode",
		"  d                 Download selected episode (Sub or Dub)",
		"",
		styles.PaneTitle.Render("Settings Tab"),
		"  Synopsis Source   Choose AniList or MyAnimeList (auto follows your login)",
		"",
		styles.PaneTitle.Render("Downloads Tab"),
		"  ↑ / ↓ or j / k    Select download job",
		"  p                 Pause / Resume active download",
		"  x                 Cancel selected download",
		"  c                 Clear completed/failed/cancelled jobs",
		"",
		styles.Muted.Render("Press ? or Esc to close help"),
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
