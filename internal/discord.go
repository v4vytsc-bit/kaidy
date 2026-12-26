package internal

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tr1xem/go-discordrpc/client"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

var discordMu sync.Mutex
var discordClient *client.Client
var isLoggedIn bool
var lastPausedState bool
var lastEpisodeNumber int
var lastAnimeTitle string
var lastUpdateTime time.Time
var lastForceUpdateTime time.Time
var discordSessionStart time.Time

func LoginClient(clientId string) error {
	discordMu.Lock()
	defer discordMu.Unlock()
	return loginClientLocked(clientId)
}

func loginClientLocked(clientId string) error {
	if discordClient != nil && isLoggedIn {
		return nil // Already logged in
	}
	clientId = tui.ResolveDiscordClientID(clientId)

	c := client.NewClient(clientId)
	if err := c.Login(); err != nil {
		discordClient = nil
		isLoggedIn = false
		return fmt.Errorf("login failed: %w", err)
	}

	discordClient = c
	isLoggedIn = true
	return nil
}

// ShouldBroadcastDiscordPresence reports whether Discord Rich Presence is allowed
// for the given config and anime (respecting private mode, DiscordPresence, and
// DiscordDisableAdult for 18+ / mature titles).
func ShouldBroadcastDiscordPresence(cfg *KaidyConfig, anime Anime) bool {
	if IsPrivateSession() {
		return false
	}
	if cfg != nil {
		if !cfg.DiscordPresence {
			return false
		}
		if cfg.DiscordDisableAdult && IsMatureAnime(anime) {
			return false
		}
	}
	return true
}

// LoadActiveDiscordRPCConfig loads Kaidy's editable DRP layout from the active config directory.
func LoadActiveDiscordRPCConfig() tui.DiscordRPCConfig {
	if strings.TrimSpace(GlobalConfigPath) == "" {
		return tui.DefaultDiscordRPCConfig()
	}
	return tui.LoadDiscordRPCConfig(filepath.Dir(GlobalConfigPath))
}

// BuildDiscordActivity converts Kaidy's anime playback state and editable DiscordRPCConfig
// into a ready go-discordrpc Activity payload, or returns (nil, false) when suppressed.
func BuildDiscordActivity(cfg *KaidyConfig, rpc tui.DiscordRPCConfig, anime Anime, isPaused bool, currentPosition, totalDuration int, now time.Time) (*client.Activity, bool) {
	if !ShouldBroadcastDiscordPresence(cfg, anime) {
		return nil, false
	}

	mode := "SUB"
	quality := "best"
	enabled := true
	disableAdult := false
	if cfg != nil {
		if strings.EqualFold(strings.TrimSpace(cfg.SubOrDub), "dub") {
			mode = "DUB"
		}
		if strings.TrimSpace(cfg.StreamQuality) != "" {
			quality = cfg.StreamQuality
		}
		enabled = cfg.DiscordPresence
		disableAdult = cfg.DiscordDisableAdult
	}

	card, ok := tui.BuildDiscordCard(rpc, tui.DiscordCardInput{
		Title:         GetAnimeName(anime),
		Episode:       anime.Ep.Number,
		TotalEpisodes: anime.TotalEpisodes,
		Mode:          mode,
		Quality:       quality,
		CoverURL:      anime.CoverImage,
		AnilistID:     anime.AnilistId,
		MalID:         anime.MalId,
		IsPaused:      isPaused,
		IsAdult:       IsMatureAnime(anime),
		PositionSec:   currentPosition,
		DurationSec:   totalDuration,
		Enabled:       enabled,
		DisableAdult:  disableAdult,
	})
	if !ok {
		return nil, false
	}

	var timestamps *client.Timestamps
	switch card.TimestampMode {
	case "episode":
		startTime := now.Add(-time.Duration(currentPosition) * time.Second)
		if !isPaused && totalDuration > 60 && totalDuration > currentPosition {
			remainingSeconds := totalDuration - currentPosition
			endTime := now.Add(time.Duration(remainingSeconds) * time.Second)
			timestamps = &client.Timestamps{
				Start: &startTime,
				End:   &endTime,
			}
		} else {
			timestamps = &client.Timestamps{
				Start: &startTime,
				End:   nil,
			}
		}
	case "session":
		start := discordSessionStart
		if start.IsZero() {
			start = now.Add(-time.Duration(currentPosition) * time.Second)
		}
		timestamps = &client.Timestamps{
			Start: &start,
			End:   nil,
		}
	default:
		timestamps = nil
	}

	var buttons []*client.Button
	for _, b := range card.Buttons {
		buttons = append(buttons, &client.Button{
			Label: b.Label,
			Url:   b.URL,
		})
	}

	return &client.Activity{
		Type:       3, // Watching
		Name:       card.Name,
		Details:    card.Details,
		State:      card.State,
		LargeImage: card.LargeImage,
		LargeText:  card.LargeText,
		SmallImage: card.SmallImage,
		SmallText:  card.SmallText,
		Timestamps: timestamps,
		Buttons:    buttons,
	}, true
}

