package webui

import (
	"context"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

// StreamOption represents one playable stream candidate returned by a provider.
type StreamOption struct {
	Label            string `json:"label"`
	URL              string `json:"url"`
	Referrer         string `json:"referrer,omitempty"`
	UserAgent        string `json:"-"`
	Cookie           string `json:"-"`
	SubtitleURL      string `json:"subtitleUrl,omitempty"`
	SubtitleReferrer string `json:"subtitleReferrer,omitempty"`
	IsHLS            bool   `json:"isHls"`
}

// ResolvedPlayback holds all playable streams and hints for one episode.
type ResolvedPlayback struct {
	ProviderID   string         `json:"providerId"`
	ProviderName string         `json:"providerName"`
	Mode         string         `json:"mode"`
	Episode      int            `json:"episode"`
	Streams      []StreamOption `json:"streams"`
	SelectedIdx  int            `json:"selectedIdx"`
}

// SkipInterval represents an AniSkip OP/ED window in seconds.
type SkipInterval struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// SkipTimes holds optional opening and ending skip ranges.
type SkipTimes struct {
	Op *SkipInterval `json:"op,omitempty"`
	Ed *SkipInterval `json:"ed,omitempty"`
}

// ThemePalette describes one of Kaidy's 18 built-in themes for CSS rendering.
type ThemePalette struct {
	Name     string `json:"name"`
	Mode     string `json:"mode"` // "dark" or "light"
	Bg       string `json:"bg"`
	Surface  string `json:"surface"`
	Surface2 string `json:"surface2"`
	Border   string `json:"border"`
	Text     string `json:"text"`
	Muted    string `json:"muted"`
	Accent   string `json:"accent"`
	Accent2  string `json:"accent2"`
	AccentFg string `json:"accentFg"`
	BadgeNew string `json:"badgeNew"`
	BadgeSub string `json:"badgeSub"`
	BadgeDub string `json:"badgeDub"`
	Success  string `json:"success"`
	Warning  string `json:"warning"`
	Error    string `json:"error"`
}

// PlayExternalRequest asks Kaidy to launch the user's configured external player (mpv/vlc/iina).
type PlayExternalRequest struct {
	Anime   tui.AnimeItem `json:"anime"`
	Episode int           `json:"episode"`
	Mode    string        `json:"mode"`
}

// TrackerStatus summarizes the active tracker mode, account connection state, and sync options.
// Secrets are never exposed; only presence booleans are returned.
type TrackerStatus struct {
	Mode                  string `json:"mode"`
	DisplayName           string `json:"displayName"`
	PrivateMode           bool   `json:"privateMode"`
	PrivateTrackingRemote string `json:"privateTrackingRemote"`
	AniListConnected      bool   `json:"aniListConnected"`
	MyAnimeListConnected  bool   `json:"myAnimeListConnected"`
	HasMALClientID        bool   `json:"hasMalClientId"`
	MALClientID           string `json:"malClientId,omitempty"`
	HasMALClientSecret    bool   `json:"hasMalClientSecret"`
	CanCrossSync          bool   `json:"canCrossSync"`
	PendingMALAuth        bool   `json:"pendingMalAuth"`
	NeedsAuth             bool   `json:"needsAuth"`
}

// TrackerConfigUpdate updates tracking mode, private tracker preference, and optional MAL credentials.
type TrackerConfigUpdate struct {
	Mode                  string `json:"mode"`
	PrivateTrackingRemote string `json:"privateTrackingRemote"`
	MALClientID           string `json:"malClientId"`
	MALClientSecret       string `json:"malClientSecret"`
	UpdateMALCreds        bool   `json:"updateMalCreds"`
	ClearMALSecret        bool   `json:"clearMalSecret"`
}

// TrackerConnectRequest starts or finishes a non-interactive browser OAuth sign-in.
type TrackerConnectRequest struct {
	Provider        string `json:"provider"`
	Force           bool   `json:"force"`
	MALClientID     string `json:"malClientId"`
	MALClientSecret string `json:"malClientSecret"`
	CallbackInput   string `json:"callbackInput"`
}

// TrackerSyncResult describes the outcome of a tracker refresh or cross-sync action.
type TrackerSyncResult struct {
	Action     string        `json:"action"`
	Message    string        `json:"message"`
	BackupPath string        `json:"backupPath,omitempty"`
	Status     TrackerStatus `json:"status"`
}

// Backend connects the embedded Web UI server to Kaidy's core engine.
type Backend interface {
	LoadLibrary() tui.LibrarySnapshot
	Recommendations(ctx context.Context) (string, []tui.AnimeItem)
	SearchTracked(ctx context.Context, query string) ([]tui.AnimeItem, error)
	SearchProviders(ctx context.Context, query, mode string) ([]tui.AnimeItem, error)
	FetchEpisodes(ctx context.Context, item tui.AnimeItem) (sub []tui.EpisodeItem, dub []tui.EpisodeItem, providerID, providerName string, err error)
	FetchDetails(ctx context.Context, item tui.AnimeItem) (tui.AnimeItem, error)

	ResolveEpisodePlayback(ctx context.Context, item tui.AnimeItem, episode int, mode, quality string) (ResolvedPlayback, error)
	FetchAniSkip(ctx context.Context, malID, anilistID, episode int) SkipTimes
	LaunchExternalPlayer(req PlayExternalRequest) (string, error)
	UpdateProgress(ctx context.Context, item tui.AnimeItem, newProgress int) error
	SaveTrackerEntry(ctx context.Context, upd tui.TrackerEntryUpdate) error
	UpdateWatchingPresence(title string, episode, total int, coverURL string, anilistID, malID int)
	ClearWatchingPresence()

	LoadTrackerStatus() TrackerStatus
	UpdateTrackerConfig(ctx context.Context, req TrackerConfigUpdate) (TrackerStatus, string, error)
	ConnectTracker(ctx context.Context, req TrackerConnectRequest) (TrackerStatus, string, error)
	DisconnectTracker(ctx context.Context, provider string) (TrackerStatus, string, error)
	SyncTrackers(ctx context.Context, action string) (TrackerSyncResult, error)

	ContinueLast() (*tui.AnimeItem, int, bool)
	LoadSettings() tui.SettingsState
	SaveSettings(s tui.SettingsState) error
	LoadSources() tui.SourcesState
	SaveSources(s tui.SourcesState) error
	ResetSourceStats() error
	ProbeWebSource(ctx context.Context, rawURL string) tui.WebProbeResult
	DownloadManager() *downloader.Manager
	AllThemes() []ThemePalette
	Version() string
	AvailableUpdate() string
	PrivateMode() bool
}
