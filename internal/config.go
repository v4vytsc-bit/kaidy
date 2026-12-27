package internal

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"sort"

	// "io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pkg/browser"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

const (
	anilistOAuthURL     = "https://anilist.co/api/v2/oauth"
	anilistClientID     = "61783"
	anilistClientSecret = "b5egBhESLDW33kMn59at5XWHRWx8Uw46LgXrCdVn"
	anilistRedirectURI  = "http://localhost:8000/oauth/callback"
	anilistServerPort   = 8000
)

// AnilistToken represents the OAuth token response from Anilist
type AnilistToken struct {
	AccessToken  string    `json:"access_token"`
	TokenType    string    `json:"token_type"`
	ExpiresIn    int       `json:"expires_in"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// KaidyConfig struct with field names that match the config keys
type KaidyConfig struct {
	Player                     string   `config:"Player"`
	MpvArgs                    []string `config:"MpvArgs"`
	MpvPlaybackStartTimeout    int      `config:"MpvPlaybackStartTimeout"`
	SubsLanguage               string   `config:"SubsLanguage"`
	SubOrDub                   string   `config:"SubOrDub"`
	SubStyle                   string   `config:"SubStyle"`
	StreamQuality              string   `config:"StreamQuality"`
	StoragePath                string   `config:"StoragePath"`
	AnimeNameLanguage          string   `config:"AnimeNameLanguage"`
	MenuOrder                  string   `config:"MenuOrder"`
	PercentageToMarkComplete   int      `config:"PercentageToMarkComplete"`
	NextEpisodePrompt          bool     `config:"NextEpisodePrompt"`
	SkipOp                     bool     `config:"SkipOp"`
	SkipEd                     bool     `config:"SkipEd"`
	SkipFiller                 bool     `config:"SkipFiller"`
	ImagePreview               bool     `config:"ImagePreview"`
	SkipRecap                  bool     `config:"SkipRecap"`
	RofiSelection              bool     `config:"RofiSelection"`
	CurrentCategory            bool     `config:"CurrentCategory"`
	ScoreOnCompletion          bool     `config:"ScoreOnCompletion"`
	SaveMpvSpeed               bool     `config:"SaveMpvSpeed"`
	AddMissingOptions          bool     `config:"AddMissingOptions"`
	AlternateScreen            bool     `config:"AlternateScreen"`
	DiscordPresence            bool     `config:"DiscordPresence"`
	DiscordDisableAdult        bool     `config:"DiscordDisableAdult"`
	DiscordClientId            string   `config:"DiscordClientId"`
	VimKeys                    bool     `config:"VimKeys"`
	CheckUpdates               bool     `config:"CheckUpdates"`
	MpvEpisodePlaylist         bool     `config:"MpvEpisodePlaylist"`
	Provider                   string   `config:"Provider"`
	ProviderOrderMode          string   `config:"ProviderOrderMode"`
	DisabledProviders          string   `config:"DisabledProviders"`
	ManualProviderSearch       bool     `config:"ManualProviderSearch"`
	TrackingLocal              bool     `config:"TrackingLocal"`
	TrackingRemote             string   `config:"TrackingRemote"`
	PrivateTrackingRemote      string   `config:"PrivateTrackingRemote"`
	TrackingConfigured         bool     `config:"TrackingConfigured"`
	MyAnimeListClientID        string   `config:"MyAnimeListClientID"`
	MyAnimeListClientSecret    string   `config:"MyAnimeListClientSecret"`
	MyAnimeListImported        bool     `config:"MyAnimeListImported"`
	MyAnimeListImportDismissed bool     `config:"MyAnimeListImportDismissed"`
	ShowNewEpisodes            bool     `config:"ShowNewEpisodes"`
	ClassicTUI                 bool     `config:"ClassicTUI"`
	ImageProtocol              string   `config:"ImageProtocol"`
	MetadataSource             string   `config:"MetadataSource"`
	Theme                      string   `config:"Theme"`
	DownloadDir                string   `config:"DownloadDir"`
	DownloadToWorkingDirectory bool     `config:"DownloadToWorkingDirectory"`
	HideMatureContent            bool   `config:"HideMatureContent"`
	HideRestrictedCovers         bool   `config:"HideRestrictedCovers"`
	DisableDubSubtitles          bool   `config:"DisableDubSubtitles"`
	NoSaveCustomSourcesInPrivate bool   `config:"NoSaveCustomSourcesInPrivate"`
	StartMenuIcon                bool   `config:"StartMenuIcon"`
	UIScale                      string `config:"UIScale"`
	StartTab                     string `config:"StartTab"`
	DefaultMode                  string `config:"DefaultMode"`
	LowEndMode                   bool   `config:"LowEndMode"`
	SearchSort                   string `config:"SearchSort"`
	SearchBackend                string `config:"SearchBackend"`
	SkipSourceVerify             bool   `config:"SkipSourceVerify"`
	WebUI                        bool   `config:"-"`
}

const (
	DefaultMpvPlaybackStartTimeout = 20
	maxMpvPlaybackStartTimeout     = 600
)

func MpvPlaybackStartTimeoutDuration(config *KaidyConfig) time.Duration {
	seconds := DefaultMpvPlaybackStartTimeout
	if config != nil && config.MpvPlaybackStartTimeout > 0 {
		seconds = config.MpvPlaybackStartTimeout
	}
	return time.Duration(seconds) * time.Second
}

func GetStoragePath() string {
	if cfg := GetGlobalConfig(); cfg != nil && cfg.StoragePath != "" {
		return os.ExpandEnv(cfg.StoragePath)
	}
	return filepath.Join(os.ExpandEnv("$HOME"), ".local", "share", "kaidy")
}

// Default configuration values as a map
func defaultConfigMap() map[string]string {
	return map[string]string{
		"Player":                     "mpv",
		"MpvArgs":                    "[]",
		"MpvPlaybackStartTimeout":    "20",
		"StoragePath":                "$HOME/.local/share/kaidy",
		"AnimeNameLanguage":          "english",
		"SubsLanguage":               "english",
		"MenuOrder":                  "CURRENT,ALL,UNTRACKED,UPDATE,REMAP_PROVIDER,CONTINUE_LAST,TRACKER,PROVIDER",
		"SubOrDub":                   "sub",
		"SubStyle":                   "ask",
		"StreamQuality":              "best",
		"PercentageToMarkComplete":   "85",
		"NextEpisodePrompt":          "false",
		"SkipOp":                     "true",
		"SkipEd":                     "true",
		"SkipFiller":                 "true",
		"SkipRecap":                  "true",
		"RofiSelection":              "false",
		"ImagePreview":               "true",
		"ScoreOnCompletion":          "true",
		"SaveMpvSpeed":               "true",
		"AddMissingOptions":          "true",
		"AlternateScreen":            "true",
		"DiscordPresence":            "true",
		"DiscordDisableAdult":        "true",
		"DiscordClientId":            "1581917325005688874",
		"VimKeys":                    "false",
		"CheckUpdates":               "true",
		"MpvEpisodePlaylist":         "true",
		"Provider":                   "stacked",
		"ProviderOrderMode":          "auto",
		"DisabledProviders":          "[]",
		"ManualProviderSearch":       "false",
		"TrackingLocal":              "true",
		"TrackingRemote":             "anilist",
		"PrivateTrackingRemote":      "",
		"TrackingConfigured":         "false",
		"MyAnimeListClientID":        defaultMyAnimeListClientID,
		"MyAnimeListClientSecret":    "",
		"MyAnimeListImported":        "false",
		"MyAnimeListImportDismissed": "false",
		"ShowNewEpisodes":            "true",
		"ClassicTUI":                 "false",
		"ImageProtocol":              "auto",
		"MetadataSource":             "auto",
		"Theme":                      theme.DetectDefaultPreset(),
		"DownloadDir":                "$HOME/Videos/kaidy",
		"DownloadToWorkingDirectory": "false",
		"HideMatureContent":          "true",
		"HideRestrictedCovers":       "true",
		"DisableDubSubtitles":        "false",
		"NoSaveCustomSourcesInPrivate": "true",
		"StartMenuIcon":              "false",
		"UIScale":                    "normal",
		"StartTab":                   "watch",
		"DefaultMode":                "tui",
		"LowEndMode":                 "false",
		"SearchSort":                 "relevance",
		"SearchBackend":              "auto",
		"SkipSourceVerify":           "false",
	}
}

// DiscordDisableAdultEnabled reports whether Discord Rich Presence should be
// suppressed while watching 18+ / mature anime (defaults to true).
func DiscordDisableAdultEnabled(config *KaidyConfig) bool {
	if config == nil {
		return true
	}
	return config.DiscordDisableAdult
}

// HideMatureContentEnabled reports whether 18+ / mature entries should be hidden
// from front pages and searches (defaults to true).
func HideMatureContentEnabled(config *KaidyConfig) bool {
	if config == nil {
		return true
	}
	return config.HideMatureContent
}

// HideRestrictedCoversEnabled reports whether R-17+ / 18+ anime covers should
// be hidden behind a reveal prompt by default (defaults to true).
func HideRestrictedCoversEnabled(config *KaidyConfig) bool {
	if config == nil {
		return true
	}
	return config.HideRestrictedCovers
}

// NoSaveCustomSourcesInPrivateEnabled reports whether custom sources entered during a
// `-nh` private session should stay in memory only instead of saving to disk (defaults to true).
func NoSaveCustomSourcesInPrivateEnabled(config *KaidyConfig) bool {
	if config == nil {
		return true
	}
	return config.NoSaveCustomSourcesInPrivate
}

// PersistStartMenuIconSetting saves StartMenuIcon in configPath while keeping other settings intact.
func PersistStartMenuIconSetting(configPath string, enabled bool) error {
	if strings.TrimSpace(configPath) == "" || IsPrivateSession() {
		return nil
	}
	cfgMap, err := LoadConfigFromFile(configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		cfgMap = defaultConfigMap()
	}
	cfgMap["StartMenuIcon"] = strconv.FormatBool(enabled)
	return SaveConfigToFile(configPath, cfgMap)
}

// VimKeysEnabled reports whether selection menus should use vim-style motions.
func VimKeysEnabled(config *KaidyConfig) bool {
	if config != nil {
		return config.VimKeys
	}
	if cfg := GetGlobalConfig(); cfg != nil {
		return cfg.VimKeys
	}
	return false
}

var globalConfig atomic.Pointer[KaidyConfig]

func SetGlobalConfig(config *KaidyConfig) {
	globalConfig.Store(config)
}

func GetGlobalConfig() *KaidyConfig {
	return globalConfig.Load()
}

// NormalizeProviderOrderMode returns "manual" when configured manually, otherwise "auto".
func NormalizeProviderOrderMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "manual") {
		return "manual"
	}
	return "auto"
}

// NormalizeAnimeNameLanguage returns "romaji" if selected, otherwise "english".
func NormalizeAnimeNameLanguage(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "romaji") {
		return "romaji"
	}
	return "english"
}

func useEnglishAnimeNames(config *KaidyConfig) bool {
	return config == nil || NormalizeAnimeNameLanguage(config.AnimeNameLanguage) == "english"
}

// Helper function to parse string array from config
func parseStringArray(value string) []string {
	value = strings.TrimSpace(value)
	var parsed []string
	if err := json.Unmarshal([]byte(value), &parsed); err == nil {
		result := make([]string, 0, len(parsed))
		for _, part := range parsed {
			part = strings.TrimSpace(part)
			if part != "" {
				result = append(result, part)
			}
		}
		return result
	}

	// Remove brackets and split by comma
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	if value == "" {
		return nil
	}

	// Split by comma and trim spaces and quotes from each element
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		// Trim spaces and quotes
		part = strings.TrimSpace(part)
		part = strings.Trim(part, "\"")
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

var GlobalConfigPath string

func persistSubStylePreference(style string) error {
	style = strings.ToLower(strings.TrimSpace(style))
	if style != "soft" && style != "hard" {
		return nil
	}
	if cfg := GetGlobalConfig(); cfg != nil {
		cfg.SubStyle = style
	}
	if strings.TrimSpace(GlobalConfigPath) == "" {
		return nil
	}
	configMap, err := LoadConfigFromFile(GlobalConfigPath)
	if err != nil {
		return err
	}
	configMap["SubStyle"] = style
	return SaveConfigToFile(GlobalConfigPath, configMap)
}

// LoadConfig reads or creates the config file, adds missing fields, and returns the populated KaidyConfig struct
func LoadConfig(configPath string) (KaidyConfig, error) {
	configPath = os.ExpandEnv(configPath) // Substitute environment variables like $HOME
	GlobalConfigPath = configPath
	createdConfig := false

	// Check if config file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// Create the config file with default values if it doesn't exist
		KaidyOut("Config file not found. Creating default config...")
		if err := createDefaultConfig(configPath); err != nil {
			return KaidyConfig{}, fmt.Errorf("error creating default config file: %v", err)
		}
		createdConfig = true
	}

	// Load the config from file
	configMap, err := LoadConfigFromFile(configPath)
	if err != nil {
		return KaidyConfig{}, fmt.Errorf("error loading config file: %v", err)
	}

	// Check AddMissingOptions setting first
	addMissing := true
	if val, exists := configMap["AddMissingOptions"]; exists {
		if parsed, parseErr := strconv.ParseBool(val); parseErr == nil {
			addMissing = parsed
		}
	}

	_, hadTrackingRemote := configMap["TrackingRemote"]
	_, hadTrackingConfigured := configMap["TrackingConfigured"]
	legacyConfig := !createdConfig && !hadTrackingRemote && !hadTrackingConfigured

	// fileMap = keys actually present on disk.
	// workMap = file keys + in-memory defaults for PopulateConfig.
	fileMap := configMap
	workMap := make(map[string]string, len(fileMap)+len(defaultConfigMap()))
	for key, value := range fileMap {
		workMap[key] = value
	}
	for key, defaultValue := range defaultConfigMap() {
		if _, exists := workMap[key]; !exists {
			workMap[key] = defaultValue
		}
	}

	// One-time legacy tracking migration: only touch tracking keys on disk.
	updated := false
	if legacyConfig {
		fileMap["TrackingLocal"] = "true"
		fileMap["TrackingRemote"] = TrackingRemoteAniList
		fileMap["TrackingConfigured"] = "true"
		workMap["TrackingLocal"] = "true"
		workMap["TrackingRemote"] = TrackingRemoteAniList
		workMap["TrackingConfigured"] = "true"
		updated = true
	} else if !createdConfig && !hadTrackingConfigured && hadTrackingRemote && strings.TrimSpace(configMap["TrackingRemote"]) != "" {
		// Existing config already specifies a tracker; never force Setup Wizard again on upgrade.
		fileMap["TrackingConfigured"] = "true"
		workMap["TrackingConfigured"] = "true"
		updated = true
	}

	if providerValue, exists := fileMap["Provider"]; exists {
		trimmedProv := strings.TrimSpace(providerValue)
		var existingList []string
		alreadyJSONList := strings.HasPrefix(trimmedProv, "[") && json.Unmarshal([]byte(trimmedProv), &existingList) == nil && len(existingList) > 0
		if !alreadyJSONList {
			normalizedProviderValue := canonicalProviderConfigValue(providerValue)
			if normalizedProviderValue != providerValue {
				fileMap["Provider"] = normalizedProviderValue
				workMap["Provider"] = normalizedProviderValue
				updated = true
			}
		}
	}

	// New config keys are NOT bulk-appended here. Only MigrateOnVersionUpgrade
	// injects options registered in configOptionsIntroducedInVersion() for the
	// versions the user actually crossed — so sparse configs never get every
	// historical default dumped in on a normal launch.

	// Persist legacy tracking / provider-token normalize (rewrite only those cases).
	if addMissing && updated {
		if err := SaveConfigToFile(configPath, fileMap); err != nil {
			return KaidyConfig{}, fmt.Errorf("error saving updated config file: %v", err)
		}
	}

	// Populate the KaidyConfig struct from the complete (in-memory) work map
	config := PopulateConfig(workMap)
	normalizeTrackingConfig(&config)

	return config, nil
}

// Create a config file with default values in key=value format
// Ensure the directory exists before creating the file
func createDefaultConfig(path string) error {
	defaultConfig := defaultConfigMap()

	// Ensure the directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("error creating directory: %v", err)
	}

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("error creating file: %v", err)
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for key, value := range defaultConfig {
		line := fmt.Sprintf("%s=%s\n", key, value)
		if _, err := writer.WriteString(line); err != nil {
			return fmt.Errorf("error writing to file: %v", err)
		}
	}
	if err := writer.Flush(); err != nil {
		return fmt.Errorf("error flushing writer: %v", err)
	}
	return nil
}

var authenticateAniListWeb = authenticateWithBrowserContext

// authenticateWithBrowser performs OAuth authentication using browser
func authenticateWithBrowser(tokenPath string) (string, error) {
	return authenticateWithBrowserContext(context.Background(), tokenPath, false)
}

func authenticateWithBrowserContext(parentCtx context.Context, tokenPath string, force bool) (string, error) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 5*time.Minute)
	defer cancel()

	if force {
		clearStoredTokenFile(tokenPath)
	} else if token, err := loadToken(tokenPath); err == nil && isTokenValid(token) {
		// Try to load existing token first
		return token.AccessToken, nil
	}

	// Start local server to handle OAuth callback
	callbackCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", anilistServerPort),
		Handler: mux,
	}

	// Handle OAuth callback - for authorization code grant, code comes in query params
	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		errorParam := r.URL.Query().Get("error")

		w.Header().Set("Content-Type", "text/html")

		if errorParam != "" {
			w.WriteHeader(http.StatusBadRequest)
			html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
    <title>Kaidy Authentication</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 50px; text-align: center; background: #1a1a1a; color: white; }
        .error { color: #f44336; font-size: 18px; margin-bottom: 20px; }
    </style>
</head>
<body>
    <div class="error">Authentication failed: %s</div>
    <p>You can close this window and try again.</p>
</body>
</html>`, errorParam)
			fmt.Fprint(w, html)
			errCh <- fmt.Errorf("oauth error: %s", errorParam)
			return
		}

		if code == "" {
			w.WriteHeader(http.StatusBadRequest)
			html := `<!DOCTYPE html>
<html>
<head>
    <title>Kaidy Authentication</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 50px; text-align: center; background: #1a1a1a; color: white; }
        .error { color: #f44336; font-size: 18px; margin-bottom: 20px; }
    </style>
</head>
<body>
    <div class="error">No authorization code received</div>
    <p>You can close this window and try again.</p>
</body>
</html>`
			fmt.Fprint(w, html)
			errCh <- fmt.Errorf("no authorization code received")
			return
		}

		// Exchange authorization code for access token
		go func() {
			tokenURL := fmt.Sprintf("%s/token", anilistOAuthURL)
			data := url.Values{
				"grant_type":    {"authorization_code"},
				"client_id":     {anilistClientID},
				"client_secret": {anilistClientSecret},
				"redirect_uri":  {anilistRedirectURI},
				"code":          {code},
			}

			resp, err := sharedHTTPClient.PostForm(tokenURL, data)
			if err != nil {
				errCh <- fmt.Errorf("failed to exchange code for token: %w", err)
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				errCh <- fmt.Errorf("token exchange failed with status: %d", resp.StatusCode)
				return
			}

			var tokenResponse struct {
				AccessToken string `json:"access_token"`
				TokenType   string `json:"token_type"`
				ExpiresIn   int    `json:"expires_in"`
			}

			if err := json.NewDecoder(resp.Body).Decode(&tokenResponse); err != nil {
				errCh <- fmt.Errorf("failed to parse token response: %w", err)
				return
			}

			if tokenResponse.AccessToken == "" {
				errCh <- fmt.Errorf("no access token in response")
				return
			}

			callbackCh <- tokenResponse.AccessToken
		}()

		// Show success page immediately
		html := `<!DOCTYPE html>
<html>
<head>
    <title>Kaidy Authentication</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 50px; text-align: center; background: #1a1a1a; color: white; }
        .loading { color: #2196F3; font-size: 18px; margin-bottom: 20px; }
    </style>
</head>
<body>
    <div class="loading">Processing authentication...</div>
    <p>Exchanging authorization code for token. You can close this window.</p>
</body>
</html>`
		fmt.Fprint(w, html)
	})

	// Start server in background
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("failed to start server: %w", err)
		}
	}()
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shutdownCancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	// Give server a moment to start
	time.Sleep(100 * time.Millisecond)

	// Open browser for authentication using Authorization Code Grant flow (response_type=code)
	authURL := fmt.Sprintf("%s/authorize?client_id=%s&redirect_uri=%s&response_type=code",
		anilistOAuthURL,
		anilistClientID,
		url.QueryEscape(anilistRedirectURI))

	fmt.Println("Opening browser for AniList authentication...")
	fmt.Printf("If the browser doesn't open automatically, visit: %s\n", authURL)

	if err := browser.OpenURL(authURL); err != nil {
		fmt.Printf("Failed to open browser automatically: %v\n", err)
		fmt.Println("Please copy and paste the URL above into your browser")
	}

	// Wait for token
	var accessToken string
	select {
	case accessToken = <-callbackCh:
	case err := <-errCh:
		return "", fmt.Errorf("authentication failed: %w", err)
	case <-ctx.Done():
		return "", fmt.Errorf("authentication timeout after 5 minutes")
	}

	// Create token object and save
	token := &AnilistToken{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   31536000, // AniList tokens are valid for 1 year
		ExpiresAt:   time.Now().Add(365 * 24 * time.Hour),
	}

	// Save token to file
	if err := saveToken(tokenPath, token); err != nil {
		return "", fmt.Errorf("failed to save token: %w", err)
	}

	fmt.Println("Authentication successful!")
	return token.AccessToken, nil
}

