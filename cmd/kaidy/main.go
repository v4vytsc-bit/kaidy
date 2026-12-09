package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal"
	"github.com/v4vytsc-bit/kaidy/internal/desktop"
	"github.com/v4vytsc-bit/kaidy/internal/manga"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

var version string // Will be set by ldflags during build

func resolvedVersion() string {
	if version == "" {
		return "1.1.7"
	}

	return version
}

func main() {
	helpRequested := false
	updateRequested := false
	privateRequested := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-v", "--version", "-version":
			fmt.Printf("Kaidy version: %s\n", resolvedVersion())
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

	configDir, err := os.UserConfigDir()
	if err != nil {
		// Fallback if UserConfigDir fails
		if runtime.GOOS == "windows" {
			configDir = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		} else {
			configDir = filepath.Join(os.Getenv("HOME"), ".config")
		}
	}

	configFilePath := filepath.Join(configDir, "kaidy", "kaidy.conf")

	var userKaidyConfig internal.KaidyConfig
	internal.SetKaidyVersion(resolvedVersion())
	if helpRequested {
		userKaidyConfig = internal.PopulateConfig(map[string]string{})
	} else {
		// load kaidy userKaidyConfig
		userKaidyConfig, err = internal.LoadConfig(configFilePath)
		if err != nil {
			if updateRequested {
				userKaidyConfig = internal.PopulateConfig(map[string]string{})
			} else {
				fmt.Println("Error loading config:", err)
				return
			}
		} else {
			if updated, migrateErr := internal.MigrateOnVersionUpgrade(configFilePath, &userKaidyConfig, resolvedVersion()); migrateErr != nil {
				fmt.Println("Error applying storage migration:", migrateErr)
				return
			} else if updated {
				fmt.Println("Updated config for this kaidy version (new options and/or migrations).")
			}
		}
	}
	internal.SetGlobalConfig(&userKaidyConfig)

	if !helpRequested && !updateRequested && !internal.IsPrivateSession() {
		logFile := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "debug.log")
		internal.SetGlobalLogFile(logFile)
		internal.ClearLogFile(logFile)
	}

	// Flags configured here cause userconfig needs to be changed.
	flag.StringVar(&userKaidyConfig.Player, "player", userKaidyConfig.Player, "Player binary for playback (mpv-compatible; falls back to mpv if unavailable)")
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
	flag.BoolVar(&userKaidyConfig.HideMatureContent, "hide-mature", userKaidyConfig.HideMatureContent, "Hide mature / 18+ content from front pages and searches (true/false)")
	showMatureFlag := flag.Bool("show-mature", false, "Show mature / 18+ content on front pages and searches")
	flag.StringVar(&userKaidyConfig.DiscordClientId, "discord-client-id", userKaidyConfig.DiscordClientId, "Discord client ID for Rich Presence")
	flag.BoolVar(&userKaidyConfig.VimKeys, "vim-keys", userKaidyConfig.VimKeys, "Enable vim motions in selection menus (j/k/h/l, / search) (true/false)")
	flag.BoolVar(&userKaidyConfig.CheckUpdates, "check-updates", userKaidyConfig.CheckUpdates, "Check for kaidy updates in the background when idle (true/false)")
	flag.BoolVar(&userKaidyConfig.ShowNewEpisodes, "show-new-episodes", userKaidyConfig.ShowNewEpisodes, "Show new episode indicators in currently watching list (true/false)")
	flag.BoolVar(&userKaidyConfig.ClassicTUI, "classic", userKaidyConfig.ClassicTUI, "Use classic compact fuzzy-list TUI instead of the multi-pane dashboard")
	flag.StringVar(&userKaidyConfig.Theme, "theme", userKaidyConfig.Theme, "Dashboard color theme preset (kaizen, catppuccin, tokyo-night, nord, dracula)")
	flag.StringVar(&userKaidyConfig.ImageProtocol, "image-protocol", userKaidyConfig.ImageProtocol, "Inline cover image protocol (auto, kitty, sixel, ueberzug, halfblock, ascii, off)")
	flag.StringVar(&userKaidyConfig.MetadataSource, "metadata-source", userKaidyConfig.MetadataSource, "Metadata & synopsis source (auto, anilist, myanimelist)")
	flag.StringVar(&userKaidyConfig.MangaProvider, "manga-provider", userKaidyConfig.MangaProvider, "Manga source stack (stacked, mangadex, weebcentral, mangadot, comix)")
	flag.StringVar(&userKaidyConfig.DownloadDir, "download-dir", userKaidyConfig.DownloadDir, "Directory for downloaded anime episodes")
	flag.StringVar(&userKaidyConfig.StreamQuality, "quality", userKaidyConfig.StreamQuality, "Preferred stream/download quality (best, 1080p, 720p, 480p, 360p, worst)")
	continueLast := flag.Bool("c", false, "Continue last episode")
	addNewAnime := flag.Bool("new", false, "Add new anime")
	episodeNumFlag := flag.Int("n", 0, "Episode number to play directly when passing a search query (e.g. kaidy -n 5 \"solo leveling\")")
	vlcFlag := flag.Bool("vlc", false, "Use VLC as the video player")
	mangaFlag := flag.Bool("manga", false, "Open directly in the built-in Manga Reader (MangaDex + AniList)")
	mangaLoginFlag := flag.Bool("manga-login", false, "Configure optional site login session (mangadot, comix, weebcentral, mangadex)")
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
	subFlag := flag.Bool("sub", false, "Watch sub version")
	dubFlag := flag.Bool("dub", false, "Watch dub version")
	softSubFlag := flag.Bool("softsub", false, "Prefer soft subtitles when available (anineko)")
	hardSubFlag := flag.Bool("hardsub", false, "Prefer hard subtitles when available (anineko)")
	versionFlag := flag.Bool("v", false, "Print version information")
	installIconFlag := flag.Bool("install-icon", false, "Create a Start Menu / App Launcher icon for Kaidy and exit")
	removeIconFlag := flag.Bool("remove-icon", false, "Remove Kaidy's Start Menu / App Launcher icon and exit")

	// Custom help/usage function
	flag.Usage = func() {
		internal.RestoreScreen()
		fmt.Fprintf(os.Stderr, "Kaidy is a CLI tool to manage anime playback with advanced features like skipping intro, outro, filler, recap, tracking progress, and integrating with Discord.\n")
		fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args[0])
		flag.PrintDefaults() // This prints the default flag information
	}

	flag.Parse()
	directQuery := strings.TrimSpace(strings.Join(flag.Args(), " "))

	userKaidyConfig.StreamQuality = internal.NormalizeStreamQuality(userKaidyConfig.StreamQuality)
	userKaidyConfig.MetadataSource = internal.NormalizeMetadataSource(userKaidyConfig.MetadataSource)
	userKaidyConfig.MangaProvider = internal.NormalizeMangaProvider(userKaidyConfig.MangaProvider)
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
		fmt.Printf("Kaidy version: %s\n", resolvedVersion())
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
		fmt.Printf("Installed Kaidy icon: %s\n", path)
		os.Exit(0)
	}
	if *removeIconFlag {
		if iconErr := desktop.Remove(""); iconErr != nil {
			fmt.Fprintf(os.Stderr, "Error removing Start Menu / App Launcher icon: %v\n", iconErr)
			os.Exit(1)
		}
		fmt.Println("Removed Kaidy Start Menu / App Launcher icon.")
		os.Exit(0)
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

	if *mangaLoginFlag {
		if err := internal.RunMangaLoginCLI(userKaidyConfig.StoragePath, directQuery); err != nil {
			fmt.Fprintf(os.Stderr, "Error configuring manga login: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if !internal.IsPrivateSession() {
		_ = manga.LoadSiteSessions(userKaidyConfig.StoragePath)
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
	internal.SetGlobalConfig(&userKaidyConfig)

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

	if err := internal.EnsureTrackingConfigured(&userKaidyConfig); err != nil {
		fmt.Println("Error configuring tracking:", err)
		return
	}
	internal.SetGlobalConfig(&userKaidyConfig)

	if *changeToken {
		internal.ChangeTrackingToken(&userKaidyConfig, &user)
		return
	}

	// Setup screen for interactive mode (only if not changing token)
	internal.ClearScreen()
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

	useDashboard := directQuery == "" && !userKaidyConfig.RofiSelection && !userKaidyConfig.ClassicTUI && !*continueLast && !*addNewAnime && !*currentCategory

	if directQuery != "" {
		if initErr := internal.InitializeUserAnimeList(&userKaidyConfig, &user); initErr != nil {
			internal.Log("Warning initializing anime list for direct playback: " + initErr.Error())
		}
		if prepErr := internal.PrepareDirectCLIPlayback(&userKaidyConfig, directQuery, *episodeNumFlag, &anime, &user, &databaseAnimes); prepErr != nil {
			internal.KaidyOut("Error: " + prepErr.Error())
			internal.ExitKaidy(prepErr)
		}
	} else if useDashboard {
		_ = theme.EnsureDefaultFile(filepath.Join(configDir, "kaidy"))
		if initErr := internal.InitializeUserAnimeList(&userKaidyConfig, &user); initErr != nil {
			internal.Log("Warning initializing anime list for dashboard: " + initErr.Error())
		}

		bridge := internal.NewTUIBridge(&userKaidyConfig, configFilePath, &user, &databaseAnimes, resolvedVersion())
		if *mangaFlag {
			bridge.SetStartTab("manga")
		}
		defer bridge.Close()

		launchClassic := false
		for {
			internal.RestoreScreen()
			action, runErr := tui.Run(bridge)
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
			case tui.ActionRemapProvider:
				internal.ClearScreen()
				internal.RemapProviderAnime(&userKaidyConfig, &user, &databaseAnimes)
				databaseAnimes = internal.LocalGetAllAnime(databaseFile)
				continue
			case tui.ActionPlay:
				internal.ClearScreen()
				if prepErr := internal.PreparePlaybackFromTUI(&userKaidyConfig, action.Playback, &anime, &user, &databaseAnimes); prepErr != nil {
					internal.Log("Playback prep aborted: " + prepErr.Error())
					continue
				}
			}
			break
		}

		if launchClassic {
			internal.ClearScreen()
			internal.SetupKaidy(&userKaidyConfig, &anime, &user, &databaseAnimes)
		}
	} else {
		if *addNewAnime {
			internal.AddNewAnime(&userKaidyConfig, &anime, &user, &databaseAnimes)
		}
		internal.SetupKaidy(&userKaidyConfig, &anime, &user, &databaseAnimes)
	}

	temp_anime, err := internal.FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(anime.AnilistId))
	if err != nil {
		internal.Log("Error finding anime by Anilist ID: " + err.Error())
	}

	if err == nil && temp_anime != nil && anime.TotalEpisodes == temp_anime.Progress && temp_anime.Status != "CURRENT" {
		internal.Log(temp_anime.Progress)
		internal.Log(anime.TotalEpisodes)
		internal.Log(user.AnimeList)
		internal.Log("Rewatching anime: " + internal.GetAnimeName(anime))
		anime.Rewatching = true
	}

	anime.Ep.Player.Speed = 1.0
	if userKaidyConfig.DiscordPresence {
		internal.KaidyOut("Starting Discord broadcast.")
	}

	// Get filler list concurrently
	go func() {
		// Get MAL ID first if not already set
		if anime.MalId == 0 {
			malID, err := internal.GetAnimeMalID(anime.AnilistId)
			if err != nil {
				internal.Log("Error getting MAL ID: " + err.Error())
				return
			}
			anime.MalId = malID
		}

		fillerList, err := internal.FetchFillerEpisodes(anime.MalId)
		if err != nil {
			internal.Log("Error getting filler list: " + err.Error())
		} else {
			anime.FillerEpisodes = fillerList
			internal.Log("Filler list fetched successfully")
			// fmt.Println("Filler episodes: ", anime.FillerEpisodes)
		}
	}()

	// Main loop (loop to keep starting new episodes)
	for {

		internal.Log(anime)

		// Create a channel to signal when to exit the skip loop
		var wg sync.WaitGroup
		skipLoopDone := make(chan struct{})
		skipLoopClosed := make(chan bool, 1) // Channel to track if skipLoopDone has been closed
		skipLoopClosed <- false              // Initialize to false (not closed yet)

		// Get MalId and CoverImage (only if discord presence is enabled)
		// Both are immutable per show and usually known from the tracker list
		// already; only look up what's missing (cached), and never let a
		// failed lookup clobber a known MAL ID with 0 — that silently
		// disabled AniSkip and filler detection for the whole session.
		if userKaidyConfig.DiscordPresence && (anime.MalId == 0 || anime.CoverImage == "") {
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
			// Skip initial Discord presence - wait for MPV to provide real duration
			// This avoids showing the default 25-minute duration before the video starts
			internal.Log("Waiting for MPV to start to get actual video duration before showing Discord presence")
		} else if anime.MalId == 0 {
			anime.MalId, err = internal.GetAnimeMalID(anime.AnilistId)
			if err != nil {
				internal.Log("Error getting anime MAL ID: " + err.Error())
			}
		}

		// Start kaidy (loop while episode is playing)
		for {
			// Check if current episode is filler/recap. Time-boxed: Jikan is
			// optional metadata and must never hold playback hostage. A late
			// answer is still picked up by the in-episode check below.
			internal.GetEpisodeDataWithin(anime.MalId, anime.Ep.Number, &anime, internal.JikanPrePlayBudget())

			// Check if episode is filler
			anime.Ep.IsFiller = internal.IsEpisodeFiller(anime.FillerEpisodes, anime.Ep.Number)

			// If not filler/recap (or skip is disabled), break and continue with playback
			if !((anime.Ep.IsFiller && userKaidyConfig.SkipFiller) || (anime.Ep.IsRecap && userKaidyConfig.SkipRecap)) {
				if anime.Ep.LastWasSkipped {
					internal.QueueAnimeProgress(user.Token, anime.AnilistId, anime.Ep.Number-1, nil)
				}
				break
			}

			// If it is filler/recap, log it and move to next episode
			if anime.Ep.IsFiller {
				internal.KaidyOut(fmt.Sprint("Filler episode, skipping: ", anime.Ep.Number))
				// Get next canon episode
				anime.Ep.Number = internal.GetNextCanonEpisode(anime.FillerEpisodes, anime.Ep.Number)
			} else {
				internal.KaidyOut(fmt.Sprint("Recap episode, skipping: ", anime.Ep.Number))
				anime.Ep.Number++
			}

			anime.Ep.LastWasSkipped = true
			anime.Ep.Started = false
			internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, 0, 0, internal.GetAnimeName(anime), internal.GetProvider().Name())

			// Check if we've reached the end of the series
			if anime.TotalEpisodes > 0 && anime.Ep.Number > anime.TotalEpisodes {
				internal.KaidyOut("Reached end of series")
				internal.ExitKaidy(nil)
			}
		}

		// Now start playback for the non-filler episode
		anime.Ep.Player.SocketPath = internal.StartKaidy(&userKaidyConfig, &anime)
		internal.Log(fmt.Sprint("Playback starting time: ", anime.Ep.Player.PlaybackTime))
		internal.Log(anime.Ep.Player.SocketPath)

		// After playback is running, lazily build MPV episode playlist / audio
		// options while idle (no startup cost, no mid-buffer stutter).
		if anime.Ep.Player.SocketPath != "" && anime.Ep.Player.SocketPath != "android-intent" && anime.Ep.Player.SocketPath != "external-vlc" {
			internal.StartMPVPlaylistController(&userKaidyConfig, &anime, anime.Ep.Player.SocketPath, skipLoopDone)
		}

		// Handle Android Intent or VLC external player
		if anime.Ep.Player.SocketPath == "android-intent" || anime.Ep.Player.SocketPath == "external-vlc" {
			if anime.Ep.Player.SocketPath == "android-intent" {
				internal.KaidyOut(fmt.Sprintf("\nOpened external player for Episode %d.", anime.Ep.Number))
				internal.KaidyOut("Press Enter when you have finished watching...")

				// Wait for user input to confirm completion
				var input string
				fmt.Scanln(&input)
			}

			// Mark as completed
			anime.Ep.IsCompleted = true

			// Local update
			if anime.AnilistId > 0 {
				internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, 0, 0, internal.CurrentAnimeProviderName(&anime), internal.GetAnimeName(anime))
			}

			shouldContinue := internal.NextEpisodePromptCLI(&userKaidyConfig)

			if shouldContinue {
				anime.Ep.Player.SocketPath = ""
				internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
				continue
			} else {
				if anime.Ep.Number == anime.TotalEpisodes && anime.AnilistId > 0 {
					internal.HandleLastEpisodeCompletion(&userKaidyConfig, &anime, user.Token)
				}
				if !anime.Rewatching && !anime.SkipRemoteSync && anime.AnilistId > 0 {
					_ = internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, anime.Ep.Number, 20*time.Second)
				}
				internal.ExitKaidy(nil)
			}
		}

		wg.Add(1)
		// Get episode data
		go func() {
			defer wg.Done()
			if episodeErr := internal.GetEpisodeData(anime.MalId, anime.Ep.Number, &anime); episodeErr != nil {
				internal.Log("Error getting episode data: " + episodeErr.Error())
			} else {
				internal.Log(anime)

				// if filler episode or recap episode and skip is enabled
				// Not while the playlist controller drives: its queue was
				// built with the same skip rule and a second advancer here
				// would race it (the controller keeps a late-discovered
				// filler playing rather than tearing down playback).
				if ((anime.Ep.IsFiller && userKaidyConfig.SkipFiller) || (anime.Ep.IsRecap && userKaidyConfig.SkipRecap)) && !internal.MPVPlaylistActive() {
					if anime.Ep.IsFiller && userKaidyConfig.SkipFiller {
						internal.KaidyOut(fmt.Sprint("Filler Episode, starting next episode: ", anime.Ep.Number+1))
						internal.Log("Filler episode detected")
					} else if anime.Ep.IsRecap && userKaidyConfig.SkipRecap {
						internal.KaidyOut(fmt.Sprint("Recap Episode, starting next episode: ", anime.Ep.Number+1))
						internal.Log("Recap episode detected")
					}

					anime.Ep.IsCompleted = true
					if !userKaidyConfig.NextEpisodePrompt {
						// fmt.Println("[DEBUG] Starting next episode from filler/recap skip")
						internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
					} else {
						// When NextEpisodePrompt is enabled, just call StartNextEpisode - it handles Rofi prompting internally
						internal.ExitMPV(anime.Ep.Player.SocketPath)
						internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
						return
					}
					// Send command to close MPV
					_, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"quit"})
					if err != nil {
						internal.Log("Error closing MPV: " + err.Error())
					}
					// Exit the skip loop - only close if not already closed
					select {
					case isClosed := <-skipLoopClosed:
						if !isClosed {
							close(skipLoopDone)
							skipLoopClosed <- true // Mark as closed
						}
					default:
						// Channel is busy, another goroutine is handling closure
					}
				}
			}
		}()

		wg.Add(1)
		// Thread to update Discord presence with simple position-gap seek detection
		go func() {
			defer wg.Done()
			if userKaidyConfig.DiscordPresence {
				var lastKnownPauseState bool = false
				var lastKnownPosition int = 0
				var lastStateCheck time.Time
				var discordPresenceInitialized bool = false // Track if Discord presence has been set with real duration

				for {
					select {
					case <-skipLoopDone:
						return
					default:
						// Get current state from MPV
						isPaused, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "pause"})
						if err != nil {
							internal.Log("Error getting pause status: " + err.Error())
							time.Sleep(5 * time.Second)
							continue
						}

						if isPaused == nil {
							isPaused = true
						}

						// Get current time position
						currentPos := 0
						timePos, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "time-pos"})
						if err == nil && timePos != nil {
							if pos, ok := timePos.(float64); ok {
								currentPos = int(pos + 0.5) // Round to nearest integer
							}
						}

						currentPauseState, ok := isPaused.(bool)
						if !ok {
							internal.Log(fmt.Sprintf("Error: pause state is not a bool (%T)", isPaused))
							currentPauseState = true
						}

						// Simple seek detection: position gap > 5 seconds
						hasSeekEvent := false
						if lastKnownPosition > 0 {
							positionDiff := currentPos - lastKnownPosition
							if positionDiff < -5 || positionDiff > 7 { // 5 sec backward or 7 sec forward (allowing normal playback + buffer)
								hasSeekEvent = true
							}
						}

						hasPlayPauseEvent := currentPauseState != lastKnownPauseState

						// Determine if we should update Discord presence
						shouldUpdate := false

						// Force update every 30 seconds for Discord keep-alive
						if lastStateCheck.IsZero() || time.Since(lastStateCheck) >= 30*time.Second {
							shouldUpdate = true
						}

						// Update on pause state change
						if hasPlayPauseEvent {
							shouldUpdate = true
						}

						// Update on seek events
						if hasSeekEvent {
							shouldUpdate = true
						}

						if shouldUpdate {
							// Only update Discord if we have real duration OR if presence was already initialized
							totalDuration := anime.Ep.Duration
							if totalDuration == 0 {
								// Skip Discord updates until we have real duration from MPV
								if !discordPresenceInitialized {
									lastKnownPauseState = currentPauseState
									lastKnownPosition = currentPos
									lastStateCheck = time.Now()
									time.Sleep(2 * time.Second)
									continue
								}
								totalDuration = currentPos + 1 // Small duration to avoid divide by zero
							} else {
								discordPresenceInitialized = true // Mark as initialized once we have real duration
							}

							// Force update on seek events to bypass Discord's internal filtering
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

						// Always update position for next comparison
						lastKnownPosition = currentPos

						time.Sleep(2 * time.Second) // Check every 2 seconds
					}
				}
			}
		}()

		// Get skip times Parallel
		go func() {
			if skipErr := internal.GetAndParseAniSkipData(anime.MalId, anime.Ep.Number, 1, &anime); skipErr != nil {
				internal.Log("Error getting and parsing AniSkip data: " + skipErr.Error())
			}
			internal.Log(anime.Ep.SkipTimes)
		}()

		// Get video duration
		go func() {
			for {
				if anime.Ep.Started {
					if anime.Ep.Duration == 0 {
						// Get video duration
						durationPos, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "duration"})
						if err != nil {
							internal.Log("Error getting video duration: " + err.Error())
						} else if durationPos != nil {
							if duration, ok := durationPos.(float64); ok {
								anime.Ep.Duration = int(duration + 0.5) // Round to nearest integer
								internal.Log(fmt.Sprintf("Video duration: %d seconds", anime.Ep.Duration))

								// Initialize Discord presence with correct duration (first time with real duration)
								if userKaidyConfig.DiscordPresence {
									isPaused, _ := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "pause"})
									currentPos := 0
									if timePos, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "time-pos"}); err == nil && timePos != nil {
										if pos, ok := timePos.(float64); ok {
											currentPos = int(pos + 0.5)
										}
									}
									pauseState := false
									if isPaused != nil {
										if value, ok := isPaused.(bool); ok {
											pauseState = value
										} else {
											internal.Log(fmt.Sprintf("Error: pause state is not a bool (%T)", isPaused))
										}
									}
									internal.Log("Initializing Discord presence with real video duration")
									if presenceErr := internal.DiscordPresence(anime, pauseState, currentPos, anime.Ep.Duration, userKaidyConfig.DiscordClientId); presenceErr != nil {
										internal.Log("Discord presence error: " + presenceErr.Error())
									}
								}
							} else {
								internal.Log("Error: duration is not a float64")
							}
						}
						break
					}
				}
				time.Sleep(1 * time.Second)
			}
		}()

		// Thread for continuous next episode prompt in CLI mode (throughout episode duration)
		go func() {
			if userKaidyConfig.NextEpisodePrompt && !userKaidyConfig.RofiSelection {
				internal.NextEpisodePromptContinuous(&userKaidyConfig, databaseFile, user.Token)
				// If the function returns, it means user made a decision
				// Exit the skip loop - only close if not already closed
				select {
				case isClosed := <-skipLoopClosed:
					if !isClosed {
						close(skipLoopDone)
						skipLoopClosed <- true // Mark as closed
					}
				default:
					// Channel is busy, another goroutine is handling closure
				}
			}
		}()

		wg.Add(1)
		// Thread to update playback time in database
		go func() {
			defer wg.Done()
			for {
				select {
				case <-skipLoopDone:
					return
				default:
					time.Sleep(1 * time.Second)

					// Get current playback time
					// internal.Log("Getting playback time "+anime.Ep.Player.SocketPath)
					timePos, err := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "time-pos"})
					if err != nil {
						internal.Log("Error getting playback time: " + err.Error())

						// The playlist controller owns advancement while active:
						// its own watcher already handles episode ends, so the
						// monitor must not advance, prompt, or exit underneath
						// it. The only monitor duty left is noticing a dead
						// player (the gated prompt can no longer quit for us).
						if internal.MPVPlaylistActive() {
							if !internal.IsMPVRunning(anime.Ep.Player.SocketPath) {
								time.Sleep(2 * time.Second)
								if !internal.IsMPVRunning(anime.Ep.Player.SocketPath) {
									internal.Log("MPV exited while playlist controller active; exiting")
									internal.ExitKaidy(nil)
									return
								}
							}
							continue
						}

						// For CLI mode with next episode prompt, let the continuous prompt handle everything
						if userKaidyConfig.NextEpisodePrompt && !userKaidyConfig.RofiSelection {
							continue
						}

						if anime.Ep.Started {
							percentageWatched := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
							action := internal.ClassifyPlaybackLoss(
								anime.Ep.Player.SocketPath,
								anime.Ep.Started,
								percentageWatched,
								userKaidyConfig.PercentageToMarkComplete,
							)
							internal.Log(fmt.Sprintf("playback loss: pct=%.1f action=%d mpvRunning=%v switching=%v",
								percentageWatched, action,
								internal.IsMPVRunning(anime.Ep.Player.SocketPath),
								internal.MPVPlaylistIsSwitching()))

							switch action {
							case internal.PlaybackLossWait:
								// Playlist jump / demuxer reload / pause — MPV still open.
								continue
							case internal.PlaybackLossExit:
								internal.Log("Episode is not completed, exiting")
								internal.ExitKaidy(nil)
								return
							case internal.PlaybackLossComplete:
								// fall through to completion handling below
							}

							// Episode completed (threshold met, with or without MPV still idle).
							internal.Log(fmt.Sprint(percentageWatched))
							internal.Log(fmt.Sprint(anime.Ep.Player.Speed))
							internal.Log(fmt.Sprint(anime.Ep.Player.PlaybackTime))
							internal.Log(fmt.Sprint(anime.Ep.Duration))
							internal.Log(fmt.Sprint(userKaidyConfig.PercentageToMarkComplete))
							// Controller already advanced (or is advancing) past
							// this end: completing here would double-advance.
							if internal.MPVPlaylistActive() {
								continue
							}
							anime.Ep.IsCompleted = true
							if !userKaidyConfig.NextEpisodePrompt {
								internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
							} else {
								// For Rofi mode, show prompt immediately after completion
								if userKaidyConfig.RofiSelection {
									shouldContinue := internal.NextEpisodePromptRofi(&userKaidyConfig)
									if shouldContinue {
										internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
									} else {
										// Episode was already marked as completed above
										// Handle completion if this was the last episode
										if anime.Ep.Number == anime.TotalEpisodes {
											internal.HandleLastEpisodeCompletion(&userKaidyConfig, &anime, user.Token)
										}
										// Update local database with completed episode
										err := internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, internal.ConvertSecondsToMinutes(anime.Ep.Duration), internal.GetAnimeName(anime), internal.GetProvider().Name())
										if err != nil {
											internal.Log("Error updating local database on quit: " + err.Error())
										}

										// Update Anilist progress if not rewatching
										if !anime.Rewatching {
											if progressErr := internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, anime.Ep.Number, 20*time.Second); progressErr != nil {
												internal.Log("Error updating Anilist progress on quit: " + progressErr.Error())
											} else {
												internal.KaidyOut(fmt.Sprintf("Episode completed! Progress updated: %d", anime.Ep.Number))
											}
										}

										internal.ExitKaidy(nil)
									}
								} else {
									// For CLI mode, let the continuous prompt handle it
									internal.Log("Episode completed, exiting monitoring to let CLI prompt handle next episode")
								}
								// Exit the skip loop - only close if not already closed
								select {
								case isClosed := <-skipLoopClosed:
									if !isClosed {
										close(skipLoopDone)
										skipLoopClosed <- true // Mark as closed
									}
								default:
									// Channel is busy, another goroutine is handling closure
								}
								return
							}
							// Exit the skip loop - only close if not already closed
							select {
							case isClosed := <-skipLoopClosed:
								if !isClosed {
									close(skipLoopDone)
									skipLoopClosed <- true // Mark as closed
								}
							default:
								// Channel is busy, another goroutine is handling closure
							}
							return
						}
					}

					// Convert timePos to integer
					if timePos != nil {
						if !anime.Ep.Started {
							anime.Ep.Started = true
							// Set the playback speed
							if userKaidyConfig.SaveMpvSpeed {
								speedCmd := []interface{}{"set_property", "speed", anime.Ep.Player.Speed}
								if _, speedErr := internal.MPVSendCommand(anime.Ep.Player.SocketPath, speedCmd); speedErr != nil {
									internal.Log("Error setting playback speed: " + speedErr.Error())
								}
							}

							// Apply OP/ED Chapters
							if skipErr := internal.SendSkipTimesToMPV(&anime); skipErr != nil {
								internal.Log("Error sending skip times to MPV: " + skipErr.Error())
							}
						}

						// If resume is true, seek to the playback time
						if anime.Ep.Resume {
							internal.SeekMPV(anime.Ep.Player.SocketPath, anime.Ep.Player.PlaybackTime)
							anime.Ep.Resume = false
						}

						animePosition, ok := timePos.(float64)
						if !ok {
							internal.Log("Error: timePos is not a float64")
							continue
						}

						anime.Ep.Player.PlaybackTime = int(animePosition + 0.5) // Round to nearest integer
						// Update Local Database
						if updateErr := internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, internal.ConvertSecondsToMinutes(anime.Ep.Duration), internal.GetAnimeName(anime), internal.GetProvider().Name()); updateErr != nil {
							internal.Log("Error updating local database: " + updateErr.Error())
						}
					}

					// Check if anything is playing; if not and episode was started, classify the loss.
					hasPlayback, err := internal.HasActivePlayback(anime.Ep.Player.SocketPath)
					if err != nil {
						internal.Log("Error checking playback status: " + err.Error())
					} else if !hasPlayback && anime.Ep.Started {
						// Wait for a moment to allow playback to start / playlist switch to settle
						time.Sleep(2 * time.Second)

						hasPlayback, err = internal.HasActivePlayback(anime.Ep.Player.SocketPath)
						if err != nil {
							internal.Log("Error checking playback status: " + err.Error())
						} else if !hasPlayback {
							// Controller owns advancement while active; only
							// notice a dead player (see time-pos branch).
							if internal.MPVPlaylistActive() {
								if !internal.IsMPVRunning(anime.Ep.Player.SocketPath) {
									time.Sleep(2 * time.Second)
									if !internal.IsMPVRunning(anime.Ep.Player.SocketPath) {
										internal.Log("MPV exited while playlist controller active; exiting")
										internal.ExitKaidy(nil)
										return
									}
								}
								continue
							}

							// For CLI mode with next episode prompt, let the continuous prompt handle everything
							if userKaidyConfig.NextEpisodePrompt && !userKaidyConfig.RofiSelection {
								continue
							}

							percentageWatched := internal.PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)
							action := internal.ClassifyPlaybackLoss(
								anime.Ep.Player.SocketPath,
								anime.Ep.Started,
								percentageWatched,
								userKaidyConfig.PercentageToMarkComplete,
							)
							internal.Log(fmt.Sprintf("no active playback: pct=%.1f action=%d", percentageWatched, action))

							switch action {
							case internal.PlaybackLossWait:
								continue
							case internal.PlaybackLossExit:
								internal.Log("Episode is not completed, exiting")
								internal.ExitKaidy(nil)
								return
							case internal.PlaybackLossComplete:
								// fall through
							}

							// Controller already advanced (or is advancing)
							// past this end: completing here would
							// double-advance.
							if internal.MPVPlaylistActive() {
								continue
							}
							anime.Ep.IsCompleted = true
							if !userKaidyConfig.NextEpisodePrompt {
								internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
							} else {
								// For Rofi mode, show prompt immediately after completion
								if userKaidyConfig.RofiSelection {
									shouldContinue := internal.NextEpisodePromptRofi(&userKaidyConfig)
									if shouldContinue {
										internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
									} else {
										// Episode was already marked as completed above
										// Update local database with completed episode
										err := internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, internal.ConvertSecondsToMinutes(anime.Ep.Duration), internal.GetAnimeName(anime), internal.GetProvider().Name())
										if err != nil {
											internal.Log("Error updating local database on quit: " + err.Error())
										}

										// Update Anilist progress if not rewatching
										if !anime.Rewatching {
											if progressErr := internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, anime.Ep.Number, 20*time.Second); progressErr != nil {
												internal.Log("Error updating Anilist progress on quit: " + progressErr.Error())
											} else {
												internal.KaidyOut(fmt.Sprintf("Episode completed! Progress updated: %d", anime.Ep.Number))
											}
										}

										internal.ExitKaidy(nil)
									}
								} else {
									// For CLI mode, update progress immediately since episode is 85%+ complete
									// Update local database with completed episode
									err := internal.LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, internal.ConvertSecondsToMinutes(anime.Ep.Duration), internal.GetAnimeName(anime), internal.GetProvider().Name())
									if err != nil {
										internal.Log("Error updating local database on completion: " + err.Error())
									}

									// Update Anilist progress if not rewatching
									if !anime.Rewatching {
										if progressErr := internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, anime.Ep.Number, 20*time.Second); progressErr != nil {
											internal.Log("Error updating Anilist progress on completion: " + progressErr.Error())
										} else {
											internal.KaidyOut(fmt.Sprintf("Episode completed! Progress updated: %d", anime.Ep.Number))
										}
									}

									internal.Log("Episode completed, updated progress, exiting monitoring to let CLI prompt handle next episode")
								}
								// Exit the skip loop - only close if not already closed
								select {
								case isClosed := <-skipLoopClosed:
									if !isClosed {
										close(skipLoopDone)
										skipLoopClosed <- true // Mark as closed
									}
								default:
									// Channel is busy, another goroutine is handling closure
								}
								return
							}
							// Exit the skip loop - only close if not already closed
							select {
							case isClosed := <-skipLoopClosed:
								if !isClosed {
									close(skipLoopDone)
									skipLoopClosed <- true // Mark as closed
								}
							default:
								// Channel is busy, another goroutine is handling closure
							}
							return
						}
					}

				}
			}
		}()

		// Skip OP and ED and Save MPV Speed
	skipLoop:
		for {
			select {
			case <-skipLoopDone:
				// Exit signal received, break out of the skipLoop
				break skipLoop
			default:
				if userKaidyConfig.SkipOp {
					if anime.Ep.Player.PlaybackTime > anime.Ep.SkipTimes.Op.Start && anime.Ep.Player.PlaybackTime < anime.Ep.SkipTimes.Op.Start+2 && anime.Ep.SkipTimes.Op.Start != anime.Ep.SkipTimes.Op.End {
						internal.SeekMPV(anime.Ep.Player.SocketPath, anime.Ep.SkipTimes.Op.End)
					}
				}
				if userKaidyConfig.SkipEd {
					if anime.Ep.Player.PlaybackTime > anime.Ep.SkipTimes.Ed.Start && anime.Ep.Player.PlaybackTime < anime.Ep.SkipTimes.Ed.Start+2 && anime.Ep.SkipTimes.Ed.Start != anime.Ep.SkipTimes.Ed.End {
						internal.SeekMPV(anime.Ep.Player.SocketPath, anime.Ep.SkipTimes.Ed.End)
					}
				}
				if _, positionErr := internal.MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"get_property", "time-pos"}); positionErr == nil && anime.Ep.Started {
					speed, speedErr := internal.GetMPVPlaybackSpeed(anime.Ep.Player.SocketPath)
					if speedErr != nil {
						internal.Log("Failed to get mpv speed " + speedErr.Error())
					} else {
						anime.Ep.Player.Speed = speed
					}
				}
			}

			time.Sleep(1 * time.Second) // Wait before checking again
		}

		// Wait for all goroutines to finish before starting the next iteration
		wg.Wait()

		// Reset the WaitGroup for the next loop
		wg = sync.WaitGroup{}

		// Exit the program if we're starting an episode beyond the total episodes
		if anime.Ep.Number > anime.TotalEpisodes && anime.TotalEpisodes > 0 {
			internal.KaidyOut("Reached end of series")
			internal.ExitKaidy(nil)
		}

		if anime.Ep.IsCompleted && !anime.Rewatching {
			// Update progress for both regular episodes and skipped fillers
			if anime.TotalEpisodes > 0 && anime.Ep.Number-1 != anime.TotalEpisodes {
				progressEpisode := anime.Ep.Number - 1
				internal.QueueAnimeProgress(user.Token, anime.AnilistId, progressEpisode, nil)
			} else {
				// Update progress for last episode

				// Exit MPV
				internal.ExitMPV(anime.Ep.Player.SocketPath)

				if progressErr := internal.UpdateAnimeProgressOrdered(user.Token, anime.AnilistId, anime.Ep.Number-1, 20*time.Second); progressErr != nil {
					internal.Log("Error updating Anilist progress: " + progressErr.Error())
				}
			}

			anime.Ep.IsCompleted = false
			// Only mark as complete and prompt for rating if we've reached the total episodes
			// AND the anime is not currently airing (total episodes > 0)
			if anime.Ep.Number-1 == anime.TotalEpisodes && userKaidyConfig.ScoreOnCompletion && anime.TotalEpisodes > 0 {

				// Get updated anime data to check if it's still airing
				updatedAnime, err := internal.GetAnimeDataByID(anime.AnilistId, user.Token)
				if err != nil {
					internal.Log("Error getting updated anime data: " + err.Error())
				} else if !updatedAnime.IsAiring {
					anime.Ep.Number = anime.Ep.Number - 1
					internal.KaidyOut("Completed anime.")
					if rateErr := internal.RateAnime(user.Token, anime.AnilistId); rateErr != nil {
						internal.Log("Error rating anime: " + rateErr.Error())
						internal.KaidyOut("Error rating anime: " + rateErr.Error())
					}
					internal.LocalDeleteAnime(databaseFile, anime.AnilistId, anime.ProviderId)
					internal.ExitKaidy(nil)
				}
			}
		}
		if anime.Rewatching && anime.Ep.IsCompleted && anime.Ep.Number-1 == anime.TotalEpisodes {
			anime.Ep.Number = anime.Ep.Number - 1
			internal.KaidyOut("Completed anime. (Rewatching so no scoring)")
			internal.LocalDeleteAnime(databaseFile, anime.AnilistId, anime.ProviderId)
			internal.ExitKaidy(nil)
		}

		// Handle next episode logic based on config
		if anime.Ep.IsCompleted {
			if userKaidyConfig.NextEpisodePrompt {
				if !userKaidyConfig.RofiSelection {
					// For CLI mode, the continuous prompt handles everything
					internal.KaidyOut("CLI mode: continuous prompt handling next episode logic")
				}
				// For both modes, if we reach here, it means the monitoring thread exited
				// and the episode should transition. Let the normal flow continue.
			} else {
				// When NextEpisodePrompt is off, continue automatically
				internal.StartNextEpisode(&anime, &userKaidyConfig, databaseFile, user.Token)
				continue
			}
		}

		// Wait for up to 5 seconds for prefetched links to become available
		for i := 0; i < 5; i++ {
			if anime.Ep.NextEpisode.Number == anime.Ep.Number && len(anime.Ep.NextEpisode.Links) > 0 {
				internal.Log("Using prefetched next episode link")
				anime.Ep.Links = anime.Ep.NextEpisode.Links
				break
			}
			time.Sleep(1 * time.Second)
		}

		// If we still don't have links, get them now
		if len(anime.Ep.Links) == 0 {
			links, _, err := internal.GetEpisodeURLForPlayback(userKaidyConfig, anime.ProviderId, anime.Ep.Number)
			if err != nil {
				internal.Log("Failed to get episode links: " + err.Error())
				internal.KaidyOut("Failed to get episode links. Try again later.")
				internal.ExitKaidy(fmt.Errorf("failed to get episode links: %v", err))
				return
			}
			anime.Ep.Links = links
		}

		// Verify that we have links before starting
		if len(anime.Ep.Links) == 0 {
			internal.KaidyOut("No episode links found. Try again later.")
			internal.ExitKaidy(fmt.Errorf("no episode links found"))
			return
		}

	}
}
