package internal

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/pkg/browser"
	"github.com/v4vytsc-bit/kaidy/rofi"
)

var alternateScreenActive bool

// screenMu guards alternateScreenActive: Ctrl+C restores the screen from
// the signal goroutine while the main goroutine may be doing the same.
var screenMu sync.Mutex

func EditConfig(configFilePath string) {
	// Get the user's preferred editor from the EDITOR environment variable
	editor := os.Getenv("EDITOR")
	if editor == "" {
		// If EDITOR is not set, use system-specific defaults
		if runtime.GOOS == "windows" {
			// Try Notepad++ first
			if _, err := exec.LookPath("notepad++"); err == nil {
				editor = "notepad++"
			} else {
				editor = "notepad.exe"
			}
		} else {
			if _, err := exec.LookPath("vim"); err == nil {
				editor = "vim"
			} else {
				editor = "nano"
			}
		}
	}

	// Construct the command to open the config file
	cmd := exec.Command(editor, configFilePath)

	// Set the command to run in the current terminal
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Run the editor command
	err := cmd.Run()
	if err != nil {
		KaidyOut(fmt.Sprintf("Error opening config file: %v", err))
		return
	}

	KaidyOut("Config file edited successfully.")
}

// ClearLogFile removes all contents from the specified log file
func ClearLogFile(logFile string) error {
	if err := os.MkdirAll(filepath.Dir(logFile), 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	// Open the file with truncate flag to clear its contents.
	file, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0666)
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}
	defer file.Close()

	return nil
}

// LogData logs the input data into a specified log file with the format [LOG] time lineNumber: logData
func Log(data interface{}) error {
	if IsPrivateSession() {
		return nil
	}
	logFile := GetGlobalLogFile()
	// Open or create the log file
	file, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	defer file.Close()

	// Attempt to marshal the data into JSON
	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	// Get the caller information
	_, filename, lineNumber, ok := runtime.Caller(1) // Caller 1 gives the caller of LogData
	if !ok {
		return fmt.Errorf("unable to get caller information")
	}

	// Log the current time and the JSON representation along with caller info
	currentTime := time.Now().Format("2006/01/02 15:04:05")
	logMessage := fmt.Sprintf("[LOG] %s %s:%d: %s\n", currentTime, filename, lineNumber, jsonData)
	_, err = fmt.Fprint(file, logMessage) // Write to the file
	if err != nil {
		return err
	}

	return nil
}

// ClearScreen clears the terminal screen and saves the state
func ClearScreen() {
	userKaidyConfig := GetGlobalConfig()
	if userKaidyConfig == nil {
		return
	}

	if userKaidyConfig.AlternateScreen == false {
		return
	}

	fmt.Print("\033[?1049h") // Switch to alternate screen buffer
	fmt.Print("\033[2J")     // Clear the entire screen
	fmt.Print("\033[H")      // Move cursor to the top left
	screenMu.Lock()
	alternateScreenActive = true
	screenMu.Unlock()
}

// RestoreScreen restores the original terminal state
func RestoreScreen() {
	screenMu.Lock()
	defer screenMu.Unlock()
	if !alternateScreenActive {
		return
	}

	fmt.Print("\033[?1049l") // Switch back to the main screen buffer
	alternateScreenActive = false
}

func ExitKaidy(err error) {
	RestoreScreen()

	anime := GetGlobalAnime()
	socketPath := ""
	if (anime != nil) && (anime.Ep.Player.SocketPath != "") {
		socketPath = anime.Ep.Player.SocketPath
		if _, quitErr := MPVSendCommand(anime.Ep.Player.SocketPath, []interface{}{"quit"}); quitErr != nil {
			Log("Error closing MPV: " + quitErr.Error())
		}
	}

	KaidyOut("Have a great day!")
	// If the error is not about the connection refused, print the error
	if err != nil && (socketPath == "" || !strings.Contains(err.Error(), "dial unix "+socketPath+": connect: connection refused")) {
		KaidyOut(fmt.Sprintf("Error: %v", err))
		if runtime.GOOS == "windows" {
			fmt.Println("Press Enter to exit")
			var wait string
			fmt.Scanln(&wait)
			exitWithRestore(1)
		} else {
			exitWithRestore(1)
		}
	}
	exitWithRestore(0)
}

var (
	kaidyOutMu         sync.RWMutex
	kaidyOutHook       func(string)
	playbackStatusMu   sync.RWMutex
	playbackStatusHook func(string)
)

// SetPlaybackStatusHook registers an optional UI callback for playback preparation stages
// (e.g. "RESOLVING STREAM...", "STARTING PLAYER..."). Pass nil to clear.
func SetPlaybackStatusHook(fn func(string)) {
	playbackStatusMu.Lock()
	playbackStatusHook = fn
	playbackStatusMu.Unlock()
}

// NotifyPlaybackStatus emits a preparation stage update to the active playback UI, if any.
func NotifyPlaybackStatus(stage string) {
	stage = strings.TrimSpace(stage)
	if stage == "" {
		return
	}
	playbackStatusMu.RLock()
	hook := playbackStatusHook
	playbackStatusMu.RUnlock()
	if hook != nil {
		hook(stage)
	}
}

// SetKaidyOutHook registers an optional UI sink (e.g. the Now Playing TUI)
// so background playback messages never write raw text onto stdout. Pass nil to restore.
func SetKaidyOutHook(fn func(string)) {
	kaidyOutMu.Lock()
	kaidyOutHook = fn
	kaidyOutMu.Unlock()
}

func KaidyOut(data interface{}) {
	kaidyOutMu.RLock()
	hook := kaidyOutHook
	kaidyOutMu.RUnlock()
	if hook != nil {
		msg := strings.TrimSpace(fmt.Sprintf("%v", data))
		if msg != "" {
			Log(msg)
			hook(msg)
		}
		return
	}
	userKaidyConfig := GetGlobalConfig()
	if userKaidyConfig == nil {
		userKaidyConfig = &KaidyConfig{}
	}
	if !userKaidyConfig.RofiSelection {
		msg := fmt.Sprintf("%v", data)
		recordPromptBanner(msg)
		fmt.Println(msg)
	} else {
		switch runtime.GOOS {
		case "windows":
			err := beeep.Notify(
				"Kaidy",
				fmt.Sprintf("%v", data),
				"",
			)

			if err != nil {
				Log(fmt.Sprintf("Failed to send notification: %v", err))
			}
		case "linux":
			// Check if the input starts with "-i" for image notification
			dataStr := fmt.Sprintf("%v", data)
			if strings.HasPrefix(dataStr, "-i") && userKaidyConfig.ImagePreview && userKaidyConfig.RofiSelection {
				// Split the string to get image path and message
				parts := strings.SplitN(dataStr, " ", 3)
				if len(parts) == 3 {
					// Remove quotes from the message
					message := strings.Trim(parts[2], "\"")
					cmd := exec.Command("notify-send",
						"-a", "Kaidy",
						"-h", "string:x-canonical-private-synchronous:kaidy-notification",
						"Kaidy",
						"-i", parts[1],
						message)
					err := cmd.Run()
					if err != nil {
						Log(fmt.Sprintf("%v", cmd))
						Log(fmt.Sprintf("Failed to send notification: %v", err))
					}
				}
			} else {
				cmd := exec.Command("notify-send",
					"-a", "Kaidy",
					"-h", "string:x-canonical-private-synchronous:kaidy-notification",
					"Kaidy",
					dataStr)
				err := cmd.Run()
				if err != nil {
					Log(fmt.Sprintf("%v", cmd))
					Log(fmt.Sprintf("Failed to send notification: %v", err))
				}
			}
		}
	}
}

