package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/v4vytsc-bit/kaidy/internal/desktop"
	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

// TUIBridge adapts Kaidy's core engine (trackers, 10-provider stack, history,
// config, downloader, cover cache) to the cycle-free internal/tui.Backend interface.
type TUIBridge struct {
	config         *KaidyConfig
	configPath     string
	user           *User
	databaseAnimes *[]Anime
	version        string

	dlManager *downloader.Manager
	covers    *cover.Renderer
	libCh     chan tui.LibrarySnapshot
	closeOnce sync.Once
	done      chan struct{}
}

// NewTUIBridge constructs a TUIBridge and wires live library refresh + downloader.
func NewTUIBridge(config *KaidyConfig, configPath string, user *User, databaseAnimes *[]Anime, version string) *TUIBridge {
	home, _ := os.UserHomeDir()
	cacheDir := filepath.Join(home, ".cache", "kaidy", "images")

	b := &TUIBridge{
		config:         config,
		configPath:     configPath,
		user:           user,
		databaseAnimes: databaseAnimes,
		version:        version,
		covers:         cover.NewRenderer(cacheDir, sharedHTTPClient),
		done:           make(chan struct{}),
	}

	b.dlManager = downloader.NewManager(downloader.Options{
		BaseDir:   config.DownloadDir,
		ToCWD:     config.DownloadToWorkingDirectory,
		UseFFmpeg: true,
		Resolve:   b.resolveStreamForDownload,
	})

	if user != nil && user.ListSync != nil {
		b.libCh = make(chan tui.LibrarySnapshot, 4)
		go b.forwardLibraryUpdates()
	}

	return b
}

// Close releases background resources (download worker, refresh forwarder).
func (b *TUIBridge) Close() {
	b.closeOnce.Do(func() {
		close(b.done)
		if b.dlManager != nil {
			b.dlManager.Close()
		}
	})
}

func (b *TUIBridge) forwardLibraryUpdates() {
	defer close(b.libCh)
	if b.user == nil || b.user.ListSync == nil {
		return
	}
	updates := b.user.ListSync.Updates()
	for {
		select {
		case <-b.done:
			return
		case list, ok := <-updates:
			if !ok {
				return
			}
			b.user.AnimeList = list
			snap := b.snapshotFromAnimeList(list)
			select {
			case b.libCh <- snap:
			default:
			}
		}
	}
}

func (b *TUIBridge) LoadLibrary() tui.LibrarySnapshot {
	if b.user == nil {
		return tui.LibrarySnapshot{}
	}
	list := b.user.AnimeList
	if b.user.ListSync != nil {
		list = b.user.ListSync.Current()
	}
	return b.snapshotFromAnimeList(list)
}

func (b *TUIBridge) LibraryUpdates() <-chan tui.LibrarySnapshot {
	return b.libCh
}

func (b *TUIBridge) snapshotFromAnimeList(list AnimeList) tui.LibrarySnapshot {
	historyByID := make(map[int]Anime)
	if b.databaseAnimes != nil {
		for _, a := range *b.databaseAnimes {
			if a.AnilistId > 0 {
				historyByID[a.AnilistId] = a
			}
		}
	}

	convert := func(entries []Entry, category string) []tui.AnimeItem {
		out := make([]tui.AnimeItem, 0, len(entries))
		for _, e := range entries {
			title := mediaDisplayTitle(e.Media, b.config)
			hasNew := b.config.ShowNewEpisodes &&
				e.Media.NextAiringEpisode != nil &&
				e.Media.NextAiringEpisode.Episode > e.Progress+1

			item := tui.AnimeItem{
				ID:             fmt.Sprintf("al:%d", e.Media.ID),
				AnilistID:      e.Media.ID,
				MalID:          e.Media.MalID,
				Title:          title,
				EnglishTitle:   e.Media.Title.English,
				RomajiTitle:    e.Media.Title.Romaji,
				CoverURL:       e.CoverImage,
				Format:         e.Media.Format,
				Status:         e.Media.Status,
				Score:          e.Score,
				TotalEpisodes:  e.Media.Episodes,
				Progress:       e.Progress,
				HasNewEpisodes: hasNew,
				ListCategory:   category,
				IsTracked:      true,
				Rewatching:     e.Status == "REPEATING",
			}
			if h, ok := historyByID[e.Media.ID]; ok {
				item.ProviderID = h.ProviderId
				item.ProviderName = h.ProviderName
			}
			out = append(out, item)
		}
		return out
	}

	return tui.LibrarySnapshot{
		Watching:      convert(list.Watching, "Watching"),
		Planning:      convert(list.Planning, "Planning"),
		Completed:     convert(list.Completed, "Completed"),
		Paused:        convert(list.Paused, "Paused"),
		Dropped:       convert(list.Dropped, "Dropped"),
		Rewatching:    convert(list.Rewatching, "Rewatching"),
		TrackerLabel:  RemoteTrackingDisplayName(b.config),
		ProviderLabel: strings.Join(ConfiguredProviderNames(b.config), ", "),
	}
}