func DiscordPresence(anime Anime, IsPaused bool, currentPosition int, totalDuration int, clientId string) error {
	return DiscordPresenceWithForce(anime, IsPaused, currentPosition, totalDuration, clientId, false)
}

func DiscordPresenceWithForce(anime Anime, IsPaused bool, currentPosition int, totalDuration int, clientId string, forceUpdate bool) error {
	discordMu.Lock()
	defer discordMu.Unlock()

	cfg := GetGlobalConfig()
	if !ShouldBroadcastDiscordPresence(cfg, anime) {
		_ = logoutClientLocked()
		return nil
	}

	now := time.Now()
	if discordSessionStart.IsZero() {
		discordSessionStart = now
	}
	rpcCfg := LoadActiveDiscordRPCConfig()
	act, ok := BuildDiscordActivity(cfg, rpcCfg, anime, IsPaused, currentPosition, totalDuration, now)
	if !ok || act == nil {
		_ = logoutClientLocked()
		return nil
	}

	// Ensure client is logged in
	if discordClient == nil || !isLoggedIn {
		if err := loginClientLocked(clientId); err != nil {
			return err
		}
	}

	currentAnimeTitle := GetAnimeName(anime)
	shouldUpdate := false

	if lastForceUpdateTime.IsZero() || time.Since(lastForceUpdateTime) >= 2*time.Minute {
		shouldUpdate = true
		lastForceUpdateTime = now
	}

	if lastUpdateTime.IsZero() ||
		lastPausedState != IsPaused ||
		lastEpisodeNumber != anime.Ep.Number ||
		lastAnimeTitle != currentAnimeTitle ||
		forceUpdate {
		shouldUpdate = true
	}

	if !shouldUpdate {
		return nil // Skip update
	}

	if err := discordClient.SetActivity(*act); err != nil {
		// Socket may have dropped or Discord restarted: reset and retry login once.
		discordClient = nil
		isLoggedIn = false
		if loginErr := loginClientLocked(clientId); loginErr != nil {
			return fmt.Errorf("failed to set Discord activity: %w (reconnect failed: %v)", err, loginErr)
		}
		if retryErr := discordClient.SetActivity(*act); retryErr != nil {
			discordClient = nil
			isLoggedIn = false
			return fmt.Errorf("failed to set Discord activity: %w", retryErr)
		}
	}

	lastPausedState = IsPaused
	lastEpisodeNumber = anime.Ep.Number
	lastAnimeTitle = currentAnimeTitle
	lastUpdateTime = now
	return nil
}

func LogoutClient() error {
	discordMu.Lock()
	defer discordMu.Unlock()
	return logoutClientLocked()
}

func logoutClientLocked() error {
	discordSessionStart = time.Time{}
	lastUpdateTime = time.Time{}
	lastForceUpdateTime = time.Time{}
	if discordClient != nil && isLoggedIn {
		if err := discordClient.Logout(); err != nil {
			isLoggedIn = false
			discordClient = nil
			return fmt.Errorf("logout failed: %w", err)
		}
		isLoggedIn = false
		discordClient = nil
	}
	return nil
}

func FormatTime(seconds int) string {
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	remainingSeconds := seconds % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, remainingSeconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, remainingSeconds)
}

func ConvertSecondsToMinutes(seconds int) int {
	return seconds / 60
}
