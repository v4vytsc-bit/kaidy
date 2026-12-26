package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"gopkg.in/yaml.v3"
)

// Palette defines the customizable colors used throughout Kaidy's TUI, Web UI, and Rofi frontends.
type Palette struct {
	Preset          string `yaml:"preset,omitempty"`
	Mode            string `yaml:"mode,omitempty"`
	Background      string `yaml:"background,omitempty"`
	Surface         string `yaml:"surface,omitempty"`
	Surface2        string `yaml:"surface2,omitempty"`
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
		Mode:            "dark",
		Background:      "#0f1018",
		Surface:         "#161724",
		Surface2:        "#1f2134",
		Foreground:      "#f8f8f2",
		Muted:           "#a5abc7",
		BorderActive:    "#a77dff",
		BorderInactive:  "#44475a",
		Accent:          "#ff75a4",
		AccentSecondary: "#2ce0e0",
		TableSelectedFg: "#0f1018",
		TableSelectedBg: "#a77dff",
		Spinner:         "#ff75a4",
		BadgeNew:        "#50fa7b",
		BadgeSub:        "#2ce0e0",
		BadgeDub:        "#ffb86c",
		Success:         "#50fa7b",
		Warning:         "#f1fa8c",
		Error:           "#ff6b6b",
		AsciiArt:        "#a77dff",
		DownloadAccent:  "#ff75a4",
		StatusBarBg:     "#232536",
		StatusBarFg:     "#f8f8f2",
	},
	"catppuccin": {
		Preset:          "catppuccin",
		Mode:            "dark",
		Background:      "#181825",
		Surface:         "#1e1e2e",
		Surface2:        "#292a3d",
		Foreground:      "#cdd6f4",
		Muted:           "#a6adc8",
		BorderActive:    "#cba6f7",
		BorderInactive:  "#45475a",
		Accent:          "#f5c2e7",
		AccentSecondary: "#89b4fa",
		TableSelectedFg: "#181825",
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
		Mode:            "dark",
		Background:      "#15161f",
		Surface:         "#1a1b26",
		Surface2:        "#24283b",
		Foreground:      "#c8d3f5",
		Muted:           "#9aa5ce",
		BorderActive:    "#7aa2f7",
		BorderInactive:  "#414868",
		Accent:          "#bb9af7",
		AccentSecondary: "#7dcfff",
		TableSelectedFg: "#15161f",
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
		StatusBarFg:     "#c8d3f5",
	},
	"nord": {
		Preset:          "nord",
		Mode:            "dark",
		Background:      "#222730",
		Surface:         "#2e3440",
		Surface2:        "#3b4252",
		Foreground:      "#eceff4",
		Muted:           "#b5c3d9",
		BorderActive:    "#88c0d0",
		BorderInactive:  "#4c566a",
		Accent:          "#8fbcbb",
		AccentSecondary: "#88c0d0",
		TableSelectedFg: "#222730",
		TableSelectedBg: "#88c0d0",
		Spinner:         "#88c0d0",
		BadgeNew:        "#a3be8c",
		BadgeSub:        "#88c0d0",
		BadgeDub:        "#ebcb8b",
		Success:         "#a3be8c",
		Warning:         "#ebcb8b",
		Error:           "#f299a2",
		AsciiArt:        "#88c0d0",
		DownloadAccent:  "#c9a6c3",
		StatusBarBg:     "#3b4252",
		StatusBarFg:     "#eceff4",
	},
	"dracula": {
		Preset:          "dracula",
		Mode:            "dark",
		Background:      "#1e1f29",
		Surface:         "#282a36",
		Surface2:        "#343746",
		Foreground:      "#f8f8f2",
		Muted:           "#a9b4e0",
		BorderActive:    "#bd93f9",
		BorderInactive:  "#4b4e63",
		Accent:          "#ff79c6",
		AccentSecondary: "#8be9fd",
		TableSelectedFg: "#1e1f29",
		TableSelectedBg: "#bd93f9",
		Spinner:         "#ff79c6",
		BadgeNew:        "#50fa7b",
		BadgeSub:        "#8be9fd",
		BadgeDub:        "#ffb86c",
		Success:         "#50fa7b",
		Warning:         "#f1fa8c",
		Error:           "#ff7b7b",
		AsciiArt:        "#bd93f9",
		DownloadAccent:  "#ff79c6",
		StatusBarBg:     "#343746",
		StatusBarFg:     "#f8f8f2",
	},
	"gruvbox": {
		Preset:          "gruvbox",
		Mode:            "dark",
		Background:      "#1d2021",
		Surface:         "#282828",
		Surface2:        "#3c3836",
		Foreground:      "#ebdbb2",
		Muted:           "#c5b79c",
		BorderActive:    "#fe8019",
		BorderInactive:  "#504945",
		Accent:          "#fabd2f",
		AccentSecondary: "#8ec07c",
		TableSelectedFg: "#1d2021",
		TableSelectedBg: "#fe8019",
		Spinner:         "#fabd2f",
		BadgeNew:        "#b8bb26",
		BadgeSub:        "#8ec07c",
		BadgeDub:        "#fe8019",
		Success:         "#b8bb26",
		Warning:         "#fabd2f",
		Error:           "#ff8070",
		AsciiArt:        "#fe8019",
		DownloadAccent:  "#e098ac",
		StatusBarBg:     "#3c3836",
		StatusBarFg:     "#ebdbb2",
	},
	"rose-pine": {
		Preset:          "rose-pine",
		Mode:            "dark",
		Background:      "#191724",
		Surface:         "#1f1d2e",
		Surface2:        "#26233a",
		Foreground:      "#e0def4",
		Muted:           "#a9a5c4",
		BorderActive:    "#c4a7e7",
		BorderInactive:  "#403d52",
		Accent:          "#ebbcba",
		AccentSecondary: "#9ccfd8",
		TableSelectedFg: "#191724",
		TableSelectedBg: "#c4a7e7",
		Spinner:         "#ebbcba",
		BadgeNew:        "#9ccfd8",
		BadgeSub:        "#9ccfd8",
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
		Mode:            "dark",
		Background:      "#16161d",
		Surface:         "#1f1f28",
		Surface2:        "#2a2a37",
		Foreground:      "#dcd7ba",
		Muted:           "#aca898",
		BorderActive:    "#7fb4ca",
		BorderInactive:  "#3e3e52",
		Accent:          "#b49ce0",
		AccentSecondary: "#7aa89f",
		TableSelectedFg: "#16161d",
		TableSelectedBg: "#7fb4ca",
		Spinner:         "#b49ce0",
		BadgeNew:        "#98bb6c",
		BadgeSub:        "#7fb4ca",
		BadgeDub:        "#ffa066",
		Success:         "#98bb6c",
		Warning:         "#e6c384",
		Error:           "#ff6e6e",
		AsciiArt:        "#7fb4ca",
		DownloadAccent:  "#e091ab",
		StatusBarBg:     "#2a2a37",
		StatusBarFg:     "#dcd7ba",
	},
	"monokai": {
		Preset:          "monokai",
		Mode:            "dark",
		Background:      "#1e1f1c",
		Surface:         "#272822",
		Surface2:        "#383630",
		Foreground:      "#fcfcfa",
		Muted:           "#b4b2a9",
		BorderActive:    "#ffd866",
		BorderInactive:  "#4e4c44",
		Accent:          "#ff7597",
		AccentSecondary: "#78dce8",
		TableSelectedFg: "#1e1f1c",
		TableSelectedBg: "#ffd866",
		Spinner:         "#ff7597",
		BadgeNew:        "#a9dc76",
		BadgeSub:        "#78dce8",
		BadgeDub:        "#fc9867",
		Success:         "#a9dc76",
		Warning:         "#ffd866",
		Error:           "#ff7597",
		AsciiArt:        "#ab9df2",
		DownloadAccent:  "#ff7597",
		StatusBarBg:     "#383630",
		StatusBarFg:     "#fcfcfa",
	},
	// Light presets: crisp dark ink on painted paper-toned canvases (WCAG AA/AAA verified).
	"latte": {
		Preset:          "latte",
		Mode:            "light",
		Background:      "#eff1f5",
		Surface:         "#ffffff",
		Surface2:        "#e2e6ee",
		Foreground:      "#2e3144",
		Muted:           "#50546b",
		BorderActive:    "#1d58d8",
		BorderInactive:  "#bcc0cc",
		Accent:          "#a82480",
		AccentSecondary: "#0e6b72",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#1d58d8",
		Spinner:         "#a82480",
		BadgeNew:        "#247318",
		BadgeSub:        "#0e6b72",
		BadgeDub:        "#a43e05",
		Success:         "#247318",
		Warning:         "#8f5600",
		Error:           "#c01036",
		AsciiArt:        "#6c28d9",
		DownloadAccent:  "#a82480",
		StatusBarBg:     "#dce0e8",
		StatusBarFg:     "#2e3144",
	},
	"daylight": {
		Preset:          "daylight",
		Mode:            "light",
		Background:      "#f8fafc",
		Surface:         "#ffffff",
		Surface2:        "#e5ebf2",
		Foreground:      "#18212f",
		Muted:           "#475569",
		BorderActive:    "#1d4ed8",
		BorderInactive:  "#cbd5e1",
		Accent:          "#be185d",
		AccentSecondary: "#0e6b85",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#1d4ed8",
		Spinner:         "#be185d",
		BadgeNew:        "#166534",
		BadgeSub:        "#0e6b85",
		BadgeDub:        "#a14d06",
		Success:         "#166534",
		Warning:         "#92400e",
		Error:           "#b91c1c",
		AsciiArt:        "#1d4ed8",
		DownloadAccent:  "#be185d",
		StatusBarBg:     "#e2e8f0",
		StatusBarFg:     "#18212f",
	},
	"paper": {
		Preset:          "paper",
		Mode:            "light",
		Background:      "#fbf7ef",
		Surface:         "#fffdf9",
		Surface2:        "#efe7d8",
		Foreground:      "#362819",
		Muted:           "#604e3b",
		BorderActive:    "#9a4006",
		BorderInactive:  "#d6c5ad",
		Accent:          "#a6360a",
		AccentSecondary: "#135a6e",
		TableSelectedFg: "#fffdf9",
		TableSelectedBg: "#9a4006",
		Spinner:         "#a6360a",
		BadgeNew:        "#166534",
		BadgeSub:        "#135a6e",
		BadgeDub:        "#8a4805",
		Success:         "#166534",
		Warning:         "#854d0e",
		Error:           "#b91c1c",
		AsciiArt:        "#9a4006",
		DownloadAccent:  "#a6360a",
		StatusBarBg:     "#eadfce",
		StatusBarFg:     "#362819",
	},
	"sakura": {
		Preset:          "sakura",
		Mode:            "light",
		Background:      "#fff5f8",
		Surface:         "#ffffff",
		Surface2:        "#f9e3ec",
		Foreground:      "#3d1e2d",
		Muted:           "#6c4859",
		BorderActive:    "#b81d62",
		BorderInactive:  "#e5c5d4",
		Accent:          "#a81c68",
		AccentSecondary: "#7422c4",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#b81d62",
		Spinner:         "#a81c68",
		BadgeNew:        "#166534",
		BadgeSub:        "#7422c4",
		BadgeDub:        "#a6380a",
		Success:         "#166534",
		Warning:         "#8a4706",
		Error:           "#b51238",
		AsciiArt:        "#b81d62",
		DownloadAccent:  "#a81c68",
		StatusBarBg:     "#f5dce7",
		StatusBarFg:     "#3d1e2d",
	},
	"mint": {
		Preset:          "mint",
		Mode:            "light",
		Background:      "#f0fdfa",
		Surface:         "#ffffff",
		Surface2:        "#dcf2ec",
		Foreground:      "#14302a",
		Muted:           "#3d5e57",
		BorderActive:    "#0b6e66",
		BorderInactive:  "#b6d6cf",
		Accent:          "#046c4e",
		AccentSecondary: "#03619c",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#0b6e66",
		Spinner:         "#046c4e",
		BadgeNew:        "#166534",
		BadgeSub:        "#03619c",
		BadgeDub:        "#9a4806",
		Success:         "#166534",
		Warning:         "#8f4b06",
		Error:           "#b91c1c",
		AsciiArt:        "#0b6e66",
		DownloadAccent:  "#046c4e",
		StatusBarBg:     "#d5ece6",
		StatusBarFg:     "#14302a",
	},
	"lavender": {
		Preset:          "lavender",
		Mode:            "light",
		Background:      "#f5f3ff",
		Surface:         "#ffffff",
		Surface2:        "#e8e3fa",
		Foreground:      "#252040",
		Muted:           "#514b73",
		BorderActive:    "#6828d9",
		BorderInactive:  "#cfc8ee",
		Accent:          "#7e22ce",
		AccentSecondary: "#1d4ed8",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#6828d9",
		Spinner:         "#7e22ce",
		BadgeNew:        "#166534",
		BadgeSub:        "#1d4ed8",
		BadgeDub:        "#9a4806",
		Success:         "#166534",
		Warning:         "#8f4b06",
		Error:           "#b91c1c",
		AsciiArt:        "#6828d9",
		DownloadAccent:  "#7e22ce",
		StatusBarBg:     "#e4def8",
		StatusBarFg:     "#252040",
	},
	"nord-light": {
		Preset:          "nord-light",
		Mode:            "light",
		Background:      "#eceff4",
		Surface:         "#fafbfd",
		Surface2:        "#dfe5ee",
		Foreground:      "#232833",
		Muted:           "#475266",
		BorderActive:    "#355c8a",
		BorderInactive:  "#c9d2e0",
		Accent:          "#2f6b7a",
		AccentSecondary: "#355c8a",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#355c8a",
		Spinner:         "#355c8a",
		BadgeNew:        "#2b6939",
		BadgeSub:        "#355c8a",
		BadgeDub:        "#9c471b",
		Success:         "#2b6939",
		Warning:         "#855209",
		Error:           "#a82d39",
		AsciiArt:        "#355c8a",
		DownloadAccent:  "#784972",
		StatusBarBg:     "#dde3ed",
		StatusBarFg:     "#232833",
	},
	"solarized-light": {
		Preset:          "solarized-light",
		Mode:            "light",
		Background:      "#fdf6e3",
		Surface:         "#fffdf5",
		Surface2:        "#eee8d5",
		Foreground:      "#2d434a",
		Muted:           "#52666d",
		BorderActive:    "#14669e",
		BorderInactive:  "#d3cbb7",
		Accent:          "#ad2064",
		AccentSecondary: "#146b65",
		TableSelectedFg: "#fffdf5",
		TableSelectedBg: "#14669e",
		Spinner:         "#ad2064",
		BadgeNew:        "#4b6900",
		BadgeSub:        "#146b65",
		BadgeDub:        "#a33a0d",
		Success:         "#4b6900",
		Warning:         "#7d5d00",
		Error:           "#b82220",
		AsciiArt:        "#14669e",
		DownloadAccent:  "#5558a8",
		StatusBarBg:     "#e9e2ce",
		StatusBarFg:     "#2d434a",
	},
	"peach": {
		Preset:          "peach",
		Mode:            "light",
		Background:      "#fff7f2",
		Surface:         "#ffffff",
		Surface2:        "#f9e5da",
		Foreground:      "#3b2015",
		Muted:           "#694a3c",
		BorderActive:    "#b83d07",
		BorderInactive:  "#e8cbbd",
		Accent:          "#be123c",
		AccentSecondary: "#0b6e66",
		TableSelectedFg: "#ffffff",
		TableSelectedBg: "#b83d07",
		Spinner:         "#be123c",
		BadgeNew:        "#166534",
		BadgeSub:        "#0b6e66",
		BadgeDub:        "#9a4006",
		Success:         "#166534",
		Warning:         "#8a4706",
		Error:           "#b51238",
		AsciiArt:        "#b83d07",
		DownloadAccent:  "#be123c",
		StatusBarBg:     "#f6e0d4",
		StatusBarFg:     "#3b2015",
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
	set(&out.Mode, override.Mode)
	set(&out.Background, override.Background)
	set(&out.Surface, override.Surface)
	set(&out.Surface2, override.Surface2)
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

func parseHexRGB(hex string) (uint8, uint8, uint8, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	r, err := strconv.ParseUint(hex[0:2], 16, 8)
	if err != nil {
		return 0, 0, 0, false
	}
	g, err := strconv.ParseUint(hex[2:4], 16, 8)
	if err != nil {
		return 0, 0, 0, false
	}
	b, err := strconv.ParseUint(hex[4:6], 16, 8)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(r), uint8(g), uint8(b), true
}

// PaintCanvas fills a full-screen TUI frame with the theme's truecolor Background and Foreground,
// preserving inner SGR styles and leaving Kitty/Sixel/OSC terminal graphics sequences untouched.
func (s Styles) PaintCanvas(content string, width, height int) string {
	br, bg, bb, ok := parseHexRGB(s.Palette.Background)
	if !ok {
		return content
	}
	var baseSeq strings.Builder
	fmt.Fprintf(&baseSeq, "\x1b[48;2;%d;%d;%dm", br, bg, bb)
	if fr, fg, fb, fok := parseHexRGB(s.Palette.Foreground); fok {
		fmt.Fprintf(&baseSeq, "\x1b[38;2;%d;%d;%dm", fr, fg, fb)
	}
	base := baseSeq.String()

	rawLines := strings.Split(content, "\n")
	outLines := make([]string, 0, max(len(rawLines), height))

	for _, line := range rawLines {
		var sb strings.Builder
		sb.WriteString(base)
		hasGraphics := false
		for i := 0; i < len(line); {
			if line[i] == 0x1b && i+1 < len(line) {
				next := line[i+1]
				switch next {
				case '_': // APC (Kitty graphics)
					if i+2 < len(line) && line[i+2] == 'G' {
						hasGraphics = true
					}
					end := findSTEnd(line, i+2)
					sb.WriteString(line[i:end])
					i = end
					continue
				case 'P': // DCS (Sixel graphics)
					hasGraphics = true
					end := findSTEnd(line, i+2)
					sb.WriteString(line[i:end])
					i = end
					continue
				case ']': // OSC
					end := findOSCEnd(line, i+2)
					sb.WriteString(line[i:end])
					i = end
					continue
				case '[': // CSI
					j := i + 2
					for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
						j++
					}
					if j < len(line) {
						end := j + 1
						seq := line[i:end]
						sb.WriteString(seq)
						if seq == "\x1b[0m" || seq == "\x1b[m" {
							sb.WriteString(base)
						}
						i = end
						continue
					}
				}
			}
			sb.WriteByte(line[i])
			i++
		}
		if !hasGraphics && width > 0 {
			if visW := lipgloss.Width(line); visW < width {
				sb.WriteString(base)
				sb.WriteString(strings.Repeat(" ", width-visW))
			}
		}
		sb.WriteString("\x1b[0m")
		outLines = append(outLines, sb.String())
	}

	if height > 0 && len(outLines) < height {
		blank := base
		if width > 0 {
			blank += strings.Repeat(" ", width)
		}
		blank += "\x1b[0m"
		for len(outLines) < height {
			outLines = append(outLines, blank)
		}
	}

	return strings.Join(outLines, "\n")
}

func findSTEnd(s string, start int) int {
	for i := start; i < len(s)-1; i++ {
		if s[i] == 0x1b && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}

func findOSCEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == 0x07 {
			return i + 1
		}
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}
