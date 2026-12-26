package theme

import (
	"os"
	"path/filepath"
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
