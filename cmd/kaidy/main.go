package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/v4vytsc-bit/kaidy/internal"
	"github.com/v4vytsc-bit/kaidy/internal/desktop"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"golang.org/x/term"
)

var version string // Will be set by ldflags during build

func resolvedVersion() string {
	if version == "" {
		return "1.1.20"
	}

	return version
}

func defaultKaidyConfigPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		if runtime.GOOS == "windows" {
			configDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		} else {
			configDir = filepath.Join(os.Getenv("HOME"), ".config")
		}
	}
	return filepath.Join(configDir, "kaidy", "kaidy.conf")
}

func printVersionAndUpdateStatus() {
	ver := resolvedVersion()
	fmt.Printf("Kaidy version: %s\n", ver)
	status := internal.FetchLatestVersionSummary(defaultKaidyConfigPath(), ver, 3*time.Second)
	switch {
	case status.Latest == "":
		fmt.Println("Latest version: unavailable (offline)")
	case status.UpdateAvailable:
		fmt.Printf("Latest version: v%s (update available — run 'kaidy -u' to update)\n", status.Latest)
	case status.LocalAhead:
		fmt.Printf("Latest version: v%s (installed version is ahead of latest release)\n", status.Latest)
	default:
		fmt.Printf("Latest version: v%s (up to date)\n", status.Latest)
	}
}