func UpdateAnimeEntry(userKaidyConfig *KaidyConfig, user *User) {
	if !UsesRemoteTracking(userKaidyConfig) {
		KaidyOut("Remote tracking is disabled in your config.")
		return
	}

	// Create update options
	updateOptions := []SelectionOption{
		{Key: "CATEGORY", Label: "Change Anime Category"},
		{Key: "PROGRESS", Label: "Change Progress"},
		{Key: "SCORE", Label: "Add/Change Score"},
	}

	// Navigation loop for update option selection
updateOptionLoop:
	for {
		// Select update option
		updateSelection, err := DynamicSelect(updateOptions)
		if err != nil {
			Log(fmt.Sprintf("Failed to select update option: %v", err))
			ExitKaidy(fmt.Errorf("Failed to select update option"))
		}

		if updateSelection.Key == "-1" {
			ExitKaidy(nil)
		}

		// Back from update selection returns to home menu
		if updateSelection.Key == "-2" {
			return // Return to caller (home menu)
		}

		// Get user's anime list
		var animeListOptions []SelectionOption
		var animeListMapPreview map[string]RofiSelectPreview

		if user.ListSync != nil {
			user.AnimeList = user.ListSync.Current()
		}

		if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
			animeListMapPreview = buildCategoryPreviewOptions(user.AnimeList, "ALL")
		} else {
			animeListOptions = buildCategorySelectionOptions(user.AnimeList, "ALL")
		}

		// Anime selection loop
	animeSelectLoop:
		for {
			// Select anime to update
			var selectedAnime SelectionOption
			if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
				selectedAnime, err = DynamicSelectPreviewWithRefresh(animeListMapPreview, false, &PreviewSelectionRefreshConfig{
					Updates: user.ListSync.Updates(),
					BuildOptions: func(list AnimeList) map[string]RofiSelectPreview {
						return buildCategoryPreviewOptions(list, "ALL")
					},
				})
			} else {
				selectedAnime, err = DynamicSelectWithRefresh(animeListOptions, &SelectionRefreshConfig{
					Updates: user.ListSync.Updates(),
					BuildOptions: func(list AnimeList) []SelectionOption {
						return buildCategorySelectionOptions(list, "ALL")
					},
				})
			}
			if err != nil {
				Log(fmt.Sprintf("Failed to select anime: %v", err))
				ExitKaidy(fmt.Errorf("Failed to select anime"))
			}

			if selectedAnime.Key == "-1" {
				ExitKaidy(nil)
			}

			// Back from anime selection goes to update option selection
			if selectedAnime.Key == "-2" {
				ClearScreen()
				continue updateOptionLoop
			}

			animeID, err := strconv.Atoi(selectedAnime.Key)
			if err != nil {
				Log(fmt.Sprintf("Failed to convert anime ID: %v", err))
				ExitKaidy(fmt.Errorf("Failed to convert anime ID"))
			}

			if user.ListSync != nil {
				user.AnimeList = user.ListSync.Current()
			}

			// After getting animeID, get the current anime entry
			selectedAnilistAnime, err := FindAnimeByAnilistID(user.AnimeList, selectedAnime.Key)
			if err != nil {
				Log(fmt.Sprintf("Can not find the anime in tracked anime list: %v", err))
				ExitKaidy(fmt.Errorf("Can not find the anime in tracked anime list"))
			}
			ClearScreen()

			// Final selection loop (for category/progress/score)
			for {
				switch updateSelection.Key {
				case "CATEGORY":
					categories := []SelectionOption{
						{Key: "CURRENT", Label: "Currently Watching"},
						{Key: "COMPLETED", Label: "Completed"},
						{Key: "PAUSED", Label: "On Hold"},
						{Key: "DROPPED", Label: "Dropped"},
						{Key: "PLANNING", Label: "Plan to Watch"},
						{Key: "REPEATING", Label: "Rewatching"}, // Anilist uses REPEATING for rewatching
					}

					currentStatus := "None"
					if selectedAnilistAnime.Status != "" {
						// Find the label for the current status
						for _, cat := range categories {
							if cat.Key == selectedAnilistAnime.Status {
								currentStatus = cat.Label
								break
							}
						}
					}
					KaidyOut(fmt.Sprintf("Current category: %s", currentStatus))

					categorySelection, err := DynamicSelect(categories)
					if err != nil {
						Log(fmt.Sprintf("Failed to select category: %v", err))
						ExitKaidy(fmt.Errorf("Failed to select category"))
					}

					if categorySelection.Key == "-1" {
						ExitKaidy(nil)
					}

					// Back from category selection goes to anime selection
					if categorySelection.Key == "-2" {
						ClearScreen()
						continue animeSelectLoop
					}

					err = UpdateAnimeStatus(user.Token, animeID, categorySelection.Key)
					if err != nil {
						Log(fmt.Sprintf("Failed to update anime status: %v", err))
						ExitKaidy(fmt.Errorf("Failed to update anime status"))
					}

				case "PROGRESS":
					currentProgress := "None"
					if selectedAnilistAnime.Progress > 0 {
						currentProgress = strconv.Itoa(selectedAnilistAnime.Progress)
					}

					progress, err := promptText(userKaidyConfig, fmt.Sprintf("Current progress: %s\nEnter new progress (episode number):", currentProgress), false)
					if err != nil {
						if IsInputCancelled(err) {
							ClearScreen()
							continue animeSelectLoop
						}
						Log(fmt.Sprintf("Failed to get progress input: %v", err))
						ExitKaidy(fmt.Errorf("Failed to get progress input"))
					}

					progressNum, err := parseNonNegativeIntInput(progress, "progress")
					if err != nil {
						Log(fmt.Sprintf("Failed to convert progress to number: %v", err))
						ExitKaidy(fmt.Errorf("Failed to convert progress to number"))
					}

					err = UpdateAnimeProgress(user.Token, animeID, progressNum)
					if err != nil {
						Log(fmt.Sprintf("Failed to update anime progress: %v", err))
						ExitKaidy(fmt.Errorf("Failed to update anime progress"))
					}

				case "SCORE":
					currentScore := "None"
					if selectedAnilistAnime.Score > 0 {
						currentScore = strconv.Itoa(int(selectedAnilistAnime.Score))
					}
					KaidyOut(fmt.Sprintf("Current score: %s", currentScore))

					err = RateAnime(user.Token, animeID)
					if err != nil {
						Log(fmt.Sprintf("Failed to update anime score: %v", err))
						ExitKaidy(fmt.Errorf("Failed to update anime score"))
					}
				}

				if err := RefreshUserAnimeList(userKaidyConfig, user); err != nil {
					Log(fmt.Sprintf("Failed to refresh anime list: %v", err))
					ExitKaidy(fmt.Errorf("Failed to refresh anime list"))
				}

				KaidyOut("Anime updated successfully!")
				return
			}
		}
	}
}

func UpdateKaidy(repo, fileName string) error {
	_, err := UpdateKaidyWithResult(repo, fileName, KaidyVersion())
	return err
}

func AddNewAnime(userKaidyConfig *KaidyConfig, anime *Anime, user *User, databaseAnimes *[]Anime) SelectionOption {
	var query string
	// Remove the redeclared variable declaration since animeOptions is already declared above
	var animeMapPreview map[string]RofiSelectPreview
	var animeOptions []SelectionOption
	var err error
	var anilistSelectedOption SelectionOption

	query, err = promptText(userKaidyConfig, "Enter the anime name", false)
	if err != nil {
		if IsInputCancelled(err) {
			return SelectionOption{Key: "-2", Label: "Back"}
		}
		Log("Error getting user input: " + err.Error())
		ExitKaidy(fmt.Errorf("Error getting user input: " + err.Error()))
	}
	if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
		animeMapPreview, err = SearchAnimeAnilistPreview(query, user.Token)
	} else {
		animeOptions, err = SearchAnimeAnilist(query, user.Token)
		if err != nil {
			Log(fmt.Sprintf("Failed to search anime: %v", err))
			ExitKaidy(fmt.Errorf("Failed to search anime"))
		}
	}
	if err != nil {
		Log(fmt.Sprintf("Failed to search anime: %v", err))
		ExitKaidy(fmt.Errorf("Failed to search anime"))
	}
	if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
		anilistSelectedOption, err = DynamicSelectPreview(animeMapPreview, false)
	} else {
		anilistSelectedOption, err = DynamicSelect(animeOptions)
	}
	if err != nil {
		Log(fmt.Sprintf("No anime available: %v", err))
		ExitKaidy(fmt.Errorf("No anime available"))
	}

	if anilistSelectedOption.Key == "-1" {
		ExitKaidy(nil)
	}

	// Handle back button - return to caller
	if anilistSelectedOption.Key == "-2" {
		return SelectionOption{Key: "-2", Label: "Back"}
	}

	animeID, err := strconv.Atoi(anilistSelectedOption.Key)
	if err != nil {
		Log(fmt.Sprintf("Failed to convert anime ID to integer: %v", err))
		ExitKaidy(fmt.Errorf("Failed to convert anime ID to integer"))
	}

	if !UsesRemoteTracking(userKaidyConfig) {
		return anilistSelectedOption
	}

	// Add category selection before adding to list
	categories := []SelectionOption{
		{Key: "CURRENT", Label: "Currently Watching"},
		{Key: "COMPLETED", Label: "Completed"},
		{Key: "PAUSED", Label: "On Hold"},
		{Key: "DROPPED", Label: "Dropped"},
		{Key: "PLANNING", Label: "Plan to Watch"},
		{Key: "REPEATING", Label: "Rewatching"}, // Anilist uses REPEATING for rewatching
	}

	ClearScreen()
	KaidyOut("Select which list to add the anime to:")

	categorySelection, err := DynamicSelect(categories)
	if err != nil {
		Log(fmt.Sprintf("Failed to select category: %v", err))
		ExitKaidy(fmt.Errorf("Failed to select category"))
	}

	if categorySelection.Key == "-1" {
		ExitKaidy(nil)
	}

	// Handle back button - return to caller
	if categorySelection.Key == "-2" {
		return SelectionOption{Key: "-2", Label: "Back"}
	}

	err = UpdateAnimeStatus(user.Token, animeID, categorySelection.Key)
	if err != nil {
		Log(fmt.Sprintf("Failed to add anime to list: %v", err))
		ExitKaidy(fmt.Errorf("Failed to add anime to list"))
	}

	if err := RefreshUserAnimeList(userKaidyConfig, user); err != nil {
		Log(fmt.Sprintf("Failed to refresh anime list: %v", err))
		ExitKaidy(fmt.Errorf("Failed to refresh anime list"))
	}

	return anilistSelectedOption
}

