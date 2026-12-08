package tui

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

var htmlTagRE = regexp.MustCompile(`<[^>]+>`)

// InfoBox displays cover art, structured metadata, and a scrollable synopsis viewport.
type InfoBox struct {
	item        *AnimeItem
	cover       *cover.RenderedCover
	coverStatus string
	viewport    viewport.Model
	width       int
	height      int
	focused     bool
	styles      theme.Styles
}

// NewInfoBox initializes an empty InfoBox.
func NewInfoBox(styles theme.Styles) InfoBox {
	vp := viewport.New(30, 6)
	vp.MouseWheelEnabled = true
	return InfoBox{
		viewport: vp,
		styles:   styles,
	}
}

// SetStyles updates the InfoBox palette live when the user switches themes.
func (b *InfoBox) SetStyles(styles theme.Styles) {
	b.styles = styles
}

// SetSize updates dimensions cleanly without risking negative viewport sizes.
func (b *InfoBox) SetSize(width, height int) {
	if width < 20 {
		width = 20
	}
	if height < 8 {
		height = 8
	}
	b.width = width
	b.height = height
	innerW := width - 4
	if innerW < 10 {
		innerW = 10
	}
	vpH := height - 12
	if vpH < 3 {
		vpH = 3
	}
	b.viewport.Width = innerW
	b.viewport.Height = vpH
	if b.item != nil {
		b.viewport.SetContent(wrapText(cleanSynopsis(b.item.Description), innerW))
	}
}

// Focus marks the synopsis viewport as focused for scrolling.
func (b *InfoBox) Focus() { b.focused = true }

// Blur unfocuses the synopsis viewport.
func (b *InfoBox) Blur() { b.focused = false }

// SetAnime loads an AnimeItem into the InfoBox and resets cover state if the URL changed.
func (b *InfoBox) SetAnime(item *AnimeItem) {
	if item == nil {
		b.item = nil
		b.cover = nil
		b.coverStatus = ""
		b.viewport.SetContent("")
		return
	}
	prevURL := ""
	if b.item != nil {
		prevURL = b.item.CoverURL
	}
	cp := *item
	b.item = &cp
	if cp.CoverURL != prevURL {
		b.cover = nil
		if strings.TrimSpace(cp.CoverURL) != "" {
			b.coverStatus = "Loading cover..."
		} else {
			b.coverStatus = ""
		}
	}
	innerW := b.viewport.Width
	if innerW < 10 {
		innerW = 28
	}
	b.viewport.SetContent(wrapText(cleanSynopsis(cp.Description), innerW))
	b.viewport.GotoTop()
}

// SetCover stores an asynchronously rendered cover image if it matches the active item.
func (b *InfoBox) SetCover(rendered cover.RenderedCover) {
	if b.item == nil || b.item.CoverURL != rendered.URL {
		return
	}
	cp := rendered
	b.cover = &cp
	b.coverStatus = ""
}

// SetCoverError records a cover fetch error so ASCII art renders cleanly.
func (b *InfoBox) SetCoverError(url string) {
	if b.item == nil || b.item.CoverURL != url {
		return
	}
	b.cover = nil
	b.coverStatus = ""
}

// CoverDimensions returns the ideal cell dimensions for the cover pane.
func (b *InfoBox) CoverDimensions() (cols, rows int) {
	cols = 18
	if b.width < 46 {
		cols = 12
	}
	rows = 9
	if b.height < 16 {
		rows = 6
	}
	return cols, rows
}

// Update handles scrolling keys when the InfoBox is focused.
func (b *InfoBox) Update(msg tea.Msg) tea.Cmd {
	if !b.focused {
		return nil
	}
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "g", "home":
			b.viewport.GotoTop()
			return nil
		case "G", "end":
			b.viewport.GotoBottom()
			return nil
		}
	}
	var cmd tea.Cmd
	b.viewport, cmd = b.viewport.Update(msg)
	return cmd
}