type aniListRichSearchResponse struct {
	Data struct {
		Page struct {
			Media []aniListRichMedia `json:"media"`
		} `json:"Page"`
		Media *aniListRichMedia `json:"Media"`
	} `json:"data"`
}

type aniListRichMedia struct {
	ID           int      `json:"id"`
	IDMal        int      `json:"idMal"`
	Episodes     int      `json:"episodes"`
	Format       string   `json:"format"`
	Status       string   `json:"status"`
	AverageScore int      `json:"averageScore"`
	SeasonYear   int      `json:"seasonYear"`
	Genres       []string `json:"genres"`
	Description  string   `json:"description"`
	Title        struct {
		Romaji  string `json:"romaji"`
		English string `json:"english"`
		Native  string `json:"native"`
	} `json:"title"`
	CoverImage struct {
		Large      string `json:"large"`
		ExtraLarge string `json:"extraLarge"`
	} `json:"coverImage"`
}

func (b *TUIBridge) mediaToTUIItem(m aniListRichMedia) tui.AnimeItem {
	title := m.Title.English
	if !useEnglishAnimeNames(b.config) && m.Title.Romaji != "" {
		title = m.Title.Romaji
	}
	if title == "" {
		title = m.Title.Romaji
	}
	if title == "" {
		title = m.Title.Native
	}
	coverURL := m.CoverImage.Large
	if coverURL == "" {
		coverURL = m.CoverImage.ExtraLarge
	}
	return tui.AnimeItem{
		ID:            fmt.Sprintf("al:%d", m.ID),
		AnilistID:     m.ID,
		MalID:         m.IDMal,
		Title:         title,
		EnglishTitle:  m.Title.English,
		RomajiTitle:   m.Title.Romaji,
		CoverURL:      coverURL,
		Format:        m.Format,
		Status:        m.Status,
		Score:         float64(m.AverageScore) / 10.0,
		TotalEpisodes: m.Episodes,
		Genres:        m.Genres,
		Description:   m.Description,
		Year:          m.SeasonYear,
		IsTracked:     true,
	}
}

func (b *TUIBridge) SearchTracked(ctx context.Context, query string) ([]tui.AnimeItem, error) {
	gql := `query ($search: String) {
		Page(page: 1, perPage: 20) {
			media(search: $search, type: ANIME, sort: SEARCH_MATCH) {
				id
				idMal
				episodes
				format
				status
				averageScore
				seasonYear
				genres
				description(asHtml: false)
				title { romaji english native }
				coverImage { large }
			}
		}
	}`
	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": map[string]any{"search": query},
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graphql.anilist.co", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if b.user != nil {
		if tok := anilistTokenForAPI(b.config, b.user.Token); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}

	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AniList search HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed aniListRichSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	items := make([]tui.AnimeItem, 0, len(parsed.Data.Page.Media))
	for _, m := range parsed.Data.Page.Media {
		items = append(items, b.mediaToTUIItem(m))
	}
	return items, nil
}

func (b *TUIBridge) SearchProviders(ctx context.Context, query, mode string) ([]tui.AnimeItem, error) {
	if mode != "dub" {
		mode = "sub"
	}
	opts, _, err := searchAnimeStack(b.config, query, mode)
	if err != nil && len(opts) == 0 {
		return nil, err
	}
	items := make([]tui.AnimeItem, 0, len(opts))
	for _, opt := range opts {
		pName, rawID, _ := ParseProviderQualifiedID(opt.Key)
		if rawID == "" {
			rawID = opt.Key
		}
		title := opt.Title
		if title == "" {
			title = opt.Label
		}
		items = append(items, tui.AnimeItem{
			ID:           "prov:" + opt.Key,
			MalID:        malIDFromProviderExtraData(opt.ExtraData),
			ProviderID:   opt.Key,
			ProviderName: pName,
			Title:        title,
			CoverURL:     opt.Thumbnail,
			Format:       pName,
			Status:       "PROVIDER",
			IsTracked:    false,
		})
	}
	return items, nil
}