func SetupKaidy(userKaidyConfig *KaidyConfig, anime *Anime, user *User, databaseAnimes *[]Anime) {
	var err error
	var startingRewatch bool

	// Filter anime list based on selected category
	var animeListOptions []SelectionOption
	var animeListMapPreview map[string]RofiSelectPreview

	// Initialize anime list. On a cache hit this is instant (reads from disk) and
	// the user ID is seeded from the cached payload, avoiding a blocking network
	// round-trip to AniList. The real user ID + latest list are refreshed in the
	// background goroutine inside InitializeUserAnimeList.
	if err := InitializeUserAnimeList(userKaidyConfig, user); err != nil {
		Log(fmt.Sprintf("Failed to initialize anime list: %v", err))
		ExitKaidy(fmt.Errorf("Failed to get user data\nYou can reset the token by running `kaidy -change-token`"))
	}

	// Variables for selection results (used in both branches and after)
	var anilistSelectedOption SelectionOption
	var selectedAllanimeAnime SelectionOption
	var userQuery string
	_ = selectedAllanimeAnime // Used later in the function

	// Navigation loop for the entire setup process
	for {
		startingRewatch = false

		// If continueLast flag is set, directly get the last watched anime
		if anime.Ep.ContinueLast {
			// Get the last anime ID from the kaidy_id file
			idFilePath := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "kaidy_id")
			idBytes, err := os.ReadFile(idFilePath)
			if err != nil {
				Log("Error reading kaidy_id file: " + err.Error())
				ExitKaidy(fmt.Errorf("No last watched anime found"))
			}

			anilistID, err := strconv.Atoi(string(idBytes))
			if err != nil {
				Log("Error converting anilist ID: " + err.Error())
				ExitKaidy(fmt.Errorf("Invalid anime ID in kaidy_id file"))
			}

			// Find the anime in database
			animePointer := LocalFindAnime(*databaseAnimes, anilistID, "")
			if animePointer == nil {
				ExitKaidy(fmt.Errorf("Last watched anime not found in database"))
			}

			// Set the anime details
			anime.AnilistId = animePointer.AnilistId
			anilistSelectedOption.Key = strconv.Itoa(animePointer.AnilistId)
			// anime.ProviderId = animePointer.ProviderId
			// anime.Title = animePointer.Title
			// anime.Ep.Number = animePointer.Ep.Number
			// anime.Ep.Player.PlaybackTime = animePointer.Ep.Player.PlaybackTime
			// anime.Ep.Resume = true

		} else {
			// Navigation loop for category and anime selection
		categorySelectionLoop:
			for {
				// Skip category selection if Current flag is set
				var categorySelection SelectionOption
				if userKaidyConfig.CurrentCategory {
					categorySelection = SelectionOption{
						Key:   "CURRENT",
						Label: "Currently Watching",
					}
				} else {
					// Create category selection map
					// Get ordered categories
					orderedCategories := getOrderedCategories(userKaidyConfig)

					// Use DynamicSelect with ordered categories directly
					categorySelection, err = DynamicSelect(orderedCategories)

					if err != nil {
						Log(fmt.Sprintf("Failed to select category: %v", err))
						ExitKaidy(fmt.Errorf("Failed to select category"))
					}

					categorySelection = NormalizeSelectionKey(categorySelection)
					if SelectionMeansQuit(categorySelection) {
						ExitKaidy(nil)
					}

					if SelectionMeansBack(categorySelection) {
						continue
					}
					if categorySelection.Key == "" {
						// Empty/cancelled selection — re-show category menu.
						continue
					}

					// Handle options
					if categorySelection.Key == "PROVIDER" {
						ClearScreen()
						ChangeProvider(userKaidyConfig)
						ClearScreen()
						continue categorySelectionLoop
					} else if categorySelection.Key == "TRACKER" {
						ClearScreen()
						ChangeTracker(userKaidyConfig, user)
						ClearScreen()
						continue categorySelectionLoop
					} else if categorySelection.Key == "UPDATE" {
						ClearScreen()
						UpdateAnimeEntry(userKaidyConfig, user)
						// If UpdateAnimeEntry returns, user pressed back - continue to category selection
						ClearScreen()
						continue categorySelectionLoop
					} else if categorySelection.Key == "UNTRACKED" {
						ClearScreen()
						WatchUntracked(userKaidyConfig)
						// If WatchUntracked returns, user pressed back OR watched is done- continue to category selection
						ClearScreen()
						continue categorySelectionLoop
					} else if categorySelection.Key == "REMAP_PROVIDER" {
						ClearScreen()
						RemapProviderAnime(userKaidyConfig, user, databaseAnimes)
						ClearScreen()
						continue categorySelectionLoop
					} else if categorySelection.Key == "CONTINUE_LAST" {
						anime.Ep.ContinueLast = true
					}

					ClearScreen()
				}

				if user.ListSync != nil {
					user.AnimeList = user.ListSync.Current()
				}

				if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
					animeListMapPreview = buildCategoryPreviewOptions(user.AnimeList, categorySelection.Key)
				} else {
					animeListOptions = buildCategorySelectionOptions(user.AnimeList, categorySelection.Key)
				}

				// Anime selection loop (for back navigation)
			animeSelectionLoop:
				for {
					if anime.Ep.ContinueLast {
						// Get the last watched anime ID from the kaidy_id file
						kaidyIDPath := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "kaidy_id")
						kaidyIDBytes, err := os.ReadFile(kaidyIDPath)
						if err != nil {
							Log(fmt.Sprintf("Error reading kaidy_id file: %v", err))
							if categorySelection.Key == "CONTINUE_LAST" {
								KaidyOut("No last watched session found yet.")
								anime.Ep.ContinueLast = false
								ClearScreen()
								continue categorySelectionLoop
							}
							ExitKaidy(fmt.Errorf("Error reading kaidy_id file"))
						}

						lastWatchedID, err := strconv.Atoi(strings.TrimSpace(string(kaidyIDBytes)))
						if err != nil {
							Log(fmt.Sprintf("Error converting kaidy_id to integer: %v", err))
							if categorySelection.Key == "CONTINUE_LAST" {
								KaidyOut("Last watched session record is invalid.")
								anime.Ep.ContinueLast = false
								ClearScreen()
								continue categorySelectionLoop
							}
							ExitKaidy(fmt.Errorf("Error converting kaidy_id to integer"))
						}

						anime.AnilistId = lastWatchedID
						anilistSelectedOption.Key = strconv.Itoa(lastWatchedID)
						break categorySelectionLoop
					}

					// Select anime to watch (Anilist)
					var err error
					if userKaidyConfig.RofiSelection && userKaidyConfig.ImagePreview {
						anilistSelectedOption, err = DynamicSelectPreviewWithRefresh(animeListMapPreview, true, &PreviewSelectionRefreshConfig{
							Updates: user.ListSync.Updates(),
							BuildOptions: func(list AnimeList) map[string]RofiSelectPreview {
								return buildCategoryPreviewOptions(list, categorySelection.Key)
							},
						})
					} else {
						// Add "Add new anime" option to the slice
						tempOptions := make([]SelectionOption, len(animeListOptions))
						copy(tempOptions, animeListOptions)

						tempOptions = append(tempOptions, SelectionOption{
							Key:   "add_new",
							Label: "Add new anime",
						})

						anilistSelectedOption, err = DynamicSelectWithRefresh(tempOptions, &SelectionRefreshConfig{
							Updates: user.ListSync.Updates(),
							BuildOptions: func(list AnimeList) []SelectionOption {
								updatedOptions := buildCategorySelectionOptions(list, categorySelection.Key)

								updatedOptions = append(updatedOptions, SelectionOption{
									Key:   "add_new",
									Label: "Add new anime",
								})
								return updatedOptions
							},
						})
					}
					if err != nil {
						Log(fmt.Sprintf("Error selecting anime: %v", err))
						ExitKaidy(fmt.Errorf("Error selecting anime"))
					}

					Log(anilistSelectedOption)

					anilistSelectedOption = NormalizeSelectionKey(anilistSelectedOption)
					if SelectionMeansQuit(anilistSelectedOption) {
						ExitKaidy(nil)
					}

					// Handle back navigation - go back to category selection
					if SelectionMeansBack(anilistSelectedOption) {
						if userKaidyConfig.CurrentCategory {
							// If CurrentCategory is forced, back means quit
							ExitKaidy(nil)
						}
						ClearScreen()
						continue categorySelectionLoop
					}
					if anilistSelectedOption.Key == "" {
						continue animeSelectionLoop
					}

					if anilistSelectedOption.Label == "add_new" || anilistSelectedOption.Key == "add_new" {
						addResult := AddNewAnime(userKaidyConfig, anime, user, databaseAnimes)
						if addResult.Key == "-2" {
							// Back from add new anime goes to anime selection
							ClearScreen()
							continue animeSelectionLoop
						}
						anilistSelectedOption = addResult
					}

					anime.AnilistId, err = strconv.Atoi(anilistSelectedOption.Key)
					if err != nil {
						Log(fmt.Sprintf("Error converting Anilist ID: %v", err))
						ExitKaidy(fmt.Errorf("Error converting Anilist ID"))
					}

					// Successfully selected anime, break out of both loops
					break categorySelectionLoop
				}
			}
		}
		// Wait for the background refresh goroutine to finish before reading
		// progress+1. RefreshDone() is a channel that is closed (broadcast) the
		// instant the goroutine completes — no polling, no race with the UI
		// Updates consumer that already drained the updates channel.
		if user.ListSync != nil {
			select {
			case <-user.ListSync.RefreshDone():
				Log("Background refresh done, using latest anime list for playback")
			case <-time.After(aniListRefreshWait):
				Log("Timed out waiting for background anime list refresh; using cached list")
			}
			user.AnimeList = user.ListSync.Current()
		}

		animePointer := LocalFindAnime(*databaseAnimes, anime.AnilistId, "")

		// Get anime entry
		selectedAnilistAnime, err := FindAnimeByAnilistID(user.AnimeList, anilistSelectedOption.Key)
		if err != nil {
			if UsesRemoteTracking(userKaidyConfig) {
				Log(fmt.Sprintf("Can not find the anime in tracked anime list: %v", err))
				ExitKaidy(fmt.Errorf("Can not find the anime in tracked anime list"))
			}

			fallbackAnime, fallbackErr := GetAnimeDataByID(anime.AnilistId, "")
			if fallbackErr != nil {
				Log(fmt.Sprintf("Failed to fetch fallback anime data: %v", fallbackErr))
				ExitKaidy(fmt.Errorf("Failed to get anime data"))
			}

			selectedAnilistAnime = &Entry{
				Media: Media{
					ID:       fallbackAnime.AnilistId,
					MalID:    fallbackAnime.MalId,
					Episodes: fallbackAnime.TotalEpisodes,
					Title:    fallbackAnime.Title,
					Status:   "FINISHED",
					IsAdult:  fallbackAnime.IsAdult,
					Genres:   append([]string(nil), fallbackAnime.Genres...),
				},
				Progress:   0,
				Status:     "CURRENT",
				CoverImage: fallbackAnime.CoverImage,
			}
		}

		if selectedAnilistAnime.Media.Status == "NOT_YET_RELEASED" {
			handleUnreleasedAnime(userKaidyConfig, user, anime, *selectedAnilistAnime)
			ClearScreen()
			continue
		}

		// Set anime entry
		anime.Title = selectedAnilistAnime.Media.Title
		anime.TotalEpisodes = selectedAnilistAnime.Media.Episodes
		anime.CoverImage = selectedAnilistAnime.CoverImage
		anime.IsAdult = selectedAnilistAnime.Media.IsAdult
		anime.Genres = append([]string(nil), selectedAnilistAnime.Media.Genres...)
		if selectedAnilistAnime.Media.MalID != 0 {
			anime.MalId = selectedAnilistAnime.Media.MalID
		}
		if anime.MalId == 0 {
			anime.MalId, _ = GetAnimeMalID(anime.AnilistId)
		}
		anime.IsAiring = selectedAnilistAnime.Media.Status == "RELEASING" || selectedAnilistAnime.Media.Status == "NOT_YET_RELEASED"
		anime.Rewatching = selectedAnilistAnime.Status == "REPEATING"
		anime.Repeat = selectedAnilistAnime.Repeat
		anime.StartedAt = selectedAnilistAnime.StartedAt
		anime.CompletedAt = selectedAnilistAnime.CompletedAt
		anime.Ep.Number = nextEpisodeFromProgress(selectedAnilistAnime.Progress)
		userQuery = anime.Title.Romaji

		if selectedAnilistAnime.Status == "COMPLETED" {
			KaidyOut("This anime is completed. Start rewatch from episode 1? Continue without updating tracker? Open details?")
			selectedOption, err := promptSelect([]SelectionOption{
				{Key: "rewatch", Label: "Start rewatch from episode 1"},
				{Key: "continue", Label: "Continue without updating tracker"},
				{Key: "details", Label: "Open details"},
			})
			if err != nil {
				Log(fmt.Sprintf("Error in completed anime prompt: %v", err))
				ExitKaidy(fmt.Errorf("Failed to select completed anime action"))
			}

			switch selectedOption.Key {
			case "rewatch":
				err = StartAnimeRewatch(user.Token, *anime)
				if err != nil {
					Log(fmt.Sprintf("Error starting anime rewatch: %v", err))
					ExitKaidy(fmt.Errorf("Failed to move anime to rewatching"))
				}

				anime.Rewatching = true
				anime.SkipRemoteSync = false
				anime.Ep.Number = 1
				anime.Ep.Player.PlaybackTime = 0
				anime.Ep.Resume = false
				startingRewatch = true
				KaidyOut("Moved anime to Rewatching and restarting from episode 1.")

				if err := RefreshUserAnimeList(userKaidyConfig, user); err != nil {
					Log("Error refreshing anime list: " + err.Error())
					ExitKaidy(err)
				}
			case "continue":
				anime.Rewatching = false
				anime.SkipRemoteSync = true
				anime.Ep.Number = 1
				anime.Ep.Player.PlaybackTime = 0
				anime.Ep.Resume = false
				startingRewatch = true
				KaidyOut("Starting episode 1 without updating your tracker.")
			case "details":
				url := fmt.Sprintf("https://anilist.co/anime/%d", anime.AnilistId)
				KaidyOut(fmt.Sprintf("Opening %s", url))
				if err := browser.OpenURL(url); err != nil {
					Log(fmt.Sprintf("Error opening browser: %v", err))
					KaidyOut("Failed to open browser.")
				}
				anime.Ep.ContinueLast = false
				continue
			case "-1":
				ExitKaidy(nil)
			default:
				anime.Ep.ContinueLast = false
				continue
			}
		}

		// Check if we need to research provider ID
		needsProviderSearch := false
		if animePointer == nil {
			needsProviderSearch = true
		} else if animePointer.ProviderId == "" {
			needsProviderSearch = true
		} else if animePointer.ProviderName != "" && !ProviderStackContains(userKaidyConfig, animePointer.ProviderName) {
			needsProviderSearch = true
		}

		// Validate a stored mapping against the live provider before trusting
		// it: a renamed, removed, or episode-missing entry re-enters mapping
		// instead of failing at playback. Transient lookup errors keep the
		// mapping; playback surfaces the real error.
		if !needsProviderSearch && animePointer != nil {
			anime.ProviderId = animePointer.ProviderId
			anime.ProviderName = animePointer.ProviderName
			if _, usable := validateSavedMapping(userKaidyConfig, anime, animePointer.Ep.Number); !usable {
				Log(fmt.Sprintf("Stored provider mapping %s::%s failed validation, re-searching", anime.ProviderName, anime.ProviderId))
				needsProviderSearch = true
			}
		}

		// if anime not found in database or provider changed, find it in animeList
		if needsProviderSearch {
			Log("Anime not found in database for current provider, searching in animeList...")
			mappingOutcome, mappingErr := ResolveAnimeProviderMapping(userKaidyConfig, anime, string(userQuery), selectedAnilistAnime)
			if mappingErr != nil {
				Log(fmt.Sprintf("Provider mapping failed: %v", mappingErr))
				ExitKaidy(mappingErr)
			}
			switch mappingOutcome {
			case ProviderMappingBack:
				KaidyOut("Going back to main menu...")
				RestoreScreen()
				if anime.Ep.ContinueLast {
					anime.Ep.ContinueLast = false
				}
				continue
			case ProviderMappingQuit:
				ExitKaidy(nil)
			}
		}

		// if anime found in database, use its playback state
		if animePointer != nil {
			if !needsProviderSearch {
				anime.ProviderId = animePointer.ProviderId
				anime.ProviderName = animePointer.ProviderName
			}
			anime.Ep.Player.PlaybackTime = animePointer.Ep.Player.PlaybackTime
			if anime.Ep.Number == animePointer.Ep.Number {
				anime.Ep.Resume = true
			}

			// If local history episode is ahead of AniList upstream, prompt user
			anilistEpisode := nextEpisodeFromProgress(selectedAnilistAnime.Progress)
			if animePointer.Ep.Number > anilistEpisode {
				trackerLabel := RemoteTrackingDisplayName(userKaidyConfig)
				Log(fmt.Sprintf("Local history episode (%d) is ahead of %s episode (%d), prompting user", animePointer.Ep.Number, trackerLabel, anilistEpisode))
				options := []SelectionOption{
					{Key: "update_upstream", Label: fmt.Sprintf("Use Kaidy episode %d", animePointer.Ep.Number)},
					{Key: "use_anilist", Label: fmt.Sprintf("Use %s episode %d", trackerLabel, anilistEpisode)},
				}
				KaidyOut(fmt.Sprintf("Kaidy has episode %d. %s has episode %d. Pick one.", animePointer.Ep.Number, trackerLabel, anilistEpisode))
				selectedOption, err := DynamicSelect(options)
				if err != nil {
					Log("Error in episode conflict selection: " + err.Error())
				} else if selectedOption.Key == "-1" {
					ExitKaidy(nil)
				} else if selectedOption.Key == "update_upstream" {
					// Update remote progress to match local history (progress = local ep - 1, since local ep is "next to watch")
					progressToUpdate := animePointer.Ep.Number - 1
					if err := UpdateAnimeProgress(user.Token, anime.AnilistId, progressToUpdate); err != nil {
						Log(fmt.Sprintf("Error updating %s progress to %d: %v", trackerLabel, progressToUpdate, err))
					} else {
						Log(fmt.Sprintf("Updated %s progress to %d", trackerLabel, progressToUpdate))
					}
					anime.Ep.Number = animePointer.Ep.Number
					anime.Ep.Resume = true
				} else if selectedOption.Key == "use_anilist" {
					// Use remote next-episode number (already set from selectedAnilistAnime.Progress + 1)
					anime.Ep.Number = anilistEpisode
					anime.Ep.Player.PlaybackTime = 0
					anime.Ep.Resume = false
				}
			} else {
				anime.Ep.Number = animePointer.Ep.Number
			}
		}

		if startingRewatch {
			anime.Ep.Player.PlaybackTime = 0
			anime.Ep.Resume = false
		}

		if selectedAllanimeAnime.Key == "-1" {
			ExitKaidy(nil)
		}

		// If anime is not in watching list, prompt user to add it into watching list
		isInWatchingList := false
		for _, entry := range user.AnimeList.Watching {
			if entry.Media.ID == anime.AnilistId {
				isInWatchingList = true
				break
			}
		}
		if !isInWatchingList {
			for _, entry := range user.AnimeList.Rewatching {
				if entry.Media.ID == anime.AnilistId {
					isInWatchingList = true
					break
				}
			}
		}
		if anime.Rewatching {
			isInWatchingList = true
		}

		if ShouldWriteRemoteTracking(userKaidyConfig, anime) && !isInWatchingList {
			// Create options for the prompt
			options := []SelectionOption{
				{Key: "yes", Label: "Add to watching list"},
				{Key: "no", Label: "Continue without adding"},
			}

			var selectedOption SelectionOption
			var err error

			// Use rofi for selection
			selectedOption, err = DynamicSelect(options)
			if err != nil {
				Log("Error in selection: " + err.Error())
				ExitKaidy(err)
			}

			if selectedOption.Key == "yes" {
				err = AddAnimeToWatchingList(anime.AnilistId, user.Token)
				if err != nil {
					Log("Error adding anime to watching list: " + err.Error())
					ExitKaidy(err)
				}
				if err := RefreshUserAnimeList(userKaidyConfig, user); err != nil {
					Log("Error refreshing anime list: " + err.Error())
					ExitKaidy(err)
				}
			} else if selectedOption.Key == "-1" {
				ExitKaidy(nil)
			} else if selectedOption.Key == "-2" {
				// Handle back button - go back to main menu
				KaidyOut("Going back to main menu...")
				RestoreScreen()
				// If we were continuing last, disable it so we go to menu next loop
				if anime.Ep.ContinueLast {
					anime.Ep.ContinueLast = false
				}
				continue
			}
		}

		// If upstream is ahead, update the episode number
		if temp_anime, err := FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(anime.AnilistId)); err == nil {
			upstreamNextEpisode := nextEpisodeFromProgress(temp_anime.Progress)
			if upstreamNextEpisode > anime.Ep.Number {
				anime.Ep.Number = upstreamNextEpisode
				anime.Ep.Player.PlaybackTime = 0
				anime.Ep.Resume = false
			}
		}

		if anime.TotalEpisodes == 0 {
			// Get updated anime data
			Log(selectedAllanimeAnime)
			updatedAnime, err := GetAnimeDataByID(anime.AnilistId, user.Token)
			Log(updatedAnime)
			if err != nil {
				Log(fmt.Sprintf("Error getting updated anime data: %v", err))
			} else {
				anime.TotalEpisodes = updatedAnime.TotalEpisodes
				Log(fmt.Sprintf("Updated total episodes: %d", anime.TotalEpisodes))
			}
		}

		if anime.TotalEpisodes == 0 { // If failed to get anime data
			KaidyOut("AniList/MAL did not return total episodes. Attempting to retrieve from provider episode list.")
			providerName, providerID := AnimeProviderID(anime)
			providerTotal, err := GetProviderTotalEpisodes(QualifyProviderID(providerName, providerID), userKaidyConfig.SubOrDub)
			if err != nil {
				Log(fmt.Sprintf("Failed to retrieve total episodes from provider episode list: %v", err))
			} else {
				anime.TotalEpisodes = providerTotal
				KaidyOut(fmt.Sprintf("Retrieved total episodes from provider: %d", anime.TotalEpisodes))
			}
		}

		if anime.TotalEpisodes == 0 { // If the mapped provider alone couldn't provide a total
			KaidyOut("Attempting to determine total episodes from the full provider stack.")
			totalQuery := animeSearchTitle(anime)
			if strings.TrimSpace(totalQuery) == "" {
				totalQuery = string(userQuery)
			}
			stackTotal, stackErr := determineProviderTotalEpisodes(userKaidyConfig, totalQuery, anime, userKaidyConfig.SubOrDub)
			if stackErr != nil {
				Log(fmt.Sprintf("Failed to determine total episodes from provider stack: %v", stackErr))
			} else {
				anime.TotalEpisodes = stackTotal
				KaidyOut(fmt.Sprintf("Retrieved total episodes from provider stack: %d", anime.TotalEpisodes))
			}
		}

		if anime.TotalEpisodes == 0 { // If provider episode list did not have a usable total
			KaidyOut("Attempting to retrieve total episodes from anime search results.")
			animeList, err := SearchAnime(string(userQuery), userKaidyConfig.SubOrDub)
			if err != nil {
				KaidyOut(fmt.Sprintf("Failed to retrieve anime list: %v", err))
			} else {
				for _, option := range animeList {
					optionProviderName, optionProviderID, ok := ParseProviderQualifiedID(option.Key)
					if !ok {
						optionProviderName = configuredProviderNames(userKaidyConfig)[0]
						optionProviderID = option.Key
					}
					if optionProviderID == anime.ProviderId && optionProviderName == CurrentAnimeProviderName(anime) {
						// Extract total episodes from the label
						if matches := regexp.MustCompile(`\((\d+) episodes\)`).FindStringSubmatch(option.Label); len(matches) > 1 {
							anime.TotalEpisodes, _ = strconv.Atoi(matches[1])
							KaidyOut(fmt.Sprintf("Retrieved total episodes: %d", anime.TotalEpisodes))
							break
						}
					}
				}
			}

			if anime.TotalEpisodes == 0 {
				KaidyOut("Still unable to determine total episodes.")
				KaidyOut(fmt.Sprintf("Your %s progress: %d", RemoteTrackingDisplayName(userKaidyConfig), selectedAnilistAnime.Progress))
				episodeNumber, err := promptPositiveEpisodeNumber(userKaidyConfig, "Enter the episode you want to start from")
				if err != nil {
					Log("Invalid episode input: " + err.Error())
					ExitKaidy(fmt.Errorf("Invalid episode number"))
				}
				anime.Ep.Number = episodeNumber
			} else {
				anime.Ep.Number = nextEpisodeFromProgress(selectedAnilistAnime.Progress)
			}
		} else if anime.TotalEpisodes < anime.Ep.Number { // Handle weird cases
			Log(fmt.Sprintf("Weird case: anime.TotalEpisodes < anime.Ep.Number: %v < %v", anime.TotalEpisodes, anime.Ep.Number))
			SetNextPromptHeader("Episode Range", fmt.Sprintf("%s has %d total episodes. Start from Episode 1?", GetAnimeName(*anime), anime.TotalEpisodes))
			selected, err := promptSelectOrdered([]SelectionOption{
				{Key: "yes", Label: "Yes, start from Episode 1"},
				{Key: "no", Label: fmt.Sprintf("No, start from Episode %d", anime.TotalEpisodes)},
			})
			if err == nil && selected.Key == "yes" {
				anime.Ep.Number = 1
			} else {
				anime.Ep.Number = anime.TotalEpisodes
			}
		}

		// If we reached here successfully, break the loop
		break
	}
}

