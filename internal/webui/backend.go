package webui

import (
	"context"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

// StreamOption represents one playable stream candidate returned by a provider.
type StreamOption struct {
	Label       string `json:"label"`
	URL         string `json:"url"`
	Referrer    string `json:"referrer,omitempty"`
	SubtitleURL string `json:"subtitleUrl,omitempty"`
	IsHLS       bool   `json:"isHls"`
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

	ContinueLast() (*tui.AnimeItem, int, bool)
	LoadSettings() tui.SettingsState
	SaveSettings(s tui.SettingsState) error
	LoadSources() tui.SourcesState
	DownloadManager() *downloader.Manager
	AllThemes() []ThemePalette
	Version() string
	AvailableUpdate() string
	PrivateMode() bool
}
