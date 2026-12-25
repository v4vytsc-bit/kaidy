package tui

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type sourcesEditorAction struct {
	save       bool
	resetStats bool
	closeModal bool
	startProbe bool
	probeID    int
	probeURL   string
	probeName  string
}

type sourcesEditorModal struct {
	state      SourcesState
	cursor     int
	adding     bool
	addField   int // 0=Name, 1=Type(consumet/web/command), 2=Endpoint(URL or Cmd), 3=Referrer
	addName    textinput.Model
	addType    string
	addTarget  textinput.Model
	addRef     textinput.Model
	addToken   textinput.Model
	easyWeb    bool
	webURL     textinput.Model
	testing    bool
	testID     int
	testURL    string
	testName   string
	testResult *WebProbeResult
	notice     string
	noticeErr  bool
}

func newSourcesEditorModal(st SourcesState) *sourcesEditorModal {
	cp := SourcesState{
		OrderMode:                    st.OrderMode,
		Sources:                      append([]SourceEntry(nil), st.Sources...),
		NoSaveCustomSourcesInPrivate: st.NoSaveCustomSourcesInPrivate,
		PrivateMode:                  st.PrivateMode,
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
	webIn := makeInput("https://example-anime-site.com", 220)
	webIn.Width = 56
	return &sourcesEditorModal{
		state:     cp,
		addName:   makeInput("e.g. myconsumet (auto for web)", 32),
		addType:   "consumet",
		addTarget: makeInput("https://your-consumet-host/anime/gogoanime", 220),
		addRef:    makeInput("optional referrer URL", 180),
		addToken:  makeInput("optional env var name (e.g. MY_SOURCE_TOKEN)", 64),
		webURL:    webIn,
	}
}

func (s *sourcesEditorModal) syncAddFocus() {
	s.addName.Blur()
	s.addTarget.Blur()
	s.addRef.Blur()
	s.addToken.Blur()
	s.webURL.Blur()
	if s.easyWeb {
		s.webURL.Focus()
		return
	}
	switch s.addField {
	case 0:
		s.addName.Focus()
	case 2:
		s.addTarget.Focus()
	case 3:
		s.addRef.Focus()
	case 4:
		s.addToken.Focus()
	}
}

func normalizeEditorWebInput(raw string) (fullURL string, baseURL string, err error) {
	uStr := strings.TrimSpace(raw)
	if uStr == "" {
		return "", "", fmt.Errorf("Website URL is required")
	}
	if !strings.Contains(uStr, "://") {
		uStr = "https://" + uStr
	}
	u, parseErr := url.Parse(uStr)
	if parseErr != nil {
		return "", "", fmt.Errorf("Invalid website URL")
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("Website URL must start with http:// or https://")
	}
	if strings.TrimSpace(u.Hostname()) == "" {
		return "", "", fmt.Errorf("Website URL must include a domain name")
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	base := strings.TrimRight((&url.URL{Scheme: scheme, Host: u.Host}).String(), "/")
	return u.String(), base, nil
}

func deriveEditorWebSourceName(rawURL string) string {
	_, base, err := normalizeEditorWebInput(rawURL)
	if err != nil {
		return "customweb"
	}
	u, err := url.Parse(base)
	if err != nil {
		return "customweb"
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if parts := strings.Split(host, "."); len(parts) > 1 {
		host = parts[0]
	}
	clean := strings.ToLower(strings.TrimSpace(host))
	clean = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(clean, "-", ""), "_", ""), " ", "")
	if clean == "" {
		return "customweb"
	}
	if len(clean) > 20 {
		clean = clean[:20]
	}
	return clean
}

func (s *sourcesEditorModal) uniqueSourceName(preferred string) string {
	base := strings.ToLower(strings.TrimSpace(preferred))
	base = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(base, "-", ""), "_", ""), " ", "")
	if base == "" {
		base = "customweb"
	}
	exists := func(cand string) bool {
		for _, ex := range s.state.Sources {
			if ex.Name == cand {
				return true
			}
		}
		return false
	}
	if !exists(base) {
		return base
	}
	for n := 2; n <= 99; n++ {
		cand := fmt.Sprintf("%s%d", base, n)
		if !exists(cand) {
			return cand
		}
	}
	return fmt.Sprintf("%s%d", base, len(s.state.Sources)+1)
}

