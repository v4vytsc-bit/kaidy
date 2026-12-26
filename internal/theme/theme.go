package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"gopkg.in/yaml.v3"
)

// Palette defines the customizable colors used throughout Kaidy's TUI.
type Palette struct {
	Preset          string `yaml:"preset,omitempty"`
	Foreground      string `yaml:"foreground,omitempty"`
	Muted           string `yaml:"muted,omitempty"`
	BorderActive    string `yaml:"border_active,omitempty"`
	BorderInactive  string `yaml:"border_inactive,omitempty"`
	Accent          string `yaml:"accent,omitempty"`
	AccentSecondary string `yaml:"accent_secondary,omitempty"`
	TableSelectedFg string `yaml:"table_selected_fg,omitempty"`
	TableSelectedBg string `yaml:"table_selected_bg,omitempty"`
	Spinner         string `yaml:"spinner,omitempty"`
	BadgeNew        string `yaml:"badge_new,omitempty"`
	BadgeSub        string `yaml:"badge_sub,omitempty"`
	BadgeDub        string `yaml:"badge_dub,omitempty"`
	Success         string `yaml:"success,omitempty"`
	Warning         string `yaml:"warning,omitempty"`
	Error           string `yaml:"error,omitempty"`
	AsciiArt        string `yaml:"ascii_art,omitempty"`
	DownloadAccent  string `yaml:"download_accent,omitempty"`
	StatusBarBg     string `yaml:"status_bar_bg,omitempty"`
	StatusBarFg     string `yaml:"status_bar_fg,omitempty"`
}

// Styles holds precomputed Lipgloss styles derived from a Palette.
type Styles struct {
	Palette Palette

	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	TabBar         lipgloss.Style
	TitleBanner    lipgloss.Style
	PaneActive     lipgloss.Style
	PaneInactive   lipgloss.Style
	PaneTitle      lipgloss.Style
	PaneTitleMuted lipgloss.Style

	TableHeader   lipgloss.Style
	TableSelected lipgloss.Style

	PillActive   lipgloss.Style
	PillInactive lipgloss.Style

	BadgeNew lipgloss.Style
	BadgeSub lipgloss.Style
	BadgeDub lipgloss.Style

	Foreground lipgloss.Style
	Muted      lipgloss.Style
	Accent     lipgloss.Style
	Success    lipgloss.Style
	Warning    lipgloss.Style
	Error      lipgloss.Style
	Spinner    lipgloss.Style
	AsciiArt   lipgloss.Style
	Download   lipgloss.Style

	StatusBar    lipgloss.Style
	Footer       lipgloss.Style
	ModalBox     lipgloss.Style
	NowPlayingBg lipgloss.Style
}