// loadToken loads the token from the token file (decrypting AES-256-GCM envelopes transparently).
func loadToken(tokenPath string) (*AnilistToken, error) {
	raw, err := os.ReadFile(tokenPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read token file: %w", err)
	}

	data, _, err := decryptTokenBytes(tokenPath, raw)
	if err != nil {
		return nil, err
	}

	var token AnilistToken
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, fmt.Errorf("failed to parse token file: %w", err)
	}

	return &token, nil
}

// saveToken encrypts and atomically saves the token to the token file.
func saveToken(tokenPath string, token *AnilistToken) error {
	data, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("failed to marshal token: %w", err)
	}

	encrypted, err := encryptTokenBytes(tokenPath, data)
	if err != nil {
		return fmt.Errorf("failed to encrypt token: %w", err)
	}

	return writeFileAtomic(tokenPath, encrypted, 0o600)
}

// isTokenValid checks if the token is still valid
func isTokenValid(token *AnilistToken) bool {
	return token != nil && token.AccessToken != "" && time.Now().Before(token.ExpiresAt)
}

// GetTokenFromFile loads the token from the token file (supports encrypted envelopes, plaintext JSON, and legacy plain text).
// Plaintext JSON tokens are transparently migrated to encrypted storage on read.
func GetTokenFromFile(tokenPath string) (string, error) {
	raw, err := os.ReadFile(tokenPath)
	if err != nil {
		return "", fmt.Errorf("failed to read token from file: %w", err)
	}

	data, wasEncrypted, err := decryptTokenBytes(tokenPath, raw)
	if err != nil {
		return "", err
	}

	// Try to parse as JSON first (new format)
	var token AnilistToken
	if err := json.Unmarshal(data, &token); err == nil {
		if isTokenValid(&token) {
			if !wasEncrypted {
				_ = saveToken(tokenPath, &token)
			}
			return token.AccessToken, nil
		}
		return "", fmt.Errorf("token has expired")
	}

	// Fall back to plain text format (old format)
	plainToken := strings.TrimSpace(string(data))
	if plainToken == "" {
		return "", fmt.Errorf("empty token file")
	}

	return plainToken, nil
}