// CreateOrWriteTokenFile creates the token file if it doesn't exist and writes the token to it
func WriteTokenToFile(token string, filePath string) error {
	// Extract the directory path
	dir := filepath.Dir(filePath)

	// Create all necessary parent directories
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directories: %v", err)
	}

	// Write the token to the file, creating it if it doesn't exist
	err := os.WriteFile(filePath, []byte(token), 0644)
	if err != nil {
		return fmt.Errorf("failed to write token to file: %v", err)
	}

	return nil
}

func handleUnreleasedAnime(userKaidyConfig *KaidyConfig, user *User, anime *Anime, entry Entry) {
	title := entry.Media.Title.Romaji
	if userKaidyConfig != nil && userKaidyConfig.AnimeNameLanguage == "english" && entry.Media.Title.English != "" {
		title = entry.Media.Title.English
	}
	if title == "" {
		title = strconv.Itoa(entry.Media.ID)
	}

	SetNextPromptHeader("Unreleased Anime", fmt.Sprintf("%s is not released yet.", title))
	options := []SelectionOption{}
	if UsesRemoteTracking(userKaidyConfig) {
		options = append(options, SelectionOption{Key: "planning", Label: "Add to Plan to Watch"})
	}
	options = append(options,
		SelectionOption{Key: "details", Label: "Open AniList details"},
		SelectionOption{Key: "back", Label: "Back to list"},
	)

	selected, err := promptSelect(options)
	if err != nil {
		Log(fmt.Sprintf("Error in unreleased anime prompt: %v", err))
		anime.Ep.ContinueLast = false
		return
	}

	switch selected.Key {
	case "planning":
		if err := AddAnimeToList(entry.Media.ID, "PLANNING", user.Token); err != nil {
			Log(fmt.Sprintf("Error adding unreleased anime to planning: %v", err))
			KaidyOut("Failed to add to Plan to Watch.")
		} else {
			KaidyOut("Added to Plan to Watch.")
			if err := RefreshUserAnimeList(userKaidyConfig, user); err != nil {
				Log("Error refreshing anime list: " + err.Error())
			}
		}
	case "details":
		url := fmt.Sprintf("https://anilist.co/anime/%d", entry.Media.ID)
		KaidyOut(fmt.Sprintf("Opening %s", url))
		if err := browser.OpenURL(url); err != nil {
			Log(fmt.Sprintf("Error opening browser: %v", err))
			KaidyOut("Failed to open browser.")
		}
	case "-1":
		ExitKaidy(nil)
	}
	anime.Ep.ContinueLast = false
}