func (b *TUIBridge) FetchDetails(ctx context.Context, item tui.AnimeItem) (tui.AnimeItem, error) {
	if item.AnilistID <= 0 {
		return item, nil
	}
	gql := `query ($id: Int) {
		Media(id: $id, type: ANIME) {
			id
			idMal
			episodes
			format
			status
			averageScore
			seasonYear
			genres
			description(asHtml: false)
			title { romaji english native }
			coverImage { large }
		}
	}`
	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": map[string]any{"id": item.AnilistID},
	})
	if err != nil {
		return item, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graphql.anilist.co", bytes.NewReader(payload))
	if err != nil {
		return item, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return item, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return item, fmt.Errorf("AniList detail HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return item, err
	}
	var parsed aniListRichSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Data.Media == nil {
		return item, err
	}
	enriched := b.mediaToTUIItem(*parsed.Data.Media)
	enriched.ID = item.ID
	enriched.ProviderID = item.ProviderID
	enriched.ProviderName = item.ProviderName
	enriched.Progress = item.Progress
	return enriched, nil
}

func (b *TUIBridge) FetchEpisodes(ctx context.Context, item tui.AnimeItem) ([]tui.EpisodeItem, []tui.EpisodeItem, string, string, error) {
	qualifiedID := strings.TrimSpace(item.ProviderID)
	provName := strings.TrimSpace(item.ProviderName)

	// Check saved local history mapping first.
	if qualifiedID == "" && item.AnilistID > 0 && b.databaseAnimes != nil {
		if saved := LocalFindAnime(*b.databaseAnimes, item.AnilistID, ""); saved != nil && saved.ProviderId != "" {
			qualifiedID = saved.ProviderId
			provName = saved.ProviderName
		}
	}

	// Non-interactive provider stack match if not mapped yet.
	if qualifiedID == "" {
		animeObj := animeFromTUIItem(item)
		results, _, err := stackedSearchWithExpansion(b.config, &animeObj, item.DisplayTitle(), b.config.SubOrDub)
		if err != nil && len(results) == 0 {
			return nil, nil, "", "", err
		}
		scope := identityScope{
			query:    item.DisplayTitle(),
			episodes: item.TotalEpisodes,
			format:   item.Format,
			mode:     b.config.SubOrDub,
		}
		if matched, ok := identityMatchProviderOption(results, &animeObj, scope); ok {
			qualifiedID = matched.Key
			provName, _, _ = ParseProviderQualifiedID(matched.Key)
		} else if len(results) > 0 {
			ranked := rankProviderSearchOptions(results, &animeObj, item.DisplayTitle(), nil)
			qualifiedID = ranked[0].Key
			provName, _, _ = ParseProviderQualifiedID(ranked[0].Key)
		}
	}
	if qualifiedID == "" {
		return nil, nil, "", "", fmt.Errorf("no provider match found for %q", item.DisplayTitle())
	}

	// Fetch sub and dub episode lists concurrently.
	var (
		subRaw []string
		dubRaw []string
		subErr error
		dubErr error
		wg     sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		subRaw, subErr = EpisodesList(qualifiedID, "sub")
	}()
	go func() {
		defer wg.Done()
		dubRaw, dubErr = EpisodesList(qualifiedID, "dub")
	}()
	wg.Wait()

	if subErr != nil && dubErr != nil {
		return nil, nil, qualifiedID, provName, subErr
	}

	return parseEpisodeItems(subRaw, "sub"), parseEpisodeItems(dubRaw, "dub"), qualifiedID, provName, nil
}

func parseEpisodeItems(raw []string, mode string) []tui.EpisodeItem {
	out := make([]tui.EpisodeItem, 0, len(raw))
	for i, s := range raw {
		lbl := strings.TrimSpace(s)
		if lbl == "" {
			continue
		}
		num := i + 1
		if parsed, err := strconv.Atoi(lbl); err == nil && parsed > 0 {
			num = parsed
		} else if f, err := strconv.ParseFloat(lbl, 64); err == nil && f > 0 {
			num = int(math.Floor(f))
			if num < 1 {
				num = 1
			}
		}
		out = append(out, tui.EpisodeItem{
			Number: num,
			Label:  lbl,
			Mode:   mode,
		})
	}
	return out
}

func (b *TUIBridge) resolveStreamForDownload(ctx context.Context, req downloader.JobRequest) (downloader.ResolvedStream, error) {
	cfg := *b.config
	if req.Mode == "dub" {
		cfg.SubOrDub = "dub"
	} else {
		cfg.SubOrDub = "sub"
	}

	animeObj := Anime{
		Title:        AnimeTitle{English: req.AnimeTitle, Romaji: req.AnimeTitle},
		AnilistId:    req.AnilistID,
		MalId:        req.MalID,
		ProviderId:   req.ProviderID,
		ProviderName: req.ProviderName,
		Ep:           Episode{Number: req.EpisodeNumber},
	}

	if animeObj.ProviderId == "" {
		results, _, err := stackedSearchWithExpansion(&cfg, &animeObj, req.AnimeTitle, cfg.SubOrDub)
		if err != nil && len(results) == 0 {
			return downloader.ResolvedStream{}, err
		}
		scope := identityScope{
			query: req.AnimeTitle,
			mode:  cfg.SubOrDub,
		}
		if matched, ok := identityMatchProviderOption(results, &animeObj, scope); ok {
			animeObj.ProviderId = matched.Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(matched.Key)
		} else if len(results) > 0 {
			ranked := rankProviderSearchOptions(results, &animeObj, req.AnimeTitle, nil)
			animeObj.ProviderId = ranked[0].Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(ranked[0].Key)
		}
	}

	res, err := ResolveEpisodeURLForPlayback(cfg, &animeObj, req.EpisodeNumber)
	if err != nil || len(res.Links) == 0 {
		if err != nil {
			return downloader.ResolvedStream{}, err
		}
		return downloader.ResolvedStream{}, fmt.Errorf("no stream links found for %s ep %d", req.AnimeTitle, req.EpisodeNumber)
	}

	qual := req.Quality
	if strings.TrimSpace(qual) == "" {
		qual = cfg.StreamQuality
	}
	bestLink := PrioritizeLinkForQuality(res.Links, qual)
	ref := animeObj.Ep.StreamReferrer
	subURL := animeObj.Ep.SubtitleURL
	if hint, ok := res.LinkHints[bestLink]; ok {
		if hint.Referrer != "" {
			ref = hint.Referrer
		}
		if hint.Subtitle != "" {
			subURL = hint.Subtitle
		}
	}
	if ref == "" && res.ProviderName != "" {
		ref = providers.Referrer(res.ProviderName)
	}

	return downloader.ResolvedStream{
		URL:          bestLink,
		Referrer:     ref,
		SubtitleURL:  subURL,
		ProviderName: res.ProviderName,
	}, nil
}

func (b *TUIBridge) UpdateProgress(ctx context.Context, item tui.AnimeItem, newProgress int) error {
	if item.AnilistID <= 0 {
		return fmt.Errorf("untracked anime cannot sync remote progress")
	}
	token := ""
	if b.user != nil {
		token = b.user.Token
	}
	QueueAnimeProgressExact(token, item.AnilistID, newProgress, nil)

	// Update in-memory list immediately so UI reflects the change.
	if b.user != nil {
		updateEntryInSlice := func(entries []Entry) {
			for i := range entries {
				if entries[i].Media.ID == item.AnilistID {
					entries[i].Progress = newProgress
				}
			}
		}
		updateEntryInSlice(b.user.AnimeList.Watching)
		updateEntryInSlice(b.user.AnimeList.Planning)
		updateEntryInSlice(b.user.AnimeList.Rewatching)
		updateEntryInSlice(b.user.AnimeList.Paused)
		if b.libCh != nil {
			select {
			case b.libCh <- b.snapshotFromAnimeList(b.user.AnimeList):
			default:
			}
		}
	}
	return nil
}

func (b *TUIBridge) ContinueLast() (*tui.AnimeItem, int, bool) {
	idPath := filepath.Join(os.ExpandEnv(b.config.StoragePath), "kaidy_id")
	raw, err := os.ReadFile(idPath)
	if err != nil {
		return nil, 0, false
	}
	idStr := strings.TrimSpace(string(raw))
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		return nil, 0, false
	}
	if b.databaseAnimes != nil {
		if saved := LocalFindAnime(*b.databaseAnimes, id, ""); saved != nil {
			item := tui.AnimeItem{
				ID:           fmt.Sprintf("al:%d", saved.AnilistId),
				AnilistID:    saved.AnilistId,
				MalID:        saved.MalId,
				ProviderID:   saved.ProviderId,
				ProviderName: saved.ProviderName,
				Title:        GetAnimeName(*saved),
				EnglishTitle: saved.Title.English,
				RomajiTitle:  saved.Title.Romaji,
				IsTracked:    true,
			}
			ep := saved.Ep.Number
			if ep < 1 {
				ep = 1
			}
			return &item, ep, true
		}
	}
	return nil, 0, false
}

