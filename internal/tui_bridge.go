package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pkg/browser"
	"github.com/v4vytsc-bit/kaidy/internal/desktop"
	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/tui/cover"
)

// aniListGraphQLURL can be overridden in unit tests for mock AniList GraphQL endpoints.
var aniListGraphQLURL = "https://graphql.anilist.co"

// TUIBridge adapts Kaidy's core engine (trackers, 10-provider stack, history,
// config, downloader, cover cache) to the cycle-free internal/tui.Backend interface.
type TUIBridge struct {
	config         *KaidyConfig
	configPath     string
	user           *User
	databaseAnimes *[]Anime
	version        string

	dlManager   *downloader.Manager
	covers      *cover.Renderer
	libCh       chan tui.LibrarySnapshot
	updateCh    <-chan string
	unsubUpdate func()
	closeOnce   sync.Once
	done        chan struct{}
	startTab    string

	detailsMu    sync.RWMutex
	detailsCache map[string]tui.AnimeItem
	userMu       sync.RWMutex

	recMu        sync.RWMutex
	recSource    string
	recItems     []tui.AnimeItem
	recFetchedAt time.Time
}

// SetStartTab selects the initial dashboard tab (e.g. "library").
func (b *TUIBridge) SetStartTab(tab string) {
	b.startTab = strings.TrimSpace(tab)
}

func (b *TUIBridge) StartTab() string {
	if IsPrivateSession() {
		return "watch"
	}
	if strings.TrimSpace(b.startTab) != "" {
		return b.startTab
	}
	if b.config != nil && strings.EqualFold(strings.TrimSpace(b.config.StartTab), "library") {
		return "library"
	}
	return "watch"
}

