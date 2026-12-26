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
	item                 *AnimeItem
	nameLang             string
	scale                string
	hideRestrictedCovers bool
	coverRevealed        bool
	cover                *cover.RenderedCover
	coverStatus          string
	viewport             viewport.Model
	width                int
	height               int
	focused              bool
	styles               theme.Styles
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

// SetHideRestrictedCovers toggles whether R-17+/18+ covers are hidden behind a reveal prompt.
func (b *InfoBox) SetHideRestrictedCovers(hide bool) {
	b.hideRestrictedCovers = hide
}

// SetCoverRevealed controls whether the currently selected restricted cover is temporarily revealed.
func (b *InfoBox) SetCoverRevealed(revealed bool) {
	b.coverRevealed = revealed
}

// IsCoverRestricted reports whether the loaded item is R-17+, 18+, or mature/ecchi-tagged.
func (b *InfoBox) IsCoverRestricted() bool {
	return b.item != nil && isRestrictedCoverItem(*b.item)
}

// IsCoverHidden reports whether the loaded item's cover should be masked right now.
func (b *InfoBox) IsCoverHidden() bool {
	return b.item != nil && b.hideRestrictedCovers && !b.coverRevealed && isRestrictedCoverItem(*b.item)
}

// SetScale updates UI density/scale ("compact", "normal", "large") and refreshes wrapping.
func (b *InfoBox) SetScale(scale string) {
	b.scale = theme.NormalizeScale(scale)
	if b.width > 0 && b.height > 0 {
		b.SetSize(b.width, b.height)
	}
}

func (b *InfoBox) synopsisWrapWidth() int {
	wrapW := b.viewport.Width
	if wrapW < 10 {
		wrapW = 28
	}
	if b.scale == "large" && wrapW > 64 {
		wrapW = 64
	}
	return wrapW
}

