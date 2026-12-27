package tui

import (
	"fmt"
	"strings"
	"time"
)

// DateValue represents a tracker FuzzyDate without coupling TUI to internal structs.
type DateValue struct {
	Year  int
	Month int
	Day   int
}

// IsZero reports whether all date fields are unset.
func (d DateValue) IsZero() bool {
	return d.Year == 0 && d.Month == 0 && d.Day == 0
}

// String formats DateValue as YYYY-MM-DD or "Not set".
func (d DateValue) String() string {
	if d.IsZero() {
		return "Not set"
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

// TodayDate returns today's local calendar date as a DateValue.
func TodayDate() DateValue {
	now := time.Now()
	return DateValue{Year: now.Year(), Month: int(now.Month()), Day: now.Day()}
}

// RelatedAnime represents a linked sequel, prequel, spin-off, OVA, movie, etc.
type RelatedAnime struct {
	RelationType  string
	AnilistID     int
	MalID         int
	Title         string
	EnglishTitle  string
	RomajiTitle   string
	Format        string
	Status        string
	TotalEpisodes int
	Year          int
	Score         float64
	CoverURL      string
}

// DisplayTitle returns the title matching lang ("english" or "romaji"), falling back gracefully.
func (r RelatedAnime) DisplayTitle(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), "romaji") {
		for _, cand := range []string{r.RomajiTitle, r.Title, r.EnglishTitle} {
			if s := strings.TrimSpace(cand); s != "" {
				return s
			}
		}
		return "Unknown Anime"
	}
	for _, cand := range []string{r.EnglishTitle, r.Title, r.RomajiTitle} {
		if s := strings.TrimSpace(cand); s != "" {
			return s
		}
	}
	return "Unknown Anime"
}

// UnreleasedStatusLabel returns "Upcoming" or "Cancelled" for unaired/cancelled anime statuses.
func UnreleasedStatusLabel(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CANCELLED":
		return "Cancelled"
	case "NOT_YET_RELEASED", "NOT YET AIRED":
		return "Upcoming"
	default:
		return ""
	}
}

// IsUnreleasedStatus reports whether an anime has not yet released or was cancelled.
func IsUnreleasedStatus(status string) bool {
	return UnreleasedStatusLabel(status) != ""
}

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
	Rating         string
	ListStatus     string
	Score          float64
	CommunityScore float64
	MetaSource     string
	TotalEpisodes  int
	Progress       int
	ResumeEpisode  int
	ResumeSeconds  int
	Repeat         int
	StartedAt      DateValue
	CompletedAt    DateValue
	HasNewEpisodes bool
	Genres         []string
	Studios        []string
	Season         string
	Rank           int
	Description    string
	Related        []RelatedAnime
	ListCategory   string
	Year           int
	IsAdult        bool
	IsTracked      bool
	Rewatching     bool
	DetailsLoaded  bool
}

// TrackerEntryUpdate describes a full entry edit saved to AniList / MyAnimeList / local history.
type TrackerEntryUpdate struct {
	AnilistID     int
	MalID         int
	Title         string
	Status        string
	Progress      int
	TotalEpisodes int
	Score         float64
	Repeat        int
	StartedAt     DateValue
	CompletedAt   DateValue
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

// DisplayTitleFor returns the title matching lang ("english" or "romaji"), falling back gracefully.
func (a AnimeItem) DisplayTitleFor(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), "romaji") {
		for _, cand := range []string{a.RomajiTitle, a.Title, a.EnglishTitle} {
			if s := strings.TrimSpace(cand); s != "" {
				return s
			}
		}
		return "Unknown Anime"
	}
	for _, cand := range []string{a.EnglishTitle, a.Title, a.RomajiTitle} {
		if s := strings.TrimSpace(cand); s != "" {
			return s
		}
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
	Player                     string
	SubOrDub                   string
	SubStyle                   string
	SubsLanguage               string
	NextEpisodePrompt          bool
	StreamQuality              string
	SkipOp                     bool
	SkipEd                     bool
	SkipFiller                 bool
	SkipRecap                  bool
	MpvEpisodePlaylist         bool
	ImageProtocol              string
	MetadataSource             string
	AnimeNameLanguage          string
	Theme                      string
	Provider                   string
	TrackingRemote             string
	PrivateTrackingRemote      string
	StartTab                   string
	DefaultMode                string
	VimKeys                    bool
	DiscordPresence            bool
	DiscordDisableAdult        bool
	DiscordClientId            string
	DiscordPreset              string
	HideMatureContent            bool
	HideRestrictedCovers         bool
	DisableDubSubtitles          bool
	NoSaveCustomSourcesInPrivate bool
	UIScale                      string
	DownloadDir                string
	DownloadToWorkingDirectory bool
	StartMenuIcon              bool
	PercentageToMarkComplete   int
	MpvPlaybackStartTimeout    int
	MpvArgs                    string
	ScoreOnCompletion          bool
	SaveMpvSpeed               bool
	ShowNewEpisodes            bool
	CheckUpdates               bool
	ProviderOrderMode          string
	LowEndMode                 bool
	SearchSort                 string
	SearchBackend              string
	SkipSourceVerify           bool
}