func ChangeToken(config *KaidyConfig, user *User) {
	var err error
	tokenPath := filepath.Join(os.ExpandEnv(config.StoragePath), "anilist_token.json")

	// Try browser-based OAuth first
	fmt.Println("Starting browser-based authentication...")
	user.Token, err = authenticateWithBrowser(tokenPath)
	if err != nil {
		Log("Browser authentication failed: " + err.Error())
		fmt.Printf("Browser authentication failed: %v\n", err)
		fmt.Println("Falling back to manual token entry...")

		// Simple CLI fallback
		oauthURL := "https://anilist.co/api/v2/oauth/authorize?client_id=" + anilistClientID + "&response_type=token&redirect_uri=http://localhost:8000/oauth/callback"
		fmt.Println("Please visit:", oauthURL)
		tokenInput, tokErr := promptText(GetGlobalConfig(), "Paste your AniList access token from:\n"+oauthURL, false)
		if tokErr != nil {
			ExitKaidy(fmt.Errorf("no token provided: %w", tokErr))
		}
		user.Token = strings.TrimSpace(tokenInput)

		if user.Token == "" {
			ExitKaidy(fmt.Errorf("no token provided"))
		}

		// Save the manually entered token as JSON format
		token := &AnilistToken{
			AccessToken: user.Token,
			TokenType:   "Bearer",
			ExpiresIn:   31536000, // AniList tokens are valid for 1 year
			ExpiresAt:   time.Now().Add(365 * 24 * time.Hour),
		}

		if err := saveToken(tokenPath, token); err != nil {
			ExitKaidy(fmt.Errorf("failed to save token: %w", err))
		}
	}

	if user.Token == "" {
		ExitKaidy(fmt.Errorf("no token provided"))
	}

	fmt.Println("Token saved successfully!")
}

