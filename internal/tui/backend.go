package tui

import (
	"context"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

// Backend decouples the Bubble Tea dashboard from Kaidy's core engine so the TUI
// stays cycle-free and 100% deterministically testable.
type Backend interface {
	LoadLibrary() LibrarySnapshot
	LibraryUpdates() <-chan LibrarySnapshot

	SearchTracked(ctx context.Context, query string) ([]AnimeItem, error)
	SearchProviders(ctx context.Context, query, mode string) ([]AnimeItem, error)
	Recommendations(ctx context.Context) (string, []AnimeItem)
	FetchEpisodes(ctx context.Context, item AnimeItem) (sub []EpisodeItem, dub []EpisodeItem, providerID, providerName string, err error)
	FetchDetails(ctx context.Context, item AnimeItem) (AnimeItem, error)

	UpdateProgress(ctx context.Context, item AnimeItem, newProgress int) error
	SaveTrackerEntry(ctx context.Context, upd TrackerEntryUpdate) error
	OpenInBrowser(item AnimeItem) error
	ContinueLast() (*AnimeItem, int, bool)
	StartTab() string

	LoadSettings() SettingsState
	SaveSettings(s SettingsState) error
	LoadSources() SourcesState
	SaveSources(s SourcesState) error
	ResetSourceStats() error
	ProbeWebSource(ctx context.Context, rawURL string) WebProbeResult

	DownloadManager() *downloader.Manager
	CoverRenderer() *cover.Renderer
	ThemeConfigDir() string
	Version() string
	AvailableUpdate() string
	UpdateNotices() <-chan string
	PrivateMode() bool
}
