package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

func renderHelpOverlay(styles theme.Styles, width, height int) string {
	sections := []string{
		styles.PaneTitle.Render("KAIDY — Keyboard Shortcuts"),
		"",
		styles.PaneTitle.Render("Global Navigation (when not typing)"),
		"  Tab / Shift+Tab   Switch tabs (Watch · Watchlist · Downloads · Settings)",
		"  ?                 Toggle this help overlay",
		"  q / Ctrl+C        Quit Kaidy",
		"  Esc               Close overlay / blur search / back",
		"",
		styles.PaneTitle.Render("Watchlist Tab"),
		"  Enter / Click     Open Anime Action Menu (Watch · Pick Ep · Edit · Related · Browser)",
		"  w                 Quick-watch next episode via MPV",
		"  E or u            Open Entry Editor directly (Episodes +/-, Score, Status, Rewatches, Dates)",
		"  R                 Browse Related Anime (Sequel, Prequel, Movie, OVA, Spin-off)",
		"  h / l or [ / ]    Switch tracker category (Watching, Planning, Completed...)",
		"  ↑ / ↓ or j / k    Navigate anime list (mouse wheel also scrolls)",
		"  /                 Filter current list",
		"  e                 Inspect Sub/Dub episodes in Watch tab",
		"  v                 View / hide restricted R-17+/18+ cover",
		"  d                 Queue next episode to Download Manager",
		"  +                 Increment watched progress by 1",
		"  c                 Continue last watched anime",
		"  r                 Remap streaming provider",
		"",
		styles.PaneTitle.Render("Watch Tab (Search & Episodes)"),
		"  1..5              Jump panes (Search · Table · Sub · Dub · InfoBox)",
		"  /                 Focus search bar (all characters type normally; Esc blurs)",
		"  t                 Toggle AniList Search vs Direct 10-Provider Stack",
		"  m / R / v         Anime Action Menu / Related Anime / View hidden cover",
		"  Enter             Search / Select / Play episode",
		"  d                 Download selected episode (Sub or Dub)",
		"",
		styles.PaneTitle.Render("Post-Playback Prompt"),
		"  Enter / 1..9      Play Next Episode, Resume/Replay, open Related Anime, or return Home",
		"  n / r / h / Esc   Next Episode / Replay or Resume / Back to Homepage",
		"",
		styles.PaneTitle.Render("CLI & Settings Shortcuts"),
		"  kaidy -n 5 <name> Direct CLI jump to episode 5 without menus",
		"  kaidy -nh         Private session (no AniList updates, no local history, no DRP)",
		"  --vlc / -no-discord Launch using VLC player or disable Discord Rich Presence",
		"  kaidy -setup      Open the interactive Setup Wizard anytime",
		"  Settings          UI Scale (Compact/Normal/Large), Theme, Player, DRP options",
		"  Shift+S / Ctrl+±  Open Setup Wizard (Settings) · Terminal font zoom: Ctrl+= / Ctrl+-",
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