func StartKaidy(userKaidyConfig *KaidyConfig, anime *Anime) string {
	if err := resolveRuntimeProviderID(userKaidyConfig, anime); err != nil {
		Log(fmt.Sprintf("Failed to resolve provider id: %v", err))
		KaidyOut("Failed to resolve anime provider id: " + err.Error())
		exitWithRestore(1)
	}

	// Validate inputs
	if anime.ProviderId == "" {
		KaidyOut("Error: No anime ID found")
		exitWithRestore(1)
	}
	if anime.Ep.Number <= 0 {
		KaidyOut("Error: Invalid episode number")
		exitWithRestore(1)
	}

	if !consumePrefetchedNextEpisode(anime, false) {
		NotifyPlaybackStatus("RESOLVING STREAM...")
		// Preferred-first resolve; diagnosed recovery only after that fails.
		episodeResult, ok := resolveEpisodeLinksWithRecovery(userKaidyConfig, anime, nil)
		if !ok {
			RestoreScreen()
			return ""
		}
		Log(fmt.Sprintf("Successfully retrieved %s/%s episode link. Links count: %d", episodeResult.ProviderName, episodeResult.Mode, len(episodeResult.Links)))
		anime.Ep.Links = episodeResult.Links
		applyStreamPlaybackHints(anime, anime.Ep.Links, episodeResult.LinkHints)
	}

	if len(anime.Ep.Links) == 0 {
		KaidyOut("No episode links found")
		RestoreScreen()
		return ""
	}
	Log(fmt.Sprintf("Episode links validation passed. Found %d links", len(anime.Ep.Links)))

	// Snapshot everything the background prefetch and the code below need
	// BEFORE spawning it: the worker publishes via publishPrefetchedNextEpisode
	// keyed off locals, and nothing below may read *anime afterwards while
	// that write is in flight.
	prefetchTotal := anime.TotalEpisodes
	prefetchFiller := anime.FillerEpisodes
	prefetchCurrentEp := anime.Ep.Number
	prefetchProviderID := anime.ProviderId
	prefetchProviderName := anime.ProviderName
	prefetchSkipFiller := userKaidyConfig.SkipFiller
	coverImage := anime.CoverImage
	anilistID := anime.AnilistId
	title := fmt.Sprintf("%s - Episode %d", GetAnimeName(*anime), anime.Ep.Number)

	// Modify the goroutine in main.go where next episode links are fetched
	// Get next episode link in parallel
	go func() {
		nextEpNum := prefetchCurrentEp + 1
		if nextEpNum <= prefetchTotal {
			// Get next canon episode number if filler skip is enabled
			if prefetchSkipFiller && IsEpisodeFiller(prefetchFiller, prefetchCurrentEp) {
				nextEpNum = GetNextCanonEpisode(prefetchFiller, nextEpNum)
			}
			var nextEpisode Anime
			nextEpisode.ProviderId = prefetchProviderID
			nextEpisode.ProviderName = prefetchProviderName
			if providerNoPrefetch(CurrentAnimeProviderName(&nextEpisode)) {
				publishPrefetchedNextEpisode(anime, NextEpisode{})
				return
			}
			nextResult, err := ResolveEpisodeURL(*userKaidyConfig, &nextEpisode, nextEpNum)
			if err != nil {
				Log(fmt.Sprintf("Error getting next episode link for ep %d: %v", nextEpNum, err))
			} else if providerNoPrefetch(nextResult.ProviderName) {
				publishPrefetchedNextEpisode(anime, NextEpisode{})
				return
			} else {
				publishPrefetchedNextEpisode(anime, NextEpisode{
					Number:       nextEpNum,
					Links:        nextResult.Links,
					LinkHints:    nextResult.LinkHints,
					ProviderName: nextResult.ProviderName,
					ProviderId:   nextResult.ProviderID,
					Mode:         nextResult.Mode,
				})
			}
		} else {
			Log(fmt.Sprintf("Next episode %d exceeds total episodes %d, skipping prefetch", nextEpNum, prefetchTotal))
		}
	}()

	// Write anime.AnilistId to kaidy_id in the storage path
	if !IsPrivateSession() {
		idFilePath := filepath.Join(os.ExpandEnv(userKaidyConfig.StoragePath), "kaidy_id")
		Log(fmt.Sprintf("idFilePath: %v", idFilePath))
		if err := os.MkdirAll(filepath.Dir(idFilePath), 0755); err != nil {
			Log(fmt.Sprintf("Failed to create directory for kaidy_id: %v", err))
		} else {
			if err := os.WriteFile(idFilePath, []byte(fmt.Sprintf("%d", anilistID)), 0644); err != nil {
				Log(fmt.Sprintf("Failed to write AnilistId to file: %v", err))
			}
		}
	}

	// Display starting message with cover image and episode info
	if coverImage != "" && userKaidyConfig.ImagePreview && userKaidyConfig.RofiSelection {
		// Get the cached image path
		cacheDir := os.ExpandEnv("${HOME}/.cache/kaidy/images")
		filename := fmt.Sprintf("%x.jpg", md5.Sum([]byte(coverImage)))
		cachePath := filepath.Join(cacheDir, filename)

		// Display the image if it exists in cache
		_, err := os.Stat(cachePath)
		if err == nil {
			// File exists
			Log(fmt.Sprintf("Image found at %s", cachePath))
			KaidyOut(fmt.Sprintf("-i %s \"%s\"", cachePath, title))
		} else {
			// File does not exist
			Log(fmt.Sprintf("Image does not exist at %s", cachePath))
			KaidyOut(title)

		}
	} else {
		KaidyOut(title)
	}

	NotifyPlaybackStatus("STARTING PLAYER...")
	return StartVideoWithProviderFallback(userKaidyConfig, anime, title)
}

