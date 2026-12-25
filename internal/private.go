package internal

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"golang.org/x/term"
)

var (
	privateSession             atomic.Bool
	privateDirMu               sync.Mutex
	privateDirPath             string
	privateTrackerOverride     atomic.Value // string
	privateTrackerConsentAsked atomic.Bool
)

// SetPrivateSession toggles private/no-history mode (-nh) globally across anime
// playback, local history writes, and AniList/MAL/Discord syncs.
func SetPrivateSession(enabled bool) {
	privateSession.Store(enabled)
	if !enabled {
		privateTrackerOverride.Store("")
		privateTrackerConsentAsked.Store(false)
	}
}

// IsPrivateSession reports whether Kaidy is running in -nh private mode.
func IsPrivateSession() bool {
	return privateSession.Load()
}

// PrivateSessionDir returns an ephemeral temporary directory for private
// session artifacts (such as cover thumbnails) deleted on exit.
func PrivateSessionDir() string {
	privateDirMu.Lock()
	defer privateDirMu.Unlock()
	if privateDirPath != "" {
		return privateDirPath
	}
	dir, err := os.MkdirTemp("", "kaidy-private-*")
	if err != nil {
		return ""
	}
	privateDirPath = dir
	return dir
}

// CleanupPrivateSession deletes any temporary files created during a private session.
func CleanupPrivateSession() {
	privateDirMu.Lock()
	dir := privateDirPath
	privateDirPath = ""
	privateDirMu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}

func privateTrackerPreference(config *KaidyConfig) string {
	if config == nil {
		return ""
	}
	if strings.TrimSpace(config.PrivateTrackingRemote) == "" {
		return ""
	}
	return normalizeRemoteTracker(config.PrivateTrackingRemote)
}

// SetPrivateTrackerOverride records which remote tracker a -nh session may
// sync to for the current process.
func SetPrivateTrackerOverride(mode string) {
	if strings.TrimSpace(mode) == "" {
		privateTrackerOverride.Store("")
		return
	}
	privateTrackerOverride.Store(normalizeRemoteTracker(mode))
}

// PrivateTrackerOverride returns the tracker selected in the current -nh session.
func PrivateTrackerOverride() string {
	mode, _ := privateTrackerOverride.Load().(string)
	return mode
}

// SetPrivateTrackerSelection applies a tracker to the current -nh session and
// persists it under PrivateTrackingRemote in kaidy.conf without touching normal TrackingRemote.
func SetPrivateTrackerSelection(mode string) string {
	return applyPrivateTrackerSelection(GetGlobalConfig(), mode)
}

func applyPrivateTrackerSelection(config *KaidyConfig, mode string) string {
	mode = normalizeRemoteTracker(mode)
	if mode == "" {
		mode = TrackingRemoteNone
	}
	SetPrivateTrackerOverride(mode)
	if config != nil {
		config.PrivateTrackingRemote = mode
	}
	if global := GetGlobalConfig(); global != nil && global != config {
		global.PrivateTrackingRemote = mode
	}
	if err := persistPrivateTrackerPreference(mode); err != nil {
		Log("Failed to save private tracker preference: " + err.Error())
		KaidyOut("Could not save private tracker preference for future sessions; using it for this session only: " + err.Error())
	}
	return mode
}

func persistPrivateTrackerPreference(mode string) error {
	if strings.TrimSpace(GlobalConfigPath) == "" {
		return nil
	}
	configMap, err := LoadConfigFromFile(GlobalConfigPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		configMap = map[string]string{}
	}
	configMap["PrivateTrackingRemote"] = mode
	return SaveConfigToFile(GlobalConfigPath, configMap)
}

type privateTrackerChooser func(config *KaidyConfig, title, current, themeConfigDir string) (string, bool)