func (b *TUIBridge) LoadSettings() tui.SettingsState {
	return tui.SettingsState{
		SubOrDub:                   b.config.SubOrDub,
		SubStyle:                   b.config.SubStyle,
		StreamQuality:              NormalizeStreamQuality(b.config.StreamQuality),
		SkipOp:                     b.config.SkipOp,
		SkipEd:                     b.config.SkipEd,
		SkipFiller:                 b.config.SkipFiller,
		SkipRecap:                  b.config.SkipRecap,
		MpvEpisodePlaylist:         b.config.MpvEpisodePlaylist,
		ImageProtocol:              b.config.ImageProtocol,
		Theme:                      b.config.Theme,
		Provider:                   b.config.Provider,
		TrackingRemote:             RemoteTrackingDisplayName(b.config),
		VimKeys:                    b.config.VimKeys,
		DiscordPresence:            b.config.DiscordPresence,
		DownloadDir:                b.config.DownloadDir,
		DownloadToWorkingDirectory: b.config.DownloadToWorkingDirectory,
		StartMenuIcon:              desktop.IsInstalled(""),
	}
}

func (b *TUIBridge) SaveSettings(s tui.SettingsState) error {
	b.config.SubOrDub = s.SubOrDub
	b.config.SubStyle = s.SubStyle
	b.config.StreamQuality = NormalizeStreamQuality(s.StreamQuality)
	b.config.SkipOp = s.SkipOp
	b.config.SkipEd = s.SkipEd
	b.config.SkipFiller = s.SkipFiller
	b.config.SkipRecap = s.SkipRecap
	b.config.MpvEpisodePlaylist = s.MpvEpisodePlaylist
	b.config.ImageProtocol = s.ImageProtocol
	b.config.Theme = s.Theme
	b.config.VimKeys = s.VimKeys
	b.config.DiscordPresence = s.DiscordPresence
	b.config.DownloadToWorkingDirectory = s.DownloadToWorkingDirectory
	SetGlobalConfig(b.config)

	// Sync Start Menu / App Launcher icon if its state changed.
	if s.StartMenuIcon != desktop.IsInstalled("") {
		if s.StartMenuIcon {
			if _, iconErr := desktop.Install(desktop.InstallOptions{
				CustomIconDir: os.ExpandEnv(b.config.StoragePath),
			}); iconErr != nil {
				return iconErr
			}
		} else {
			if iconErr := desktop.Remove(""); iconErr != nil {
				return iconErr
			}
		}
	}

	if b.configPath == "" {
		return nil
	}
	cfgMap, err := LoadConfigFromFile(b.configPath)
	if err != nil {
		cfgMap = defaultConfigMap()
	}
	cfgMap["SubOrDub"] = s.SubOrDub
	cfgMap["SubStyle"] = s.SubStyle
	cfgMap["StreamQuality"] = NormalizeStreamQuality(s.StreamQuality)
	cfgMap["SkipOp"] = strconv.FormatBool(s.SkipOp)
	cfgMap["SkipEd"] = strconv.FormatBool(s.SkipEd)
	cfgMap["SkipFiller"] = strconv.FormatBool(s.SkipFiller)
	cfgMap["SkipRecap"] = strconv.FormatBool(s.SkipRecap)
	cfgMap["MpvEpisodePlaylist"] = strconv.FormatBool(s.MpvEpisodePlaylist)
	cfgMap["ImageProtocol"] = s.ImageProtocol
	cfgMap["Theme"] = s.Theme
	cfgMap["VimKeys"] = strconv.FormatBool(s.VimKeys)
	cfgMap["DiscordPresence"] = strconv.FormatBool(s.DiscordPresence)
	cfgMap["DownloadToWorkingDirectory"] = strconv.FormatBool(s.DownloadToWorkingDirectory)
	return SaveConfigToFile(b.configPath, cfgMap)
}