func main() {
	helpRequested := false
	updateRequested := false
	privateRequested := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-v", "--version", "-version":
			printVersionAndUpdateStatus()
			os.Exit(0)
		case "-h", "--help", "-help":
			helpRequested = true
		case "-u", "--u", "-u=true", "--u=true":
			updateRequested = true
		case "-nh", "--nh", "-no-history", "--no-history", "-private", "--private":
			privateRequested = true
		}
	}
	if privateRequested {
		internal.SetPrivateSession(true)
	}

	var anime internal.Anime
	var user internal.User

	internal.SetGlobalAnime(&anime)
	internal.SetGlobalUser(&user)

	configFilePath := defaultKaidyConfigPath()

	var userKaidyConfig internal.KaidyConfig
	internal.SetKaidyVersion(resolvedVersion())
	var err error
	if helpRequested {
		userKaidyConfig = internal.PopulateConfig(map[string]string{})
	} else {
		// Register custom sources before loading config so Provider lists keep custom source names.
		if csErr := internal.LoadAndRegisterCustomSources(filepath.Dir(configFilePath)); csErr != nil {
			internal.Log("Warning loading custom_sources.json: " + csErr.Error())
		}
		// load kaidy userKaidyConfig
		userKaidyConfig, err = internal.LoadConfig(configFilePath)
		if err != nil {
			if updateRequested {
				userKaidyConfig = internal.PopulateConfig(map[string]string{})
			} else {
				fmt.Println("Error loading config:", err)
				return
			}
		} else if !updateRequested {
			if updated, migrateErr := internal.MigrateOnVersionUpgrade(configFilePath, &userKaidyConfig, resolvedVersion()); migrateErr != nil {
				fmt.Println("Error applying storage migration:", migrateErr)
				return
			} else if updated {
				fmt.Println("Updated config for this kaidy version (new options and/or migrations).")
			}
		}
	}
	userKaidyConfig.Theme = theme.NormalizePreset(userKaidyConfig.Theme)
	internal.SetGlobalConfig(&userKaidyConfig)

	if !helpRequested && !updateRequested && !internal.IsPrivateSession() {
		logFile := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "debug.log")
		internal.SetGlobalLogFile(logFile)
		internal.ClearLogFile(logFile)
	}

	// Flags configured here cause userconfig needs to be changed.
	flag.StringVar(&userKaidyConfig.Player, "player", userKaidyConfig.Player, "Video player binary for playback (mpv, vlc, iina)")
	flag.StringVar(&userKaidyConfig.StoragePath, "storage-path", userKaidyConfig.StoragePath, "Path to the storage directory")
	flag.StringVar(&userKaidyConfig.SubsLanguage, "subs-lang", userKaidyConfig.SubsLanguage, "Subtitles language")
	flag.IntVar(&userKaidyConfig.PercentageToMarkComplete, "percentage-to-mark-complete", userKaidyConfig.PercentageToMarkComplete, "Percentage to mark episode as complete")

	// Boolean flags that accept true/false
	flag.BoolVar(&userKaidyConfig.NextEpisodePrompt, "next-episode-prompt", userKaidyConfig.NextEpisodePrompt, "Prompt for the next episode (true/false)")
	flag.BoolVar(&userKaidyConfig.SkipOp, "skip-op", userKaidyConfig.SkipOp, "Skip opening (true/false)")
	flag.BoolVar(&userKaidyConfig.SkipEd, "skip-ed", userKaidyConfig.SkipEd, "Skip ending (true/false)")
	flag.BoolVar(&userKaidyConfig.SkipFiller, "skip-filler", userKaidyConfig.SkipFiller, "Skip filler episodes (true/false)")
	flag.BoolVar(&userKaidyConfig.SkipRecap, "skip-recap", userKaidyConfig.SkipRecap, "Skip recap (true/false)")
	flag.BoolVar(&userKaidyConfig.ScoreOnCompletion, "score-on-completion", userKaidyConfig.ScoreOnCompletion, "Score on episode completion (true/false)")
	flag.BoolVar(&userKaidyConfig.SaveMpvSpeed, "save-mpv-speed", userKaidyConfig.SaveMpvSpeed, "Save MPV speed setting (true/false)")
	flag.BoolVar(&userKaidyConfig.DiscordPresence, "discord-presence", userKaidyConfig.DiscordPresence, "Enable Discord presence (true/false)")
	flag.BoolVar(&userKaidyConfig.DiscordDisableAdult, "discord-disable-adult", userKaidyConfig.DiscordDisableAdult, "Disable Discord Rich Presence when watching 18+ / mature anime (true/false)")
	noDiscordFlag := flag.Bool("no-discord", false, "Disable Discord Rich Presence for this session")
	flag.BoolVar(&userKaidyConfig.HideMatureContent, "hide-mature", userKaidyConfig.HideMatureContent, "Hide mature / 18+ content from front pages and searches (true/false)")
	showMatureFlag := flag.Bool("show-mature", false, "Show mature / 18+ content on front pages and searches")
	flag.StringVar(&userKaidyConfig.DiscordClientId, "discord-client-id", userKaidyConfig.DiscordClientId, "Discord client ID for Rich Presence")
	flag.BoolVar(&userKaidyConfig.VimKeys, "vim-keys", userKaidyConfig.VimKeys, "Enable vim motions in selection menus (j/k/h/l, / search) (true/false)")
	flag.BoolVar(&userKaidyConfig.CheckUpdates, "check-updates", userKaidyConfig.CheckUpdates, "Check for kaidy updates in the background when idle (true/false)")
	flag.BoolVar(&userKaidyConfig.ShowNewEpisodes, "show-new-episodes", userKaidyConfig.ShowNewEpisodes, "Show new episode indicators in currently watching list (true/false)")
	flag.BoolVar(&userKaidyConfig.ClassicTUI, "classic", userKaidyConfig.ClassicTUI, "Use classic compact fuzzy-list TUI instead of the multi-pane dashboard")
	flag.StringVar(&userKaidyConfig.Theme, "theme", userKaidyConfig.Theme, "Dashboard color theme preset ("+strings.Join(theme.PresetNames(), ", ")+")")
	flag.StringVar(&userKaidyConfig.ImageProtocol, "image-protocol", userKaidyConfig.ImageProtocol, "Inline cover image protocol (auto, kitty, sixel, ueberzug, halfblock, ascii, off)")
	flag.StringVar(&userKaidyConfig.MetadataSource, "metadata-source", userKaidyConfig.MetadataSource, "Metadata & synopsis source (auto, anilist, myanimelist)")
	flag.StringVar(&userKaidyConfig.DownloadDir, "download-dir", userKaidyConfig.DownloadDir, "Directory for downloaded anime episodes")
	flag.StringVar(&userKaidyConfig.StreamQuality, "quality", userKaidyConfig.StreamQuality, "Preferred stream/download quality (best, 1080p, 720p, 480p, 360p, worst)")
	continueLast := flag.Bool("c", false, "Continue last episode")
	addNewAnime := flag.Bool("new", false, "Add new anime")
	episodeNumFlag := flag.Int("n", 0, "Episode number to play directly when passing a search query (e.g. kaidy -n 5 \"solo leveling\")")
	vlcFlag := flag.Bool("vlc", false, "Use VLC as the video player")
	nhFlag := flag.Bool("nh", false, "Private / no-history mode: skip AniList/MAL updates, local history, and Discord RPC")
	noHistoryFlag := flag.Bool("no-history", false, "Alias for -nh (private / no-history mode)")
	privateFlag := flag.Bool("private", false, "Alias for -nh (private / no-history mode)")
	rofiSelection := flag.Bool("rofi", false, "Open selection in rofi")
	noRofi := flag.Bool("no-rofi", false, "No rofi")
	imagePreview := flag.Bool("image-preview", false, "Show image preview")
	noImagePreview := flag.Bool("no-image-preview", false, "No image preview")
	changeToken := flag.Bool("change-token", false, "Change token")
	currentCategory := flag.Bool("current", false, "Current category")
	updateScript := flag.Bool("u", false, "Update the script")
	editConfig := flag.Bool("e", false, "Edit config")
	setupFlag := flag.Bool("setup", false, "Run the interactive first-time setup wizard")
	subFlag := flag.Bool("sub", false, "Watch sub version")
	dubFlag := flag.Bool("dub", false, "Watch dub version")
	softSubFlag := flag.Bool("softsub", false, "Prefer soft subtitles when available")
	hardSubFlag := flag.Bool("hardsub", false, "Prefer hard subtitles when available")
	versionFlag := flag.Bool("v", false, "Print version information")
	installIconFlag := flag.Bool("install-icon", false, "Create a Start Menu / App Launcher icon for Kaidy and exit")
	removeIconFlag := flag.Bool("remove-icon", false, "Remove Kaidy's Start Menu / App Launcher icon and exit")

	// Custom help/usage function
	flag.Usage = func() {
		internal.RestoreScreen()
		fmt.Fprintf(os.Stderr, "Kaidy is a terminal anime client with AniList/MAL tracking, downloads, skip features, Discord RPC, and private mode (-nh).\n")
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		flag.PrintDefaults() // This prints the default flag information
	}

	flag.Parse()
	directQuery := strings.TrimSpace(strings.Join(flag.Args(), " "))

	userKaidyConfig.StreamQuality = internal.NormalizeStreamQuality(userKaidyConfig.StreamQuality)
	userKaidyConfig.MetadataSource = internal.NormalizeMetadataSource(userKaidyConfig.MetadataSource)
	userKaidyConfig.AnimeNameLanguage = internal.NormalizeAnimeNameLanguage(userKaidyConfig.AnimeNameLanguage)
	userKaidyConfig.UIScale = internal.NormalizeUIScale(userKaidyConfig.UIScale)
	if *vlcFlag {
		userKaidyConfig.Player = "vlc"
	}
	// Validate PercentageToMarkComplete range (0-100) from CLI flag
	if userKaidyConfig.PercentageToMarkComplete < 0 {
		userKaidyConfig.PercentageToMarkComplete = 0
	} else if userKaidyConfig.PercentageToMarkComplete > 100 {
		userKaidyConfig.PercentageToMarkComplete = 100
	}

	// Check version before screen clearing
	if *versionFlag {
		printVersionAndUpdateStatus()
		os.Exit(0)
	}
	if *installIconFlag {
		path, iconErr := desktop.Install(desktop.InstallOptions{
			CustomIconDir: os.ExpandEnv(userKaidyConfig.StoragePath),
		})
		if iconErr != nil {
			fmt.Fprintf(os.Stderr, "Error installing Start Menu / App Launcher icon: %v\n", iconErr)
			os.Exit(1)
		}
		if persistErr := internal.PersistStartMenuIconSetting(configFilePath, true); persistErr != nil {
			internal.Log("Warning saving StartMenuIcon=true: " + persistErr.Error())
		}
		fmt.Printf("Installed Kaidy icon: %s\n", path)
		os.Exit(0)
	}
	if *removeIconFlag {
		if iconErr := desktop.Remove(""); iconErr != nil {
			fmt.Fprintf(os.Stderr, "Error removing Start Menu / App Launcher icon: %v\n", iconErr)
			os.Exit(1)
		}
		if persistErr := internal.PersistStartMenuIconSetting(configFilePath, false); persistErr != nil {
			internal.Log("Warning saving StartMenuIcon=false: " + persistErr.Error())
		}
		fmt.Println("Removed Kaidy Start Menu / App Launcher icon.")
		os.Exit(0)
	}

	if *noDiscordFlag {
		userKaidyConfig.DiscordPresence = false
	}
	if *showMatureFlag {
		userKaidyConfig.HideMatureContent = false
	}
	if *nhFlag || *noHistoryFlag || *privateFlag || privateRequested {
		internal.SetPrivateSession(true)
	}
	defer internal.CleanupPrivateSession()
	if internal.IsPrivateSession() {
		userKaidyConfig.DiscordPresence = false
		userKaidyConfig.ScoreOnCompletion = false
	}

	anime.Ep.ContinueLast = *continueLast

	// Apply UI flags before -u so password prompt mode (terminal vs GTK) is correct.
	if *rofiSelection {
		userKaidyConfig.RofiSelection = true
	}
	if *noRofi || runtime.GOOS == "windows" {
		userKaidyConfig.RofiSelection = false
	}
	// `kaidy -u` is a CLI operation: always use the terminal for sudo when stdin is a TTY,
	// even if RofiSelection is enabled in the config file.
	if *updateScript {
		userKaidyConfig.RofiSelection = false
	}
	userKaidyConfig.Theme = theme.NormalizePreset(userKaidyConfig.Theme)
	internal.SetGlobalConfig(&userKaidyConfig)
	if !helpRequested && !updateRequested && internal.IsPrivateSession() {
		internal.PromptPrivateTrackerConsent(filepath.Dir(defaultKaidyConfigPath()))
	}

	if *updateScript {
		repo := "v4vytsc-bit/kaidy"
		fileName := "kaidy"
		fmt.Printf("Checking for Kaidy updates (current: v%s)...\n", resolvedVersion())

		res, err := internal.UpdateKaidyWithResult(repo, fileName, resolvedVersion())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error updating executable: %v\n", err)
			os.Exit(1)
		}
		switch {
		case res.AlreadyUpToDate:
			fmt.Printf("Kaidy is already up to date (v%s).\n", res.LatestVersion)
		case res.LocalAhead:
			fmt.Printf("Installed Kaidy v%s is newer than the latest published release (v%s); skipping downgrade.\n", res.CurrentVersion, res.LatestVersion)
		case res.Updated:
			fmt.Printf("Updated Kaidy: v%s -> v%s (%s)\n", res.CurrentVersion, res.LatestVersion, res.AssetName)
			if (userKaidyConfig.StartMenuIcon || desktop.IsInstalled("")) && res.ExecutablePath != "" {
				_ = exec.Command(res.ExecutablePath, "-install-icon").Run()
			}
		default:
			fmt.Println("Program Updated!")
		}
		os.Exit(0)
	}

	if *currentCategory {
		userKaidyConfig.CurrentCategory = true
	}

	if *imagePreview {
		userKaidyConfig.ImagePreview = true
	}

	if *noImagePreview || runtime.GOOS == "windows" {
		userKaidyConfig.ImagePreview = false
	}

	if !helpRequested && !updateRequested && !internal.IsPrivateSession() && userKaidyConfig.StartMenuIcon && !desktop.IsInstalled("") {
		if _, iconErr := desktop.Install(desktop.InstallOptions{
			CustomIconDir: os.ExpandEnv(userKaidyConfig.StoragePath),
		}); iconErr != nil {
			internal.Log("Warning restoring Start Menu / App Launcher icon: " + iconErr.Error())
		}
	}

	if *editConfig {
		internal.EditConfig(configFilePath)
		return
	}

	if userKaidyConfig.RofiSelection {
		filesToCheck := []string{
			"selectanimepreview.rasi",
			"selectanime.rasi",
			"userinput.rasi",
		}

		err := internal.CheckAndDownloadFiles(os.ExpandEnv(userKaidyConfig.StoragePath), filesToCheck)
		if err != nil {
			internal.Log(fmt.Sprintf("Error checking and downloading files: %v\n", err))
			internal.KaidyOut(fmt.Sprintf("Error checking and downloading files: %v\n", err))
			internal.ExitKaidy(err)
		}
	}

	if *setupFlag || (!userKaidyConfig.TrackingConfigured && !userKaidyConfig.RofiSelection) {
		_, aborted, setupErr := internal.RunInteractiveSetupWizard(&userKaidyConfig, configFilePath)
		if setupErr != nil {
			fmt.Println("Error running setup wizard:", setupErr)
			return
		}
		if aborted {
			return
		}
	}

	if err := internal.EnsureTrackingConfigured(&userKaidyConfig); err != nil {
		fmt.Println("Error configuring tracking:", err)
		return
	}
	userKaidyConfig.Theme = theme.NormalizePreset(userKaidyConfig.Theme)
	internal.SetGlobalConfig(&userKaidyConfig)
	internal.InitSmartSources(os.ExpandEnv(userKaidyConfig.StoragePath))

	if *changeToken {
		internal.ChangeTrackingToken(&userKaidyConfig, &user)
		return
	}

	internal.InstallTerminalInterruptHandler()
	defer internal.RestoreScreen()

	// Set SubOrDub based on the flags
	if *subFlag {
		userKaidyConfig.SubOrDub = "sub"
	} else if *dubFlag {
		userKaidyConfig.SubOrDub = "dub"
	}
	if *softSubFlag {
		userKaidyConfig.SubStyle = "soft"
	} else if *hardSubFlag {
		userKaidyConfig.SubStyle = "hard"
	}

	// Show update found by a previous idle check (no network on the hot path).
	if !internal.IsPrivateSession() {
		if internal.HandlePendingUpdatePrompt(&userKaidyConfig, resolvedVersion()) {
			return
		}

		// Idle background check — does not block startup; stores result for next launch.
		internal.StartBackgroundUpdateCheck(&userKaidyConfig, resolvedVersion())
	}

	// Get the token from the token file for the configured remote tracker.
	if internal.UsesRemoteTracking(&userKaidyConfig) {
		if err := internal.EnsureConfiguredTrackersReady(&userKaidyConfig, &user); err != nil {
			internal.Log("Error preparing trackers: " + err.Error())
			internal.ExitKaidy(err)
		}
	}

	// Load animes in database (skipped in -nh private session).
	databaseFile := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "kaidy_history.txt")
	var databaseAnimes []internal.Anime
	if !internal.IsPrivateSession() {
		databaseAnimes = internal.LocalGetAllAnime(databaseFile)
	}

	type episodeEndReason struct {
		PlayerClosed bool
		Completed    bool
		WatchedSec   int
		DurationSec  int
	}

	pendingDirectQuery := directQuery
	pendingContinueLast := *continueLast
	pendingAddNew := *addNewAnime
	pendingCurrent := *currentCategory
	var pendingRelated *tui.RelatedAnime
	var pendingReturnView *tui.ViewSnapshot
	var lastPlayView *tui.ViewSnapshot