// NewTUIBridge constructs a TUIBridge and wires live library refresh + downloader.
func NewTUIBridge(config *KaidyConfig, configPath string, user *User, databaseAnimes *[]Anime, version string) *TUIBridge {
	var cacheDir string
	if IsPrivateSession() {
		cacheDir = filepath.Join(PrivateSessionDir(), "covers")
	} else {
		home, _ := os.UserHomeDir()
		cacheDir = filepath.Join(home, ".cache", "kaidy", "images")
	}

	b := &TUIBridge{
		config:         config,
		configPath:     configPath,
		user:           user,
		databaseAnimes: databaseAnimes,
		version:        version,
		covers:         cover.NewRenderer(cacheDir, sharedHTTPClient),
		done:           make(chan struct{}),
		detailsCache:   make(map[string]tui.AnimeItem),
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
	if !IsPrivateSession() && config != nil && config.CheckUpdates {
		b.updateCh, b.unsubUpdate = SubscribeUpdateNotice()
	}

	return b
}

// Close releases background resources (download worker, refresh forwarder, in-memory caches).
func (b *TUIBridge) Close() {
	b.closeOnce.Do(func() {
		close(b.done)
		if b.unsubUpdate != nil {
			b.unsubUpdate()
		}
		if b.dlManager != nil {
			b.dlManager.Close()
		}
		if b.covers != nil {
			b.covers.ClearCache()
		}
		b.detailsMu.Lock()
		b.detailsCache = make(map[string]tui.AnimeItem)
		b.detailsMu.Unlock()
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
			b.userMu.Lock()
			b.user.AnimeList = list
			b.userMu.Unlock()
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
	b.userMu.RLock()
	list := b.user.AnimeList
	syncPtr := b.user.ListSync
	b.userMu.RUnlock()
	if syncPtr != nil {
		list = syncPtr.Current()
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

			listStatus := strings.ToUpper(strings.TrimSpace(e.Status))
			if listStatus == "" {
				listStatus = statusFromCategory(category)
			}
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
				ListStatus:     listStatus,
				Score:          e.Score,
				TotalEpisodes:  e.Media.Episodes,
				Progress:       e.Progress,
				Repeat:         e.Repeat,
				StartedAt:      tui.DateValue{Year: e.StartedAt.Year, Month: e.StartedAt.Month, Day: e.StartedAt.Day},
				CompletedAt:    tui.DateValue{Year: e.CompletedAt.Year, Month: e.CompletedAt.Month, Day: e.CompletedAt.Day},
				HasNewEpisodes: hasNew,
				Genres:         e.Media.Genres,
				ListCategory:   category,
				IsAdult:        e.Media.IsAdult,
				IsTracked:      true,
				Rewatching:     listStatus == "REPEATING",
			}
			if e.Media.IsAdult {
				item.Rating = "18+"
			}
			if h, ok := historyByID[e.Media.ID]; ok {
				item.ProviderID = h.ProviderId
				item.ProviderName = h.ProviderName
				item.ResumeEpisode = h.Ep.Number
				item.ResumeSeconds = h.Ep.Player.PlaybackTime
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
		TrackerLabel:  ActiveTrackingDisplayName(b.config),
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

type aniListRelationNode struct {
	ID           int      `json:"id"`
	IDMal        int      `json:"idMal"`
	Type         string   `json:"type"`
	Format       string   `json:"format"`
	Status       string   `json:"status"`
	Episodes     int      `json:"episodes"`
	AverageScore int      `json:"averageScore"`
	SeasonYear   int      `json:"seasonYear"`
	IsAdult      bool     `json:"isAdult"`
	Synonyms     []string `json:"synonyms"`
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

type aniListRichMedia struct {
	ID           int      `json:"id"`
	IDMal        int      `json:"idMal"`
	Episodes     int      `json:"episodes"`
	Format       string   `json:"format"`
	Status       string   `json:"status"`
	AverageScore int      `json:"averageScore"`
	MeanScore    int      `json:"meanScore"`
	IsAdult      bool     `json:"isAdult"`
	Season       string   `json:"season"`
	SeasonYear   int      `json:"seasonYear"`
	Genres       []string `json:"genres"`
	Description  string   `json:"description"`
	Studios      struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"studios"`
	Relations struct {
		Edges []struct {
			RelationType string                `json:"relationType"`
			Node         aniListRelationNode `json:"node"`
		} `json:"edges"`
	} `json:"relations"`
	Title struct {
		Romaji  string `json:"romaji"`
		English string `json:"english"`
		Native  string `json:"native"`
	} `json:"title"`
	CoverImage struct {
		Large      string `json:"large"`
		ExtraLarge string `json:"extraLarge"`
	} `json:"coverImage"`
}

func isLatinPrintable(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.In(r, unicode.Latin) {
				return false
			}
		}
	}
	return hasLetter
}

func bestRelatedEnglishTitle(parentEnglish, nodeEnglish string, synonyms []string) string {
	if s := strings.TrimSpace(nodeEnglish); s != "" {
		return s
	}
	if parent := strings.TrimSpace(parentEnglish); parent != "" {
		parentLower := strings.ToLower(parent)
		for _, raw := range synonyms {
			syn := strings.TrimSpace(raw)
			if syn != "" && isLatinPrintable(syn) && strings.Contains(strings.ToLower(syn), parentLower) {
				return syn
			}
		}
	}
	return ""
}

func pickPreferredAnimeTitle(english, romaji, native string, preferEnglish bool) string {
	order := []string{english, romaji, native}
	if !preferEnglish {
		order = []string{romaji, english, native}
	}
	for _, cand := range order {
		if s := strings.TrimSpace(cand); s != "" {
			return s
		}
	}
	return ""
}

func (b *TUIBridge) mediaToTUIItem(m aniListRichMedia) tui.AnimeItem {
	preferEnglish := useEnglishAnimeNames(b.config)
	title := pickPreferredAnimeTitle(m.Title.English, m.Title.Romaji, m.Title.Native, preferEnglish)
	coverURL := m.CoverImage.ExtraLarge
	if coverURL == "" {
		coverURL = m.CoverImage.Large
	}
	community := float64(m.AverageScore) / 10.0
	if community <= 0 && m.MeanScore > 0 {
		community = float64(m.MeanScore) / 10.0
	}
	studios := make([]string, 0, len(m.Studios.Nodes))
	for _, st := range m.Studios.Nodes {
		if name := strings.TrimSpace(st.Name); name != "" {
			studios = append(studios, name)
		}
	}
	var related []tui.RelatedAnime
	for _, edge := range m.Relations.Edges {
		n := edge.Node
		if !strings.EqualFold(n.Type, "ANIME") || n.ID <= 0 {
			continue
		}
		if HideMatureContentEnabled(b.config) && n.IsAdult {
			continue
		}
		relEnglish := bestRelatedEnglishTitle(m.Title.English, n.Title.English, n.Synonyms)
		relRomaji := strings.TrimSpace(n.Title.Romaji)
		relTitle := pickPreferredAnimeTitle(relEnglish, relRomaji, n.Title.Native, preferEnglish)
		relCover := n.CoverImage.ExtraLarge
		if relCover == "" {
			relCover = n.CoverImage.Large
		}
		related = append(related, tui.RelatedAnime{
			RelationType:  normalizeRelationType(edge.RelationType),
			AnilistID:     n.ID,
			MalID:         n.IDMal,
			Title:         relTitle,
			EnglishTitle:  relEnglish,
			RomajiTitle:   relRomaji,
			Format:        n.Format,
			Status:        n.Status,
			TotalEpisodes: n.Episodes,
			Year:          n.SeasonYear,
			Score:         float64(n.AverageScore) / 10.0,
			CoverURL:      relCover,
		})
	}
	sortRelatedAnime(related)
	if len(related) > 12 {
		related = related[:12]
	}
	rating := ""
	if m.IsAdult {
		rating = "18+"
	}
	return tui.AnimeItem{
		ID:             fmt.Sprintf("al:%d", m.ID),
		AnilistID:      m.ID,
		MalID:          m.IDMal,
		Title:          title,
		EnglishTitle:   m.Title.English,
		RomajiTitle:    m.Title.Romaji,
		CoverURL:       coverURL,
		Format:         m.Format,
		Status:         m.Status,
		Rating:         rating,
		CommunityScore: community,
		MetaSource:     "AniList",
		TotalEpisodes:  m.Episodes,
		Genres:         m.Genres,
		Studios:        studios,
		Season:         m.Season,
		Description:    m.Description,
		Related:        related,
		Year:           m.SeasonYear,
		IsAdult:        m.IsAdult,
		IsTracked:      true,
		DetailsLoaded:  m.Description != "" || community > 0,
	}
}

func isUnreleasedAnimeStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "NOT_YET_RELEASED", "NOT YET AIRED", "CANCELLED":
		return true
	default:
		return false
	}
}

func (b *TUIBridge) SearchTracked(ctx context.Context, query string) ([]tui.AnimeItem, error) {
	hideMature := HideMatureContentEnabled(b.config)
	if EffectiveMetadataSource(b.config) == "myanimelist" {
		if malItems, err := b.searchMyAnimeList(ctx, query, hideMature); err == nil && len(malItems) > 0 {
			return malItems, nil
		}
	}
	return b.searchAniList(ctx, query, hideMature)
}

func (b *TUIBridge) searchMyAnimeList(ctx context.Context, query string, hideMature bool) ([]tui.AnimeItem, error) {
	u := fmt.Sprintf("%s/anime?q=%s&limit=25&order_by=members&sort=desc", strings.TrimRight(jikanBaseURL, "/"), url.QueryEscape(strings.TrimSpace(query)))
	if hideMature {
		u += "&sfw=true"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := jikanHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MyAnimeList search HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []struct {
			MalID         int     `json:"mal_id"`
			Title         string  `json:"title"`
			TitleEnglish  string  `json:"title_english"`
			TitleJapanese string  `json:"title_japanese"`
			Type          string  `json:"type"`
			Episodes      int     `json:"episodes"`
			Status        string  `json:"status"`
			Rating        string  `json:"rating"`
			Score         float64 `json:"score"`
			Year          int     `json:"year"`
			Aired         struct {
				Prop struct {
					From struct {
						Year int `json:"year"`
					} `json:"from"`
				} `json:"prop"`
			} `json:"aired"`
			Season   string `json:"season"`
			Synopsis string `json:"synopsis"`
			Images   struct {
				JPG struct {
					LargeImageURL string `json:"large_image_url"`
					ImageURL      string `json:"image_url"`
				} `json:"jpg"`
			} `json:"images"`
			Genres  []struct{ Name string `json:"name"` } `json:"genres"`
			Studios []struct{ Name string `json:"name"` } `json:"studios"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	lang := "english"
	if b.config != nil {
		lang = NormalizeAnimeNameLanguage(b.config.AnimeNameLanguage)
	}
	wantMusic := strings.Contains(strings.ToLower(query), "music") || strings.Contains(strings.ToLower(query), "mv")
	items := make([]tui.AnimeItem, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if strings.EqualFold(strings.TrimSpace(m.Status), "Not yet aired") {
			continue
		}
		if !wantMusic && strings.EqualFold(strings.TrimSpace(m.Type), "Music") {
			continue
		}
		genres := make([]string, 0, len(m.Genres))
		for _, g := range m.Genres {
			if g.Name != "" {
				genres = append(genres, g.Name)
			}
		}
		isAdult := strings.Contains(strings.ToLower(m.Rating), "rx")
		if hideMature && IsMatureContent(isAdult, m.Rating, genres) {
			continue
		}
		studios := make([]string, 0, len(m.Studios))
		for _, s := range m.Studios {
			if s.Name != "" {
				studios = append(studios, s.Name)
			}
		}
		eng := strings.TrimSpace(m.TitleEnglish)
		rom := strings.TrimSpace(m.Title)
		disp := eng
		if lang == "romaji" || disp == "" {
			disp = rom
		}
		if disp == "" {
			disp = eng
		}
		coverURL := m.Images.JPG.LargeImageURL
		if coverURL == "" {
			coverURL = m.Images.JPG.ImageURL
		}
		yr := m.Year
		if yr <= 0 {
			yr = m.Aired.Prop.From.Year
		}
		items = append(items, tui.AnimeItem{
			ID:             fmt.Sprintf("mal:%d", m.MalID),
			MalID:          m.MalID,
			Title:          disp,
			EnglishTitle:   eng,
			RomajiTitle:    rom,
			CoverURL:       coverURL,
			TotalEpisodes:  m.Episodes,
			CommunityScore: m.Score,
			Format:         m.Type,
			Status:         m.Status,
			Rating:         m.Rating,
			Year:           yr,
			Season:         strings.ToUpper(m.Season),
			Genres:         genres,
			Studios:        studios,
			Description:    m.Synopsis,
			IsAdult:        isAdult,
		})
	}
	return items, nil
}

func (b *TUIBridge) searchAniList(ctx context.Context, query string, hideMature bool) ([]tui.AnimeItem, error) {
	gql := `query ($search: String, $isAdult: Boolean) {
		Page(page: 1, perPage: 40) {
			media(search: $search, type: ANIME, isAdult: $isAdult, status_not_in: [NOT_YET_RELEASED, CANCELLED], sort: [POPULARITY_DESC]) {
				id
				idMal
				episodes
				format
				status
				averageScore
				meanScore
				isAdult
				season
				seasonYear
				genres
				description(asHtml: false)
				studios(isMain: true) { nodes { name } }
				title { romaji english native }
				coverImage { extraLarge large }
			}
		}
	}`
	vars := map[string]any{"search": query}
	if hideMature {
		vars["isAdult"] = false
	}
	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": vars,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, aniListGraphQLURL, bytes.NewReader(payload))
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

	wantMusic := strings.Contains(strings.ToLower(query), "music") || strings.Contains(strings.ToLower(query), "mv")
	items := make([]tui.AnimeItem, 0, len(parsed.Data.Page.Media))
	for _, m := range parsed.Data.Page.Media {
		if isUnreleasedAnimeStatus(m.Status) {
			continue
		}
		if !wantMusic && strings.EqualFold(strings.TrimSpace(m.Format), "MUSIC") {
			continue
		}
		if hideMature && IsMatureContent(m.IsAdult, "", m.Genres) {
			continue
		}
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
	if item.AnilistID <= 0 && item.MalID <= 0 {
		item.DetailsLoaded = true
		return item, nil
	}

	source := EffectiveMetadataSource(b.config)
	cacheKey := fmt.Sprintf("%s|%s|%d|%d", source, NormalizeAnimeNameLanguage(b.config.AnimeNameLanguage), item.AnilistID, item.MalID)

	b.detailsMu.RLock()
	if cached, ok := b.detailsCache[cacheKey]; ok {
		b.detailsMu.RUnlock()
		return applyCachedDetails(item, cached), nil
	}
	b.detailsMu.RUnlock()

	var (
		enriched tui.AnimeItem
		err      error
	)
	if source == "myanimelist" {
		enriched, err = b.fetchMALDetails(ctx, item)
		if err != nil && item.AnilistID > 0 {
			if fallback, fbErr := b.fetchAniListDetails(ctx, item); fbErr == nil {
				enriched, err = fallback, nil
			}
		}
	} else {
		enriched, err = b.fetchAniListDetails(ctx, item)
		if err != nil {
			if fallback, fbErr := b.fetchMALDetails(ctx, item); fbErr == nil {
				enriched, err = fallback, nil
			}
		}
	}
	if err != nil {
		return item, err
	}

	b.detailsMu.Lock()
	if b.detailsCache != nil {
		if len(b.detailsCache) >= 256 {
			b.detailsCache = make(map[string]tui.AnimeItem)
		}
		b.detailsCache[cacheKey] = enriched
	}
	b.detailsMu.Unlock()
	return applyCachedDetails(item, enriched), nil
}

func applyCachedDetails(base, meta tui.AnimeItem) tui.AnimeItem {
	out := base
	out.DetailsLoaded = meta.DetailsLoaded
	out.MetaSource = meta.MetaSource
	if meta.Rating != "" {
		out.Rating = meta.Rating
	}
	if meta.AnilistID > 0 && out.AnilistID <= 0 {
		out.AnilistID = meta.AnilistID
	}
	if meta.MalID > 0 && out.MalID <= 0 {
		out.MalID = meta.MalID
	}
	if meta.CommunityScore > 0 {
		out.CommunityScore = meta.CommunityScore
	}
	if meta.Rank > 0 {
		out.Rank = meta.Rank
	}
	if strings.TrimSpace(meta.Description) != "" {
		out.Description = meta.Description
	}
	if len(meta.Studios) > 0 {
		out.Studios = meta.Studios
	}
	if len(meta.Genres) > 0 {
		out.Genres = meta.Genres
	}
	if meta.Season != "" {
		out.Season = meta.Season
	}
	if meta.Year > 0 {
		out.Year = meta.Year
	}
	if out.Format == "" && meta.Format != "" {
		out.Format = meta.Format
	}
	if out.Status == "" && meta.Status != "" {
		out.Status = meta.Status
	}
	if out.TotalEpisodes <= 0 && meta.TotalEpisodes > 0 {
		out.TotalEpisodes = meta.TotalEpisodes
	}
	if out.CoverURL == "" && meta.CoverURL != "" {
		out.CoverURL = meta.CoverURL
	}
	if len(meta.Related) > 0 {
		out.Related = meta.Related
	}
	return out
}

func normalizeRelationType(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(strings.ReplaceAll(raw, "_", " ")))
	if s == "" {
		return "RELATED"
	}
	return s
}

func relationPriority(rel string) int {
	switch normalizeRelationType(rel) {
	case "PREQUEL":
		return 1
	case "SEQUEL":
		return 2
	case "PARENT", "PARENT STORY":
		return 3
	case "SIDE STORY":
		return 4
	case "SPIN OFF", "SPIN-OFF":
		return 5
	case "ALTERNATIVE", "ALTERNATIVE VERSION", "ALTERNATIVE SETTING":
		return 6
	case "SUMMARY":
		return 7
	case "COMPILATION":
		return 8
	case "CHARACTER":
		return 9
	default:
		return 10
	}
}

func sortRelatedAnime(items []tui.RelatedAnime) {
	sort.SliceStable(items, func(i, j int) bool {
		pi, pj := relationPriority(items[i].RelationType), relationPriority(items[j].RelationType)
		if pi != pj {
			return pi < pj
		}
		if items[i].Year != items[j].Year && items[i].Year > 0 && items[j].Year > 0 {
			return items[i].Year < items[j].Year
		}
		return items[i].Title < items[j].Title
	})
}

func (b *TUIBridge) fetchAniListDetails(ctx context.Context, item tui.AnimeItem) (tui.AnimeItem, error) {
	var (
		gql  string
		vars map[string]any
	)
	const selection = `
		id
		idMal
		episodes
		format
		status
		averageScore
		meanScore
		isAdult
		season
		seasonYear
		genres
		description(asHtml: false)
		studios(isMain: true) { nodes { name } }
		relations {
			edges {
				relationType(version: 2)
				node {
					id
					idMal
					type
					format
					status
					episodes
					averageScore
					seasonYear
					isAdult
					synonyms
					title { romaji english native }
					coverImage { extraLarge large }
				}
			}
		}
		title { romaji english native }
		coverImage { extraLarge large }
	`
	if item.AnilistID > 0 {
		gql = "query ($id: Int) { Media(id: $id, type: ANIME) { " + selection + " } }"
		vars = map[string]any{"id": item.AnilistID}
	} else if item.MalID > 0 {
		gql = "query ($idMal: Int) { Media(idMal: $idMal, type: ANIME) { " + selection + " } }"
		vars = map[string]any{"idMal": item.MalID}
	} else {
		return item, fmt.Errorf("no AniList or MAL ID available")
	}

	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": vars,
	})
	if err != nil {
		return item, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, aniListGraphQLURL, bytes.NewReader(payload))
	if err != nil {
		return item, err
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
	if err := json.Unmarshal(body, &parsed); err != nil {
		return item, err
	}
	if parsed.Data.Media == nil {
		return item, fmt.Errorf("AniList media not found")
	}
	meta := b.mediaToTUIItem(*parsed.Data.Media)
	meta.DetailsLoaded = true
	return applyCachedDetails(item, meta), nil
}

type jikanAnimeDetailResponse struct {
	Data struct {
		MalID        int     `json:"mal_id"`
		TitleEnglish string  `json:"title_english"`
		Score        float64 `json:"score"`
		Rank     int     `json:"rank"`
		Season   string  `json:"season"`
		Year     int     `json:"year"`
		Episodes int     `json:"episodes"`
		Type     string  `json:"type"`
		Status   string  `json:"status"`
		Rating   string  `json:"rating"`
		Synopsis string  `json:"synopsis"`
		Genres   []struct {
			Name string `json:"name"`
		} `json:"genres"`
		Studios []struct {
			Name string `json:"name"`
		} `json:"studios"`
		Relations []struct {
			Relation string `json:"relation"`
			Entry    []struct {
				MalID int    `json:"mal_id"`
				Type  string `json:"type"`
				Name  string `json:"name"`
			} `json:"entry"`
		} `json:"relations"`
		Images struct {
			JPG struct {
				LargeImageURL string `json:"large_image_url"`
			} `json:"jpg"`
		} `json:"images"`
	} `json:"data"`
}

func (b *TUIBridge) fetchMALDetails(ctx context.Context, item tui.AnimeItem) (tui.AnimeItem, error) {
	malID := item.MalID
	if malID <= 0 && item.AnilistID > 0 {
		resolved, err := GetAnimeMalID(item.AnilistID)
		if err == nil && resolved > 0 {
			malID = resolved
		}
	}
	if malID <= 0 {
		return item, fmt.Errorf("no MyAnimeList ID available")
	}

	endpoint := strings.TrimRight(jikanBaseURL, "/") + "/anime/" + strconv.Itoa(malID) + "/full"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return item, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := jikanHTTPClient().Do(req)
	if err != nil {
		return item, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return item, fmt.Errorf("MAL/Jikan detail HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return item, err
	}

	var parsed jikanAnimeDetailResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return item, err
	}

	d := parsed.Data
	meta := tui.AnimeItem{
		MalID:          malID,
		CommunityScore: d.Score,
		Rank:           d.Rank,
		MetaSource:     "MAL",
		Description:    strings.TrimSpace(d.Synopsis),
		Season:         strings.ToUpper(strings.TrimSpace(d.Season)),
		Year:           d.Year,
		Format:         strings.TrimSpace(d.Type),
		Status:         strings.TrimSpace(d.Status),
		Rating:         shortAgeRating(d.Rating),
		TotalEpisodes:  d.Episodes,
		CoverURL:       strings.TrimSpace(d.Images.JPG.LargeImageURL),
		DetailsLoaded:  true,
	}
	for _, g := range d.Genres {
		if name := strings.TrimSpace(g.Name); name != "" {
			meta.Genres = append(meta.Genres, name)
		}
	}
	for _, st := range d.Studios {
		if name := strings.TrimSpace(st.Name); name != "" {
			meta.Studios = append(meta.Studios, name)
		}
	}
	var related []tui.RelatedAnime
	for _, relGroup := range d.Relations {
		relType := normalizeRelationType(relGroup.Relation)
		for _, entry := range relGroup.Entry {
			if !strings.EqualFold(entry.Type, "anime") || entry.MalID <= 0 {
				continue
			}
			related = append(related, tui.RelatedAnime{
				RelationType: relType,
				MalID:        entry.MalID,
				Title:        strings.TrimSpace(entry.Name),
				RomajiTitle:  strings.TrimSpace(entry.Name),
			})
		}
	}
	related = b.enrichMALRelatedTitles(ctx, strings.TrimSpace(d.TitleEnglish), related)
	sortRelatedAnime(related)
	if len(related) > 12 {
		related = related[:12]
	}
	meta.Related = related
	return applyCachedDetails(item, meta), nil
}

func (b *TUIBridge) enrichMALRelatedTitles(ctx context.Context, parentEnglish string, items []tui.RelatedAnime) []tui.RelatedAnime {
	if len(items) == 0 {
		return items
	}
	malIDs := make([]int, 0, len(items))
	seen := make(map[int]struct{}, len(items))
	for _, it := range items {
		if it.MalID > 0 {
			if _, ok := seen[it.MalID]; !ok {
				seen[it.MalID] = struct{}{}
				malIDs = append(malIDs, it.MalID)
			}
		}
	}
	if len(malIDs) == 0 {
		return items
	}

	subCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	const gql = `query ($ids: [Int]) {
		Page(perPage: 12) {
			media(idMal_in: $ids, type: ANIME) {
				id
				idMal
				format
				status
				episodes
				averageScore
				seasonYear
				isAdult
				synonyms
				title { romaji english native }
				coverImage { extraLarge large }
			}
		}
	}`
	payload, err := json.Marshal(map[string]any{
		"query":     gql,
		"variables": map[string]any{"ids": malIDs},
	})
	if err != nil {
		return items
	}
	req, err := http.NewRequestWithContext(subCtx, http.MethodPost, aniListGraphQLURL, bytes.NewReader(payload))
	if err != nil {
		return items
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
		return items
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return items
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return items
	}
	var parsed struct {
		Data struct {
			Page struct {
				Media []aniListRelationNode `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return items
	}
	byMal := make(map[int]aniListRelationNode, len(parsed.Data.Page.Media))
	for _, n := range parsed.Data.Page.Media {
		if n.IDMal > 0 {
			byMal[n.IDMal] = n
		}
	}

	preferEnglish := useEnglishAnimeNames(b.config)
	hideMature := HideMatureContentEnabled(b.config)
	enriched := make([]tui.RelatedAnime, 0, len(items))
	for _, it := range items {
		node, ok := byMal[it.MalID]
		if !ok {
			enriched = append(enriched, it)
			continue
		}
		if hideMature && node.IsAdult {
			continue
		}
		relEnglish := bestRelatedEnglishTitle(parentEnglish, node.Title.English, node.Synonyms)
		relRomaji := strings.TrimSpace(node.Title.Romaji)
		if relRomaji == "" {
			relRomaji = it.RomajiTitle
		}
		if t := pickPreferredAnimeTitle(relEnglish, relRomaji, node.Title.Native, preferEnglish); t != "" {
			it.Title = t
		}
		it.AnilistID = node.ID
		it.EnglishTitle = relEnglish
		it.RomajiTitle = relRomaji
		if node.Format != "" {
			it.Format = node.Format
		}
		if node.Status != "" {
			it.Status = node.Status
		}
		if node.Episodes > 0 {
			it.TotalEpisodes = node.Episodes
		}
		if node.SeasonYear > 0 {
			it.Year = node.SeasonYear
		}
		if node.AverageScore > 0 {
			it.Score = float64(node.AverageScore) / 10.0
		}
		if node.CoverImage.ExtraLarge != "" {
			it.CoverURL = node.CoverImage.ExtraLarge
		} else if node.CoverImage.Large != "" {
			it.CoverURL = node.CoverImage.Large
		}
		enriched = append(enriched, it)
	}
	return enriched
}

func shortAgeRating(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "pg-13"), strings.Contains(low, "suggestive"):
		return "PG-13"
	case strings.HasPrefix(low, "r - 17+"), strings.Contains(low, "17+"):
		return "R-17+"
	case strings.HasPrefix(low, "r+"):
		return "R+"
	case strings.HasPrefix(low, "rx"), strings.Contains(low, "erotica"), strings.Contains(low, "pornographic"), strings.Contains(low, "hentai"):
		return "18+"
	case strings.HasPrefix(low, "pg "):
		return "PG"
	case strings.HasPrefix(low, "g -"), low == "g", low == "safe":
		return "All Ages"
	}
	if idx := strings.Index(s, " - "); idx > 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

func fetchEpisodesPair(qualifiedID string) ([]string, []string, error) {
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
		return nil, nil, subErr
	}
	if len(subRaw) == 0 && len(dubRaw) == 0 {
		if subErr != nil {
			return nil, nil, subErr
		}
		if dubErr != nil {
			return nil, nil, dubErr
		}
		return nil, nil, fmt.Errorf("no episodes returned")
	}
	return subRaw, dubRaw, nil
}

func (b *TUIBridge) FetchEpisodes(ctx context.Context, item tui.AnimeItem) ([]tui.EpisodeItem, []tui.EpisodeItem, string, string, error) {
	type epCandidate struct {
		qualifiedID string
		provName    string
	}
	var candidates []epCandidate
	seenProv := make(map[string]bool)
	addCandidate := func(qid, pname string) {
		qid = strings.TrimSpace(qid)
		if qid == "" {
			return
		}
		if pname == "" {
			pname, _, _ = ParseProviderQualifiedID(qid)
		}
		key := strings.ToLower(strings.TrimSpace(pname)) + "::" + qid
		if seenProv[key] {
			return
		}
		seenProv[key] = true
		candidates = append(candidates, epCandidate{qualifiedID: qid, provName: pname})
	}

	if qid := strings.TrimSpace(item.ProviderID); qid != "" {
		pname := strings.TrimSpace(item.ProviderName)
		if _, _, ok := ParseProviderQualifiedID(qid); !ok && pname != "" {
			qid = QualifyProviderID(pname, qid)
		}
		addCandidate(qid, pname)
	}

	// Check saved local history mapping first.
	if len(candidates) == 0 && item.AnilistID > 0 && b.databaseAnimes != nil {
		if saved := LocalFindAnime(*b.databaseAnimes, item.AnilistID, ""); saved != nil && saved.ProviderId != "" {
			addCandidate(saved.ProviderId, saved.ProviderName)
		}
	}

	// Try initial candidate first if we already have one; if it fails (e.g. stale ID or 404),
	// fall back to stacked provider search across remaining enabled providers.
	var lastErr error
	var lastID, lastProv string
	triedProviders := make(map[string]bool)

	if len(candidates) > 0 {
		c := candidates[0]
		triedProviders[strings.ToLower(c.provName)] = true
		subRaw, dubRaw, err := fetchEpisodesPair(c.qualifiedID)
		if err == nil {
			return parseEpisodeItems(subRaw, "sub"), parseEpisodeItems(dubRaw, "dub"), c.qualifiedID, c.provName, nil
		}
		lastErr, lastID, lastProv = err, c.qualifiedID, c.provName
	}

	// Non-interactive provider stack match (or fallback when first provider returned 404/empty).
	animeObj := animeFromTUIItem(item)
	results, _, searchErr := stackedSearchWithExpansion(b.config, &animeObj, item.DisplayTitle(), b.config.SubOrDub)
	if searchErr != nil && len(results) == 0 {
		if lastErr != nil {
			return nil, nil, lastID, lastProv, lastErr
		}
		return nil, nil, "", "", searchErr
	}

	scope := identityScope{
		query:    item.DisplayTitle(),
		episodes: item.TotalEpisodes,
		format:   item.Format,
		mode:     b.config.SubOrDub,
	}
	var fallbackList []epCandidate
	seenFallbackProv := make(map[string]bool)
	addFallback := func(opt SelectionOption) {
		pn, _, _ := ParseProviderQualifiedID(opt.Key)
		low := strings.ToLower(strings.TrimSpace(pn))
		if low != "" && (triedProviders[low] || seenFallbackProv[low]) {
			return
		}
		if low != "" {
			seenFallbackProv[low] = true
		}
		fallbackList = append(fallbackList, epCandidate{qualifiedID: opt.Key, provName: pn})
	}

	if matched, ok := identityMatchProviderOption(results, &animeObj, scope); ok {
		addFallback(matched)
	}
	for _, opt := range rankProviderSearchOptions(results, &animeObj, item.DisplayTitle(), nil) {
		addFallback(opt)
		if len(fallbackList) >= 4 {
			break
		}
	}

	for _, c := range fallbackList {
		subRaw, dubRaw, err := fetchEpisodesPair(c.qualifiedID)
		if err == nil {
			return parseEpisodeItems(subRaw, "sub"), parseEpisodeItems(dubRaw, "dub"), c.qualifiedID, c.provName, nil
		}
		lastErr, lastID, lastProv = err, c.qualifiedID, c.provName
	}

	if lastErr != nil {
		return nil, nil, lastID, lastProv, lastErr
	}
	return nil, nil, "", "", fmt.Errorf("no provider match found for %q", item.DisplayTitle())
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
	if IsPrivateSession() {
		return fmt.Errorf("private session (-nh): AniList/MAL updates are disabled")
	}
	if item.AnilistID <= 0 && item.MalID > 0 {
		if media, cover, err := lookupAniListMediaByMalID(item.MalID); err == nil && media.ID > 0 {
			item.AnilistID = media.ID
			if item.TotalEpisodes <= 0 && media.Episodes > 0 {
				item.TotalEpisodes = media.Episodes
			}
			if item.CoverURL == "" {
				item.CoverURL = cover
			}
		}
	}
	if item.AnilistID <= 0 && item.MalID <= 0 {
		return fmt.Errorf("untracked anime cannot sync remote progress")
	}
	if newProgress < 0 {
		newProgress = 0
	}
	if item.TotalEpisodes > 0 && newProgress > item.TotalEpisodes {
		newProgress = item.TotalEpisodes
	}

	token := ""
	if b.user != nil {
		b.userMu.RLock()
		token = strings.TrimSpace(b.user.Token)
		b.userMu.RUnlock()
	}
	if token == "" && b.config != nil && UsesAniListTracking(b.config) {
		if stored, err := GetTokenFromFile(anilistTokenPath(b.config)); err == nil && strings.TrimSpace(stored) != "" {
			token = strings.TrimSpace(stored)
			if b.user != nil {
				b.userMu.Lock()
				b.user.Token = token
				b.userMu.Unlock()
			}
		}
	}

	if b.config != nil && strings.TrimSpace(b.config.StoragePath) != "" && item.AnilistID > 0 {
		historyFile := filepath.Join(os.ExpandEnv(b.config.StoragePath), "kaidy_history.txt")
		provID := item.ProviderID
		if provID == "" {
			provID = fmt.Sprintf("al:%d", item.AnilistID)
		}
		_ = LocalUpdateAnime(historyFile, item.AnilistID, provID, newProgress, 0, 0, item.DisplayTitle(), item.ProviderName)
	}

	var onResult func(error)
	if !IsPrivateSession() && UsesRemoteTracking(b.config) && b.user != nil && b.user.ListSync != nil {
		cfgCopy := *b.config
		b.userMu.RLock()
		userCopy := User{
			Token:    token,
			Username: b.user.Username,
			Id:       b.user.Id,
			ListSync: b.user.ListSync,
		}
		b.userMu.RUnlock()
		onResult = func(syncErr error) {
			if syncErr == nil {
				_ = RefreshUserAnimeList(&cfgCopy, &userCopy)
			} else {
				Log("Remote progress sync error: " + syncErr.Error())
			}
		}
	}

	if item.AnilistID > 0 {
		QueueAnimeProgressExact(token, item.AnilistID, newProgress, onResult)
	} else if item.MalID > 0 && UsesMyAnimeListTracking(b.config) {
		if err := updateMyAnimeListProgress(b.config, item.MalID, newProgress); err != nil {
			return err
		}
		if onResult != nil {
			go onResult(nil)
		}
	}

	if b.user != nil && item.AnilistID > 0 {
		b.userMu.Lock()
		list := b.user.AnimeList
		if b.user.ListSync != nil {
			list = b.user.ListSync.Current()
		}
		existing, err := FindAnimeByAnilistID(list, strconv.Itoa(item.AnilistID))
		var updated Entry
		if err == nil && existing != nil {
			updated = *existing
			updated.Progress = newProgress
			if item.TotalEpisodes > 0 && newProgress >= item.TotalEpisodes && strings.ToUpper(strings.TrimSpace(updated.Status)) != "COMPLETED" {
				updated.Status = "COMPLETED"
			} else if strings.ToUpper(strings.TrimSpace(updated.Status)) == "PLANNING" && newProgress > 0 {
				updated.Status = "CURRENT"
			}
		} else {
			status := "CURRENT"
			if item.TotalEpisodes > 0 && newProgress >= item.TotalEpisodes {
				status = "COMPLETED"
			}
			titleEn := item.EnglishTitle
			titleRo := item.RomajiTitle
			if titleEn == "" && titleRo == "" {
				titleEn = item.Title
			}
			updated = Entry{
				Status:     status,
				Progress:   newProgress,
				CoverImage: item.CoverURL,
				Media: Media{
					ID:       item.AnilistID,
					MalID:    item.MalID,
					Episodes: item.TotalEpisodes,
					Format:   item.Format,
					Status:   item.Status,
					IsAdult:  item.IsAdult,
					Genres:   item.Genres,
					Title:    AnimeTitle{English: titleEn, Romaji: titleRo},
				},
			}
		}
		UpsertEntryInAnimeList(&list, updated)
		b.user.AnimeList = list
		if b.user.ListSync != nil {
			b.user.ListSync.Replace(list, false)
		}
		b.userMu.Unlock()
		if b.libCh != nil {
			select {
			case b.libCh <- b.snapshotFromAnimeList(list):
			default:
			}
		}
	}
	return nil
}

func statusFromCategory(cat string) string {
	switch cat {
	case "Planning":
		return "PLANNING"
	case "Completed":
		return "COMPLETED"
	case "Paused":
		return "PAUSED"
	case "Dropped":
		return "DROPPED"
	case "Rewatching":
		return "REPEATING"
	default:
		return "CURRENT"
	}
}

func (b *TUIBridge) SaveTrackerEntry(ctx context.Context, upd tui.TrackerEntryUpdate) error {
	if IsPrivateSession() {
		return fmt.Errorf("private session (-nh): AniList/MAL updates are disabled")
	}
	if upd.AnilistID <= 0 && upd.MalID > 0 {
		if media, _, err := lookupAniListMediaByMalID(upd.MalID); err == nil && media.ID > 0 {
			upd.AnilistID = media.ID
			if upd.TotalEpisodes <= 0 && media.Episodes > 0 {
				upd.TotalEpisodes = media.Episodes
			}
		}
	}
	if upd.AnilistID <= 0 && upd.MalID <= 0 {
		return fmt.Errorf("anime has no AniList or MyAnimeList ID")
	}
	token := ""
	if b.user != nil {
		b.userMu.RLock()
		token = strings.TrimSpace(b.user.Token)
		b.userMu.RUnlock()
	}
	if token == "" && b.config != nil && UsesAniListTracking(b.config) {
		if stored, err := GetTokenFromFile(anilistTokenPath(b.config)); err == nil && strings.TrimSpace(stored) != "" {
			token = strings.TrimSpace(stored)
			if b.user != nil {
				b.userMu.Lock()
				b.user.Token = token
				b.userMu.Unlock()
			}
		}
	}

	var existing *Entry
	if b.user != nil {
		if upd.AnilistID > 0 {
			existing, _ = FindAnimeByAnilistID(b.user.AnimeList, strconv.Itoa(upd.AnilistID))
		}
		if existing == nil && upd.MalID > 0 {
			for _, cat := range [][]Entry{
				b.user.AnimeList.Watching,
				b.user.AnimeList.Planning,
				b.user.AnimeList.Completed,
				b.user.AnimeList.Paused,
				b.user.AnimeList.Dropped,
				b.user.AnimeList.Rewatching,
			} {
				for i := range cat {
					if cat[i].Media.MalID == upd.MalID {
						e := cat[i]
						existing = &e
						break
					}
				}
				if existing != nil {
					break
				}
			}
		}
	}

	entry := Entry{
		Status:      upd.Status,
		Progress:    upd.Progress,
		Score:       upd.Score,
		Repeat:      upd.Repeat,
		StartedAt:   FuzzyDate{Year: upd.StartedAt.Year, Month: upd.StartedAt.Month, Day: upd.StartedAt.Day},
		CompletedAt: FuzzyDate{Year: upd.CompletedAt.Year, Month: upd.CompletedAt.Month, Day: upd.CompletedAt.Day},
	}
	if existing != nil {
		entry.ListID = existing.ListID
		entry.Media = existing.Media
		entry.CoverImage = existing.CoverImage
		if entry.Media.ID == 0 && upd.AnilistID > 0 {
			entry.Media.ID = upd.AnilistID
		}
		if entry.Media.MalID == 0 && upd.MalID > 0 {
			entry.Media.MalID = upd.MalID
		}
		if entry.Media.Episodes == 0 && upd.TotalEpisodes > 0 {
			entry.Media.Episodes = upd.TotalEpisodes
		}
	} else {
		entry.Media = Media{
			ID:       upd.AnilistID,
			MalID:    upd.MalID,
			Episodes: upd.TotalEpisodes,
			Title:    AnimeTitle{English: upd.Title, Romaji: upd.Title},
		}
	}

	if err := SaveTrackedEntry(b.config, token, entry); err != nil {
		return err
	}

	if b.user != nil {
		b.userMu.Lock()
		list := b.user.AnimeList
		UpsertEntryInAnimeList(&list, entry)
		b.user.AnimeList = list
		if b.user.ListSync != nil {
			b.user.ListSync.Replace(list, false)
		}
		b.userMu.Unlock()
		if b.libCh != nil {
			select {
			case b.libCh <- b.snapshotFromAnimeList(list):
			default:
			}
		}
	}
	return nil
}

func (b *TUIBridge) OpenInBrowser(item tui.AnimeItem) error {
	var targetURL string
	preferMAL := EffectiveMetadataSource(b.config) == "myanimelist"
	switch {
	case preferMAL && item.MalID > 0:
		targetURL = fmt.Sprintf("https://myanimelist.net/anime/%d", item.MalID)
	case item.AnilistID > 0:
		targetURL = fmt.Sprintf("https://anilist.co/anime/%d", item.AnilistID)
	case item.MalID > 0:
		targetURL = fmt.Sprintf("https://myanimelist.net/anime/%d", item.MalID)
	default:
		return fmt.Errorf("no AniList or MyAnimeList URL available")
	}
	return browser.OpenURL(targetURL)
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
			ep := saved.Ep.Number
			if ep < 1 {
				ep = 1
			}
			item := tui.AnimeItem{
				ID:            fmt.Sprintf("al:%d", saved.AnilistId),
				AnilistID:     saved.AnilistId,
				MalID:         saved.MalId,
				ProviderID:    saved.ProviderId,
				ProviderName:  saved.ProviderName,
				Title:         GetAnimeName(*saved),
				EnglishTitle:  saved.Title.English,
				RomajiTitle:   saved.Title.Romaji,
				ResumeEpisode: ep,
				ResumeSeconds: saved.Ep.Player.PlaybackTime,
				IsTracked:     true,
			}
			if b.user != nil {
				b.userMu.RLock()
				list := b.user.AnimeList
				syncPtr := b.user.ListSync
				b.userMu.RUnlock()
				if syncPtr != nil {
					list = syncPtr.Current()
				}
				if entry, findErr := FindAnimeByAnilistID(list, strconv.Itoa(saved.AnilistId)); findErr == nil && entry != nil {
					if prefTitle := mediaDisplayTitle(entry.Media, b.config); prefTitle != "" {
						item.Title = prefTitle
					}
					item.EnglishTitle = entry.Media.Title.English
					item.RomajiTitle = entry.Media.Title.Romaji
					item.MalID = entry.Media.MalID
					item.TotalEpisodes = entry.Media.Episodes
					item.CoverURL = entry.CoverImage
					item.Genres = append([]string(nil), entry.Media.Genres...)
					item.IsAdult = entry.Media.IsAdult
					item.Progress = entry.Progress
				}
			}
			return &item, ep, true
		}
	}
	return nil, 0, false
}

func defaultNonEmpty(v, fallback string) string {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return fallback
}

func (b *TUIBridge) LoadSettings() tui.SettingsState {
	return tui.SettingsState{
		Player:                     b.config.Player,
		SubOrDub:                   b.config.SubOrDub,
		SubStyle:                   b.config.SubStyle,
		SubsLanguage:               defaultNonEmpty(b.config.SubsLanguage, "english"),
		NextEpisodePrompt:          b.config.NextEpisodePrompt,
		StreamQuality:              NormalizeStreamQuality(b.config.StreamQuality),
		SkipOp:                     b.config.SkipOp,
		SkipEd:                     b.config.SkipEd,
		SkipFiller:                 b.config.SkipFiller,
		SkipRecap:                  b.config.SkipRecap,
		MpvEpisodePlaylist:         b.config.MpvEpisodePlaylist,
		ImageProtocol:              b.config.ImageProtocol,
		MetadataSource:             NormalizeMetadataSource(b.config.MetadataSource),
		AnimeNameLanguage:          NormalizeAnimeNameLanguage(b.config.AnimeNameLanguage),
		Theme:                      b.config.Theme,
		Provider:                   b.config.Provider,
		TrackingRemote:             RemoteTrackingDisplayName(b.config),
		PrivateTrackingRemote:      EffectivePrivateTrackingRemote(b.config),
		StartTab:                   defaultNonEmpty(strings.ToLower(strings.TrimSpace(b.config.StartTab)), "watch"),
		DefaultMode:                NormalizeDefaultMode(b.config.DefaultMode),
		VimKeys:                    b.config.VimKeys,
		DiscordPresence:            b.config.DiscordPresence,
		DiscordDisableAdult:        DiscordDisableAdultEnabled(b.config),
		DiscordClientId:            b.config.DiscordClientId,
		DiscordPreset:              tui.LoadDiscordRPCConfig(b.ThemeConfigDir()).Preset,
		HideMatureContent:            HideMatureContentEnabled(b.config),
		HideRestrictedCovers:         HideRestrictedCoversEnabled(b.config),
		DisableDubSubtitles:          b.config.DisableDubSubtitles,
		NoSaveCustomSourcesInPrivate: NoSaveCustomSourcesInPrivateEnabled(b.config),
		UIScale:                      NormalizeUIScale(b.config.UIScale),
		DownloadDir:                b.config.DownloadDir,
		DownloadToWorkingDirectory: b.config.DownloadToWorkingDirectory,
		StartMenuIcon:              b.config.StartMenuIcon || desktop.IsInstalled(""),
		PercentageToMarkComplete:   b.config.PercentageToMarkComplete,
		MpvPlaybackStartTimeout:    b.config.MpvPlaybackStartTimeout,
		MpvArgs:                    strings.Join(b.config.MpvArgs, " "),
		ScoreOnCompletion:          b.config.ScoreOnCompletion,
		SaveMpvSpeed:               b.config.SaveMpvSpeed,
		ShowNewEpisodes:            b.config.ShowNewEpisodes,
		CheckUpdates:               b.config.CheckUpdates,
		ProviderOrderMode:          NormalizeProviderOrderMode(b.config.ProviderOrderMode),
		LowEndMode:                 b.config.LowEndMode,
		SearchSort:                 defaultNonEmpty(b.config.SearchSort, "relevance"),
		SearchBackend:              defaultNonEmpty(b.config.SearchBackend, "auto"),
		SkipSourceVerify:           b.config.SkipSourceVerify,
	}
}

func (b *TUIBridge) SaveSettings(s tui.SettingsState) error {
	nextMetaSource := NormalizeMetadataSource(s.MetadataSource)
	metaSourceChanged := b.config.MetadataSource != nextMetaSource
	nextLang := NormalizeAnimeNameLanguage(b.config.AnimeNameLanguage)
	if strings.TrimSpace(s.AnimeNameLanguage) != "" {
		nextLang = NormalizeAnimeNameLanguage(s.AnimeNameLanguage)
	}
	nameLangChanged := NormalizeAnimeNameLanguage(b.config.AnimeNameLanguage) != nextLang

	if strings.TrimSpace(s.Player) != "" {
		b.config.Player = strings.TrimSpace(s.Player)
	}
	b.config.SubOrDub = s.SubOrDub
	b.config.SubStyle = s.SubStyle
	if strings.TrimSpace(s.SubsLanguage) != "" {
		b.config.SubsLanguage = strings.ToLower(strings.TrimSpace(s.SubsLanguage))
	}
	b.config.NextEpisodePrompt = s.NextEpisodePrompt
	b.config.StreamQuality = NormalizeStreamQuality(s.StreamQuality)
	b.config.SkipOp = s.SkipOp
	b.config.SkipEd = s.SkipEd
	b.config.SkipFiller = s.SkipFiller
	b.config.SkipRecap = s.SkipRecap
	b.config.MpvEpisodePlaylist = s.MpvEpisodePlaylist
	b.config.ImageProtocol = s.ImageProtocol
	b.config.MetadataSource = nextMetaSource
	b.config.AnimeNameLanguage = nextLang
	b.config.Theme = s.Theme
	if strings.EqualFold(strings.TrimSpace(s.StartTab), "library") {
		b.config.StartTab = "library"
	} else {
		b.config.StartTab = "watch"
	}
	b.config.DefaultMode = NormalizeDefaultMode(s.DefaultMode)
	if strings.TrimSpace(s.PrivateTrackingRemote) != "" {
		b.config.PrivateTrackingRemote = normalizeRemoteTracker(s.PrivateTrackingRemote)
		if b.config.PrivateTrackingRemote == "" {
			b.config.PrivateTrackingRemote = TrackingRemoteNone
		}
		SetPrivateTrackerOverride(b.config.PrivateTrackingRemote)
	}
	b.config.VimKeys = s.VimKeys
	b.config.DiscordPresence = s.DiscordPresence
	b.config.DiscordDisableAdult = s.DiscordDisableAdult
	if strings.TrimSpace(s.DiscordClientId) != "" {
		b.config.DiscordClientId = strings.TrimSpace(s.DiscordClientId)
	}
	hideMatureChanged := b.config.HideMatureContent != s.HideMatureContent
	b.config.HideMatureContent = s.HideMatureContent
	b.config.HideRestrictedCovers = s.HideRestrictedCovers
	b.config.DisableDubSubtitles = s.DisableDubSubtitles
	b.config.NoSaveCustomSourcesInPrivate = s.NoSaveCustomSourcesInPrivate
	b.config.LowEndMode = s.LowEndMode
	if strings.TrimSpace(s.SearchSort) != "" {
		b.config.SearchSort = strings.ToLower(strings.TrimSpace(s.SearchSort))
	}
	if strings.TrimSpace(s.SearchBackend) != "" {
		b.config.SearchBackend = strings.ToLower(strings.TrimSpace(s.SearchBackend))
	}
	b.config.SkipSourceVerify = s.SkipSourceVerify
	b.config.UIScale = NormalizeUIScale(s.UIScale)
	b.config.DownloadToWorkingDirectory = s.DownloadToWorkingDirectory
	if strings.TrimSpace(s.DownloadDir) != "" {
		b.config.DownloadDir = strings.TrimSpace(s.DownloadDir)
	}
	if s.PercentageToMarkComplete >= 50 && s.PercentageToMarkComplete <= 100 {
		b.config.PercentageToMarkComplete = s.PercentageToMarkComplete
	}
	if s.MpvPlaybackStartTimeout >= 5 && s.MpvPlaybackStartTimeout <= 600 {
		b.config.MpvPlaybackStartTimeout = s.MpvPlaybackStartTimeout
	}
	b.config.MpvArgs = strings.Fields(s.MpvArgs)
	b.config.ScoreOnCompletion = s.ScoreOnCompletion
	b.config.SaveMpvSpeed = s.SaveMpvSpeed
	b.config.ShowNewEpisodes = s.ShowNewEpisodes
	b.config.CheckUpdates = s.CheckUpdates
	b.config.StartMenuIcon = s.StartMenuIcon
	if strings.TrimSpace(s.ProviderOrderMode) != "" {
		b.config.ProviderOrderMode = NormalizeProviderOrderMode(s.ProviderOrderMode)
	}
	SetGlobalConfig(b.config)
	if b.dlManager != nil {
		b.dlManager.UpdateOutputConfig(b.config.DownloadDir, b.config.DownloadToWorkingDirectory)
	}

	if metaSourceChanged || nameLangChanged {
		b.detailsMu.Lock()
		b.detailsCache = make(map[string]tui.AnimeItem)
		b.detailsMu.Unlock()
	}
	if hideMatureChanged {
		b.recMu.Lock()
		b.recItems = nil
		b.recFetchedAt = time.Time{}
		b.recMu.Unlock()
	}

	if IsPrivateSession() {
		return fmt.Errorf("private session (-nh): settings applied in memory only (not saved to disk)")
	}

	// Sync Start Menu / App Launcher icon if its state changed (desktop OS only).
	if runtime.GOOS != "android" && os.Getenv("KAIDY_ANDROID") != "1" && s.StartMenuIcon != desktop.IsInstalled("") {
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
		if !os.IsNotExist(err) {
			return fmt.Errorf("read config before saving settings: %w", err)
		}
		cfgMap = defaultConfigMap()
	}
	if strings.TrimSpace(s.Player) != "" {
		cfgMap["Player"] = strings.TrimSpace(s.Player)
	}
	cfgMap["SubOrDub"] = s.SubOrDub
	cfgMap["SubStyle"] = s.SubStyle
	if b.config.SubsLanguage != "" {
		cfgMap["SubsLanguage"] = b.config.SubsLanguage
	}
	cfgMap["NextEpisodePrompt"] = strconv.FormatBool(b.config.NextEpisodePrompt)
	cfgMap["StreamQuality"] = NormalizeStreamQuality(s.StreamQuality)
	cfgMap["SkipOp"] = strconv.FormatBool(s.SkipOp)
	cfgMap["SkipEd"] = strconv.FormatBool(s.SkipEd)
	cfgMap["SkipFiller"] = strconv.FormatBool(s.SkipFiller)
	cfgMap["SkipRecap"] = strconv.FormatBool(s.SkipRecap)
	cfgMap["MpvEpisodePlaylist"] = strconv.FormatBool(s.MpvEpisodePlaylist)
	cfgMap["ImageProtocol"] = s.ImageProtocol
	cfgMap["MetadataSource"] = NormalizeMetadataSource(s.MetadataSource)
	cfgMap["AnimeNameLanguage"] = nextLang
	cfgMap["Theme"] = s.Theme
	cfgMap["StartTab"] = b.config.StartTab
	cfgMap["DefaultMode"] = b.config.DefaultMode
	cfgMap["RofiSelection"] = strconv.FormatBool(b.config.DefaultMode == "rofi")
	cfgMap["ClassicTUI"] = strconv.FormatBool(b.config.DefaultMode == "classic")
	if strings.TrimSpace(b.config.PrivateTrackingRemote) != "" {
		cfgMap["PrivateTrackingRemote"] = b.config.PrivateTrackingRemote
	}
	cfgMap["VimKeys"] = strconv.FormatBool(s.VimKeys)
	cfgMap["DiscordPresence"] = strconv.FormatBool(s.DiscordPresence)
	cfgMap["DiscordDisableAdult"] = strconv.FormatBool(s.DiscordDisableAdult)
	if strings.TrimSpace(s.DiscordClientId) != "" {
		cfgMap["DiscordClientId"] = strings.TrimSpace(s.DiscordClientId)
	}
	cfgMap["HideMatureContent"] = strconv.FormatBool(s.HideMatureContent)
	cfgMap["HideRestrictedCovers"] = strconv.FormatBool(s.HideRestrictedCovers)
	cfgMap["DisableDubSubtitles"] = strconv.FormatBool(s.DisableDubSubtitles)
	cfgMap["NoSaveCustomSourcesInPrivate"] = strconv.FormatBool(s.NoSaveCustomSourcesInPrivate)
	cfgMap["UIScale"] = NormalizeUIScale(s.UIScale)
	cfgMap["DownloadToWorkingDirectory"] = strconv.FormatBool(s.DownloadToWorkingDirectory)
	cfgMap["DownloadDir"] = b.config.DownloadDir
	if b.config.PercentageToMarkComplete > 0 {
		cfgMap["PercentageToMarkComplete"] = strconv.Itoa(b.config.PercentageToMarkComplete)
	}
	if b.config.MpvPlaybackStartTimeout > 0 {
		cfgMap["MpvPlaybackStartTimeout"] = strconv.Itoa(b.config.MpvPlaybackStartTimeout)
	}
	if mpvJSON, jErr := json.Marshal(b.config.MpvArgs); jErr == nil {
		cfgMap["MpvArgs"] = string(mpvJSON)
	}
	cfgMap["ScoreOnCompletion"] = strconv.FormatBool(b.config.ScoreOnCompletion)
	cfgMap["SaveMpvSpeed"] = strconv.FormatBool(b.config.SaveMpvSpeed)
	cfgMap["ShowNewEpisodes"] = strconv.FormatBool(b.config.ShowNewEpisodes)
	cfgMap["CheckUpdates"] = strconv.FormatBool(b.config.CheckUpdates)
	cfgMap["StartMenuIcon"] = strconv.FormatBool(s.StartMenuIcon)
	cfgMap["ProviderOrderMode"] = NormalizeProviderOrderMode(b.config.ProviderOrderMode)
	cfgMap["LowEndMode"] = strconv.FormatBool(b.config.LowEndMode)
	cfgMap["SearchSort"] = defaultNonEmpty(b.config.SearchSort, "relevance")
	cfgMap["SearchBackend"] = defaultNonEmpty(b.config.SearchBackend, "auto")
	cfgMap["SkipSourceVerify"] = strconv.FormatBool(b.config.SkipSourceVerify)
	return SaveConfigToFile(b.configPath, cfgMap)
}

func (b *TUIBridge) LoadSources() tui.SourcesState {
	customList, _ := ActiveCustomSources(b.ThemeConfigDir())
	customMap := make(map[string]CustomSourceConfig, len(customList))
	for _, c := range customList {
		customMap[c.Name] = c
	}

	disabledMap := make(map[string]bool)
	for _, dn := range parseDisabledProviderNames(b.config.DisabledProviders) {
		disabledMap[dn] = true
	}

	// Build full candidate list preserving user's manual order first, then any remaining active/custom sources.
	var candidates []string
	seen := make(map[string]bool)
	addCand := func(name string) {
		canon := providers.NormalizeName(name)
		if canon == "" {
			canon = strings.ToLower(strings.TrimSpace(name))
		}
		if canon == "" || seen[canon] {
			return
		}
		if meta, ok := providers.MetaFor(canon); ok && meta.DefaultDisabled {
			if _, isCustom := customMap[canon]; !isCustom {
				return
			}
		}
		seen[canon] = true
		candidates = append(candidates, canon)
	}

	rawProv := strings.TrimSpace(b.config.Provider)
	if rawProv != "" && !isStackedProviderConfig(rawProv) {
		parsed, _ := parseProviderConfig(rawProv)
		for _, n := range parsed {
			addCand(n)
		}
	}
	for _, n := range preferredProviderOrder {
		addCand(n)
	}
	for _, n := range providers.RegisteredNames() {
		addCand(n)
	}
	for _, c := range customList {
		addCand(c.Name)
	}

	orderMode := NormalizeProviderOrderMode(b.config.ProviderOrderMode)
	if orderMode == "auto" {
		candidates = RankProvidersSmart(candidates)
	}

	stats := GetProviderStatsSnapshot()
	entries := make([]tui.SourceEntry, 0, len(candidates))
	for _, name := range candidates {
		c, isCustom := customMap[name]
		enabled := !disabledMap[name]
		if isCustom {
			enabled = c.Enabled && !disabledMap[name]
		}
		se := tui.SourceEntry{
			Name:    name,
			Enabled: enabled,
			Custom:  isCustom,
			Healthy: true,
		}
		if isCustom {
			se.Temporary = c.Temporary
			se.Type = c.Type
			se.BaseURL = c.BaseURL
			se.Command = c.Command
			se.Referrer = c.Referrer
			se.SearchPath = c.SearchPath
			se.SearchParam = c.SearchParam
			se.TokenEnv = c.TokenEnv
		}
		if st, ok := stats[name]; ok {
			se.AvgLatencyMs = st.AvgLatencyMs
			se.Successes = st.Successes
			se.Failures = st.Failures
			se.ConsecFails = st.ConsecFails
			se.SuccessRate = st.SuccessRatePct()
			se.Healthy = st.ConsecFails == 0
		}
		entries = append(entries, se)
	}

	return tui.SourcesState{
		OrderMode:                    orderMode,
		Sources:                      entries,
		NoSaveCustomSourcesInPrivate: NoSaveCustomSourcesInPrivateEnabled(b.config),
		PrivateMode:                  IsPrivateSession(),
	}
}

func (b *TUIBridge) SaveSources(s tui.SourcesState) error {
	var customList []CustomSourceConfig
	var enabledNames []string
	var disabledNames []string
	var persistedEnabledNames []string
	var persistedDisabledNames []string
	var persistedCustomCount int

	for _, src := range s.Sources {
		if src.Custom {
			customList = append(customList, CustomSourceConfig{
				Name:        src.Name,
				Type:        src.Type,
				BaseURL:     src.BaseURL,
				Command:     src.Command,
				Referrer:    src.Referrer,
				SearchPath:  src.SearchPath,
				SearchParam: src.SearchParam,
				TokenEnv:    src.TokenEnv,
				Enabled:     src.Enabled,
				Temporary:   src.Temporary,
			})
			if !src.Temporary {
				persistedCustomCount++
			}
		}
		if src.Enabled {
			enabledNames = append(enabledNames, src.Name)
			if !(src.Custom && src.Temporary) {
				persistedEnabledNames = append(persistedEnabledNames, src.Name)
			}
		} else {
			disabledNames = append(disabledNames, src.Name)
			if !(src.Custom && src.Temporary) {
				persistedDisabledNames = append(persistedDisabledNames, src.Name)
			}
		}
	}

	b.config.NoSaveCustomSourcesInPrivate = s.NoSaveCustomSourcesInPrivate
	orderMode := NormalizeProviderOrderMode(s.OrderMode)
	b.config.ProviderOrderMode = orderMode
	if len(enabledNames) > 0 {
		if orderMode == "auto" && len(disabledNames) == 0 && len(customList) == 0 && providerListsEqual(enabledNames, defaultEnabledProviderStack()) {
			b.config.Provider = stackedProviderConfigValue
		} else {
			b.config.Provider = formatProviderConfigValue(enabledNames, false)
		}
	} else {
		b.config.Provider = stackedProviderConfigValue
	}
	if len(disabledNames) == 0 {
		b.config.DisabledProviders = "[]"
	} else if dj, err := json.Marshal(disabledNames); err == nil {
		b.config.DisabledProviders = string(dj)
	}
	SetGlobalConfig(b.config)

	b.recMu.Lock()
	b.recItems = nil
	b.recSource = ""
	b.recFetchedAt = time.Time{}
	b.recMu.Unlock()
	b.detailsMu.Lock()
	b.detailsCache = make(map[string]tui.AnimeItem)
	b.detailsMu.Unlock()

	if s.SessionOnly {
		RegisterCustomSourcesForDir(b.ThemeConfigDir(), customList)
		return nil
	}

	if IsPrivateSession() {
		if s.NoSaveCustomSourcesInPrivate {
			RegisterCustomSourcesForDir(b.ThemeConfigDir(), customList)
			return nil
		}
		return SaveCustomSources(b.ThemeConfigDir(), customList)
	}

	if err := SaveCustomSources(b.ThemeConfigDir(), customList); err != nil {
		return err
	}
	if b.configPath == "" {
		return nil
	}
	cfgMap, err := LoadConfigFromFile(b.configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("read config before saving sources: %w", err)
		}
		cfgMap = defaultConfigMap()
	}
	persistedProvider := stackedProviderConfigValue
	if len(persistedEnabledNames) > 0 {
		if orderMode == "auto" && len(persistedDisabledNames) == 0 && persistedCustomCount == 0 && providerListsEqual(persistedEnabledNames, defaultEnabledProviderStack()) {
			persistedProvider = stackedProviderConfigValue
		} else {
			persistedProvider = formatProviderConfigValue(persistedEnabledNames, false)
		}
	}
	persistedDisabled := "[]"
	if len(persistedDisabledNames) > 0 {
		if dj, jErr := json.Marshal(persistedDisabledNames); jErr == nil {
			persistedDisabled = string(dj)
		}
	}
	cfgMap["ProviderOrderMode"] = b.config.ProviderOrderMode
	cfgMap["Provider"] = persistedProvider
	cfgMap["DisabledProviders"] = persistedDisabled
	cfgMap["NoSaveCustomSourcesInPrivate"] = strconv.FormatBool(b.config.NoSaveCustomSourcesInPrivate)
	return SaveConfigToFile(b.configPath, cfgMap)
}

func (b *TUIBridge) ResetSourceStats() error {
	return ResetSmartSourceStats()
}

func (b *TUIBridge) ProbeWebSource(ctx context.Context, rawURL string) tui.WebProbeResult {
	res := ProbeWebSource(ctx, rawURL, sharedHTTPClient)
	out := tui.WebProbeResult{
		OK:          res.OK,
		URL:         res.URL,
		BaseURL:     res.BaseURL,
		Name:        res.Name,
		Reason:      res.Reason,
		SearchPath:  res.SearchPath,
		SearchParam: res.SearchParam,
		Samples:     make([]tui.WebProbeSample, 0, len(res.Samples)),
	}
	for _, s := range res.Samples {
		out.Samples = append(out.Samples, tui.WebProbeSample{
			Title:    s.Title,
			URL:      s.URL,
			Episodes: s.Episodes,
		})
	}
	return out
}

func (b *TUIBridge) DownloadManager() *downloader.Manager { return b.dlManager }
func (b *TUIBridge) CoverRenderer() *cover.Renderer       { return b.covers }
func (b *TUIBridge) ThemeConfigDir() string               { return filepath.Dir(b.configPath) }
func (b *TUIBridge) Version() string { return b.version }
func (b *TUIBridge) AvailableUpdate() string {
	if IsPrivateSession() {
		return ""
	}
	return AvailableUpdateVersion(b.config, b.version)
}
func (b *TUIBridge) UpdateNotices() <-chan string { return b.updateCh }
func (b *TUIBridge) PrivateMode() bool            { return IsPrivateSession() }

func (b *TUIBridge) ClearHomeCache() {
	b.recMu.Lock()
	b.recItems = nil
	b.recSource = ""
	b.recFetchedAt = time.Time{}
	b.recMu.Unlock()
}

func (b *TUIBridge) Recommendations(ctx context.Context) (string, []tui.AnimeItem) {
	b.recMu.RLock()
	if len(b.recItems) > 0 && time.Since(b.recFetchedAt) < 10*time.Minute {
		src := b.recSource
		items := append([]tui.AnimeItem(nil), b.recItems...)
		b.recMu.RUnlock()
		return src, items
	}
	b.recMu.RUnlock()

	if ctx == nil {
		ctx = context.Background()
	}
	rctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()

	var src string
	var items []tui.AnimeItem
	if s, it := SourceHomepageRecommendations(rctx, b.LoadSources().Sources, sharedHTTPClient); len(it) > 0 {
		src, items = s, it
	} else {
		src, items = FetchAniListTrendingHomepage(rctx, HideMatureContentEnabled(b.config), sharedHTTPClient)
	}
	if len(items) > 0 {
		b.recMu.Lock()
		b.recSource = src
		b.recItems = append([]tui.AnimeItem(nil), items...)
		b.recFetchedAt = time.Now()
		b.recMu.Unlock()
	}
	return src, items
}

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
		IsAdult:       item.IsAdult,
		AgeRating:     item.Rating,
		Genres:        append([]string(nil), item.Genres...),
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
	anime.SkipRemoteSync = IsPrivateSession() || req.Untracked || item.AnilistID <= 0

	// Restore local playback resume timestamp if watching the saved episode.
	if !IsPrivateSession() && req.Resume && databaseAnimes != nil && anime.AnilistId > 0 {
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
	if !IsPrivateSession() && anime.AnilistId > 0 {
		historyFile := filepath.Join(os.ExpandEnv(config.StoragePath), "kaidy_history.txt")
		_ = LocalUpdateAnime(historyFile, anime.AnilistId, anime.ProviderId, anime.Ep.Number, anime.Ep.Player.PlaybackTime, ConvertSecondsToMinutes(anime.Ep.Duration), GetAnimeName(*anime), CurrentAnimeProviderName(anime))
	}

	return nil
}