func (s *sourcesEditorModal) beginWebProbe(rawURL, preferredName, ref string) sourcesEditorAction {
	fullURL, _, err := normalizeEditorWebInput(rawURL)
	if err != nil {
		s.notice = err.Error()
		s.noticeErr = true
		return sourcesEditorAction{}
	}
	name := strings.TrimSpace(preferredName)
	if name == "" {
		name = deriveEditorWebSourceName(fullURL)
	}
	name = s.uniqueSourceName(name)
	if strings.TrimSpace(ref) != "" {
		s.addRef.SetValue(strings.TrimSpace(ref))
	}
	s.easyWeb = false
	s.adding = false
	s.testing = true
	s.testID++
	s.testURL = fullURL
	s.testName = name
	s.testResult = nil
	s.notice = ""
	s.noticeErr = false
	return sourcesEditorAction{
		startProbe: true,
		probeID:    s.testID,
		probeURL:   fullURL,
		probeName:  name,
	}
}

func (s *sourcesEditorModal) applyProbeResult(probeID int, res WebProbeResult) {
	if !s.testing || probeID != s.testID {
		return
	}
	s.testing = false
	if strings.TrimSpace(res.URL) == "" {
		res.URL = s.testURL
	}
	cp := res
	s.testResult = &cp
	if !res.OK {
		s.notice = ""
		s.noticeErr = false
		return
	}

	name := strings.TrimSpace(s.testName)
	if name == "" {
		name = strings.TrimSpace(res.Name)
	}
	name = s.uniqueSourceName(name)
	baseURL := strings.TrimRight(strings.TrimSpace(res.BaseURL), "/")
	if baseURL == "" {
		_, b, err := normalizeEditorWebInput(res.URL)
		if err == nil {
			baseURL = b
		}
	}
	ref := strings.TrimSpace(s.addRef.Value())
	if ref == "" && baseURL != "" {
		ref = baseURL + "/"
	}
	entry := SourceEntry{
		Name:        name,
		Enabled:     true,
		Custom:      true,
		Type:        "web",
		BaseURL:     baseURL,
		Referrer:    ref,
		SearchPath:  strings.TrimSpace(res.SearchPath),
		SearchParam: strings.TrimSpace(res.SearchParam),
		Healthy:     true,
	}
	s.state.Sources = append([]SourceEntry{entry}, s.state.Sources...)
	s.cursor = 0
	s.testResult.Name = name
	s.notice = fmt.Sprintf("Added website source %q — press s to save", name)
	s.noticeErr = false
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

// handleKey processes input for Sources Manager, Easy Website URL, Add Custom Source, and Testing screens.
func (s *sourcesEditorModal) handleKey(msg tea.KeyMsg) sourcesEditorAction {
	key := msg.String()

	if s.testing {
		if key == "esc" {
			s.testing = false
			s.testID++
			s.notice = "Website test cancelled"
			s.noticeErr = false
		}
		return sourcesEditorAction{}
	}

	if s.testResult != nil {
		switch key {
		case "s", "ctrl+s":
			if s.testResult.OK {
				s.testResult = nil
				return sourcesEditorAction{save: true, closeModal: true}
			}
		case "enter":
			if !s.testResult.OK {
				prevURL := s.testResult.URL
				s.testResult = nil
				s.easyWeb = true
				s.webURL.SetValue(prevURL)
				s.syncAddFocus()
				s.notice = ""
				return sourcesEditorAction{}
			}
			s.testResult = nil
			return sourcesEditorAction{}
		case "esc":
			s.testResult = nil
			return sourcesEditorAction{}
		}
		return sourcesEditorAction{}
	}

	if s.easyWeb {
		switch key {
		case "esc":
			s.easyWeb = false
			s.webURL.Blur()
			s.notice = ""
			return sourcesEditorAction{}
		case "enter":
			return s.beginWebProbe(s.webURL.Value(), "", "")
		}
		var cmd tea.Cmd
		s.webURL, cmd = s.webURL.Update(msg)
		_ = cmd
		return sourcesEditorAction{}
	}

	if s.adding {
		switch key {
		case "esc":
			s.adding = false
			s.notice = ""
			return sourcesEditorAction{}
		case "tab", "down":
			fieldCount := 4
			if s.addType == "consumet" {
				fieldCount = 5
			}
			s.addField = (s.addField + 1) % fieldCount
			s.syncAddFocus()
			return sourcesEditorAction{}
		case "shift+tab", "up":
			fieldCount := 4
			if s.addType == "consumet" {
				fieldCount = 5
			}
			s.addField = (s.addField + fieldCount - 1) % fieldCount
			s.syncAddFocus()
			return sourcesEditorAction{}
		case "left", "right", " ":
			if s.addField == 1 {
				order := []string{"consumet", "web", "command"}
				dir := 1
				if key == "left" {
					dir = -1
				}
				s.addType = cycleOption(s.addType, order, dir, "consumet")
				switch s.addType {
				case "command":
					s.addTarget.Placeholder = "shell script taking: search|episodes|stream"
				case "web":
					s.addTarget.Placeholder = "https://example-anime-site.com"
				default:
					s.addTarget.Placeholder = "https://your-consumet-host/anime/gogoanime"
				}
				return sourcesEditorAction{}
			}
		case "enter":
			maxField := 3
			if s.addType == "consumet" {
				maxField = 4
			}
			if s.addField < maxField {
				s.addField++
				s.syncAddFocus()
				return sourcesEditorAction{}
			}
			if s.addType == "web" {
				return s.beginWebProbe(s.addTarget.Value(), s.addName.Value(), s.addRef.Value())
			}
			name := strings.ToLower(strings.TrimSpace(s.addName.Value()))
			name = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(name, " ", ""), "-", ""), "_", "")
			target := strings.TrimSpace(s.addTarget.Value())
			if name == "" || target == "" {
				s.notice = "Name and URL/Command are required"
				s.noticeErr = true
				return sourcesEditorAction{}
			}
			for _, ex := range s.state.Sources {
				if ex.Name == name {
					s.notice = fmt.Sprintf("Source %q already exists", name)
					s.noticeErr = true
					return sourcesEditorAction{}
				}
			}
			tokenEnv := ""
			if s.addType == "consumet" {
				tokenEnv = strings.TrimSpace(s.addToken.Value())
			}
			entry := SourceEntry{
				Name:     name,
				Enabled:  true,
				Custom:   true,
				Type:     s.addType,
				Referrer: strings.TrimSpace(s.addRef.Value()),
				TokenEnv: tokenEnv,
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
			return sourcesEditorAction{}
		}
		var cmd tea.Cmd
		switch s.addField {
		case 0:
			s.addName, cmd = s.addName.Update(msg)
		case 2:
			s.addTarget, cmd = s.addTarget.Update(msg)
		case 3:
			s.addRef, cmd = s.addRef.Update(msg)
		case 4:
			s.addToken, cmd = s.addToken.Update(msg)
		}
		_ = cmd
		return sourcesEditorAction{}
	}

	switch key {
	case "esc":
		return sourcesEditorAction{closeModal: true}
	case "s", "ctrl+s":
		return sourcesEditorAction{save: true, closeModal: true}
	case "r":
		return sourcesEditorAction{resetStats: true}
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
	case "p":
		s.state.NoSaveCustomSourcesInPrivate = !s.state.NoSaveCustomSourcesInPrivate
		if s.state.NoSaveCustomSourcesInPrivate {
			s.notice = "-nh mode: custom sources stay session-only (not saved to disk) — press s to save"
		} else {
			s.notice = "-nh mode: custom sources will also be saved to disk — press s to save"
		}
		s.noticeErr = false
	case " ", "enter":
		if s.cursor >= 0 && s.cursor < len(s.state.Sources) {
			s.state.Sources[s.cursor].Enabled = !s.state.Sources[s.cursor].Enabled
		}
	case "[", "K":
		s.moveCursor(-1)
	case "]", "J":
		s.moveCursor(1)
	case "w":
		s.easyWeb = true
		s.adding = false
		s.testResult = nil
		s.webURL.SetValue("")
		s.addRef.SetValue("")
		s.syncAddFocus()
		s.notice = ""
	case "a":
		s.adding = true
		s.easyWeb = false
		s.testResult = nil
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
				return sourcesEditorAction{}
			}
			s.state.Sources = append(s.state.Sources[:s.cursor], s.state.Sources[s.cursor+1:]...)
			if s.cursor >= len(s.state.Sources) && s.cursor > 0 {
				s.cursor--
			}
			s.notice = fmt.Sprintf("Removed custom source %q — press s to save", cur.Name)
			s.noticeErr = false
		}
	}
	return sourcesEditorAction{}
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