func (b *TUIBridge) DownloadManager() *downloader.Manager { return b.dlManager }
func (b *TUIBridge) CoverRenderer() *cover.Renderer       { return b.covers }
func (b *TUIBridge) ThemeConfigDir() string               { return filepath.Dir(b.configPath) }
func (b *TUIBridge) Version() string                      { return b.version }

func animeFromTUIItem(item tui.AnimeItem) Anime {
	return Anime{
		Title: AnimeTitle{
			English: item.EnglishTitle,
			Romaji:  item.RomajiTitle,
		},
		CoverImage:    item.CoverURL,
		TotalEpisodes: item.TotalEpisodes,
		MalId:         item.MalID,
		AnilistId:     item.AnilistID,
		Rewatching:    item.Rewatching,
		ProviderId:    item.ProviderID,
		ProviderName:  item.ProviderName,
	}
}

// PreparePlaybackFromTUI populates anime from a dashboard PlaybackRequest and
// ensures a valid provider mapping before entering the MPV playback loop.
func PreparePlaybackFromTUI(config *KaidyConfig, req *tui.PlaybackRequest, anime *Anime, user *User, databaseAnimes *[]Anime) error {
	if req == nil {
		return fmt.Errorf("nil playback request")
	}
	item := req.Anime
	*anime = animeFromTUIItem(item)
	if anime.Title.English == "" && anime.Title.Romaji == "" {
		anime.Title.English = item.DisplayTitle()
	}
	if req.Episode.Mode == "dub" {
		config.SubOrDub = "dub"
	} else {
		config.SubOrDub = "sub"
	}
	anime.Ep.Number = req.Episode.Number
	if anime.Ep.Number < 1 {
		anime.Ep.Number = 1
	}
	anime.SkipRemoteSync = req.Untracked || item.AnilistID <= 0

	// Restore local playback resume timestamp if watching the saved episode.
	if req.Resume && databaseAnimes != nil && anime.AnilistId > 0 {
		if saved := LocalFindAnime(*databaseAnimes, anime.AnilistId, ""); saved != nil {
			if anime.ProviderId == "" {
				anime.ProviderId = saved.ProviderId
				anime.ProviderName = saved.ProviderName
			}
			if saved.Ep.Number == anime.Ep.Number && saved.Ep.Player.PlaybackTime > 0 {
				anime.Ep.Player.PlaybackTime = saved.Ep.Player.PlaybackTime
				anime.Ep.Resume = true
			}
		}
	}

	// Ensure a provider mapping exists before starting MPV.
	if anime.ProviderId == "" {
		var entry *Entry
		if user != nil && anime.AnilistId > 0 {
			entry, _ = FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(anime.AnilistId))
		}
		outcome, err := ResolveAnimeProviderMapping(config, anime, item.DisplayTitle(), entry)
		if err != nil {
			return err
		}
		if outcome == ProviderMappingBack {
			return fmt.Errorf("cancelled")
		}
	}

	// Determine total episodes if missing.
	if anime.TotalEpisodes <= 0 && anime.ProviderId != "" {
		if total, err := GetProviderTotalEpisodes(anime.ProviderId, config.SubOrDub); err == nil && total > 0 {
			anime.TotalEpisodes = total
		}
	}

	// Persist local history mapping.
	if anime.AnilistId > 0 {
		historyFile := filepath.Join(os.ExpandEnv(config.StoragePath), "kaidy_history.txt")
		_ = LocalUpdateAnime(historyFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, anime.Ep.Duration, anime.ProviderName, GetAnimeName(*anime))
	}

	return nil
}