func resolveRuntimeProviderID(userKaidyConfig *KaidyConfig, anime *Anime) error {
	if anime == nil || anime.ProviderId == "" {
		return nil
	}

	providerName, providerID := AnimeProviderID(anime)
	if providerName != "animepahe" || !ProviderEnabled("animepahe") {
		return nil
	}
	if !ProviderStackContains(userKaidyConfig, "animepahe") {
		return nil
	}

	provider, err := ProviderByName(providerName)
	if err != nil {
		return err
	}

	query := GetAnimeName(*anime)
	if query == "" {
		query = anime.Title.Romaji
	}
	if query == "" {
		query = anime.Title.English
	}

	resolved, err := resolveProviderID(provider, providerID, query)
	if err != nil {
		return err
	}
	if resolved != "" && resolved != providerID {
		Log(fmt.Sprintf("Resolved Animepahe provider id %s to runtime id %s", providerID, resolved))
		anime.ProviderId = resolved
		anime.ProviderName = providerName
	}

	return nil
}

func CheckAndDownloadFiles(storagePath string, filesToCheck []string) error {
	// Create storage directory if it doesn't exist
	storagePath = os.ExpandEnv(storagePath)
	if err := os.MkdirAll(storagePath, 0755); err != nil {
		return fmt.Errorf("failed to create storage directory: %v", err)
	}

	// Base URL for downloading config files (fallback if not embedded)
	baseURL := "https://raw.githubusercontent.com/v4vytsc-bit/kaidy/refs/heads/main/rofi/"

	// Check each file
	for _, fileName := range filesToCheck {
		filePath := filepath.Join(storagePath, fileName)

		// Upgrade legacy curd/Kaidy default .rasi files to Kaidy Rofi Theme v2,
		// while preserving any custom user-edited themes.
		if existing, err := os.ReadFile(filePath); err == nil {
			if isLegacyDefaultRofiTheme(fileName, string(existing)) {
				if embedded, embedErr := rofi.Themes.ReadFile(fileName); embedErr == nil {
					if writeErr := os.WriteFile(filePath, embedded, 0644); writeErr != nil {
						return fmt.Errorf("failed to upgrade %s: %v", fileName, writeErr)
					}
				}
			}
			continue
		}

		// Prefer embedded .rasi files so Rofi works offline without GitHub access.
		if embedded, embedErr := rofi.Themes.ReadFile(fileName); embedErr == nil {
			if writeErr := os.WriteFile(filePath, embedded, 0644); writeErr != nil {
				return fmt.Errorf("failed to write embedded %s: %v", fileName, writeErr)
			}
			continue
		}

		// Fallback to downloading file if not in embedded FS
		resp, err := sharedHTTPClient.Get(baseURL + fileName)
		if err != nil {
			return fmt.Errorf("failed to download %s: %v", fileName, err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("failed to download %s: received status code %d", fileName, resp.StatusCode)
		}

		// Create the file
		out, err := os.Create(filePath)
		if err != nil {
			resp.Body.Close()
			return fmt.Errorf("failed to create file %s: %v", fileName, err)
		}

		// Write the content
		if _, err := io.Copy(out, resp.Body); err != nil {
			resp.Body.Close()
			out.Close()
			return fmt.Errorf("failed to write file %s: %v", fileName, err)
		}
		resp.Body.Close()
		if err := out.Close(); err != nil {
			return fmt.Errorf("failed to close file %s: %v", fileName, err)
		}
	}

	return nil
}

func getEntriesByCategory(list AnimeList, category string) []Entry {
	switch category {
	case "ALL":
		// Combine all categories into one slice. Dedupe by Media.ID so Show All
		// never surfaces the same anime twice (e.g. stale cache / dual-track edge cases).
		allEntries := make([]Entry, 0)
		allEntries = append(allEntries, list.Watching...)
		allEntries = append(allEntries, list.Completed...)
		allEntries = append(allEntries, list.Paused...)
		allEntries = append(allEntries, list.Dropped...)
		allEntries = append(allEntries, list.Planning...)
		allEntries = append(allEntries, list.Rewatching...)
		return dedupeEntriesByMediaID(allEntries)
	case "CURRENT":
		currentEntries := make([]Entry, 0, len(list.Watching)+len(list.Rewatching))
		currentEntries = append(currentEntries, list.Watching...)
		currentEntries = append(currentEntries, list.Rewatching...)
		return dedupeEntriesByMediaID(currentEntries)
	case "COMPLETED":
		return dedupeEntriesByMediaID(list.Completed)
	case "PAUSED":
		return dedupeEntriesByMediaID(list.Paused)
	case "DROPPED":
		return dedupeEntriesByMediaID(list.Dropped)
	case "PLANNING":
		return dedupeEntriesByMediaID(list.Planning)
	case "REWATCHING": // Added for completeness, though "ALL" covers it.
		return dedupeEntriesByMediaID(list.Rewatching)
	default:
		return []Entry{}
	}
}

func NextEpisodePromptCLI(userKaidyConfig *KaidyConfig) bool {
	anime := GetGlobalAnime()

	// Show the next episode number that will be started
	nextEpisodeNum := anime.Ep.Number + 1
	isLastKnownEpisode := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes
	if isLastKnownEpisode {
		KaidyOut("Finish this series?")
	} else {
		KaidyOut(fmt.Sprintf("Start next episode (%d)?", nextEpisodeNum))
	}

	// Create options for the selection - no "quit" option since it's built into selection menu
	label := fmt.Sprintf("Yes, continue to episode %d", nextEpisodeNum)
	if isLastKnownEpisode {
		label = "Yes, finish series"
	}
	options := []SelectionOption{
		{Key: "yes", Label: label},
	}

	// Use DynamicSelect for CLI mode
	selectedOption, err := DynamicSelect(options)
	if err != nil {
		Log(fmt.Sprintf("Error in CLI next episode prompt selection: %v", err))
		return false
	}

	Log(fmt.Sprintf("CLI User Selected Key: '%s', Label: '%s'", selectedOption.Key, selectedOption.Label))

	if selectedOption.Key == "-1" || selectedOption.Key == "-2" {
		// User selected to quit/back via the built-in option
		KaidyOut("Exiting")
		return false
	}

	return selectedOption.Key == "yes"
}

// NextEpisodePromptContinuous provides a continuous next episode prompt for CLI mode
// This runs throughout the episode duration and handles completion logic
func NextEpisodePromptContinuous(userKaidyConfig *KaidyConfig, databaseFile string, userToken string) {
	anime := GetGlobalAnime()

	for {
		// Check if episode has started
		if !anime.Ep.Started {
			time.Sleep(1 * time.Second)
			continue
		}

		// While the MPV playlist controller owns advancement it already
		// plays every next episode (continuous playback, no per-episode
		// prompt): stand down until it yields (series end or failure).
		if MPVPlaylistActive() {
			time.Sleep(1 * time.Second)
			continue
		}

		// Show the next episode number that will be started
		nextEpisodeNum := anime.Ep.Number + 1
		isLastKnownEpisode := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes
		if isLastKnownEpisode {
			KaidyOut("Finish this series or quit?")
		} else {
			KaidyOut(fmt.Sprintf("Continue to next episode (%d) or quit?", nextEpisodeNum))
		}

		// Create options for the selection - no "quit" option since it's built into selection menu
		label := "Yes, start next episode now"
		if isLastKnownEpisode {
			label = "Yes, finish series"
		}
		options := []SelectionOption{
			{Key: "yes", Label: label},
		}

		// Use DynamicSelect for CLI mode
		selectedOption, err := DynamicSelect(options)
		if err != nil {
			Log(fmt.Sprintf("Error in CLI continuous next episode prompt: %v", err))
			break
		}

		Log(fmt.Sprintf("CLI Continuous User Selected Key: '%s', Label: '%s'", selectedOption.Key, selectedOption.Label))

		if selectedOption.Key == "-1" || selectedOption.Key == "-2" {
			// User selected to quit/back via the built-in option

			// Check completion percentage
			percentageWatched := PercentageWatched(anime.Ep.Player.PlaybackTime, anime.Ep.Duration)

			if int(percentageWatched) >= userKaidyConfig.PercentageToMarkComplete {
				// Episode is considered completed, mark it and update progress
				anime.Ep.IsCompleted = true

				// Handle completion if this was the last episode
				if anime.Ep.Number == anime.TotalEpisodes {
					HandleLastEpisodeCompletion(userKaidyConfig, anime, userToken)
				}

				// Update local database
				if updateErr := LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, ConvertSecondsToMinutes(anime.Ep.Duration), GetAnimeName(*anime), CurrentAnimeProviderName(anime)); updateErr != nil {
					Log("Error updating local database on quit: " + updateErr.Error())
				}

				if !(anime.TotalEpisodes > 0 && anime.Ep.Number == anime.TotalEpisodes && anime.Rewatching) {
					completedEpisode := anime.Ep.Number
					QueueAnimeProgress(userToken, anime.AnilistId, completedEpisode, nil)
				}

				KaidyOut(fmt.Sprintf("Episode completed (%.1f%% watched). Exiting.", percentageWatched))
			} else {
				KaidyOut(fmt.Sprintf("Episode not completed (%.1f%% watched). Exiting.", percentageWatched))
			}

			ExitMPV(anime.Ep.Player.SocketPath)
			ExitKaidy(nil)
			return
		}

		if selectedOption.Key == "yes" {
			// User wants to start next episode immediately
			anime.Ep.IsCompleted = true
			socketPath := anime.Ep.Player.SocketPath
			if anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes {
				ExitMPV(socketPath)
			}
			StartNextEpisode(anime, userKaidyConfig, databaseFile, userToken)
			ExitMPV(socketPath)
			return // Exit this function, let the main loop handle next episode
		}
	}
}

