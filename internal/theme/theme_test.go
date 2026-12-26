package theme

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestPresetsAndNormalize(t *testing.T) {
	names := PresetNames()
	if len(names) < 5 {
		t.Fatalf("expected at least 5 presets, got %d (%v)", len(names), names)
	}
	foundKaidy := false
	for _, n := range names {
		if n == "kaidy" {
			foundKaidy = true
		}
		if n == "kaizen" {
			t.Fatalf("legacy preset name 'kaizen' should not appear in PresetNames(): %v", names)
		}
	}
	if !foundKaidy {
		t.Fatalf("expected 'kaidy' in PresetNames(), got %v", names)
	}
	if got := NormalizePreset("kaizen"); got != "kaidy" {
		t.Fatalf("expected legacy alias 'kaizen' to normalize to 'kaidy', got %q", got)
	}
	if got := NormalizePreset("CATPPUCCIN"); got != "catppuccin" {
		t.Fatalf("expected catppuccin, got %q", got)
	}
	if got := NormalizePreset("nonexistent"); got != "nord" {
		t.Fatalf("expected nord fallback, got %q", got)
	}
}

func TestDetectDefaultPreset(t *testing.T) {
	t.Setenv("COLORFGBG", "0;15")
	if got := DetectDefaultPreset(); got != DefaultLightPreset {
		t.Fatalf("expected light default %q for COLORFGBG=0;15, got %q", DefaultLightPreset, got)
	}
	t.Setenv("COLORFGBG", "15;0")
	if got := DetectDefaultPreset(); got != DefaultDarkPreset {
		t.Fatalf("expected dark default %q for COLORFGBG=15;0, got %q", DefaultDarkPreset, got)
	}
	t.Setenv("COLORFGBG", "")
	if got := DetectDefaultPreset(); got != DefaultDarkPreset {
		t.Fatalf("expected dark default %q when unset, got %q", DefaultDarkPreset, got)
	}
}

func TestLoadWithYAMLOverridesAndFallback(t *testing.T) {
	dir := t.TempDir()

	// Write custom override file.
	yamlData := "preset: nord\naccent: \"#123456\"\ndownload_accent: \"#abcdef\"\n"
	if err := os.WriteFile(ThemeFilePath(dir), []byte(yamlData), 0o644); err != nil {
		t.Fatal(err)
	}

	styles := Load(dir, "")
	if styles.Palette.Accent != "#123456" {
		t.Fatalf("expected overridden accent #123456, got %q", styles.Palette.Accent)
	}
	if styles.Palette.DownloadAccent != "#abcdef" {
		t.Fatalf("expected overridden download accent #abcdef, got %q", styles.Palette.DownloadAccent)
	}
	// Base nord foreground should be preserved.
	if styles.Palette.Foreground != Preset("nord").Foreground {
		t.Fatalf("expected nord foreground %q, got %q", Preset("nord").Foreground, styles.Palette.Foreground)
	}

	// Malformed YAML degrades gracefully to requested preset.
	if err := os.WriteFile(ThemeFilePath(dir), []byte(":::not valid yaml::: ["), 0o644); err != nil {
		t.Fatal(err)
	}
	fallback := Load(dir, "dracula")
	if fallback.Palette.BorderActive != Preset("dracula").BorderActive {
		t.Fatalf("expected dracula fallback on malformed YAML, got %q", fallback.Palette.BorderActive)
	}
}

func TestEnsureDefaultFileDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureDefaultFile(dir); err != nil {
		t.Fatalf("EnsureDefaultFile failed: %v", err)
	}
	path := ThemeFilePath(dir)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected theme.yaml to be created: %v", err)
	}

	custom := "preset: dracula\n"
	if err := os.WriteFile(path, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDefaultFile(dir); err != nil {
		t.Fatalf("second EnsureDefaultFile failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "theme.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != custom {
		t.Fatalf("EnsureDefaultFile overwrote existing user theme.yaml")
	}
}

func TestModalBoxMatchesActivePaneTheme(t *testing.T) {
	for _, name := range PresetNames() {
		styles := BuildStyles(Preset(name))
		if got, want := styles.ModalBox.GetBorderTopForeground(), styles.PaneActive.GetBorderTopForeground(); got != want {
			t.Fatalf("preset %q: ModalBox border foreground = %v, want PaneActive border foreground %v", name, got, want)
		}
		if got := styles.ModalBox.GetBorderStyle(); got != lipgloss.RoundedBorder() {
			t.Fatalf("preset %q: ModalBox border style = %#v, want RoundedBorder", name, got)
		}
	}
}

func relativeLuminance(t *testing.T, hex string) float64 {
	t.Helper()
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		t.Fatalf("invalid hex color %q", hex)
	}
	lin := func(v uint8) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrastRatio(t *testing.T, hex1, hex2 string) float64 {
	t.Helper()
	l1 := relativeLuminance(t, hex1)
	l2 := relativeLuminance(t, hex2)
	hi, lo := l1, l2
	if lo > hi {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

func TestAllPresetsMeetWCAGContrast(t *testing.T) {
	for _, name := range PresetNames() {
		p := Preset(name)
		if p.Mode != "dark" && p.Mode != "light" {
			t.Fatalf("preset %q has invalid mode %q", name, p.Mode)
		}
		surfaces := []struct {
			name string
			hex  string
		}{
			{"background", p.Background},
			{"surface", p.Surface},
			{"surface2", p.Surface2},
		}
		for _, surf := range surfaces {
			if r := contrastRatio(t, p.Foreground, surf.hex); r < 7.0 {
				t.Errorf("preset %q: Foreground (%s) on %s (%s) = %.2f < 7.0", name, p.Foreground, surf.name, surf.hex, r)
			}
			for _, tok := range []struct {
				label string
				hex   string
			}{
				{"Muted", p.Muted},
				{"BorderActive", p.BorderActive},
				{"Accent", p.Accent},
				{"AccentSecondary", p.AccentSecondary},
				{"BadgeNew", p.BadgeNew},
				{"BadgeSub", p.BadgeSub},
				{"BadgeDub", p.BadgeDub},
				{"Success", p.Success},
				{"Warning", p.Warning},
				{"Error", p.Error},
				{"DownloadAccent", p.DownloadAccent},
			} {
				if r := contrastRatio(t, tok.hex, surf.hex); r < 4.5 {
					t.Errorf("preset %q: %s (%s) on %s (%s) = %.2f < 4.5", name, tok.label, tok.hex, surf.name, surf.hex, r)
				}
			}
		}
		for _, pair := range []struct {
			label string
			fg    string
			bg    string
			min   float64
		}{
			{"TableSelectedFg/TableSelectedBg", p.TableSelectedFg, p.TableSelectedBg, 4.5},
			{"TableSelectedFg/BorderActive", p.TableSelectedFg, p.BorderActive, 4.5},
			{"TableSelectedFg/AccentSecondary", p.TableSelectedFg, p.AccentSecondary, 4.5},
			{"StatusBarFg/StatusBarBg", p.StatusBarFg, p.StatusBarBg, 7.0},
		} {
			if r := contrastRatio(t, pair.fg, pair.bg); r < pair.min {
				t.Errorf("preset %q: %s (%s on %s) = %.2f < %.1f", name, pair.label, pair.fg, pair.bg, r, pair.min)
			}
		}
	}
}

func TestPaintCanvasPreservesTextAndGraphics(t *testing.T) {
	styles := BuildStyles(Preset("mint"))
	kitty := "\x1b_Ga=T,f=100;AAAA\x1b\\"
	sixel := "\x1bPq#0;2;0;0;0~\x1b\\"
	raw := "Hello\x1b[0m World\n" + kitty + "\n" + sixel

	painted := styles.PaintCanvas(raw, 20, 5)
	const wantBase = "\x1b[48;2;240;253;250m\x1b[38;2;20;48;42m"
	lines := strings.Split(painted, "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines after height padding, got %d", len(lines))
	}
	if !strings.HasPrefix(lines[0], wantBase) {
		t.Fatalf("expected canvas base prefix on line 0, got %q", lines[0])
	}
	if !strings.Contains(lines[0], "\x1b[0m"+wantBase+" World") {
		t.Fatalf("expected base sequence re-injected after SGR reset, got %q", lines[0])
	}
	if !strings.Contains(lines[1], kitty) {
		t.Fatalf("expected Kitty APC sequence untouched, got %q", lines[1])
	}
	if !strings.Contains(lines[2], sixel) {
		t.Fatalf("expected Sixel DCS sequence untouched, got %q", lines[2])
	}
	if !strings.HasPrefix(lines[4], wantBase+strings.Repeat(" ", 20)+"\x1b[0m") {
		t.Fatalf("expected blank canvas filler row, got %q", lines[4])
	}
}
