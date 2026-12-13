package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const keybindingsFileName = "keybindings.json"

// KeyBindings defines customizable single-key shortcuts for dashboard navigation and Now Playing.
type KeyBindings struct {
	WatchNow      string `json:"watch_now"`
	OpenEpisodes  string `json:"open_episodes"`
	EditEntry     string `json:"edit_entry"`
	Download      string `json:"download"`
	Related       string `json:"related"`
	RemapProvider string `json:"remap_provider"`
	RevealCover   string `json:"reveal_cover"`
	SearchFocus   string `json:"search_focus"`
	ToggleSource  string `json:"toggle_source"`
	ActionMenu    string `json:"action_menu"`
	Help          string `json:"help"`
	Quit          string `json:"quit"`
	NowPlayPause  string `json:"now_play_pause"`
	NowPlayNext   string `json:"now_play_next"`
	NowPlaySkip   string `json:"now_play_skip"`
}

// DefaultKeyBindings returns the built-in shortcut defaults.
func DefaultKeyBindings() KeyBindings {
	return KeyBindings{
		WatchNow:      "w",
		OpenEpisodes:  "e",
		EditEntry:     "E",
		Download:      "d",
		Related:       "R",
		RemapProvider: "r",
		RevealCover:   "v",
		SearchFocus:   "/",
		ToggleSource:  "t",
		ActionMenu:    "m",
		Help:          "?",
		Quit:          "q",
		NowPlayPause:  "p",
		NowPlayNext:   "n",
		NowPlaySkip:   "s",
	}
}

// WithDefaults fills any empty shortcut fields with their built-in defaults.
func (k KeyBindings) WithDefaults() KeyBindings {
	def := DefaultKeyBindings()
	fallback := func(cur, d string) string {
		if strings.TrimSpace(cur) == "" {
			return d
		}
		return strings.TrimSpace(cur)
	}
	k.WatchNow = fallback(k.WatchNow, def.WatchNow)
	k.OpenEpisodes = fallback(k.OpenEpisodes, def.OpenEpisodes)
	k.EditEntry = fallback(k.EditEntry, def.EditEntry)
	k.Download = fallback(k.Download, def.Download)
	k.Related = fallback(k.Related, def.Related)
	k.RemapProvider = fallback(k.RemapProvider, def.RemapProvider)
	k.RevealCover = fallback(k.RevealCover, def.RevealCover)
	k.SearchFocus = fallback(k.SearchFocus, def.SearchFocus)
	k.ToggleSource = fallback(k.ToggleSource, def.ToggleSource)
	k.ActionMenu = fallback(k.ActionMenu, def.ActionMenu)
	k.Help = fallback(k.Help, def.Help)
	k.Quit = fallback(k.Quit, def.Quit)
	k.NowPlayPause = fallback(k.NowPlayPause, def.NowPlayPause)
	k.NowPlayNext = fallback(k.NowPlayNext, def.NowPlayNext)
	k.NowPlaySkip = fallback(k.NowPlaySkip, def.NowPlaySkip)
	return k
}

// KeyBindingsFilePath returns the config file path for persisted shortcuts.
func KeyBindingsFilePath(configDir string) string {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		return ""
	}
	return filepath.Join(configDir, keybindingsFileName)
}

// LoadKeyBindings reads keybindings.json from configDir and backfills missing defaults.
func LoadKeyBindings(configDir string) KeyBindings {
	kb := DefaultKeyBindings()
	p := KeyBindingsFilePath(configDir)
	if p == "" {
		return kb
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return kb
	}
	_ = json.Unmarshal(data, &kb)
	return kb.WithDefaults()
}

// SaveKeyBindings persists kb to keybindings.json inside configDir.
func SaveKeyBindings(configDir string, kb KeyBindings) error {
	p := KeyBindingsFilePath(configDir)
	if p == "" {
		return nil
	}
	kb = kb.WithDefaults()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(kb, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
