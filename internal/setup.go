package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/v4vytsc-bit/kaidy/internal/desktop"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"golang.org/x/term"
)

// RunInteractiveSetupWizard launches Kaidy's interactive setup wizard on TTY sessions,
// persists chosen options (or Local Only defaults on skip), and returns (saved, aborted, err).
func RunInteractiveSetupWizard(config *KaidyConfig, configPath string) (bool, bool, error) {
	if config == nil {
		return false, false, fmt.Errorf("missing config")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false, false, nil
	}

	themeDir := ""
	if strings.TrimSpace(configPath) != "" {
		themeDir = filepath.Dir(os.ExpandEnv(configPath))
	}

	firstRun := !config.TrackingConfigured
	trackingSeed := config.TrackingRemote
	if firstRun {
		trackingSeed = TrackingRemoteBoth
	}

	opts := tui.SetupWizardOptions{
		ThemeConfigDir:       themeDir,
		FirstRun:             firstRun,
		TrackingRemote:       trackingSeed,
		Player:               config.Player,
		SubOrDub:             config.SubOrDub,
		StreamQuality:        NormalizeStreamQuality(config.StreamQuality),
		AnimeNameLanguage:    NormalizeAnimeNameLanguage(config.AnimeNameLanguage),
		Theme:                config.Theme,
		UIScale:              NormalizeUIScale(config.UIScale),
		HideMatureContent:    HideMatureContentEnabled(config),
		HideRestrictedCovers: HideRestrictedCoversEnabled(config),
		DiscordPresence:      config.DiscordPresence,
		DiscordDisableAdult:  DiscordDisableAdultEnabled(config),
		StartMenuIcon:        config.StartMenuIcon || desktop.IsInstalled(""),
	}

	res, err := tui.RunSetupWizard(opts)
	ClearScreen()
	if err != nil {
		return false, false, err
	}
	if res.Aborted {
		return false, true, nil
	}

	targetPath := strings.TrimSpace(configPath)
	if targetPath == "" {
		targetPath = GlobalConfigPath
	} else {
		targetPath = os.ExpandEnv(targetPath)
	}

	if res.UseDefaults {
		config.TrackingLocal = true
		config.TrackingRemote = TrackingRemoteNone
		config.TrackingConfigured = true
		normalizeTrackingConfig(config)
		SetGlobalConfig(config)
		if targetPath != "" && !IsPrivateSession() {
			cfgMap, err := LoadConfigFromFile(targetPath)
			if err != nil {
				if !os.IsNotExist(err) {
					return true, false, fmt.Errorf("read config before saving: %w", err)
				}
				cfgMap = defaultConfigMap()
			}
			cfgMap["TrackingLocal"] = "true"
			cfgMap["TrackingRemote"] = TrackingRemoteNone
			cfgMap["TrackingConfigured"] = "true"
			if err := SaveConfigToFile(targetPath, cfgMap); err != nil {
				return true, false, fmt.Errorf("save default config: %w", err)
			}
		}
		return true, false, nil
	}

	if !res.Saved {
		return false, false, nil
	}

	config.TrackingLocal = true
	if res.TrackingRemote == "none" {
		config.TrackingRemote = TrackingRemoteNone
	} else {
		config.TrackingRemote = normalizeRemoteTracker(res.TrackingRemote)
	}
	config.TrackingConfigured = true
	normalizeTrackingConfig(config)
	if strings.TrimSpace(res.Player) != "" {
		config.Player = strings.TrimSpace(res.Player)
	}
	if res.SubOrDub == "dub" {
		config.SubOrDub = "dub"
	} else {
		config.SubOrDub = "sub"
	}
	config.StreamQuality = NormalizeStreamQuality(res.StreamQuality)
	config.AnimeNameLanguage = NormalizeAnimeNameLanguage(res.AnimeNameLanguage)
	if strings.TrimSpace(res.Theme) != "" {
		config.Theme = strings.TrimSpace(res.Theme)
	}
	config.UIScale = NormalizeUIScale(res.UIScale)
	config.HideMatureContent = res.HideMatureContent
	config.HideRestrictedCovers = res.HideRestrictedCovers
	config.DiscordPresence = res.DiscordPresence
	config.DiscordDisableAdult = res.DiscordDisableAdult
	config.StartMenuIcon = res.StartMenuIcon
	SetGlobalConfig(config)

	if targetPath != "" && !IsPrivateSession() {
		cfgMap, err := LoadConfigFromFile(targetPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return true, false, fmt.Errorf("read config before saving setup: %w", err)
			}
			cfgMap = defaultConfigMap()
		}
		cfgMap["TrackingLocal"] = strconv.FormatBool(config.TrackingLocal)
		cfgMap["TrackingRemote"] = config.TrackingRemote
		cfgMap["TrackingConfigured"] = "true"
		cfgMap["Player"] = config.Player
		cfgMap["SubOrDub"] = config.SubOrDub
		cfgMap["StreamQuality"] = config.StreamQuality
		cfgMap["AnimeNameLanguage"] = config.AnimeNameLanguage
		cfgMap["Theme"] = config.Theme
		cfgMap["UIScale"] = config.UIScale
		cfgMap["HideMatureContent"] = strconv.FormatBool(config.HideMatureContent)
		cfgMap["HideRestrictedCovers"] = strconv.FormatBool(config.HideRestrictedCovers)
		cfgMap["DiscordPresence"] = strconv.FormatBool(config.DiscordPresence)
		cfgMap["DiscordDisableAdult"] = strconv.FormatBool(config.DiscordDisableAdult)
		cfgMap["StartMenuIcon"] = strconv.FormatBool(config.StartMenuIcon)
		if err := SaveConfigToFile(targetPath, cfgMap); err != nil {
			return true, false, fmt.Errorf("save setup config: %w", err)
		}
	}

	if res.StartMenuIcon != desktop.IsInstalled("") {
		if res.StartMenuIcon {
			if _, iconErr := desktop.Install(desktop.InstallOptions{
				CustomIconDir: os.ExpandEnv(config.StoragePath),
			}); iconErr != nil {
				Log(fmt.Sprintf("Setup shortcut install skipped: %v", iconErr))
			}
		} else {
			if iconErr := desktop.Remove(""); iconErr != nil {
				Log(fmt.Sprintf("Setup shortcut removal skipped: %v", iconErr))
			}
		}
	}

	return true, false, nil
}