sessionLoop:
	for {
		anime = internal.Anime{}
		anime.Ep.ContinueLast = pendingContinueLast
		useDashboard := pendingDirectQuery == "" && pendingRelated == nil && !userKaidyConfig.RofiSelection && !userKaidyConfig.ClassicTUI

		if pendingRelated != nil {
			lastPlayView = nil
			pendingReturnView = nil
			rel := *pendingRelated
			pendingRelated = nil
			internal.ClearScreen()
			if initErr := internal.InitializeUserAnimeList(&userKaidyConfig, &user); initErr != nil {
				internal.Log("Warning initializing anime list for related playback: " + initErr.Error())
			}
			if prepErr := internal.PreparePlaybackFromRelated(&userKaidyConfig, rel, &anime, &user, &databaseAnimes); prepErr != nil {
				internal.Log("Related playback prep cancelled/failed: " + prepErr.Error())
				internal.KaidyOut("Could not open related anime: " + prepErr.Error())
				continue sessionLoop
			}
		} else if pendingDirectQuery != "" {
			lastPlayView = nil
			pendingReturnView = nil
			q := pendingDirectQuery
			pendingDirectQuery = ""
			internal.ClearScreen()
			if initErr := internal.InitializeUserAnimeList(&userKaidyConfig, &user); initErr != nil {
				internal.Log("Warning initializing anime list for direct playback: " + initErr.Error())
			}
			if prepErr := internal.PrepareDirectCLIPlayback(&userKaidyConfig, q, *episodeNumFlag, &anime, &user, &databaseAnimes); prepErr != nil {
				internal.KaidyOut("Error: " + prepErr.Error())
				continue sessionLoop
			}
		} else if useDashboard {
			_ = theme.EnsureDefaultFile(filepath.Dir(configFilePath))
			if initErr := internal.InitializeUserAnimeList(&userKaidyConfig, &user); initErr != nil {
				internal.Log("Warning initializing anime list for dashboard: " + initErr.Error())
			}

			bridge := internal.NewTUIBridge(&userKaidyConfig, configFilePath, &user, &databaseAnimes, resolvedVersion())
			launchClassic := false
			selectedPlay := false
			if pendingContinueLast {
				pendingContinueLast = false
				if item, ep, ok := bridge.ContinueLast(); ok && item != nil {
					mode := "sub"
					if strings.EqualFold(strings.TrimSpace(userKaidyConfig.SubOrDub), "dub") {
						mode = "dub"
					}
					if prepErr := internal.PreparePlaybackFromTUI(&userKaidyConfig, &tui.PlaybackRequest{
						Anime:   *item,
						Episode: tui.EpisodeItem{Number: ep, Label: strconv.Itoa(ep), Mode: mode},
						Resume:  true,
					}, &anime, &user, &databaseAnimes); prepErr == nil {
						selectedPlay = true
					} else {
						internal.Log("Continue last playback prep aborted: " + prepErr.Error())
					}
				}
			}
			if !selectedPlay {
				if pendingCurrent {
					pendingCurrent = false
					bridge.SetStartTab("library")
				} else if pendingAddNew {
					pendingAddNew = false
					bridge.SetStartTab("watch")
				}
			}
			returnSnap := pendingReturnView
			pendingReturnView = nil
			for !selectedPlay {
				action, runErr := tui.RunWithSnapshot(bridge, returnSnap)
				returnSnap = nil
				if runErr != nil {
					internal.Log("Dashboard error: " + runErr.Error())
					launchClassic = true
					break
				}
				switch action.Kind {
				case tui.ActionQuit:
					bridge.Close()
					return
				case tui.ActionSwitchClassic:
					launchClassic = true
				case tui.ActionChangeTracker:
					internal.ClearScreen()
					internal.ChangeTracker(&userKaidyConfig, &user)
					_ = internal.InitializeUserAnimeList(&userKaidyConfig, &user)
					continue
				case tui.ActionRunSetup:
					internal.RestoreScreen()
					if saved, _, setupErr := internal.RunInteractiveSetupWizard(&userKaidyConfig, configFilePath); setupErr == nil && saved {
						if internal.UsesRemoteTracking(&userKaidyConfig) {
							_ = internal.EnsureConfiguredTrackersReady(&userKaidyConfig, &user)
							_ = internal.InitializeUserAnimeList(&userKaidyConfig, &user)
						}
					}
					continue
				case tui.ActionRemapProvider:
					internal.ClearScreen()
					internal.RemapProviderForAnime(&userKaidyConfig, &user, &databaseAnimes, action.Anime)
					databaseAnimes = internal.LocalGetAllAnime(databaseFile)
					returnSnap = action.ReturnView
					continue
				case tui.ActionPlay:
					if action.Playback != nil && action.Playback.Anime.ProviderID == "" {
						internal.ClearScreen()
					}
					if prepErr := internal.PreparePlaybackFromTUI(&userKaidyConfig, action.Playback, &anime, &user, &databaseAnimes); prepErr != nil {
						internal.Log("Playback prep aborted: " + prepErr.Error())
						returnSnap = action.ReturnView
						continue
					}
					lastPlayView = action.ReturnView
					selectedPlay = true
				}
				break
			}
			bridge.Close()

			if launchClassic {
				lastPlayView = nil
				internal.ClearScreen()
				internal.SetupKaidy(&userKaidyConfig, &anime, &user, &databaseAnimes)
			} else if !selectedPlay {
				return
			}
		} else {
			lastPlayView = nil
			pendingReturnView = nil
			internal.ClearScreen()
			if pendingAddNew {
				pendingAddNew = false
				internal.AddNewAnime(&userKaidyConfig, &anime, &user, &databaseAnimes)
			}
			pendingContinueLast = false
			pendingCurrent = false
			internal.SetupKaidy(&userKaidyConfig, &anime, &user, &databaseAnimes)
		}

		temp_anime, err := internal.FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(anime.AnilistId))
		if err != nil {
			internal.Log("Error finding anime by Anilist ID: " + err.Error())
		}

		if err == nil && temp_anime != nil {
			if temp_anime.Media.IsAdult {
				anime.IsAdult = true
			}
			if len(anime.Genres) == 0 && len(temp_anime.Media.Genres) > 0 {
				anime.Genres = append([]string(nil), temp_anime.Media.Genres...)
			}
		}

		if err == nil && temp_anime != nil && anime.TotalEpisodes == temp_anime.Progress && temp_anime.Status != "CURRENT" {
			internal.Log(temp_anime.Progress)
			internal.Log(anime.TotalEpisodes)
			internal.Log(user.AnimeList)
			internal.Log("Rewatching anime: " + internal.GetAnimeName(anime))
			anime.Rewatching = true
		}

		if userKaidyConfig.DiscordPresence && userKaidyConfig.DiscordDisableAdult && !internal.IsMatureAnime(anime) && anime.AnilistId > 0 && len(anime.Genres) == 0 && anime.AgeRating == "" {
			if fetched, fetchErr := internal.GetAnimeDataByID(anime.AnilistId, user.Token); fetchErr == nil {
				if fetched.IsAdult {
					anime.IsAdult = true
				}
				if len(fetched.Genres) > 0 {
					anime.Genres = append([]string(nil), fetched.Genres...)
				}
				if anime.MalId == 0 && fetched.MalId != 0 {
					anime.MalId = fetched.MalId
				}
				if anime.CoverImage == "" && fetched.CoverImage != "" {
					anime.CoverImage = fetched.CoverImage
				}
			}
		}

		anime.Ep.Player.Speed = 1.0
		isTTY := !userKaidyConfig.RofiSelection && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
		discordEnabled := internal.ShouldBroadcastDiscordPresence(&userKaidyConfig, anime)
		drpStatus := "OFF"
		if internal.IsPrivateSession() {
			drpStatus = "OFF (-nh)"
		} else if discordEnabled {
			rpcCfg := internal.LoadActiveDiscordRPCConfig()
			presetName := "Full"
			if len(rpcCfg.Preset) > 0 {
				presetName = strings.ToUpper(rpcCfg.Preset[:1]) + rpcCfg.Preset[1:]
			}
			drpStatus = "ON · " + presetName
			internal.Log("Starting Discord broadcast.")
			if !isTTY {
				internal.KaidyOut("Starting Discord broadcast.")
			}
		} else if userKaidyConfig.DiscordPresence {
			drpStatus = "OFF (18+)"
			internal.Log("Discord Rich Presence suppressed for 18+ / mature anime: " + internal.GetAnimeName(anime))
			if !isTTY {
				internal.KaidyOut("Discord Rich Presence disabled for 18+ anime.")
			}
		}

		// Get filler list concurrently without mutating anime directly across goroutines.
		fillerCh := make(chan []int, 1)
		go func(anilistID, malID int) {
			if malID == 0 && anilistID > 0 {
				var idErr error
				malID, idErr = internal.GetAnimeMalID(anilistID)
				if idErr != nil {
					internal.Log("Error getting MAL ID: " + idErr.Error())
					return
				}
			}
			if malID <= 0 {
				return
			}
			fillerList, fErr := internal.FetchFillerEpisodes(malID)
			if fErr != nil {
				internal.Log("Error getting filler list: " + fErr.Error())
				return
			}
			internal.Log("Filler list fetched successfully")
			select {
			case fillerCh <- fillerList:
			default:
			}
		}(anime.AnilistId, anime.MalId)

	episodeLoop:
		for {
			select {
			case fl := <-fillerCh:
				anime.FillerEpisodes = fl
			default:
			}

			internal.Log(anime)

			var wg sync.WaitGroup
			var stopOnce sync.Once
			skipLoopDone := make(chan struct{})
			closeSkipLoop := func() {
				stopOnce.Do(func() {
					close(skipLoopDone)
				})
			}

			var endedMu sync.Mutex
			episodeEnded := make(chan episodeEndReason, 1)
			var sockVal atomic.Value
			sockVal.Store("")
			var stopRequested atomic.Bool
			var userWantedNext atomic.Bool
			var sessionProg *tea.Program
			var sendToSession func(msg tea.Msg)
			sendToSession = func(msg tea.Msg) {
				if sessionProg != nil {
					sessionProg.Send(msg)
				}
			}

			finishEpisode := func(r episodeEndReason) {
				endedMu.Lock()
				select {
				case episodeEnded <- r:
				default:
				}
				endedMu.Unlock()
				closeSkipLoop()
			}

			var endReason episodeEndReason
			haveEndReason := false

			runEpisodeLifecycle := func() {
				// Fetch MalId / CoverImage concurrently with StartKaidy so Discord lookup does not delay player startup.
				type idImageRes struct {
					malID int
					cover string
				}
				var idImageCh chan idImageRes
				needIDOrCover := (discordEnabled && (anime.MalId == 0 || anime.CoverImage == "")) || (anime.MalId == 0 && anime.AnilistId > 0)
				if needIDOrCover && !(userKaidyConfig.SkipFiller || userKaidyConfig.SkipRecap) {
					idImageCh = make(chan idImageRes, 1)
					go func(anilistID int, needCover bool, curMal int) {
						var res idImageRes
						if needCover {
							m, c, idErr := internal.GetAnimeIDAndImage(anilistID)
							if idErr != nil {
								internal.Log("Error getting anime ID and image: " + idErr.Error())
							}
							res.malID = m
							res.cover = c
						} else if curMal == 0 && anilistID > 0 {
							m, mErr := internal.GetAnimeMalID(anilistID)
							if mErr != nil {
								internal.Log("Error getting anime MAL ID: " + mErr.Error())
							}
							res.malID = m
						}
						idImageCh <- res
					}(anime.AnilistId, discordEnabled && (anime.MalId == 0 || anime.CoverImage == ""), anime.MalId)
				} else if needIDOrCover {
					if discordEnabled && (anime.MalId == 0 || anime.CoverImage == "") {
						malID, cover, idErr := internal.GetAnimeIDAndImage(anime.AnilistId)
						if idErr != nil {
							internal.Log("Error getting anime ID and image: " + idErr.Error())
						}
						if malID != 0 {
							anime.MalId = malID
						}
						if cover != "" {
							anime.CoverImage = cover
						}
					} else if anime.MalId == 0 && anime.AnilistId > 0 {
						anime.MalId, err = internal.GetAnimeMalID(anime.AnilistId)
						if err != nil {
							internal.Log("Error getting anime MAL ID: " + err.Error())
						}
					}
				}

				// Skip pre-playback filler / recap episodes only when skip settings are enabled.
				reachedSeriesEnd := false
				if userKaidyConfig.SkipFiller || userKaidyConfig.SkipRecap {
					sendToSession(tui.NowPlayingUpdateMsg{StatusText: "CHECKING EPISODE..."})
					for {
						internal.GetEpisodeDataWithin(anime.MalId, anime.Ep.Number, &anime, internal.JikanPrePlayBudget())
						anime.Ep.IsFiller = internal.IsEpisodeFiller(anime.FillerEpisodes, anime.Ep.Number)

						if !((anime.Ep.IsFiller && userKaidyConfig.SkipFiller) || (anime.Ep.IsRecap && userKaidyConfig.SkipRecap)) {
							if anime.Ep.LastWasSkipped && !anime.Rewatching && !anime.SkipRemoteSync && anime.AnilistId > 0 {
								internal.QueueAnimeProgress(user.Token, anime.AnilistId, anime.Ep.Number-1, nil)
							}
							break
						}

						if anime.Ep.IsFiller {
							internal.KaidyOut(fmt.Sprint("Filler episode, skipping: ", anime.Ep.Number))
							anime.Ep.Number = internal.GetNextCanonEpisode(anime.FillerEpisodes, anime.Ep.Number)
						} else {
							internal.KaidyOut(fmt.Sprint("Recap episode, skipping: ", anime.Ep.Number))
							anime.Ep.Number++
						}

						anime.Ep.LastWasSkipped = true
						anime.Ep.Started = false
						if !internal.IsPrivateSession() && anime.AnilistId > 0 {
							_ = internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, 0, 0, internal.GetAnimeName(anime), internal.GetProvider().Name())
						}

						if anime.TotalEpisodes > 0 && anime.Ep.Number > anime.TotalEpisodes {
							anime.Ep.Number = anime.TotalEpisodes
							reachedSeriesEnd = true
							break
						}
					}
				}

				if stopRequested.Load() {
					endReason = episodeEndReason{PlayerClosed: true, Completed: false, WatchedSec: anime.Ep.Player.PlaybackTime, DurationSec: anime.Ep.Duration}
					haveEndReason = true
					return
				}

				if reachedSeriesEnd {
					internal.KaidyOut("Reached end of series")
					endReason = episodeEndReason{Completed: true}
					haveEndReason = true
					return
				}

				// Start playback for the episode.
				anime.Ep.Player.SocketPath = internal.StartKaidy(&userKaidyConfig, &anime)
				if idImageCh != nil {
					select {
					case res := <-idImageCh:
						if anime.MalId == 0 && res.malID != 0 {
							anime.MalId = res.malID
						}
						if anime.CoverImage == "" && res.cover != "" {
							anime.CoverImage = res.cover
						}
					case <-time.After(150 * time.Millisecond):
					}
				}

				internal.Log(fmt.Sprint("Playback starting time: ", anime.Ep.Player.PlaybackTime))
				internal.Log(anime.Ep.Player.SocketPath)

				if anime.Ep.Player.SocketPath == "" {
					endReason = episodeEndReason{PlayerClosed: true, Completed: false, WatchedSec: anime.Ep.Player.PlaybackTime, DurationSec: anime.Ep.Duration}
					haveEndReason = true
					return
				}
				if stopRequested.Load() {
					internal.ExitMPV(anime.Ep.Player.SocketPath)
					endReason = episodeEndReason{PlayerClosed: true, Completed: false, WatchedSec: anime.Ep.Player.PlaybackTime, DurationSec: anime.Ep.Duration}
					haveEndReason = true
					return
				}
				if anime.Ep.Player.SocketPath == "android-intent" || anime.Ep.Player.SocketPath == "external-vlc" {
					if anime.Ep.Player.SocketPath == "android-intent" {
						internal.KaidyOut(fmt.Sprintf("\nOpened external player for Episode %d.", anime.Ep.Number))
						internal.KaidyOut("Press Enter when you have finished watching...")
						var input string
						fmt.Scanln(&input)
					}
					anime.Ep.IsCompleted = true
					endReason = episodeEndReason{PlayerClosed: true, Completed: true}
					haveEndReason = true
					return
				}

				sockPath := anime.Ep.Player.SocketPath
				sockVal.Store(sockPath)
				sendToSession(tui.NowPlayingUpdateMsg{
					Provider:   internal.CurrentAnimeProviderName(&anime),
					StatusText: "BUFFERING...",
				})

				// Lazily build MPV episode playlist while idle.
				internal.StartMPVPlaylistController(&userKaidyConfig, &anime, sockPath, skipLoopDone)

				// Get episode data concurrently
				wg.Add(1)
				go func() {
					defer wg.Done()
					if episodeErr := internal.GetEpisodeData(anime.MalId, anime.Ep.Number, &anime); episodeErr != nil {
						internal.Log("Error getting episode data: " + episodeErr.Error())
						return
					}
					internal.Log(anime)
					if ((anime.Ep.IsFiller && userKaidyConfig.SkipFiller) || (anime.Ep.IsRecap && userKaidyConfig.SkipRecap)) && !internal.MPVPlaylistActive() {
						if anime.Ep.IsFiller && userKaidyConfig.SkipFiller {
							internal.KaidyOut(fmt.Sprint("Filler Episode, skipping Episode ", anime.Ep.Number))
							internal.Log("Filler episode detected")
						} else if anime.Ep.IsRecap && userKaidyConfig.SkipRecap {
							internal.KaidyOut(fmt.Sprint("Recap Episode, skipping Episode ", anime.Ep.Number))
							internal.Log("Recap episode detected")
						}
						internal.ExitMPV(sockPath)
						finishEpisode(episodeEndReason{
							Completed:   true,
							WatchedSec:  anime.Ep.Player.PlaybackTime,
							DurationSec: anime.Ep.Duration,
						})
					}
				}()

				// Thread to update Discord presence with seek & pause detection
				wg.Add(1)
				go func() {
					defer wg.Done()
					if !discordEnabled {
						return
					}
					var lastKnownPauseState bool
					var lastKnownPosition int
					var lastStateCheck time.Time
					var discordPresenceInitialized bool

					for {
						select {
						case <-skipLoopDone:
							return
						default:
						}

						isPaused, err := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "pause"})
						if err != nil {
							internal.Log("Error getting pause status: " + err.Error())
							select {
							case <-skipLoopDone:
								return
							case <-time.After(2 * time.Second):
								continue
							}
						}
						if isPaused == nil {
							isPaused = true
						}

						currentPos := 0
						if timePos, tpErr := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "time-pos"}); tpErr == nil && timePos != nil {
							if pos, ok := timePos.(float64); ok {
								currentPos = int(pos + 0.5)
							}
						}

						currentPauseState, ok := isPaused.(bool)
						if !ok {
							internal.Log(fmt.Sprintf("Error: pause state is not a bool (%T)", isPaused))
							currentPauseState = true
						}

						hasSeekEvent := false
						if lastKnownPosition > 0 {
							positionDiff := currentPos - lastKnownPosition
							if positionDiff < -5 || positionDiff > 7 {
								hasSeekEvent = true
							}
						}

						shouldUpdate := lastStateCheck.IsZero() ||
							time.Since(lastStateCheck) >= 30*time.Second ||
							currentPauseState != lastKnownPauseState ||
							hasSeekEvent

						if shouldUpdate {
							totalDuration := anime.Ep.Duration
							if totalDuration == 0 {
								if !discordPresenceInitialized {
									lastKnownPauseState = currentPauseState
									lastKnownPosition = currentPos
									lastStateCheck = time.Now()
									select {
									case <-skipLoopDone:
										return
									case <-time.After(1500 * time.Millisecond):
										continue
									}
								}
								totalDuration = currentPos + 1
							} else {
								discordPresenceInitialized = true
							}

							var presenceErr error
							if hasSeekEvent {
								presenceErr = internal.DiscordPresenceWithForce(anime, currentPauseState, currentPos, totalDuration, userKaidyConfig.DiscordClientId, true)
							} else {
								presenceErr = internal.DiscordPresence(anime, currentPauseState, currentPos, totalDuration, userKaidyConfig.DiscordClientId)
							}
							if presenceErr != nil {
								internal.Log("Error setting Discord presence: " + presenceErr.Error())
							}
							lastKnownPauseState = currentPauseState
							lastStateCheck = time.Now()
						}

						lastKnownPosition = currentPos
						select {
						case <-skipLoopDone:
							return
						case <-time.After(2 * time.Second):
						}
					}
				}()

				// Get AniSkip data in parallel
				go func(malID, epNum int) {
					if skipErr := internal.GetAndParseAniSkipData(malID, epNum, 1, &anime); skipErr != nil {
						internal.Log("Error getting and parsing AniSkip data: " + skipErr.Error())
					}
					internal.Log(anime.Ep.SkipTimes)
				}(anime.MalId, anime.Ep.Number)

				// Get video duration cleanly with exit check
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						select {
						case <-skipLoopDone:
							return
						default:
						}
						if anime.Ep.Started && anime.Ep.Duration == 0 {
							durationPos, dErr := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "duration"})
							if dErr != nil {
								internal.Log("Error getting video duration: " + dErr.Error())
							} else if durationPos != nil {
								if duration, ok := durationPos.(float64); ok {
									anime.Ep.Duration = int(duration + 0.5)
									internal.Log(fmt.Sprintf("Video duration: %d seconds", anime.Ep.Duration))
									if discordEnabled && internal.ShouldBroadcastDiscordPresence(&userKaidyConfig, anime) {
										isPaused, _ := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "pause"})
										currentPos := 0
										if tp, tpErr := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "time-pos"}); tpErr == nil && tp != nil {
											if pos, ok := tp.(float64); ok {
												currentPos = int(pos + 0.5)
											}
										}
										pauseState := false
										if b, ok := isPaused.(bool); ok {
											pauseState = b
										}
										internal.Log("Initializing Discord presence with real video duration")
										if presenceErr := internal.DiscordPresence(anime, pauseState, currentPos, anime.Ep.Duration, userKaidyConfig.DiscordClientId); presenceErr != nil {
											internal.Log("Discord presence error: " + presenceErr.Error())
										}
									}
								}
							}
						}
						select {
						case <-skipLoopDone:
							return
						case <-time.After(500 * time.Millisecond):
						}
					}
				}()

				// Monitor MPV playback: closing the player window at ANY time stops gracefully
				// and triggers the post-playback prompt rather than exiting Kaidy.
				wg.Add(1)
				go func() {
					defer wg.Done()
					checkPlayerClosed := func() bool {
						if internal.MPVPlaylistIsSwitching() {
							return false
						}
						if internal.IsMPVRunning(sockPath) {
							return false
						}
						time.Sleep(250 * time.Millisecond)
						if internal.MPVPlaylistIsSwitching() || internal.IsMPVRunning(sockPath) {
							return false
						}
						pct := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
						completed := anime.Ep.Duration > 0 && int(pct) >= userKaidyConfig.PercentageToMarkComplete
						internal.Log(fmt.Sprintf("Player window closed (ep=%d, watched=%ds/%ds, pct=%.1f%%, completed=%v)",
							anime.Ep.Number, anime.Ep.Player.PlaybackTime, anime.Ep.Duration, pct, completed))
						finishEpisode(episodeEndReason{
							PlayerClosed: true,
							Completed:    completed,
							WatchedSec:   anime.Ep.Player.PlaybackTime,
							DurationSec:  anime.Ep.Duration,
						})
						return true
					}

					pollOnce := func() bool {
						timePos, tpErr := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "time-pos"})
						if tpErr != nil {
							internal.Log("Error getting playback time: " + tpErr.Error())
							if checkPlayerClosed() {
								return true
							}
							if !internal.MPVPlaylistActive() && anime.Ep.Started {
								pct := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
								action := internal.ClassifyPlaybackLoss(
									sockPath,
									anime.Ep.Started,
									pct,
									userKaidyConfig.PercentageToMarkComplete,
								)
								switch action {
								case internal.PlaybackLossWait:
									return false
								case internal.PlaybackLossComplete:
									finishEpisode(episodeEndReason{
										PlayerClosed: false,
										Completed:    true,
										WatchedSec:   anime.Ep.Player.PlaybackTime,
										DurationSec:  anime.Ep.Duration,
									})
									return true
								case internal.PlaybackLossExit:
									finishEpisode(episodeEndReason{
										PlayerClosed: true,
										Completed:    false,
										WatchedSec:   anime.Ep.Player.PlaybackTime,
										DurationSec:  anime.Ep.Duration,
									})
									return true
								}
							}
							return false
						}

						if timePos != nil {
							if !anime.Ep.Started {
								anime.Ep.Started = true
								if userKaidyConfig.SaveMpvSpeed {
									_, _ = internal.MPVSendCommand(sockPath, []interface{}{"set_property", "speed", anime.Ep.Player.Speed})
								}
								if skipErr := internal.SendSkipTimesToMPV(&anime); skipErr != nil {
									internal.Log("Error sending skip times to MPV: " + skipErr.Error())
								}
							}
							if anime.Ep.Resume {
								internal.SeekMPV(sockPath, anime.Ep.Player.PlaybackTime)
								anime.Ep.Resume = false
							}
							if animePosition, ok := timePos.(float64); ok {
								anime.Ep.Player.PlaybackTime = int(animePosition + 0.5)
								if !internal.IsPrivateSession() && anime.AnilistId > 0 {
									if updateErr := internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, internal.ConvertSecondsToMinutes(anime.Ep.Duration), internal.GetAnimeName(anime), internal.GetProvider().Name()); updateErr != nil {
										internal.Log("Error updating local database: " + updateErr.Error())
									}
								}
							}
						}

						if sessionProg != nil {
							isPaused, _ := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "pause"})
							pausedBool, _ := isPaused.(bool)
							sendToSession(tui.NowPlayingUpdateMsg{
								Episode:       anime.Ep.Number,
								TotalEpisodes: anime.TotalEpisodes,
								PositionSec:   anime.Ep.Player.PlaybackTime,
								DurationSec:   anime.Ep.Duration,
								Paused:        pausedBool,
								Speed:         anime.Ep.Player.Speed,
								Started:       anime.Ep.Started,
								OpStart:       anime.Ep.SkipTimes.Op.Start,
								OpEnd:         anime.Ep.SkipTimes.Op.End,
								EdStart:       anime.Ep.SkipTimes.Ed.Start,
								EdEnd:         anime.Ep.SkipTimes.Ed.End,
								DRPStatus:     drpStatus,
							})
						}

						hasPlayback, hpErr := internal.HasActivePlayback(sockPath)
						if hpErr != nil {
							internal.Log("Error checking playback status: " + hpErr.Error())
							if checkPlayerClosed() {
								return true
							}
							return false
						}
						if !hasPlayback && anime.Ep.Started {
							time.Sleep(1500 * time.Millisecond)
							hasPlayback, hpErr = internal.HasActivePlayback(sockPath)
							if hpErr != nil || !hasPlayback {
								if checkPlayerClosed() {
									return true
								}
								if internal.MPVPlaylistActive() {
									return false
								}
								pct := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
								action := internal.ClassifyPlaybackLoss(
									sockPath,
									anime.Ep.Started,
									pct,
									userKaidyConfig.PercentageToMarkComplete,
								)
								switch action {
								case internal.PlaybackLossWait:
									return false
								case internal.PlaybackLossComplete:
									finishEpisode(episodeEndReason{
										PlayerClosed: false,
										Completed:    true,
										WatchedSec:   anime.Ep.Player.PlaybackTime,
										DurationSec:  anime.Ep.Duration,
									})
									return true
								case internal.PlaybackLossExit:
									finishEpisode(episodeEndReason{
										PlayerClosed: true,
										Completed:    false,
										WatchedSec:   anime.Ep.Player.PlaybackTime,
										DurationSec:  anime.Ep.Duration,
									})
									return true
								}
							}
						}
						return false
					}

					// Poll immediately on connect before waiting on ticker.
					if pollOnce() {
						return
					}
					for {
						select {
						case <-skipLoopDone:
							return
						case <-time.After(500 * time.Millisecond):
						}
						if pollOnce() {
							return
						}
					}
				}()

				// Skip OP and ED and Save MPV Speed
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						select {
						case <-skipLoopDone:
							return
						default:
							if userKaidyConfig.SkipOp {
								if anime.Ep.Player.PlaybackTime > anime.Ep.SkipTimes.Op.Start && anime.Ep.Player.PlaybackTime < anime.Ep.SkipTimes.Op.Start+2 && anime.Ep.SkipTimes.Op.Start != anime.Ep.SkipTimes.Op.End {
									internal.SeekMPV(sockPath, anime.Ep.SkipTimes.Op.End)
								}
							}
							if userKaidyConfig.SkipEd {
								if anime.Ep.Player.PlaybackTime > anime.Ep.SkipTimes.Ed.Start && anime.Ep.Player.PlaybackTime < anime.Ep.SkipTimes.Ed.Start+2 && anime.Ep.SkipTimes.Ed.Start != anime.Ep.SkipTimes.Ed.End {
									internal.SeekMPV(sockPath, anime.Ep.SkipTimes.Ed.End)
								}
							}
							if _, positionErr := internal.MPVSendCommand(sockPath, []interface{}{"get_property", "time-pos"}); positionErr == nil && anime.Ep.Started {
								if speed, speedErr := internal.GetMPVPlaybackSpeed(sockPath); speedErr == nil {
									anime.Ep.Player.Speed = speed
								}
							}
						}
						select {
						case <-skipLoopDone:
							return
						case <-time.After(1 * time.Second):
						}
					}
				}()

				wg.Wait()
			}

			var (
				postRes   tui.PostPlayResult
				promptErr error
			)

			syncEpisodeCompletion := func(epNum, durSec int, isLastEpisode bool) {
				if anime.Ep.IsCompleted {
					return
				}
				anime.Ep.IsCompleted = true
				if !internal.IsPrivateSession() && anime.AnilistId > 0 {
					_ = internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, epNum, 0, internal.ConvertSecondsToMinutes(durSec), internal.GetAnimeName(anime), internal.CurrentAnimeProviderName(&anime))
				}
				if !internal.IsPrivateSession() && !anime.Rewatching && !anime.SkipRemoteSync && anime.AnilistId > 0 {
					internal.ApplyLocalProgressToUserList(&user, anime.AnilistId, epNum, anime.TotalEpisodes)
					refreshList := func(syncErr error) {
						if syncErr == nil && user.ListSync != nil {
							go func(cfg internal.KaidyConfig, uCopy internal.User) {
								_ = internal.RefreshUserAnimeList(&cfg, &uCopy)
							}(userKaidyConfig, internal.User{
								Token:    user.Token,
								Username: user.Username,
								Id:       user.Id,
								ListSync: user.ListSync,
							})
						}
					}
					if isLastEpisode {
						syncErr := internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, epNum, 20*time.Second)
						refreshList(syncErr)
					} else {
						internal.QueueAnimeProgress(user.Token, anime.AnilistId, epNum, refreshList)
					}
				}
				if isLastEpisode {
					if !anime.Rewatching && userKaidyConfig.ScoreOnCompletion {
						if updatedAnime, fetchErr := internal.GetAnimeDataByID(anime.AnilistId, user.Token); fetchErr == nil {
							anime.IsAiring = updatedAnime.IsAiring
						}
						if !anime.IsAiring {
							internal.HandleLastEpisodeCompletion(&userKaidyConfig, &anime, user.Token)
						}
					}
					if !internal.IsPrivateSession() && anime.AnilistId > 0 {
						internal.LocalDeleteAnime(databaseFile, anime.AnilistId, anime.ProviderId)
					}
				}
			}

			finalizeEpisodeCleanup := func() bool {
				internal.ExitMPV(anime.Ep.Player.SocketPath)
				internal.ResetMPVPlaylistState()
				_ = internal.LogoutClient()

				if !haveEndReason {
					select {
					case endReason = <-episodeEnded:
						haveEndReason = true
					default:
						pct := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
						endReason = episodeEndReason{
							PlayerClosed: true,
							Completed:    anime.Ep.Duration > 0 && int(pct) >= userKaidyConfig.PercentageToMarkComplete,
							WatchedSec:   anime.Ep.Player.PlaybackTime,
							DurationSec:  anime.Ep.Duration,
						}
					}
				}

				if userWantedNext.Load() {
					endReason.Completed = true
				}

				isLastEpisode := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes
				if endReason.Completed {
					syncEpisodeCompletion(anime.Ep.Number, endReason.DurationSec, isLastEpisode)
				} else if !internal.IsPrivateSession() && anime.AnilistId > 0 && endReason.WatchedSec > 0 {
					_ = internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, endReason.WatchedSec, internal.ConvertSecondsToMinutes(endReason.DurationSec), internal.GetAnimeName(anime), internal.CurrentAnimeProviderName(&anime))
				}
				return isLastEpisode
			}

			if isTTY {
				provName := internal.CurrentAnimeProviderName(&anime)
				sessionModel := tui.NewPlaybackSessionModel(tui.NowPlayingOptions{
					ThemeConfigDir: filepath.Dir(configFilePath),
					Theme:          userKaidyConfig.Theme,
					UIScale:        userKaidyConfig.UIScale,
					Title:          internal.GetAnimeName(anime),
					Episode:        anime.Ep.Number,
					TotalEpisodes:  anime.TotalEpisodes,
					SubOrDub:       userKaidyConfig.SubOrDub,
					Quality:        userKaidyConfig.StreamQuality,
					Provider:       provName,
					TrackerLabel:   internal.RemoteTrackingDisplayName(&userKaidyConfig),
					DRPStatus:      drpStatus,
					PrivateMode:    internal.IsPrivateSession(),
					SkipOp:         userKaidyConfig.SkipOp,
					SkipEd:         userKaidyConfig.SkipEd,
					Keys:           tui.LoadKeyBindings(filepath.Dir(configFilePath)),
					OnTogglePause: func() {
						if sp, _ := sockVal.Load().(string); sp != "" {
							_, _ = internal.MPVSendCommand(sp, []interface{}{"cycle", "pause"})
						}
					},
					OnSeek: func(deltaSec int) {
						if sp, _ := sockVal.Load().(string); sp != "" {
							_, _ = internal.MPVSendCommand(sp, []interface{}{"seek", deltaSec, "relative"})
						}
					},
					OnAdjustSpeed: func(delta float64) {
						if sp, _ := sockVal.Load().(string); sp != "" {
							_, _ = internal.MPVSendCommand(sp, []interface{}{"add", "speed", delta})
						}
					},
					OnSkipSegment: func() {
						if sp, _ := sockVal.Load().(string); sp != "" {
							_, _ = internal.MPVSendCommand(sp, []interface{}{"seek", 85, "relative"})
						}
					},
					OnUserExit: func(act tui.NowPlayingAction) {
						stopRequested.Store(true)
						if act == tui.NowPlayingNext {
							userWantedNext.Store(true)
						}
						if sp, _ := sockVal.Load().(string); sp != "" {
							internal.ExitMPV(sp)
						}
					},
				})
				sessionProg = tea.NewProgram(sessionModel, tea.WithAltScreen(), tea.WithMouseCellMotion())
				internal.SetKaidyOutHook(func(s string) {
					sessionProg.Send(tui.NowPlayingUpdateMsg{Toast: s, ToastOnly: true})
				})
				internal.SetPlaybackStatusHook(func(stage string) {
					sessionProg.Send(tui.NowPlayingUpdateMsg{StatusText: stage})
				})
				internal.SetInteractivePromptGuard(func(run func()) {
					_ = sessionProg.ReleaseTerminal()
					defer func() { _ = sessionProg.RestoreTerminal() }()
					run()
				})

				go func() {
					runEpisodeLifecycle()

					isLastHint := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes
					if userWantedNext.Load() && !isLastHint {
						sendToSession(tui.PlaybackPreparingPostPlayMsg{Notice: "Loading next episode..."})
					} else if isLastHint {
						sendToSession(tui.PlaybackPreparingPostPlayMsg{Notice: "Loading related anime..."})
					} else {
						sendToSession(tui.PlaybackPreparingPostPlayMsg{Notice: "Preparing options..."})
					}

					isLastEpisode := finalizeEpisodeCleanup()
					if userWantedNext.Load() && !isLastEpisode {
						sendToSession(tui.PlaybackSessionExitMsg{Result: tui.PostPlayResult{Action: tui.PostPlayNext}})
						return
					}

					opts := internal.BuildPostPlayOptions(
						&userKaidyConfig,
						configFilePath,
						&user,
						anime,
						endReason.WatchedSec,
						endReason.DurationSec,
						endReason.Completed,
						lastPlayView != nil,
						lastPlayView.BackLabel(),
					)
					sendToSession(tui.PlaybackShowPostPlayMsg{Options: opts})
				}()

				finalModel, runErr := sessionProg.Run()
				internal.SetKaidyOutHook(nil)
				internal.SetPlaybackStatusHook(nil)
				internal.SetInteractivePromptGuard(nil)
				if runErr != nil {
					internal.Log("Playback session UI error: " + runErr.Error())
					postRes = tui.PostPlayResult{Action: tui.PostPlayHome}
				} else if sm, ok := finalModel.(tui.PlaybackSessionModel); ok {
					postRes = sm.Result()
				} else {
					postRes = tui.PostPlayResult{Action: tui.PostPlayHome}
				}
			} else {
				runEpisodeLifecycle()
				_ = finalizeEpisodeCleanup()

				postRes, promptErr = internal.RunPostPlaybackPrompt(
					&userKaidyConfig,
					configFilePath,
					&user,
					anime,
					endReason.WatchedSec,
					endReason.DurationSec,
					endReason.Completed,
					lastPlayView != nil,
					lastPlayView.BackLabel(),
				)
				if promptErr != nil {
					internal.Log("Post-playback prompt error (returning to homepage): " + promptErr.Error())
					postRes = tui.PostPlayResult{Action: tui.PostPlayHome}
				}
			}

			switch postRes.Action {
			case tui.PostPlayNext:
				if !anime.Ep.IsCompleted {
					syncEpisodeCompletion(anime.Ep.Number, endReason.DurationSec, false)
				}
				anime.Ep.Number++
				anime.Ep.Started = false
				anime.Ep.IsCompleted = false
				anime.Ep.Resume = false
				anime.Ep.Duration = 0
				anime.Ep.Player.PlaybackTime = 0
				anime.Ep.Player.SocketPath = ""

				anime.Ep.Links = nil
				if !internal.IsPrivateSession() && anime.AnilistId > 0 {
					_ = internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, 0, 0, internal.GetAnimeName(anime), internal.CurrentAnimeProviderName(&anime))
				}
				continue episodeLoop

			case tui.PostPlayReplay:
				if !endReason.Completed && endReason.WatchedSec > 5 {
					anime.Ep.Player.PlaybackTime = endReason.WatchedSec
					anime.Ep.Resume = true
				} else {
					anime.Ep.Player.PlaybackTime = 0
					anime.Ep.Resume = false
				}
				anime.Ep.Started = false
				anime.Ep.IsCompleted = false
				anime.Ep.Duration = 0
				anime.Ep.Player.SocketPath = ""
				anime.Ep.Links = nil
				continue episodeLoop

			case tui.PostPlayRelated:
				if postRes.Related != nil {
					pendingRelated = postRes.Related
				}
				if !internal.IsPrivateSession() {
					databaseAnimes = internal.LocalGetAllAnime(databaseFile)
				}
				break episodeLoop

			case tui.PostPlayBack:
				pendingReturnView = lastPlayView
				if !internal.IsPrivateSession() {
					databaseAnimes = internal.LocalGetAllAnime(databaseFile)
				}
				break episodeLoop

			case tui.PostPlayHome:
				pendingReturnView = nil
				lastPlayView = nil
				if !internal.IsPrivateSession() {
					databaseAnimes = internal.LocalGetAllAnime(databaseFile)
				}
				break episodeLoop

			case tui.PostPlayQuit:
				internal.ExitKaidy(nil)
				return
			}
		}
	}
}