var builtinPresets = map[string]Palette{
	"kaidy": {
		Preset:          "kaidy",
		Foreground:      "#f8f8f2",
		Muted:           "#8b8fa8",
		BorderActive:    "#9b6dff",
		BorderInactive:  "#44475a",
		Accent:          "#ff6699",
		AccentSecondary: "#00d2d3",
		TableSelectedFg: "#11121a",
		TableSelectedBg: "#9b6dff",
		Spinner:         "#ff6699",
		BadgeNew:        "#50fa7b",
		BadgeSub:        "#00d2d3",
		BadgeDub:        "#ffb86c",
		Success:         "#50fa7b",
		Warning:         "#f1fa8c",
		Error:           "#ff5555",
		AsciiArt:        "#9b6dff",
		DownloadAccent:  "#ff6699",
		StatusBarBg:     "#232536",
		StatusBarFg:     "#f8f8f2",
	},
	"catppuccin": {
		Preset:          "catppuccin",
		Foreground:      "#cdd6f4",
		Muted:           "#9399b2",
		BorderActive:    "#cba6f7",
		BorderInactive:  "#45475a",
		Accent:          "#f5c2e7",
		AccentSecondary: "#89b4fa",
		TableSelectedFg: "#1e1e2e",
		TableSelectedBg: "#cba6f7",
		Spinner:         "#f5c2e7",
		BadgeNew:        "#a6e3a1",
		BadgeSub:        "#89dceb",
		BadgeDub:        "#fab387",
		Success:         "#a6e3a1",
		Warning:         "#f9e2af",
		Error:           "#f38ba8",
		AsciiArt:        "#cba6f7",
		DownloadAccent:  "#f5c2e7",
		StatusBarBg:     "#313244",
		StatusBarFg:     "#cdd6f4",
	},
	"tokyo-night": {
		Preset:          "tokyo-night",
		Foreground:      "#c0caf5",
		Muted:           "#7982a9",
		BorderActive:    "#7aa2f7",
		BorderInactive:  "#3b4261",
		Accent:          "#bb9af7",
		AccentSecondary: "#7dcfff",
		TableSelectedFg: "#1a1b26",
		TableSelectedBg: "#7aa2f7",
		Spinner:         "#bb9af7",
		BadgeNew:        "#9ece6a",
		BadgeSub:        "#7dcfff",
		BadgeDub:        "#e0af68",
		Success:         "#9ece6a",
		Warning:         "#e0af68",
		Error:           "#f7768e",
		AsciiArt:        "#7aa2f7",
		DownloadAccent:  "#f7768e",
		StatusBarBg:     "#24283b",
		StatusBarFg:     "#c0caf5",
	},
	"nord": {
		Preset:          "nord",
		Foreground:      "#eceff4",
		Muted:           "#81a1c1",
		BorderActive:    "#88c0d0",
		BorderInactive:  "#4c566a",
		Accent:          "#8fbcbb",
		AccentSecondary: "#81a1c1",
		TableSelectedFg: "#2e3440",
		TableSelectedBg: "#88c0d0",
		Spinner:         "#88c0d0",
		BadgeNew:        "#a3be8c",
		BadgeSub:        "#88c0d0",
		BadgeDub:        "#ebcb8b",
		Success:         "#a3be8c",
		Warning:         "#ebcb8b",
		Error:           "#bf616a",
		AsciiArt:        "#88c0d0",
		DownloadAccent:  "#b48ead",
		StatusBarBg:     "#3b4252",
		StatusBarFg:     "#eceff4",
	},
	"dracula": {
		Preset:          "dracula",
		Foreground:      "#f8f8f2",
		Muted:           "#6272a4",
		BorderActive:    "#bd93f9",
		BorderInactive:  "#44475a",
		Accent:          "#ff79c6",
		AccentSecondary: "#8be9fd",
		TableSelectedFg: "#282a36",
		TableSelectedBg: "#bd93f9",
		Spinner:         "#ff79c6",
		BadgeNew:        "#50fa7b",
		BadgeSub:        "#8be9fd",
		BadgeDub:        "#ffb86c",
		Success:         "#50fa7b",
		Warning:         "#f1fa8c",
		Error:           "#ff5555",
		AsciiArt:        "#bd93f9",
		DownloadAccent:  "#ff79c6",
		StatusBarBg:     "#343746",
		StatusBarFg:     "#f8f8f2",
	},
	"gruvbox": {
		Preset:          "gruvbox",
		Foreground:      "#ebdbb2",
		Muted:           "#928374",
		BorderActive:    "#fe8019",
		BorderInactive:  "#504945",
		Accent:          "#fabd2f",
		AccentSecondary: "#8ec07c",
		TableSelectedFg: "#282828",
		TableSelectedBg: "#fe8019",
		Spinner:         "#fabd2f",
		BadgeNew:        "#b8bb26",
		BadgeSub:        "#83a598",
		BadgeDub:        "#fe8019",
		Success:         "#b8bb26",
		Warning:         "#fabd2f",
		Error:           "#fb4934",
		AsciiArt:        "#fe8019",
		DownloadAccent:  "#d3869b",
		StatusBarBg:     "#3c3836",
		StatusBarFg:     "#ebdbb2",
	},
	"rose-pine": {
		Preset:          "rose-pine",
		Foreground:      "#e0def4",
		Muted:           "#908caa",
		BorderActive:    "#c4a7e7",
		BorderInactive:  "#403d52",
		Accent:          "#ebbcba",
		AccentSecondary: "#9ccfd8",
		TableSelectedFg: "#191724",
		TableSelectedBg: "#c4a7e7",
		Spinner:         "#ebbcba",
		BadgeNew:        "#9ccfd8",
		BadgeSub:        "#31748f",
		BadgeDub:        "#f6c177",
		Success:         "#9ccfd8",
		Warning:         "#f6c177",
		Error:           "#eb6f92",
		AsciiArt:        "#c4a7e7",
		DownloadAccent:  "#ebbcba",
		StatusBarBg:     "#26233a",
		StatusBarFg:     "#e0def4",
	},
	"kanagawa": {
		Preset:          "kanagawa",
		Foreground:      "#dcd7ba",
		Muted:           "#727169",
		BorderActive:    "#7e9cd8",
		BorderInactive:  "#363646",
		Accent:          "#957fb8",
		AccentSecondary: "#7aa89f",
		TableSelectedFg: "#1f1f28",
		TableSelectedBg: "#7e9cd8",
		Spinner:         "#957fb8",
		BadgeNew:        "#98bb6c",
		BadgeSub:        "#7e9cd8",
		BadgeDub:        "#ffa066",
		Success:         "#98bb6c",
		Warning:         "#e6c384",
		Error:           "#e82424",
		AsciiArt:        "#7e9cd8",
		DownloadAccent:  "#d27e99",
		StatusBarBg:     "#2a2a37",
		StatusBarFg:     "#dcd7ba",
	},
	"monokai": {
		Preset:          "monokai",
		Foreground:      "#fcfcfa",
		Muted:           "#939293",
		BorderActive:    "#ffd866",
		BorderInactive:  "#403e41",
		Accent:          "#ff6188",
		AccentSecondary: "#78dce8",
		TableSelectedFg: "#2d2a2e",
		TableSelectedBg: "#ffd866",
		Spinner:         "#ff6188",
		BadgeNew:        "#a9dc76",
		BadgeSub:        "#78dce8",
		BadgeDub:        "#fc9867",
		Success:         "#a9dc76",
		Warning:         "#ffd866",
		Error:           "#ff6188",
		AsciiArt:        "#ab9df2",
		DownloadAccent:  "#ff6188",
		StatusBarBg:     "#383539",
		StatusBarFg:     "#fcfcfa",
	},
	// Light presets: dark ink on paper-toned backgrounds for daytime terminals.
	"latte": {
		Preset:          "latte",
		Foreground:      "#4c4f69",
		Muted:           "#7c7f93",
		BorderActive:    "#1e66f5",
		BorderInactive:  "#bcc0cc",
		Accent:          "#ea76cb",
		AccentSecondary: "#179299",
		TableSelectedFg: "#eff1f5",
		TableSelectedBg: "#1e66f5",
		Spinner:         "#ea76cb",
		BadgeNew:        "#40a02b",
		BadgeSub:        "#179299",
		BadgeDub:        "#fe640b",
		Success:         "#40a02b",
		Warning:         "#df8e1d",
		Error:           "#d20f39",
		AsciiArt:        "#8839ef",
		DownloadAccent:  "#ea76cb",
		StatusBarBg:     "#ccd0da",
		StatusBarFg:     "#4c4f69",
	},
	"daylight": {
		Preset:          "daylight",
		Foreground:      "#1f2937",
		Muted:           "#6b7280",
		BorderActive:    "#2563eb",
		BorderInactive:  "#d1d5db",
		Accent:          "#db2777",
		AccentSecondary: "#0891b2",
		TableSelectedFg: "#f9fafb",
		TableSelectedBg: "#2563eb",
		Spinner:         "#db2777",
		BadgeNew:        "#16a34a",
		BadgeSub:        "#0891b2",
		BadgeDub:        "#d97706",
		Success:         "#16a34a",
		Warning:         "#d97706",
		Error:           "#dc2626",
		AsciiArt:        "#2563eb",
		DownloadAccent:  "#db2777",
		StatusBarBg:     "#e5e7eb",
		StatusBarFg:     "#1f2937",
	},
	"paper": {
		Preset:          "paper",
		Foreground:      "#433422",
		Muted:           "#8a7660",
		BorderActive:    "#b45309",
		BorderInactive:  "#d6c7b0",
		Accent:          "#c2410c",
		AccentSecondary: "#155e75",
		TableSelectedFg: "#fdf6ec",
		TableSelectedBg: "#b45309",
		Spinner:         "#c2410c",
		BadgeNew:        "#15803d",
		BadgeSub:        "#155e75",
		BadgeDub:        "#a16207",
		Success:         "#15803d",
		Warning:         "#a16207",
		Error:           "#b91c1c",
		AsciiArt:        "#b45309",
		DownloadAccent:  "#c2410c",
		StatusBarBg:     "#eadfce",
		StatusBarFg:     "#433422",
	},
	"sakura": {
		Preset:          "sakura",
		Foreground:      "#4a2c3a",
		Muted:           "#8d6e7b",
		BorderActive:    "#db2777",
		BorderInactive:  "#e5c7d4",
		Accent:          "#ec4899",
		AccentSecondary: "#9333ea",
		TableSelectedFg: "#fff5f9",
		TableSelectedBg: "#db2777",
		Spinner:         "#ec4899",
		BadgeNew:        "#15803d",
		BadgeSub:        "#9333ea",
		BadgeDub:        "#c2410c",
		Success:         "#15803d",
		Warning:         "#b45309",
		Error:           "#be123c",
		AsciiArt:        "#db2777",
		DownloadAccent:  "#ec4899",
		StatusBarBg:     "#f5e1ea",
		StatusBarFg:     "#4a2c3a",
	},
	"mint": {
		Preset:          "mint",
		Foreground:      "#1e3a34",
		Muted:           "#5b7a72",
		BorderActive:    "#0d9488",
		BorderInactive:  "#c2dcd6",
		Accent:          "#059669",
		AccentSecondary: "#0284c7",
		TableSelectedFg: "#f0fdfa",
		TableSelectedBg: "#0d9488",
		Spinner:         "#059669",
		BadgeNew:        "#16a34a",
		BadgeSub:        "#0284c7",
		BadgeDub:        "#d97706",
		Success:         "#16a34a",
		Warning:         "#d97706",
		Error:           "#dc2626",
		AsciiArt:        "#0d9488",
		DownloadAccent:  "#059669",
		StatusBarBg:     "#d7ece7",
		StatusBarFg:     "#1e3a34",
	},
	"lavender": {
		Preset:          "lavender",
		Foreground:      "#2e2a4a",
		Muted:           "#6d688f",
		BorderActive:    "#7c3aed",
		BorderInactive:  "#d4cef0",
		Accent:          "#a855f7",
		AccentSecondary: "#2563eb",
		TableSelectedFg: "#f5f3ff",
		TableSelectedBg: "#7c3aed",
		Spinner:         "#a855f7",
		BadgeNew:        "#16a34a",
		BadgeSub:        "#2563eb",
		BadgeDub:        "#d97706",
		Success:         "#16a34a",
		Warning:         "#d97706",
		Error:           "#dc2626",
		AsciiArt:        "#7c3aed",
		DownloadAccent:  "#a855f7",
		StatusBarBg:     "#e5e0f7",
		StatusBarFg:     "#2e2a4a",
	},
	"nord-light": {
		Preset:          "nord-light",
		Foreground:      "#2e3440",
		Muted:           "#616e88",
		BorderActive:    "#5e81ac",
		BorderInactive:  "#d8dee9",
		Accent:          "#88c0d0",
		AccentSecondary: "#5e81ac",
		TableSelectedFg: "#eceff4",
		TableSelectedBg: "#5e81ac",
		Spinner:         "#5e81ac",
		BadgeNew:        "#a3be8c",
		BadgeSub:        "#5e81ac",
		BadgeDub:        "#d08770",
		Success:         "#6c9455",
		Warning:         "#b88a2e",
		Error:           "#bf616a",
		AsciiArt:        "#5e81ac",
		DownloadAccent:  "#b48ead",
		StatusBarBg:     "#e5e9f0",
		StatusBarFg:     "#2e3440",
	},
	"solarized-light": {
		Preset:          "solarized-light",
		Foreground:      "#586e75",
		Muted:           "#93a1a1",
		BorderActive:    "#268bd2",
		BorderInactive:  "#d3cbb7",
		Accent:          "#d33682",
		AccentSecondary: "#2aa198",
		TableSelectedFg: "#fdf6e3",
		TableSelectedBg: "#268bd2",
		Spinner:         "#d33682",
		BadgeNew:        "#859900",
		BadgeSub:        "#2aa198",
		BadgeDub:        "#cb4b16",
		Success:         "#859900",
		Warning:         "#b58900",
		Error:           "#dc322f",
		AsciiArt:        "#268bd2",
		DownloadAccent:  "#6c71c4",
		StatusBarBg:     "#eee8d5",
		StatusBarFg:     "#586e75",
	},
	"peach": {
		Preset:          "peach",
		Foreground:      "#43281c",
		Muted:           "#8c6a5a",
		BorderActive:    "#ea580c",
		BorderInactive:  "#ebd2c5",
		Accent:          "#e11d48",
		AccentSecondary: "#0d9488",
		TableSelectedFg: "#fff7f2",
		TableSelectedBg: "#ea580c",
		Spinner:         "#e11d48",
		BadgeNew:        "#15803d",
		BadgeSub:        "#0d9488",
		BadgeDub:        "#b45309",
		Success:         "#15803d",
		Warning:         "#b45309",
		Error:           "#be123c",
		AsciiArt:        "#ea580c",
		DownloadAccent:  "#e11d48",
		StatusBarBg:     "#f7e4da",
		StatusBarFg:     "#43281c",
	},
}

