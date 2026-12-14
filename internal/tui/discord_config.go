package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultDiscordClientID is Kaidy's default Discord Rich Presence Application ID.
	DefaultDiscordClientID        = "1581917325005688874"
	legacyUpstreamDiscordClientID = "1287457464148820089"
	defaultDiscordCover           = "https://anilist.co/img/icons/icon.svg"
	maxDiscordFieldRunes          = 128
	maxDiscordAssetURL            = 256
	maxDiscordButtonURL           = 512
	maxDiscordButtonLabel         = 32
)

// ResolveDiscordClientID returns DefaultDiscordClientID when raw is empty or matches the retired upstream default.
func ResolveDiscordClientID(raw string) string {
	cid := strings.TrimSpace(raw)
	if cid == "" || cid == legacyUpstreamDiscordClientID {
		return DefaultDiscordClientID
	}
	return cid
}

// DiscordCustomButton represents a custom button slot on the Discord Rich Presence card.
type DiscordCustomButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// DiscordRPCConfig controls how Kaidy assembles and filters its Discord Rich Presence card.
// Modeled after Limusy's editable DRP settings (presets, status slot, templates, buttons, privacy).
type DiscordRPCConfig struct {
	Preset          string              `json:"preset"`
	StatusLine      string              `json:"status_line"` // title | app | episode
	AppName         string              `json:"app_name"`
	Line1           string              `json:"line1"` // title | title_ep | episode | custom
	Line2           string              `json:"line2"` // episode_total | episode | audio_quality | title | off | custom
	Line3           string              `json:"line3"` // title | audio_ep | app | off | custom
	Line1Template   string              `json:"line1_template"`
	Line2Template   string              `json:"line2_template"`
	Line3Template   string              `json:"line3_template"`
	PausedTemplate  string              `json:"paused_template"`
	Cover           bool                `json:"cover"`
	FallbackArtwork bool                `json:"fallback_artwork"`
	Timestamps      string              `json:"timestamps"` // episode | session | off
	ShowPaused      bool                `json:"show_paused"`
	PauseBadge      bool                `json:"pause_badge"`
	HideDetails     bool                `json:"hide_details"`
	PrivateTitles   string              `json:"private_titles"`
	Button1         string              `json:"button1"` // anilist | mal | app | custom | off
	Button2         string              `json:"button2"` // mal | anilist | app | custom | off
	CustomButton1   DiscordCustomButton `json:"custom_button1"`
	CustomButton2   DiscordCustomButton `json:"custom_button2"`
}

// DiscordCardInput supplies live playback metadata to BuildDiscordCard.
type DiscordCardInput struct {
	Title         string
	Episode       int
	TotalEpisodes int
	Mode          string
	Quality       string
	CoverURL      string
	AnilistID     int
	MalID         int
	IsPaused      bool
	IsAdult       bool
	PositionSec   int
	DurationSec   int
	Enabled       bool
	DisableAdult  bool
}

// RenderedDiscordCard holds the resolved Discord Rich Presence fields shared by
// the live Discord IPC publisher and the TUI Settings preview card.
type RenderedDiscordCard struct {
	Name          string
	Details       string
	State         string
	LargeImage    string
	LargeText     string
	SmallImage    string
	SmallText     string
	TimestampMode string // episode | session | off
	Buttons       []DiscordCustomButton
	HiddenReason  string
}

// DefaultDiscordRPCConfig returns the default Full Discord Rich Presence layout.
func DefaultDiscordRPCConfig() DiscordRPCConfig {
	return DiscordRPCConfig{
		Preset:          "full",
		StatusLine:      "title",
		AppName:         "",
		Line1:           "title",
		Line2:           "episode_total",
		Line3:           "title",
		Line1Template:   "",
		Line2Template:   "",
		Line3Template:   "",
		PausedTemplate:  "Paused · Episode {ep}",
		Cover:           true,
		FallbackArtwork: true,
		Timestamps:      "episode",
		ShowPaused:      true,
		PauseBadge:      true,
		HideDetails:     false,
		PrivateTitles:   "",
		Button1:         "anilist",
		Button2:         "mal",
		CustomButton1:   DiscordCustomButton{},
		CustomButton2:   DiscordCustomButton{},
	}
}