func selectPrivateTrackerSession(config *KaidyConfig, title, current, themeConfigDir string) (string, bool) {
	current = normalizeRemoteTracker(current)
	if current == "" {
		current = TrackingRemoteNone
	}
	if config != nil && config.RofiSelection {
		options := []SelectionOption{
			{Key: TrackingRemoteNone, Label: "No sync (nothing saved)"},
			{Key: TrackingRemoteAniList, Label: "AniList"},
			{Key: TrackingRemoteMyAnimeList, Label: "MyAnimeList"},
			{Key: TrackingRemoteBoth, Label: "AniList + MyAnimeList"},
		}
		SetNextPromptHeader(title, "Private mode (-nh): local history and Discord stay off. Choose a remote tracker to sync progress, or No Sync.")
		selected, err := DynamicSelect(options)
		if err != nil || selected.Key == "" || selected.Key == "-1" || selected.Key == "-2" {
			return current, false
		}
		return normalizeRemoteTracker(selected.Key), true
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return current, false
	}
	themeName, scale := "", ""
	if config != nil {
		themeName = config.Theme
		scale = config.UIScale
	}
	res, err := tui.RunTrackerSessionPicker(tui.TrackerSessionOptions{
		ThemeConfigDir: themeConfigDir,
		Theme:          themeName,
		UIScale:        scale,
		Current:        current,
		Title:          title,
	})
	if err != nil || !res.Confirmed {
		return current, false
	}
	return normalizeRemoteTracker(res.Mode), true
}

// PromptPrivateTrackerConsent asks once whether a -nh session should sync to a
// remote tracker and remembers the answer under PrivateTrackingRemote.
func PromptPrivateTrackerConsent(themeConfigDir string) string {
	return promptPrivateTrackerConsent(themeConfigDir, selectPrivateTrackerSession)
}

func promptPrivateTrackerConsent(themeConfigDir string, choose privateTrackerChooser) string {
	if !IsPrivateSession() {
		return ""
	}
	config := GetGlobalConfig()
	if remembered := privateTrackerPreference(config); remembered != "" {
		SetPrivateTrackerOverride(remembered)
		privateTrackerConsentAsked.Store(true)
		return remembered
	}
	if !privateTrackerConsentAsked.CompareAndSwap(false, true) {
		if mode := PrivateTrackerOverride(); mode != "" {
			return mode
		}
		return TrackingRemoteNone
	}
	choice, confirmed := choose(config, "Private Session Tracker", TrackingRemoteNone, themeConfigDir)
	if !confirmed {
		SetPrivateTrackerOverride(TrackingRemoteNone)
		return TrackingRemoteNone
	}
	mode := normalizeRemoteTracker(choice)
	if mode == "" {
		mode = TrackingRemoteNone
	}
	return SetPrivateTrackerSelection(mode)
}

// EffectivePrivateTrackingRemote returns the active remote tracker during a -nh
// session (checking session override first, then PrivateTrackingRemote).
func EffectivePrivateTrackingRemote(config *KaidyConfig) string {
	if mode := PrivateTrackerOverride(); mode != "" {
		return mode
	}
	if pref := privateTrackerPreference(config); pref != "" {
		return pref
	}
	return TrackingRemoteNone
}

// ConfigurePrivateTrackerSelection opens the picker to change PrivateTrackingRemote
// without altering normal TrackingRemote.
func ConfigurePrivateTrackerSelection(themeConfigDir string) string {
	config := GetGlobalConfig()
	current := EffectivePrivateTrackingRemote(config)
	choice, confirmed := selectPrivateTrackerSession(config, "Private Session Tracker", current, themeConfigDir)
	if !confirmed {
		return current
	}
	return SetPrivateTrackerSelection(choice)
}

// FormatPrivateTrackerLabel returns a human-readable label for PrivateTrackingRemote.
func FormatPrivateTrackerLabel(mode string) string {
	switch normalizeRemoteTracker(mode) {
	case TrackingRemoteAniList:
		return "AniList"
	case TrackingRemoteMyAnimeList:
		return "MyAnimeList"
	case TrackingRemoteBoth:
		return "AniList + MyAnimeList"
	default:
		return fmt.Sprintf("No sync")
	}
}