// View renders the InfoBox with border, cover art, metadata, and scrollable synopsis.
func (b *InfoBox) View(proto cover.Protocol) string {
	border := b.styles.PaneInactive
	titleStyle := b.styles.PaneTitleMuted
	if b.focused {
		border = b.styles.PaneActive
		titleStyle = b.styles.PaneTitle
	}
	innerW := b.width - 4
	if innerW < 16 {
		innerW = 16
	}
	innerH := b.height - 2
	if innerH < 6 {
		innerH = 6
	}

	if b.item == nil {
		art := b.styles.AsciiArt.Render(cover.KaidyJapaneseASCII())
		body := lipgloss.Place(innerW, innerH, lipgloss.Center, lipgloss.Center, art)
		return border.Width(b.width - 2).Height(innerH).Render(body)
	}

	item := b.item
	coverCols, coverRows := b.CoverDimensions()

	// Render cover column (unless narrow or protocol=off).
	showCover := proto != cover.ProtocolOff && innerW >= 38
	var topSection string

	metaWidth := innerW
	if showCover {
		metaWidth = innerW - coverCols - 2
		if metaWidth < 16 {
			metaWidth = 16
		}
	}

	var metaLines []string
	metaLines = append(metaLines, titleStyle.Render(truncateRunes(item.DisplayTitle(), metaWidth)))
	if item.RomajiTitle != "" && !strings.EqualFold(item.RomajiTitle, item.DisplayTitle()) {
		metaLines = append(metaLines, b.styles.Muted.Render(truncateRunes(item.RomajiTitle, metaWidth)))
	}

	var facts []string
	if item.Format != "" {
		facts = append(facts, item.Format)
	}
	if item.Status != "" {
		facts = append(facts, item.Status)
	}
	if item.Score > 0 {
		facts = append(facts, fmt.Sprintf("★ %.1f", item.Score))
	}
	if item.Year > 0 {
		facts = append(facts, fmt.Sprintf("%d", item.Year))
	}
	if len(facts) > 0 {
		metaLines = append(metaLines, b.styles.Accent.Render(truncateRunes(strings.Join(facts, " · "), metaWidth)))
	}

	epStr := "?"
	if item.TotalEpisodes > 0 {
		epStr = fmt.Sprintf("%d", item.TotalEpisodes)
	}
	progLine := fmt.Sprintf("Progress: %d / %s", item.Progress, epStr)
	if item.HasNewEpisodes {
		progLine += " " + b.styles.BadgeNew.Render("[NEW]")
	}
	metaLines = append(metaLines, b.styles.Foreground.Render(progLine))

	if item.ProviderName != "" {
		metaLines = append(metaLines, b.styles.Muted.Render("Provider: "+item.ProviderName))
	}
	if len(item.Genres) > 0 {
		metaLines = append(metaLines, b.styles.Muted.Render("Genres: "+truncateRunes(strings.Join(item.Genres, ", "), metaWidth-8)))
	}
	metaLines = append(metaLines, b.styles.Download.Render("Enter: Watch  •  d: Download"))

	metaCol := lipgloss.NewStyle().Width(metaWidth).Render(strings.Join(metaLines, "\n"))

	if showCover {
		var coverView string
		switch {
		case b.cover != nil && b.cover.Output != "":
			if b.cover.Protocol == cover.ProtocolKitty || b.cover.Protocol == cover.ProtocolSixel {
				// Reserve exact blank cell box so Lipgloss layout never collapses under graphics overlay.
				coverView = b.cover.Output + lipgloss.NewStyle().Width(coverCols).Height(coverRows).Render("")
			} else {
				coverView = lipgloss.NewStyle().Width(coverCols).Height(coverRows).Render(b.cover.Output)
			}
		case b.coverStatus != "":
			coverView = lipgloss.Place(coverCols, coverRows, lipgloss.Center, lipgloss.Center, b.styles.Muted.Render(b.coverStatus))
		default:
			coverView = lipgloss.Place(coverCols, coverRows, lipgloss.Center, lipgloss.Center, b.styles.Muted.Render("[No Cover]"))
		}
		topSection = lipgloss.JoinHorizontal(lipgloss.Top, coverView, "  ", metaCol)
	} else {
		topSection = metaCol
	}

	synHeader := b.styles.PaneTitleMuted.Render("Synopsis")
	if b.focused {
		synHeader = b.styles.PaneTitle.Render("Synopsis (↑/↓ scroll)")
	}
	synBody := b.viewport.View()

	content := lipgloss.JoinVertical(lipgloss.Left, topSection, "", synHeader, synBody)
	return border.Width(b.width - 2).Height(innerH).Render(content)
}

func cleanSynopsis(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "No synopsis available yet. Select an anime to view details."
	}
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = htmlTagRE.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&#039;", "'")
	s = strings.ReplaceAll(s, "&apos;", "'")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	return strings.TrimSpace(s)
}

func wrapText(text string, width int) string {
	if width < 10 {
		width = 10
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := words[0]
		lineLen := utf8.RuneCountInString(line)
		for _, w := range words[1:] {
			wLen := utf8.RuneCountInString(w)
			if lineLen+1+wLen > width {
				out = append(out, line)
				line = w
				lineLen = wLen
			} else {
				line += " " + w
				lineLen += 1 + wLen
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// truncateRunes truncates s safely on UTF-8 rune boundaries.
func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}