// Simple next episode prompt for Rofi mode - just asks if user wants to continue
func NextEpisodePromptRofi(userKaidyConfig *KaidyConfig) bool {
	anime := GetGlobalAnime()

	// Show the next episode number that will be started
	nextEpisodeNum := anime.Ep.Number + 1
	isLastKnownEpisode := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes

	// Create options for the selection
	label := fmt.Sprintf("Yes, start episode %d", nextEpisodeNum)
	if isLastKnownEpisode {
		label = "Yes, finish series"
	}
	options := []SelectionOption{
		{Key: "yes", Label: label},
	}

	// Use DynamicSelect for Rofi mode
	selectedOption, err := DynamicSelect(options)
	if err != nil {
		Log(fmt.Sprintf("Error in next episode prompt selection: %v", err))
		return false
	}

	Log(fmt.Sprintf("Rofi User Selected Key: '%s', Label: '%s'", selectedOption.Key, selectedOption.Label))

	return selectedOption.Key == "yes"
}

// StartNextEpisode handles the logic for starting the next episode
// It updates the episode number, resets necessary flags, and handles database updates
func StartNextEpisode(anime *Anime, userKaidyConfig *KaidyConfig, databaseFile string, userToken string) {
	// Save previous episode number for progress update
	prevEpisode := anime.Ep.Number

	// Check if we just completed the last episode
	if anime.TotalEpisodes > 0 && anime.Ep.Number == anime.TotalEpisodes {
		// Handle scoring and completion for the last episode
		HandleLastEpisodeCompletion(userKaidyConfig, anime, userToken)

		if !anime.Rewatching {
			err := UpdateAnimeProgressOrdered(userToken, anime.AnilistId, prevEpisode, 20*time.Second)
			if err != nil {
				Log("Error updating Anilist progress: " + err.Error())
			}
		}
		// Note: UpdateAnimeProgress already outputs a message on success

		KaidyOut("Series completed!")
		ExitKaidy(nil)
		return
	}

	// Increment episode number
	anime.Ep.Number++

	// Check if we've reached the end of the series
	if anime.TotalEpisodes > 0 && anime.Ep.Number > anime.TotalEpisodes {
		KaidyOut("Reached end of series")
		ExitKaidy(nil)
		return
	}

	// Use prefetched links if available for the next episode
	if consumePrefetchedNextEpisode(anime, false) {
		Log(fmt.Sprintf("Using prefetched links for episode %d", anime.Ep.Number))
	} else {
		// Clear links to force fetching new ones
		anime.Ep.Links = []string{}
		Log(fmt.Sprintf("No prefetched links available for episode %d, will fetch new ones", anime.Ep.Number))
	}

	// Reset episode flags
	anime.Ep.Started = false
	anime.Ep.IsCompleted = false

	// Log the transition
	Log("Completed episode, starting next.")

	// Update local database
	err := LocalUpdateAnime(databaseFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, 0, 0, GetAnimeName(*anime), CurrentAnimeProviderName(anime))
	if err != nil {
		Log("Error updating local database: " + err.Error())
	}

	QueueAnimeProgress(userToken, anime.AnilistId, prevEpisode, nil)

	// Output message to user
	KaidyOut(fmt.Sprint("Starting next episode: ", anime.Ep.Number))
}

