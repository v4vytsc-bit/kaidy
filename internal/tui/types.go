package tui

import (
	"fmt"
	"strings"
)

// AnimeItem is the unified metadata record shown in Library, Browse, and InfoBox.
type AnimeItem struct {
	ID             string
	AnilistID      int
	MalID          int
	ProviderID     string
	ProviderName   string
	Title          string
	EnglishTitle   string
	RomajiTitle    string
	CoverURL       string
	Format         string
	Status         string
	Score          float64
	TotalEpisodes  int
	Progress       int
	HasNewEpisodes bool
	Genres         []string
	Description    string
	ListCategory   string
	Year           int
	IsTracked      bool
	Rewatching     bool
}

// DisplayTitle returns the preferred non-empty display title.
func (a AnimeItem) DisplayTitle() string {
	if s := strings.TrimSpace(a.Title); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.EnglishTitle); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.RomajiTitle); s != "" {
		return s
	}
	return "Unknown Anime"
}

// EpisodeItem represents a single selectable episode without fragile string parsing.
type EpisodeItem struct {
	Number int
	Label  string
	Mode   string // "sub" or "dub"
}

// DisplayLabel returns a clean human-readable episode label.
func (e EpisodeItem) DisplayLabel() string {
	lbl := strings.TrimSpace(e.Label)
	if lbl == "" {
		lbl = fmt.Sprintf("%d", e.Number)
	}
	return fmt.Sprintf("Episode %s", lbl)
}

// LibrarySnapshot holds categorized tracker lists for the Library tab.
type LibrarySnapshot struct {
	Watching      []AnimeItem
	Planning      []AnimeItem
	Completed     []AnimeItem
	Paused        []AnimeItem
	Dropped       []AnimeItem
	Rewatching    []AnimeItem
	TrackerLabel  string
	ProviderLabel string
}

// CategoryList returns the entries for a named category.
func (l LibrarySnapshot) CategoryList(cat string) []AnimeItem {
	switch cat {
	case "Watching":
		return l.Watching
	case "Planning":
		return l.Planning
	case "Completed":
		return l.Completed
	case "Paused":
		return l.Paused
	case "Dropped":
		return l.Dropped
	case "Rewatching":
		return l.Rewatching
	default:
		return l.Watching
	}
}

// SettingsState holds user-configurable options displayed on the Settings tab.
type SettingsState struct {
	SubOrDub                   string
	SubStyle                   string
	StreamQuality              string
	SkipOp                     bool
	SkipEd                     bool
	SkipFiller                 bool
	SkipRecap                  bool
	MpvEpisodePlaylist         bool
	ImageProtocol              string
	Theme                      string
	Provider                   string
	TrackingRemote             string
	VimKeys                    bool
	DiscordPresence            bool
	DownloadDir                string
	DownloadToWorkingDirectory bool
	StartMenuIcon              bool
}

// ActionKind identifies what host action the TUI exited to perform.
type ActionKind int

const (
	ActionQuit ActionKind = iota
	ActionPlay
	ActionRemapProvider
	ActionChangeTracker
	ActionSwitchClassic
	ActionSwitchRofi
)

// PlaybackRequest describes an episode the user wants to watch.
type PlaybackRequest struct {
	Anime     AnimeItem
	Episode   EpisodeItem
	Resume    bool
	Untracked bool
}

// ActionResult is returned by Run() when the user launches playback or a host flow.
type ActionResult struct {
	Kind     ActionKind
	Playback *PlaybackRequest
	Anime    *AnimeItem
}