// LoadConfigFromFile loads config file from disk into a map (key=value format)
func LoadConfigFromFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	configMap := make(map[string]string)
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue // Skip empty lines and comments
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			configMap[key] = value
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return configMap, nil
}

// SaveConfigToFile atomically writes updated config map to disk in key=value format.
func SaveConfigToFile(path string, configMap map[string]string) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	keys := make([]string, 0, len(configMap))
	for key := range configMap {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	tmp, err := os.CreateTemp(dir, ".kaidy.conf-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	writer := bufio.NewWriter(tmp)
	for _, key := range keys {
		line := fmt.Sprintf("%s=%s\n", key, configMap[key])
		if _, err := writer.WriteString(line); err != nil {
			return err
		}
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// PopulateConfig populates the KaidyConfig struct from a map
func PopulateConfig(configMap map[string]string) KaidyConfig {
	config := KaidyConfig{}
	configValue := reflect.ValueOf(&config).Elem()
	defaults := defaultConfigMap()

	for i := 0; i < configValue.NumField(); i++ {
		field := configValue.Type().Field(i)
		tag := field.Tag.Get("config")

		value, exists := configMap[tag]
		if !exists || value == "" {
			value = defaults[tag]
		}
		fieldValue := configValue.FieldByName(field.Name)

		if fieldValue.CanSet() {
			switch fieldValue.Kind() {
			case reflect.String:
				fieldValue.SetString(value)
			case reflect.Int:
				intVal, err := strconv.Atoi(value)
				if err != nil {
					intVal, _ = strconv.Atoi(defaults[tag])
				}
				fieldValue.SetInt(int64(intVal))
			case reflect.Bool:
				boolVal, err := strconv.ParseBool(value)
				if err != nil {
					boolVal, _ = strconv.ParseBool(defaults[tag])
				}
				fieldValue.SetBool(boolVal)
			}
		}
	}

	// Handle MpvArgs specially
	if mpvArgs, exists := configMap["MpvArgs"]; exists {
		config.MpvArgs = parseStringArray(mpvArgs)
	}

	// Validate PercentageToMarkComplete range (0-100)
	if config.PercentageToMarkComplete < 0 {
		config.PercentageToMarkComplete = 0
	} else if config.PercentageToMarkComplete > 100 {
		config.PercentageToMarkComplete = 100
	}

	if config.MpvPlaybackStartTimeout <= 0 {
		config.MpvPlaybackStartTimeout = DefaultMpvPlaybackStartTimeout
	} else if config.MpvPlaybackStartTimeout > maxMpvPlaybackStartTimeout {
		config.MpvPlaybackStartTimeout = maxMpvPlaybackStartTimeout
	}

	if strings.TrimSpace(configMap["DefaultMode"]) == "" {
		if config.RofiSelection {
			config.DefaultMode = "rofi"
		} else if config.ClassicTUI {
			config.DefaultMode = "classic"
		} else {
			config.DefaultMode = "tui"
		}
	} else {
		config.DefaultMode = NormalizeDefaultMode(config.DefaultMode)
		switch config.DefaultMode {
		case "web":
			config.WebUI = true
			config.RofiSelection = false
			config.ClassicTUI = false
		case "rofi":
			config.WebUI = false
			config.RofiSelection = true
			config.ClassicTUI = false
		case "classic":
			config.WebUI = false
			config.RofiSelection = false
			config.ClassicTUI = true
		default:
			config.WebUI = false
			config.RofiSelection = false
			config.ClassicTUI = false
		}
	}

	return config
}

func normalizeRemoteTracker(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "none", "disabled", "off", "local":
		return TrackingRemoteNone
	case "anilist", "ani-list":
		return TrackingRemoteAniList
	case "myanimelist", "my_anime_list", "my-anime-list", "mal":
		return TrackingRemoteMyAnimeList
	case "anilist+myanimelist", "anilist,myanimelist", "myanimelist+anilist", "myanimelist,anilist", "both", "dual":
		return TrackingRemoteBoth
	default:
		return ""
	}
}

func normalizeTrackingConfig(config *KaidyConfig) {
	if config == nil {
		return
	}

	remote := normalizeRemoteTracker(config.TrackingRemote)
	if remote == "" {
		config.TrackingConfigured = false
		remote = TrackingRemoteAniList
	}

	config.TrackingRemote = remote
	config.TrackingLocal = true
}

// NormalizeMetadataSource normalizes MetadataSource config values into "auto", "anilist", or "myanimelist".
func NormalizeMetadataSource(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "al", "anilist":
		return "anilist"
	case "mal", "myanimelist":
		return "myanimelist"
	default:
		return "auto"
	}
}

// EffectiveMetadataSource resolves the metadata & synopsis source ("anilist" or "myanimelist"),
// defaulting to whichever tracker the user is signed into when set to "auto".
func EffectiveMetadataSource(config *KaidyConfig) string {
	if config != nil {
		switch NormalizeMetadataSource(config.MetadataSource) {
		case "anilist":
			return "anilist"
		case "myanimelist":
			return "myanimelist"
		}
		if normalizeRemoteTracker(config.TrackingRemote) == TrackingRemoteMyAnimeList {
			return "myanimelist"
		}
	}
	return "anilist"
}

// NormalizeUIScale normalizes UIScale into "compact", "normal", or "large".
func NormalizeUIScale(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "compact", "small":
		return "compact"
	case "large", "big":
		return "large"
	default:
		return "normal"
	}
}