func (s *sourcesEditorModal) render(styles theme.Styles, spinnerView string, width, height int) string {
	boxW := 78
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 46 {
		boxW = 46
	}
	innerW := boxW - 6

	if s.testing {
		sp := strings.TrimSpace(spinnerView)
		if sp != "" {
			sp += " "
		}
		lines := []string{
			styles.PaneTitle.Render(truncateDisplayWidth(sp+"Website Under Testing", innerW)),
			"",
			styles.Foreground.Render(truncateDisplayWidth("The website you provided is currently under testing.", innerW)),
			"",
			styles.Accent.Render("Website URL: ") + styles.Foreground.Render(truncateDisplayWidth(s.testURL, innerW-13)),
			"",
			styles.Muted.Render(truncateDisplayWidth("Checking low-security access and scraping 5 anime + their episodes...", innerW)),
			"",
			styles.Muted.Render(truncateDisplayWidth("Esc: cancel test", innerW)),
		}
		box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	if s.testResult != nil {
		res := s.testResult
		var lines []string
		if res.OK {
			lines = append(lines,
				styles.Success.Render(truncateDisplayWidth(fmt.Sprintf("✓ Website Verified & Added (%s)", res.Name), innerW)),
				"",
				styles.Accent.Render("Website URL: ")+styles.Foreground.Render(truncateDisplayWidth(res.URL, innerW-13)),
				"",
				styles.PaneTitle.Render(fmt.Sprintf("Verified %d Anime Samples:", len(res.Samples))),
			)
			for i, sample := range res.Samples {
				row := fmt.Sprintf("  %d. %s (%d eps)", i+1, sample.Title, sample.Episodes)
				lines = append(lines, styles.Foreground.Render(truncateDisplayWidth(row, innerW)))
			}
			lines = append(lines,
				"",
				styles.Muted.Render(truncateDisplayWidth("s: Save & Apply  •  Enter / Esc: Back to Sources", innerW)),
			)
		} else {
			reason := strings.TrimSpace(res.Reason)
			if reason == "" {
				reason = "This website cannot be scraped as a low-security anime source"
			}
			lines = append(lines,
				styles.Error.Render(truncateDisplayWidth("✗ This website can't be added", innerW)),
				"",
				styles.Accent.Render("Website URL: ")+styles.Foreground.Render(truncateDisplayWidth(res.URL, innerW-13)),
				"",
			)
			for _, rl := range strings.Split(wrapText("R: "+reason, innerW), "\n") {
				lines = append(lines, styles.Warning.Render(rl))
			}
			lines = append(lines,
				"",
				styles.Muted.Render(truncateDisplayWidth("Enter: edit & retry URL  •  Esc: Back to Sources", innerW)),
			)
		}
		box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	if s.easyWeb {
		lines := []string{
			styles.PaneTitle.Render("Add Anime Website (Easy Mode)"),
			styles.Muted.Render(truncateDisplayWidth("Paste any open / low-security anime site URL — Kaidy will test 5 anime & episodes first.", innerW)),
			"",
			styles.Foreground.Render("Website URL: ") + s.webURL.View(),
			"",
		}
		if s.state.PrivateMode && s.state.NoSaveCustomSourcesInPrivate {
			lines = append(lines, styles.Warning.Render(truncateDisplayWidth("[PRIVATE · -nh] Custom sources added here won't be saved to disk", innerW)), "")
		}
		if s.notice != "" {
			st := styles.Success
			if s.noticeErr {
				st = styles.Error
			}
			lines = append(lines, st.Render(truncateDisplayWidth(s.notice, innerW)), "")
		}
		lines = append(lines, styles.Muted.Render(truncateDisplayWidth("Enter: accept URL & start testing  •  Esc: back", innerW)))
		box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	if s.adding {
		typeHint := "Consumet HTTP API (/<query>, /info/<id>, /watch/<epId>)"
		switch s.addType {
		case "command":
			typeHint = "Executable Command (args: search|episodes|stream)"
		case "web":
			typeHint = "Low-Security Website URL (auto-probed for 5 anime & episodes)"
		}
		lines := []string{
			styles.PaneTitle.Render("Add Custom Streaming Source"),
			styles.Muted.Render(truncateDisplayWidth(typeHint, innerW)),
			"",
			styles.Foreground.Render("Name:     ") + s.addName.View(),
			styles.Foreground.Render("Type:     ") + styles.Accent.Render(fmt.Sprintf("◀ %s ▶ (Space to switch)", s.addType)),
			styles.Foreground.Render("Endpoint: ") + s.addTarget.View(),
			styles.Foreground.Render("Referrer: ") + s.addRef.View(),
		}
		if s.addType == "consumet" {
			lines = append(lines, styles.Foreground.Render("TokenEnv: ") + s.addToken.View())
		}
		lines = append(lines, "")
		if s.state.PrivateMode && s.state.NoSaveCustomSourcesInPrivate {
			lines = append(lines, styles.Warning.Render(truncateDisplayWidth("[PRIVATE · -nh] Custom sources added here won't be saved to disk", innerW)), "")
		}
		if s.notice != "" {
			st := styles.Success
			if s.noticeErr {
				st = styles.Error
			}
			lines = append(lines, st.Render(truncateDisplayWidth(s.notice, innerW)), "")
		}
		lines = append(lines, styles.Muted.Render(truncateDisplayWidth("Tab/↑/↓: field  •  Enter: next / test or add source  •  Esc: back", innerW)))
		box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
	}

	modeLabel := "Auto (Smart Speed & Health)"
	if s.state.OrderMode == "manual" {
		modeLabel = "Manual (Custom Order)"
	}
	privateStorageLabel := "Store to disk"
	if s.state.NoSaveCustomSourcesInPrivate {
		privateStorageLabel = "Don't store (session-only)"
	}

	lines := []string{
		styles.PaneTitle.Render(truncateDisplayWidth("Streaming Sources — Smart Auto / Manual / Custom", innerW)),
		styles.Accent.Render(truncateDisplayWidth(fmt.Sprintf("Order Mode: ◀  %s  ▶   (m or ←/→ to switch)", modeLabel), innerW)),
		styles.Foreground.Render(truncateDisplayWidth(fmt.Sprintf("Private (-nh) Custom Sources: ◀  %s  ▶   (p to toggle)", privateStorageLabel), innerW)),
	}
	if s.state.PrivateMode && s.state.NoSaveCustomSourcesInPrivate {
		lines = append(lines, styles.Warning.Render(truncateDisplayWidth("[PRIVATE · -nh] Custom sources added here won't be saved to disk", innerW)))
	}
	lines = append(lines, "")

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

	footer1 := "Space: toggle  •  w: add website (easy)  •  a: add custom  •  x: delete custom"
	footer2 := "[/] or J/K: order  •  m: Auto/Manual  •  p: -nh storage  •  r: reset stats  •  s: save"
	lines = append(lines,
		"",
		styles.Muted.Render(truncateDisplayWidth(footer1, innerW)),
		styles.Muted.Render(truncateDisplayWidth(footer2, innerW)),
	)

	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