// HandleLastEpisodeCompletion handles scoring and completion for the last episode
func HandleLastEpisodeCompletion(userKaidyConfig *KaidyConfig, anime *Anime, userToken string) {
	if anime.TotalEpisodes <= 0 || anime.Ep.Number != anime.TotalEpisodes {
		return
	}

	summary := []string{}
	canWriteRemote := ShouldWriteRemoteTracking(userKaidyConfig, anime)

	if userKaidyConfig.ScoreOnCompletion && !anime.IsAiring && canWriteRemote {
		SetNextPromptHeader("Series Completed", fmt.Sprintf("You've completed %s! Would you like to rate it?", GetAnimeName(*anime)))

		scoreOptions := []SelectionOption{
			{Key: "yes", Label: "Yes, rate this anime"},
			{Key: "no", Label: "No, skip rating"},
		}

		selectedOption, err := DynamicSelect(scoreOptions)
		if err != nil {
			Log(fmt.Sprintf("Error in score prompt selection: %v", err))
		} else if selectedOption.Key == "yes" {
			err = RateAnime(userToken, anime.AnilistId)
			if err != nil {
				Log(fmt.Sprintf("Error rating anime: %v", err))
				KaidyOut("Failed to rate anime")
				summary = append(summary, "rating failed")
			} else {
				KaidyOut("Anime rated successfully!")
				summary = append(summary, "rating saved")
			}
		} else {
			summary = append(summary, "rating skipped")
		}
		// Back (-2) and no are treated as skip
	} else {
		summary = append(summary, "rating skipped")
	}

	if !anime.IsAiring && canWriteRemote {
		if anime.Rewatching {
			err := CompleteAnimeRewatch(userToken, *anime)
			if err != nil {
				Log("Error completing anime rewatch: " + err.Error())
				summary = append(summary, "rewatch completion failed")
			} else {
				summary = append(summary, "rewatch completed")
			}
		} else {
			err := UpdateAnimeStatus(userToken, anime.AnilistId, "COMPLETED")
			if err != nil {
				Log("Error updating anime status to completed: " + err.Error())
				summary = append(summary, "status update failed")
			} else {
				summary = append(summary, "marked completed")
			}
		}
	} else if !anime.IsAiring {
		summary = append(summary, "tracker updates skipped")
	}

	if sequelSummary := handleSequelCheck(userKaidyConfig, anime, userToken); sequelSummary != "" {
		summary = append(summary, sequelSummary)
	}
	if len(summary) > 0 {
		KaidyOut("Completion summary: " + strings.Join(summary, "; "))
	}
}

// handleSequelCheck checks for sequels and prompts the user accordingly
func handleSequelCheck(userKaidyConfig *KaidyConfig, anime *Anime, userToken string) (summary string) {
	if !ShouldWriteRemoteTracking(userKaidyConfig, anime) {
		return "sequel check skipped"
	}

	// Recover from any panics in this function to prevent crashes
	defer func() {
		if r := recover(); r != nil {
			Log(fmt.Sprintf("Recovered from panic in handleSequelCheck: %v", r))
			summary = "sequel check failed"
		}
	}()

	// Fetch sequel information
	sequels, err := GetAnimeSequel(anime.AnilistId, userToken)
	if err != nil {
		Log(fmt.Sprintf("Error fetching sequel information: %v", err))
		return "sequel check failed"
	}

	if len(sequels) == 0 {
		Log("No sequel found for this anime")
		return "no sequel found"
	}

	sequel := &sequels[0]
	if len(sequels) > 1 {
		selectedSequel, ok := selectSequel(userKaidyConfig, sequels)
		if !ok {
			return "sequel skipped"
		}
		sequel = selectedSequel
	}

	return promptSequelAction(userKaidyConfig, sequel, userToken)
}

func selectSequel(userKaidyConfig *KaidyConfig, sequels []SequelInfo) (*SequelInfo, bool) {
	SetNextPromptHeader("Multiple Sequels Found", "Choose a sequel to inspect or skip.")
	options := make([]SelectionOption, 0, len(sequels)+1)
	for i := range sequels {
		title := sequelDisplayTitle(userKaidyConfig, &sequels[i])
		status := strings.ToLower(strings.ReplaceAll(sequels[i].Status, "_", " "))
		options = append(options, SelectionOption{
			Key:   strconv.Itoa(i),
			Label: fmt.Sprintf("%s (%s)", title, status),
		})
	}
	options = append(options, SelectionOption{Key: "skip", Label: "Skip"})

	selected, err := promptSelect(options)
	if err != nil {
		Log(fmt.Sprintf("Error selecting sequel: %v", err))
		return nil, false
	}
	if selected.Key == "skip" || selected.Key == "-1" || selected.Key == "-2" {
		return nil, false
	}
	index, err := strconv.Atoi(selected.Key)
	if err != nil || index < 0 || index >= len(sequels) {
		return nil, false
	}
	return &sequels[index], true
}

func sequelDisplayTitle(userKaidyConfig *KaidyConfig, sequel *SequelInfo) string {
	if sequel == nil {
		return ""
	}
	if userKaidyConfig != nil && userKaidyConfig.AnimeNameLanguage == "english" && sequel.Title.English != "" {
		return sequel.Title.English
	}
	if sequel.Title.Romaji != "" {
		return sequel.Title.Romaji
	}
	return strconv.Itoa(sequel.ID)
}

func promptSequelAction(userKaidyConfig *KaidyConfig, sequel *SequelInfo, userToken string) string {
	if sequel == nil {
		return ""
	}

	sequelTitle := sequelDisplayTitle(userKaidyConfig, sequel)
	Log(fmt.Sprintf("Found sequel: %s (ID: %d)", sequelTitle, sequel.ID))

	currentUser := GetGlobalUser()
	userAnimeList := AnimeList{}
	if currentUser != nil {
		userAnimeList = currentUser.AnimeList
	}
	sequelStatus, isInList := "", false
	if hasAnyEntries(userAnimeList) {
		sequelStatus, isInList = FindSequelInAnimeList(userAnimeList, sequel.ID)
	}

	sequelHeader := fmt.Sprintf("Sequel found: %s", sequelTitle)
	if isInList {
		sequelHeader = fmt.Sprintf("Sequel found: %s (%s)", sequelTitle, sequelStatus)
	}
	SetNextPromptHeader("Sequel Available", sequelHeader)

	options := []SelectionOption{}
	if sequel.Status != "NOT_YET_RELEASED" {
		if !isInList || sequelStatus == "PLANNING" || sequelStatus == "PAUSED" || sequelStatus == "DROPPED" {
			options = append(options, SelectionOption{Key: "watching", Label: "Add to Watching"})
		}
	}
	if !isInList || sequelStatus != "PLANNING" {
		options = append(options, SelectionOption{Key: "planning", Label: "Add to Plan to Watch"})
	}
	options = append(options,
		SelectionOption{Key: "details", Label: "Open AniList details"},
		SelectionOption{Key: "skip", Label: "Skip"},
	)

	selected, err := promptSelect(options)
	if err != nil {
		Log(fmt.Sprintf("Error in sequel action prompt: %v", err))
		return "sequel action failed"
	}

	switch selected.Key {
	case "watching":
		if err := AddAnimeToList(sequel.ID, "CURRENT", userToken); err != nil {
			Log(fmt.Sprintf("Error adding sequel to watching list: %v", err))
			KaidyOut("Failed to add sequel to Watching.")
			return "sequel add failed"
		} else {
			KaidyOut(fmt.Sprintf("Added '%s' to Watching.", sequelTitle))
			return "sequel added to Watching"
		}
	case "planning":
		if err := AddAnimeToList(sequel.ID, "PLANNING", userToken); err != nil {
			Log(fmt.Sprintf("Error adding sequel to planning list: %v", err))
			KaidyOut("Failed to add sequel to Plan to Watch.")
			return "sequel add failed"
		} else {
			KaidyOut(fmt.Sprintf("Added '%s' to Plan to Watch.", sequelTitle))
			return "sequel added to Plan to Watch"
		}
	case "details":
		url := sequel.SiteURL
		if url == "" {
			url = fmt.Sprintf("https://anilist.co/anime/%d", sequel.ID)
		}
		KaidyOut(fmt.Sprintf("Opening %s", url))
		if err := browser.OpenURL(url); err != nil {
			Log(fmt.Sprintf("Error opening browser: %v", err))
			KaidyOut("Failed to open browser.")
			return "sequel details failed"
		}
		return "sequel details opened"
	case "skip", "-1", "-2":
		Log("User skipped sequel action")
	}
	return "sequel skipped"
}

// ChangeProvider allows the user to switch the anime provider
func ChangeProvider(userKaidyConfig *KaidyConfig) {
	options := providerSelectionOptions()
	if len(options) == 0 {
		KaidyOut("\nNo providers are currently enabled.\n")
		return
	}

	selected, err := DynamicSelect(options)
	if err != nil || selected.Key == "-1" || selected.Key == "-2" {
		return
	}

	// Update the config
	providerValue := canonicalProviderConfigValue(selected.Key)
	userKaidyConfig.Provider = providerValue
	resetCurrentProvider()

	// Save to config file
	configPath := GlobalConfigPath
	configMap, err := LoadConfigFromFile(configPath)
	if err == nil {
		configMap["Provider"] = providerValue
		SaveConfigToFile(configPath, configMap)
	}

	KaidyOut(fmt.Sprintf("\nProvider successfully changed to %s.\n", providerConfigDisplayLabel(userKaidyConfig.Provider)))
	time.Sleep(1 * time.Second)
}