// PresetNames returns all built-in preset names in deterministic sorted order.
func PresetNames() []string {
	names := make([]string, 0, len(builtinPresets))
	for name := range builtinPresets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// DefaultDarkPreset and DefaultLightPreset are the built-in presets that best
// match Kaidy's cyan-on-obsidian geometric logo in dark and light terminals.
const (
	DefaultDarkPreset  = "nord"
	DefaultLightPreset = "mint"
)

// DetectDefaultPreset picks DefaultLightPreset ("mint") when the terminal
// advertises a light background via COLORFGBG, and DefaultDarkPreset ("nord")
// otherwise. Never blocks on stdin.
func DetectDefaultPreset() string {
	colorFGBG := strings.TrimSpace(os.Getenv("COLORFGBG"))
	if colorFGBG != "" {
		parts := strings.Split(colorFGBG, ";")
		if len(parts) > 0 {
			bg := strings.TrimSpace(parts[len(parts)-1])
			switch bg {
			case "7", "15":
				return DefaultLightPreset
			}
		}
	}
	return DefaultDarkPreset
}

// NormalizePreset canonicalizes a preset name, falling back to DefaultDarkPreset ("nord").
func NormalizePreset(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "kaizen" {
		key = "kaidy"
	}
	if _, ok := builtinPresets[key]; ok {
		return key
	}
	return DefaultDarkPreset
}

// Preset returns the built-in Palette for name (or DefaultDarkPreset if unknown).
func Preset(name string) Palette {
	return builtinPresets[NormalizePreset(name)]
}

// Merge overlays non-empty fields from override onto base.
func Merge(base, override Palette) Palette {
	out := base
	set := func(dst *string, val string) {
		if v := strings.TrimSpace(val); v != "" {
			*dst = v
		}
	}
	set(&out.Preset, override.Preset)
	set(&out.Foreground, override.Foreground)
	set(&out.Muted, override.Muted)
	set(&out.BorderActive, override.BorderActive)
	set(&out.BorderInactive, override.BorderInactive)
	set(&out.Accent, override.Accent)
	set(&out.AccentSecondary, override.AccentSecondary)
	set(&out.TableSelectedFg, override.TableSelectedFg)
	set(&out.TableSelectedBg, override.TableSelectedBg)
	set(&out.Spinner, override.Spinner)
	set(&out.BadgeNew, override.BadgeNew)
	set(&out.BadgeSub, override.BadgeSub)
	set(&out.BadgeDub, override.BadgeDub)
	set(&out.Success, override.Success)
	set(&out.Warning, override.Warning)
	set(&out.Error, override.Error)
	set(&out.AsciiArt, override.AsciiArt)
	set(&out.DownloadAccent, override.DownloadAccent)
	set(&out.StatusBarBg, override.StatusBarBg)
	set(&out.StatusBarFg, override.StatusBarFg)
	return out
}

// ThemeFilePath returns the path to theme.yaml inside configDir.
func ThemeFilePath(configDir string) string {
	return filepath.Join(configDir, "theme.yaml")
}

// Load reads <configDir>/theme.yaml if present and applies it over presetName.
// Missing or malformed theme files degrade gracefully to the built-in preset.
func Load(configDir, presetName string) Styles {
	return LoadScaled(configDir, presetName, "normal")
}

// NormalizeScale canonicalizes UI scale into "compact", "normal", or "large".
func NormalizeScale(scale string) string {
	switch strings.ToLower(strings.TrimSpace(scale)) {
	case "compact", "small":
		return "compact"
	case "large", "big":
		return "large"
	default:
		return "normal"
	}
}

// LoadScaled reads <configDir>/theme.yaml and constructs Styles tuned for scale ("compact", "normal", "large").
func LoadScaled(configDir, presetName, scale string) Styles {
	baseName := NormalizePreset(presetName)
	base := Preset(baseName)

	if strings.TrimSpace(configDir) != "" {
		raw, err := os.ReadFile(ThemeFilePath(configDir))
		if err == nil && len(raw) > 0 {
			var filePalette Palette
			if yamlErr := yaml.Unmarshal(raw, &filePalette); yamlErr == nil {
				if strings.TrimSpace(presetName) == "" && strings.TrimSpace(filePalette.Preset) != "" {
					base = Preset(filePalette.Preset)
				}
				base = Merge(base, filePalette)
				if strings.TrimSpace(presetName) != "" {
					// Preserve explicit preset choice from kaidy.conf over starter preset in theme.yaml.
					base.Preset = baseName
				}
			}
		}
	}

	return BuildStylesScaled(base, scale)
}

// EnsureDefaultFile writes a commented starter theme.yaml when absent.
func EnsureDefaultFile(configDir string) error {
	if strings.TrimSpace(configDir) == "" {
		return nil
	}
	path := ThemeFilePath(configDir)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return fmt.Errorf("create theme directory: %w", err)
	}
	sample := `# Kaidy TUI theme overrides
# Built-in presets: kaidy, catppuccin, tokyo-night, nord, dracula, gruvbox, rose-pine, kanagawa, monokai (dark)
#                   latte, daylight, paper, sakura, mint, lavender, nord-light, solarized-light, peach (light)
# Uncomment any field below to override the active preset.
preset: nord
# border_active: "#9b6dff"
# border_inactive: "#44475a"
# accent: "#ff6699"
# accent_secondary: "#00d2d3"
# table_selected_fg: "#11121a"
# table_selected_bg: "#9b6dff"
# download_accent: "#ff6699"
`
	return os.WriteFile(path, []byte(sample), 0o644)
}