// NormalizeDefaultMode normalizes DefaultMode into "tui", "web", "rofi", or "classic".
func NormalizeDefaultMode(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "web", "webui":
		return "web"
	case "rofi":
		return "rofi"
	case "classic":
		return "classic"
	default:
		return "tui"
	}
}

func getOrderedCategories(userKaidyConfig *KaidyConfig) []SelectionOption {
	// Define the default categories and all available labels
	defaultOrder := []string{"CURRENT", "ALL", "UNTRACKED", "UPDATE", "REMAP_PROVIDER", "CONTINUE_LAST", "TRACKER", "PROVIDER"}
	availableLabels := map[string]string{
		"CURRENT":        "Currently Watching",
		"ALL":            "Show All",
		"UNTRACKED":      "Untracked Watching",
		"UPDATE":         "Update (Episode, Status, Score)",
		"REMAP_PROVIDER": "Remap Provider",
		"CONTINUE_LAST":  "Continue Last Session",
		"PLANNING":       "Plan to Watch",
		"COMPLETED":      "Completed",
		"PAUSED":         "Paused",
		"DROPPED":        "Dropped",
		"REWATCHING":     "Rewatching",
		"TRACKER":        "Change Tracker",
		"PROVIDER":       "Change Provider",
	}

	// Create ordered list to store final result
	finalOrder := make([]string, 0)
	seen := make(map[string]bool)

	// If no menu order specified, use default order
	if userKaidyConfig.MenuOrder == "" {
		finalOrder = defaultOrder
	} else {
		// Only show items explicitly specified by user
		menuItems := strings.Split(userKaidyConfig.MenuOrder, ",")
		for _, key := range menuItems {
			key = strings.TrimSpace(key)
			if _, exists := availableLabels[key]; exists && !seen[key] {
				finalOrder = append(finalOrder, key)
				seen[key] = true
			}
		}
	}

	// Create the final ordered slice of SelectionOptions
	if !seen["TRACKER"] {
		finalOrder = append(finalOrder, "TRACKER")
	}
	orderedCategories := make([]SelectionOption, 0, len(finalOrder))
	for _, key := range finalOrder {
		if !trackingCategoryEnabled(userKaidyConfig, key) {
			continue
		}
		orderedCategories = append(orderedCategories, SelectionOption{
			Key:   key,
			Label: availableLabels[key],
		})
	}

	return orderedCategories
}