// SetNameLanguage updates the preferred title language ("english" or "romaji") and refreshes content.
func (b *InfoBox) SetNameLanguage(lang string) {
	if strings.EqualFold(strings.TrimSpace(lang), "romaji") {
		b.nameLang = "romaji"
	} else {
		b.nameLang = "english"
	}
	if b.item != nil {
		b.viewport.SetContent(wrapText(b.synopsisText(), b.synopsisWrapWidth()))
	}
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
	_, coverRows := b.CoverDimensions()
	innerW := width - 4
	if innerW < 10 {
		innerW = 10
	}
	vpH := height - coverRows - 4
	if vpH < 3 {
		vpH = 3
	}
	b.viewport.Width = innerW
	b.viewport.Height = vpH
	if b.item != nil {
		b.viewport.SetContent(wrapText(b.synopsisText(), b.synopsisWrapWidth()))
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
		b.coverRevealed = false
		b.viewport.SetContent("")
		return
	}
	prevURL := ""
	prevID := ""
	if b.item != nil {
		prevURL = b.item.CoverURL
		prevID = b.item.ID
	}
	cp := *item
	b.item = &cp
	if cp.CoverURL != prevURL || cp.ID != prevID {
		b.cover = nil
		b.coverRevealed = false
		if strings.TrimSpace(cp.CoverURL) != "" {
			b.coverStatus = "Loading cover..."
		} else {
			b.coverStatus = ""
		}
	}
	if b.item != nil {
		b.viewport.SetContent(wrapText(b.synopsisText(), b.synopsisWrapWidth()))
	}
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

// ClearCover resets the rendered cover image so it can be re-fetched on protocol change.
func (b *InfoBox) ClearCover() {
	b.cover = nil
	if b.item != nil && strings.TrimSpace(b.item.CoverURL) != "" {
		b.coverStatus = "Loading cover..."
	} else {
		b.coverStatus = ""
	}
}

// CoverDimensions returns portrait 2:3 cell dimensions for the cover pane.
func (b *InfoBox) CoverDimensions() (cols, rows int) {
	cols = 22
	rows = 14
	if b.width >= 66 && b.height >= 22 {
		cols = 28
		rows = 16
	} else if b.width < 52 || b.height < 18 {
		cols = 16
		rows = 10
	}
	switch b.scale {
	case "compact":
		cols -= 4
		if cols < 14 {
			cols = 14
		}
		rows -= 3
		if rows < 8 {
			rows = 8
		}
	case "large":
		cols += 6
		if cols > 34 {
			cols = 34
		}
		rows += 4
		if rows > 20 {
			rows = 20
		}
		if b.width > 0 && b.width-cols-8 < 18 {
			cols = maxInt(16, b.width-26)
		}
		if b.height > 0 && b.height-rows-4 < 4 {
			rows = maxInt(8, b.height-8)
		}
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
		body := clampLinesHeight(lipgloss.Place(innerW, innerH, lipgloss.Center, lipgloss.Center, art), innerH)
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
	primaryTitle := item.DisplayTitleFor(b.nameLang)
	metaLines = append(metaLines, titleStyle.Render(truncateRunes(primaryTitle, metaWidth)))
	altTitle := item.RomajiTitle
	if strings.EqualFold(strings.TrimSpace(b.nameLang), "romaji") {
		altTitle = item.EnglishTitle
	}
	if altTitle != "" && !strings.EqualFold(altTitle, primaryTitle) {
		metaLines = append(metaLines, b.styles.Muted.Render(truncateRunes(altTitle, metaWidth)))
	}

	var facts []string
	if item.Format != "" {
		facts = append(facts, item.Format)
	}
	if item.Status != "" {
		facts = append(facts, item.Status)
	}
	if item.Season != "" && item.Year > 0 {
		facts = append(facts, fmt.Sprintf("%s %d", strings.ToUpper(item.Season), item.Year))
	} else if item.Year > 0 {
		facts = append(facts, fmt.Sprintf("%d", item.Year))
	}
	if item.Rating != "" {
		facts = append(facts, item.Rating)
	}
	if len(facts) > 0 {
		metaLines = append(metaLines, b.styles.Accent.Render(truncateRunes(strings.Join(facts, " · "), metaWidth)))
	}

	if item.CommunityScore > 0 || item.Rank > 0 {
		var ratingParts []string
		if item.CommunityScore > 0 {
			srcTag := ""
			switch strings.ToLower(item.MetaSource) {
			case "anilist":
				srcTag = " (AL)"
			case "mal", "myanimelist":
				srcTag = " (MAL)"
			}
			ratingParts = append(ratingParts, fmt.Sprintf("★ %.1f%s", item.CommunityScore, srcTag))
		}
		if item.Rank > 0 {
			ratingParts = append(ratingParts, fmt.Sprintf("#%d", item.Rank))
		}
		metaLines = append(metaLines, b.styles.Warning.Render(truncateRunes(strings.Join(ratingParts, " · "), metaWidth)))
	}

	epStr := "?"
	if item.TotalEpisodes > 0 {
		epStr = fmt.Sprintf("%d", item.TotalEpisodes)
	}
	progLine := fmt.Sprintf("Progress: %d / %s", item.Progress, epStr)
	if item.Score > 0 {
		progLine += fmt.Sprintf(" · Yours: %.1f/10", item.Score)
	}
	if item.HasNewEpisodes {
		progLine += " " + b.styles.BadgeNew.Render("[NEW]")
	}
	metaLines = append(metaLines, b.styles.Foreground.Render(truncateRunes(progLine, metaWidth)))

	if len(item.Studios) > 0 {
		metaLines = append(metaLines, b.styles.Muted.Render("Studio: "+truncateRunes(strings.Join(item.Studios, ", "), maxInt(8, metaWidth-8))))
	}
	if len(item.Genres) > 0 {
		metaLines = append(metaLines, b.styles.Muted.Render("Genres: "+truncateRunes(strings.Join(item.Genres, ", "), maxInt(8, metaWidth-8))))
	}
	if item.ProviderName != "" {
		metaLines = append(metaLines, b.styles.Muted.Render("Provider: "+item.ProviderName))
	}
	var hintLine string
	if len(item.Related) > 0 {
		hintLine = fmt.Sprintf("Enter / Click: Actions  •  R: Related (%d)  •  w: Watch  •  d: Download", len(item.Related))
	} else {
		hintLine = "Enter / Click: Actions & Edit  •  w: Watch  •  d: Download"
	}
	if b.IsCoverHidden() {
		hintLine += "  •  v: View Cover"
	} else if b.hideRestrictedCovers && b.IsCoverRestricted() && b.coverRevealed {
		hintLine += "  •  v: Hide Cover"
	}
	metaLines = append(metaLines, b.styles.Download.Render(hintLine))

	metaCol := lipgloss.NewStyle().Width(metaWidth).Render(strings.Join(metaLines, "\n"))

	if showCover {
		var coverView string
		switch {
		case b.IsCoverHidden():
			badge := b.styles.Warning.Render("[ R-17+ / 18+ ]")
			msg := lipgloss.JoinVertical(lipgloss.Center,
				badge,
				b.styles.Muted.Render("Cover Hidden"),
				"",
				b.styles.Accent.Render("Press v to view"),
			)
			coverView = lipgloss.Place(coverCols, coverRows, lipgloss.Center, lipgloss.Center, msg)
		case b.cover != nil && b.cover.Protocol == cover.ProtocolUeberzug && b.cover.FilePath != "":
			// Reserve blank cell rectangle for external ueberzugpp layer placement.
			coverView = lipgloss.NewStyle().Width(coverCols).Height(coverRows).Render("")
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

	synTitle := "Synopsis"
	if item.MetaSource != "" {
		synTitle = fmt.Sprintf("Synopsis (%s)", item.MetaSource)
	}
	synHeader := b.styles.PaneTitleMuted.Render(synTitle)
	if b.focused {
		synHeader = b.styles.PaneTitle.Render(synTitle + " (↑/↓ scroll)")
	}
	topH := lipgloss.Height(topSection)
	availVP := innerH - topH - 2
	var content string
	if availVP >= 2 {
		b.viewport.Height = availVP
		synBody := b.viewport.View()
		content = lipgloss.JoinVertical(lipgloss.Left, topSection, "", synHeader, synBody)
	} else {
		content = topSection
	}
	content = clampLinesHeight(content, innerH)
	return border.Width(b.width - 2).Height(innerH).Render(content)
}

func clampLinesHeight(s string, maxLines int) string {
	if maxLines <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= maxLines {
		return s
	}
	return strings.Join(lines[:maxLines], "\n")
}

func (b *InfoBox) synopsisText() string {
	if b.item == nil {
		return ""
	}
	var body string
	if strings.TrimSpace(b.item.Description) != "" {
		body = cleanSynopsis(b.item.Description)
	} else if !b.item.DetailsLoaded && (b.item.AnilistID > 0 || b.item.MalID > 0) {
		body = "Loading synopsis..."
	} else {
		body = "No synopsis available."
	}

	if len(b.item.Related) > 0 {
		var sb strings.Builder
		sb.WriteString(body)
		sb.WriteString(fmt.Sprintf("\n\nRelated Anime (%d) [press R to open]:", len(b.item.Related)))
		for _, rel := range b.item.Related {
			line := fmt.Sprintf("\n  • [%s] %s", rel.RelationType, rel.DisplayTitle(b.nameLang))
			var meta []string
			if rel.Format != "" {
				meta = append(meta, rel.Format)
			}
			if lbl := UnreleasedStatusLabel(rel.Status); lbl != "" {
				meta = append(meta, lbl)
			}
			if rel.Year > 0 {
				meta = append(meta, fmt.Sprintf("%d", rel.Year))
			}
			if rel.Score > 0 {
				meta = append(meta, fmt.Sprintf("★ %.1f", rel.Score))
			}
			if len(meta) > 0 {
				line += " (" + strings.Join(meta, " · ") + ")"
			}
			sb.WriteString(line)
		}
		return sb.String()
	}
	return body
}

var malRewriteRE = regexp.MustCompile(`(?i)\s*\[written by mal rewrite\]\s*$`)
var sourceNoteRE = regexp.MustCompile(`(?i)\s*\(source:\s*[^)]+\)\s*$`)
var multiNewlineRE = regexp.MustCompile(`\n{3,}`)

func cleanSynopsis(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "No synopsis available."
	}
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = htmlTagRE.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&#039;", "'")
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = strings.ReplaceAll(s, "&apos;", "'")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = malRewriteRE.ReplaceAllString(s, "")
	s = sourceNoteRE.ReplaceAllString(s, "")
	s = multiNewlineRE.ReplaceAllString(s, "\n\n")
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