// BuildStyles constructs all Lipgloss styles for a Palette at normal scale.
func BuildStyles(p Palette) Styles {
	return BuildStylesScaled(p, "normal")
}

// BuildStylesScaled constructs all Lipgloss styles for a Palette tuned for UI scale ("compact", "normal", "large").
func BuildStylesScaled(p Palette, scale string) Styles {
	c := func(hex string) lipgloss.Color { return lipgloss.Color(hex) }

	tabPadX := 2
	pillPadX := 1
	modalPadY, modalPadX := 1, 2
	switch NormalizeScale(scale) {
	case "compact":
		tabPadX = 1
		pillPadX = 1
		modalPadY, modalPadX = 0, 1
	case "large":
		tabPadX = 3
		pillPadX = 2
		modalPadY, modalPadX = 1, 3
	}

	return Styles{
		Palette: p,

		TabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.TableSelectedFg)).
			Background(c(p.BorderActive)).
			Padding(0, tabPadX),
		TabInactive: lipgloss.NewStyle().
			Foreground(c(p.Muted)).
			Padding(0, tabPadX),
		TabBar: lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(c(p.BorderInactive)),
		TitleBanner: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.Accent)).
			Padding(0, 1),

		PaneActive: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(c(p.BorderActive)).
			Padding(0, 1),
		PaneInactive: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(c(p.BorderInactive)).
			Padding(0, 1),
		PaneTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.BorderActive)),
		PaneTitleMuted: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.Muted)),

		TableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.AccentSecondary)).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(c(p.BorderInactive)),
		TableSelected: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.TableSelectedFg)).
			Background(c(p.TableSelectedBg)),

		PillActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(c(p.TableSelectedFg)).
			Background(c(p.AccentSecondary)).
			Padding(0, pillPadX),
		PillInactive: lipgloss.NewStyle().
			Foreground(c(p.Muted)).
			Padding(0, pillPadX),

		BadgeNew: lipgloss.NewStyle().Bold(true).Foreground(c(p.BadgeNew)),
		BadgeSub: lipgloss.NewStyle().Bold(true).Foreground(c(p.BadgeSub)),
		BadgeDub: lipgloss.NewStyle().Bold(true).Foreground(c(p.BadgeDub)),

		Foreground: lipgloss.NewStyle().Foreground(c(p.Foreground)),
		Muted:      lipgloss.NewStyle().Foreground(c(p.Muted)),
		Accent:     lipgloss.NewStyle().Bold(true).Foreground(c(p.Accent)),
		Success:    lipgloss.NewStyle().Bold(true).Foreground(c(p.Success)),
		Warning:    lipgloss.NewStyle().Bold(true).Foreground(c(p.Warning)),
		Error:      lipgloss.NewStyle().Bold(true).Foreground(c(p.Error)),
		Spinner:    lipgloss.NewStyle().Foreground(c(p.Spinner)),
		AsciiArt:   lipgloss.NewStyle().Foreground(c(p.AsciiArt)),
		Download:   lipgloss.NewStyle().Bold(true).Foreground(c(p.DownloadAccent)),

		StatusBar: lipgloss.NewStyle().
			Foreground(c(p.StatusBarFg)).
			Background(c(p.StatusBarBg)).
			Padding(0, 1),
		Footer: lipgloss.NewStyle().
			Foreground(c(p.Muted)),
		ModalBox: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(c(p.BorderActive)).
			Padding(modalPadY, modalPadX),
		NowPlayingBg: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(c(p.Success)).
			Padding(1, 2),
	}
}