// DiscordPresetDefaults returns a preset baseline ("full", "minimal", or "private").
func DiscordPresetDefaults(preset string) DiscordRPCConfig {
	cfg := DefaultDiscordRPCConfig()
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "minimal":
		cfg.Preset = "minimal"
		cfg.StatusLine = "app"
		cfg.Line1 = "title"
		cfg.Line2 = "episode"
		cfg.Line3 = "off"
		cfg.Cover = false
		cfg.FallbackArtwork = false
		cfg.Timestamps = "off"
		cfg.PauseBadge = false
		cfg.Button1 = "off"
		cfg.Button2 = "off"
		cfg.PausedTemplate = "Paused"
	case "private":
		cfg.Preset = "private"
		cfg.StatusLine = "app"
		cfg.HideDetails = true
		cfg.Cover = false
		cfg.FallbackArtwork = false
		cfg.Timestamps = "off"
		cfg.PauseBadge = false
		cfg.Button1 = "off"
		cfg.Button2 = "off"
	default:
		cfg.Preset = "full"
	}
	return cfg
}

// NormalizeDiscordRPCConfig clamps fields of cfg into valid enum values.
func NormalizeDiscordRPCConfig(cfg DiscordRPCConfig) DiscordRPCConfig {
	switch strings.ToLower(strings.TrimSpace(cfg.Preset)) {
	case "minimal", "private":
		cfg.Preset = strings.ToLower(strings.TrimSpace(cfg.Preset))
	default:
		cfg.Preset = "full"
	}
	switch strings.ToLower(strings.TrimSpace(cfg.StatusLine)) {
	case "app", "episode":
		cfg.StatusLine = strings.ToLower(strings.TrimSpace(cfg.StatusLine))
	default:
		cfg.StatusLine = "title"
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Line1)) {
	case "title_ep", "episode", "custom":
		cfg.Line1 = strings.ToLower(strings.TrimSpace(cfg.Line1))
	default:
		cfg.Line1 = "title"
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Line2)) {
	case "episode", "audio_quality", "title", "off", "custom":
		cfg.Line2 = strings.ToLower(strings.TrimSpace(cfg.Line2))
	default:
		cfg.Line2 = "episode_total"
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Line3)) {
	case "audio_ep", "app", "off", "custom":
		cfg.Line3 = strings.ToLower(strings.TrimSpace(cfg.Line3))
	default:
		cfg.Line3 = "title"
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Timestamps)) {
	case "session", "off":
		cfg.Timestamps = strings.ToLower(strings.TrimSpace(cfg.Timestamps))
	default:
		cfg.Timestamps = "episode"
	}
	normalizeButton := func(v, def string) string {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "anilist", "mal", "app", "custom", "off":
			return strings.ToLower(strings.TrimSpace(v))
		default:
			return def
		}
	}
	cfg.Button1 = normalizeButton(cfg.Button1, "anilist")
	cfg.Button2 = normalizeButton(cfg.Button2, "mal")
	if strings.TrimSpace(cfg.PausedTemplate) == "" {
		cfg.PausedTemplate = "Paused · Episode {ep}"
	}
	return cfg
}

// DiscordRPCFilePath returns the path to Kaidy's editable DRP config file.
func DiscordRPCFilePath(configDir string) string {
	dir := strings.TrimSpace(configDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "discord_rpc.json")
}

// LoadDiscordRPCConfig reads discord_rpc.json from configDir, falling back to defaults.
func LoadDiscordRPCConfig(configDir string) DiscordRPCConfig {
	def := DefaultDiscordRPCConfig()
	path := DiscordRPCFilePath(configDir)
	if path == "" {
		return def
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return def
	}
	parsed := def
	if err := json.Unmarshal(data, &parsed); err != nil {
		return def
	}
	return NormalizeDiscordRPCConfig(parsed)
}