// SourceEntry describes one built-in or user-defined streaming source and its runtime telemetry.
type SourceEntry struct {
	Name         string
	Enabled      bool
	Custom       bool
	Temporary    bool
	Type         string // "consumet", "web", or "command" (for custom sources)
	BaseURL      string
	Command      string
	Referrer     string
	SearchPath   string
	SearchParam  string
	TokenEnv     string
	AvgLatencyMs int64
	Successes    int
	Failures     int
	ConsecFails  int
	SuccessRate  int
	Healthy      bool
}

// WebProbeSample summarizes one anime verified during a website source test.
type WebProbeSample struct {
	Title    string
	URL      string
	Episodes int
}

// WebProbeResult reports whether a website URL is low-security and scrapable for 5+ anime & episodes.
type WebProbeResult struct {
	OK          bool
	URL         string
	BaseURL     string
	Name        string
	Reason      string
	SearchPath  string
	SearchParam string
	Samples     []WebProbeSample
}

// SourcesState captures Smart/Manual ordering mode and the current ordered source list.
type SourcesState struct {
	OrderMode                    string // "auto" or "manual"
	Sources                      []SourceEntry
	NoSaveCustomSourcesInPrivate bool
	PrivateMode                  bool
	SessionOnly                  bool // when true, apply source toggles/order/customs in memory only for this session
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
	ActionRunSetup
)

// PlaybackRequest describes an episode the user wants to watch.
type PlaybackRequest struct {
	Anime     AnimeItem
	Episode   EpisodeItem
	Resume    bool
	Untracked bool
}

// ViewSnapshot captures lightweight dashboard navigation state (without buffers or backend handles)
// so returning via Post-Playback "Back" restores the previous Library or Watch search page cleanly.
type ViewSnapshot struct {
	ActiveTab      Tab
	LibCatIdx      int
	LibCursor      int
	LibFilter      string
	SearchQuery    string
	SearchProvider bool
	SearchResults  []AnimeItem
	TableCursor    int
	SubEpisodes    []EpisodeItem
	DubEpisodes    []EpisodeItem
	SubCursor      int
	DubCursor      int
	BrowseFocus    BrowseFocus
	SelectedAnime  *AnimeItem
}

// BackLabel returns a concise label describing the page ViewSnapshot returns to.
func (s *ViewSnapshot) BackLabel() string {
	if s == nil {
		return ""
	}
	if s.ActiveTab == TabLibrary {
		return "Library"
	}
	if s.ActiveTab == TabBrowse {
		if q := strings.TrimSpace(s.SearchQuery); q != "" {
			return fmt.Sprintf("Search: %s", truncateRunes(q, 24))
		}
		return "Watch"
	}
	return ""
}

// ActionResult is returned by Run() when the user launches playback or a host flow.
type ActionResult struct {
	Kind       ActionKind
	Playback   *PlaybackRequest
	Anime      *AnimeItem
	ReturnView *ViewSnapshot
}