// SaveDiscordRPCConfig persists cfg to discord_rpc.json inside configDir.
func SaveDiscordRPCConfig(configDir string, cfg DiscordRPCConfig) error {
	path := DiscordRPCFilePath(configDir)
	if path == "" {
		return fmt.Errorf("missing config directory for discord_rpc.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	normalized := NormalizeDiscordRPCConfig(cfg)
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func renderDiscordTemplate(tpl string, in DiscordCardInput) string {
	epStr := fmt.Sprintf("%d", maxInt(1, in.Episode))
	totStr := "?"
	if in.TotalEpisodes > 0 {
		totStr = fmt.Sprintf("%d", in.TotalEpisodes)
	}
	mode := strings.ToUpper(strings.TrimSpace(in.Mode))
	if mode != "DUB" {
		mode = "SUB"
	}
	qual := strings.TrimSpace(in.Quality)
	if qual == "" {
		qual = "best"
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Anime"
	}
	repl := strings.NewReplacer(
		"{title}", title,
		"{ep}", epStr,
		"{total}", totStr,
		"{mode}", mode,
		"{quality}", qual,
	)
	return strings.TrimSpace(repl.Replace(tpl))
}

func clampDiscordField(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		if maxRunes > 1 {
			return string(runes[:maxRunes-1]) + "…"
		}
		return string(runes[:maxRunes])
	}
	// Discord rejects single-character activity strings (< 2 chars).
	if len(runes) == 1 {
		return s + " "
	}
	return s
}

func validDiscordHTTPURL(raw string, maxLen int) (string, bool) {
	u := strings.TrimSpace(raw)
	if u == "" || len(u) > maxLen {
		return "", false
	}
	low := strings.ToLower(u)
	if !strings.HasPrefix(low, "https://") && !strings.HasPrefix(low, "http://") {
		return "", false
	}
	return u, true
}

func matchesPrivateTitles(list, title string) bool {
	if strings.TrimSpace(list) == "" || strings.TrimSpace(title) == "" {
		return false
	}
	lowTitle := strings.ToLower(title)
	parts := strings.FieldsFunc(list, func(r rune) bool {
		return r == ',' || r == '\n' || r == ';'
	})
	for _, p := range parts {
		tok := strings.ToLower(strings.TrimSpace(p))
		if tok != "" && strings.Contains(lowTitle, tok) {
			return true
		}
	}
	return false
}

func resolveDiscordButton(kind string, custom DiscordCustomButton, in DiscordCardInput) (DiscordCustomButton, bool) {
	switch kind {
	case "anilist":
		if in.AnilistID <= 0 {
			return DiscordCustomButton{}, false
		}
		return DiscordCustomButton{
			Label: "View on AniList",
			URL:   fmt.Sprintf("https://anilist.co/anime/%d", in.AnilistID),
		}, true
	case "mal":
		if in.MalID <= 0 {
			return DiscordCustomButton{}, false
		}
		return DiscordCustomButton{
			Label: "View on MAL",
			URL:   fmt.Sprintf("https://myanimelist.net/anime/%d", in.MalID),
		}, true
	case "app":
		return DiscordCustomButton{
			Label: "Get Kaidy",
			URL:   "https://github.com/v4vytsc-bit/kaidy",
		}, true
	case "custom":
		lbl := strings.TrimSpace(custom.Label)
		if lbl == "" || len([]rune(lbl)) > maxDiscordButtonLabel {
			return DiscordCustomButton{}, false
		}
		u, ok := validDiscordHTTPURL(custom.URL, maxDiscordButtonURL)
		if !ok {
			return DiscordCustomButton{}, false
		}
		return DiscordCustomButton{Label: lbl, URL: u}, true
	default:
		return DiscordCustomButton{}, false
	}
}

// BuildDiscordCard resolves the final Discord Rich Presence card fields from rpc + playback input.
// Returns (card, false) when Rich Presence should be hidden/cleared.
func BuildDiscordCard(rpc DiscordRPCConfig, in DiscordCardInput) (RenderedDiscordCard, bool) {
	rpc = NormalizeDiscordRPCConfig(rpc)

	if !in.Enabled {
		return RenderedDiscordCard{HiddenReason: "Discord Rich Presence is OFF"}, false
	}
	if in.DisableAdult && in.IsAdult {
		return RenderedDiscordCard{HiddenReason: "Suppressed for 18+ / mature anime"}, false
	}
	if in.IsPaused && !rpc.ShowPaused {
		return RenderedDiscordCard{HiddenReason: "Hidden while paused"}, false
	}

	appName := strings.TrimSpace(rpc.AppName)
	if appName == "" {
		appName = "Kaidy"
	}

	if rpc.HideDetails || matchesPrivateTitles(rpc.PrivateTitles, in.Title) {
		return RenderedDiscordCard{
			Name:          clampDiscordField(appName, maxDiscordFieldRunes),
			Details:       "Watching Anime",
			State:         clampDiscordField("On "+appName, maxDiscordFieldRunes),
			TimestampMode: "off",
		}, true
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Anime"
	}
	ep := maxInt(1, in.Episode)
	epStr := fmt.Sprintf("Episode %d", ep)
	epTotalStr := epStr
	if in.TotalEpisodes > 0 {
		epTotalStr = fmt.Sprintf("Episode %d / %d", ep, in.TotalEpisodes)
	}
	mode := strings.ToUpper(strings.TrimSpace(in.Mode))
	if mode != "DUB" {
		mode = "SUB"
	}
	qual := strings.TrimSpace(in.Quality)
	if qual == "" {
		qual = "best"
	}

	var details string
	switch rpc.Line1 {
	case "title_ep":
		details = fmt.Sprintf("%s — Ep %d", title, ep)
	case "episode":
		details = epTotalStr
	case "custom":
		details = renderDiscordTemplate(rpc.Line1Template, in)
		if details == "" {
			details = title
		}
	default:
		details = title
	}
	details = clampDiscordField(details, maxDiscordFieldRunes)

	var state string
	if in.IsPaused {
		state = renderDiscordTemplate(rpc.PausedTemplate, in)
		if state == "" {
			state = fmt.Sprintf("Paused · Episode %d", ep)
		}
	} else {
		switch rpc.Line2 {
		case "episode":
			state = epStr
		case "audio_quality":
			state = fmt.Sprintf("%s · %s", mode, qual)
		case "title":
			state = title
		case "off":
			state = ""
		case "custom":
			state = renderDiscordTemplate(rpc.Line2Template, in)
		default:
			state = epTotalStr
		}
	}
	state = clampDiscordField(state, maxDiscordFieldRunes)

	var name string
	switch rpc.StatusLine {
	case "app":
		name = appName
	case "episode":
		name = fmt.Sprintf("%s · Ep %d", title, ep)
	default:
		name = title
	}
	name = clampDiscordField(name, maxDiscordFieldRunes)

	largeImg := ""
	largeText := ""
	if rpc.Cover {
		if u, ok := validDiscordHTTPURL(in.CoverURL, maxDiscordAssetURL); ok {
			largeImg = u
		} else if rpc.FallbackArtwork {
			largeImg = defaultDiscordCover
		}
		if largeImg != "" {
			switch rpc.Line3 {
			case "audio_ep":
				largeText = fmt.Sprintf("%s · Episode %d", mode, ep)
			case "app":
				largeText = appName
			case "off":
				largeText = ""
			case "custom":
				largeText = renderDiscordTemplate(rpc.Line3Template, in)
			default:
				largeText = title
			}
			largeText = clampDiscordField(largeText, maxDiscordFieldRunes)
		}
	}

	smallImg := ""
	smallText := ""
	if in.IsPaused && rpc.PauseBadge {
		smallImg = "pause-button"
		smallText = "Paused"
	}

	tsMode := rpc.Timestamps
	if in.IsPaused && tsMode == "episode" {
		tsMode = "session"
	}

	var buttons []DiscordCustomButton
	if b1, ok := resolveDiscordButton(rpc.Button1, rpc.CustomButton1, in); ok {
		buttons = append(buttons, b1)
	}
	if b2, ok := resolveDiscordButton(rpc.Button2, rpc.CustomButton2, in); ok {
		// Avoid two identical buttons (e.g. if both slots set to "app").
		if len(buttons) == 0 || buttons[0].URL != b2.URL {
			buttons = append(buttons, b2)
		}
	}

	return RenderedDiscordCard{
		Name:          name,
		Details:       details,
		State:         state,
		LargeImage:    largeImg,
		LargeText:     largeText,
		SmallImage:    smallImg,
		SmallText:     smallText,
		TimestampMode: tsMode,
		Buttons:       buttons,
	}, true
}
