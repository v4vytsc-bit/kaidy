package internal

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/webui"
)

type webUIBridge struct {
	*TUIBridge
	trackerMu sync.Mutex
}

// RunWebUI starts Kaidy's local Anikoto-style streaming web app (-web) and blocks until closed.
func RunWebUI(ctx context.Context, config *KaidyConfig, configPath string, user *User, databaseAnimes *[]Anime, version, windowMode string, webPort int) error {
	_ = theme.EnsureDefaultFile(filepath.Dir(configPath))

	tb := NewTUIBridge(config, configPath, user, databaseAnimes, version)
	defer tb.Close()

	// Pre-warm AniList/MAL library & Trending feed asynchronously while the window opens
	// so startup is instantaneous instead of blocking before the HTTP server binds.
	SetGlobalUser(user)
	go func() {
		if UsesRemoteTracking(config) {
			_ = LoadTokenForConfiguredTracking(config, user)
		}
		if err := InitializeUserAnimeList(config, user); err != nil {
			Log("Warning initializing anime list for Web UI: " + err.Error())
		}
	}()
	go func() {
		pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, _ = tb.Recommendations(pctx)
	}()

	addr := ""
	if webPort > 0 {
		addr = fmt.Sprintf("127.0.0.1:%d", webPort)
	}
	bridge := &webUIBridge{TUIBridge: tb}
	return webui.Run(ctx, bridge, webui.Options{
		WindowMode: windowMode,
		Addr:       addr,
		HTTPClient: sharedHTTPClient,
	})
}

func (b *webUIBridge) ResolveEpisodePlayback(ctx context.Context, item tui.AnimeItem, episode int, mode, quality string) (webui.ResolvedPlayback, error) {
	cfg := *b.config
	if strings.EqualFold(strings.TrimSpace(mode), "dub") {
		cfg.SubOrDub = "dub"
	} else {
		cfg.SubOrDub = "sub"
	}
	if episode < 1 {
		episode = 1
	}

	title := item.DisplayTitle()
	if strings.TrimSpace(title) == "" {
		title = strings.TrimSpace(item.Title)
	}

	animeObj := animeFromTUIItem(item)
	if animeObj.Title.English == "" && animeObj.Title.Romaji == "" {
		animeObj.Title.English = title
	}
	animeObj.Ep.Number = episode

	// When the user explicitly switches servers in the Web UI, pin resolution to that server.
	forcedProvider := ""
	if strings.TrimSpace(item.ProviderName) != "" && strings.TrimSpace(item.ProviderID) == "" {
		forcedProvider = strings.TrimSpace(item.ProviderName)
		cfg.Provider = forcedProvider
		animeObj.ProviderName = forcedProvider
	}

	if animeObj.ProviderId == "" {
		results, _, err := stackedSearchWithExpansion(&cfg, &animeObj, title, cfg.SubOrDub)
		if err != nil && len(results) == 0 {
			return webui.ResolvedPlayback{}, err
		}
		scope := identityScope{query: title, mode: cfg.SubOrDub}
		if matched, ok := identityMatchProviderOption(results, &animeObj, scope); ok {
			animeObj.ProviderId = matched.Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(matched.Key)
		} else if len(results) > 0 {
			ranked := rankProviderSearchOptions(results, &animeObj, title, nil)
			animeObj.ProviderId = ranked[0].Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(ranked[0].Key)
		}
	}

	res, err := ResolveEpisodeURLForPlayback(cfg, &animeObj, episode)
	if err != nil || len(res.Links) == 0 {
		if err != nil {
			return webui.ResolvedPlayback{}, err
		}
		return webui.ResolvedPlayback{}, fmt.Errorf("no stream links found for %s ep %d", title, episode)
	}

	qual := strings.TrimSpace(quality)
	if qual == "" {
		qual = cfg.StreamQuality
	}
	bestLink := PrioritizeLinkForQuality(res.Links, qual)

	streams := make([]webui.StreamOption, 0, len(res.Links))
	selectedIdx := 0
	hasAnySub := false
	for i, link := range res.Links {
		if link == bestLink {
			selectedIdx = len(streams)
		}
		ref := animeObj.Ep.StreamReferrer
		subURL := animeObj.Ep.SubtitleURL
		if hint, ok := res.LinkHints[link]; ok {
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
		if subURL != "" {
			hasAnySub = true
		}
		streamUA, streamCookie := lookupCustomStreamHeaders(link)
		isHLS := detectStreamIsHLS(ctx, link, ref, streamUA, streamCookie)
		streams = append(streams, webui.StreamOption{
			Label:            webStreamOptionLabel(link, res.ProviderName, i+1, isHLS),
			URL:              link,
			Referrer:         ref,
			UserAgent:        streamUA,
			Cookie:           streamCookie,
			SubtitleURL:      subURL,
			SubtitleReferrer: ref,
			IsHLS:            isHLS,
		})
	}

	// Borrow the English subtitle track best-effort when Dub omits captions OR when
	// switching to a Sub server that didn't return an external soft caption track.
	// Skip for custom web sources so non-anime videos start immediately.
	isCustomProv := CustomSourceNames()[NormalizeCustomSourceName(res.ProviderName)]
	if !hasAnySub && !isCustomProv && (cfg.SubOrDub == "dub" || forcedProvider != "") {
		subURL, subRef := fetchFallbackEnglishSubtitleForAnime(ctx, cfg, animeObj, title, episode)
		if subURL != "" {
			for i := range streams {
				streams[i].SubtitleURL = subURL
				streams[i].SubtitleReferrer = subRef
			}
		}
	}

	if !IsPrivateSession() && animeObj.AnilistId > 0 && animeObj.ProviderId != "" {
		historyFile := filepath.Join(os.ExpandEnv(b.config.StoragePath), "kaidy_history.txt")
		_ = LocalUpdateAnime(historyFile, animeObj.AnilistId, animeObj.ProviderId, episode, 0, 0, GetAnimeName(animeObj), res.ProviderName)
	}

	return webui.ResolvedPlayback{
		ProviderID:   animeObj.ProviderId,
		ProviderName: res.ProviderName,
		Mode:         cfg.SubOrDub,
		Episode:      episode,
		Streams:      streams,
		SelectedIdx:  selectedIdx,
	}, nil
}

func fetchFallbackEnglishSubtitleForAnime(ctx context.Context, baseCfg KaidyConfig, animeObj Anime, title string, episode int) (string, string) {
	subCfg := baseCfg
	subCfg.SubOrDub = "sub"
	subCfg.SubStyle = "soft"
	subAnime := animeObj
	subAnime.Ep.SubtitleURL = ""
	subAnime.Ep.StreamReferrer = ""

	type subResult struct {
		url string
		ref string
	}
	ch := make(chan subResult, 1)
	go func() {
		tryResolve := func(candidate Anime) (string, string) {
			res, err := ResolveEpisodeURLForPlayback(subCfg, &candidate, episode)
			if err != nil {
				return "", ""
			}
			for _, link := range res.Links {
				if hint, ok := res.LinkHints[link]; ok && strings.TrimSpace(hint.Subtitle) != "" {
					ref := hint.Referrer
					if ref == "" && res.ProviderName != "" {
						ref = providers.Referrer(res.ProviderName)
					}
					return strings.TrimSpace(hint.Subtitle), ref
				}
			}
			if strings.TrimSpace(candidate.Ep.SubtitleURL) != "" {
				ref := candidate.Ep.StreamReferrer
				if ref == "" && res.ProviderName != "" {
					ref = providers.Referrer(res.ProviderName)
				}
				return strings.TrimSpace(candidate.Ep.SubtitleURL), ref
			}
			return "", ""
		}

		if u, r := tryResolve(subAnime); u != "" {
			ch <- subResult{url: u, ref: r}
			return
		}
		// If the dub provider had no sub track (or broken subtitle), try stacked search across other providers.
		fresh := subAnime
		fresh.ProviderId = ""
		fresh.ProviderName = ""
		results, _, err := stackedSearchWithExpansion(&subCfg, &fresh, title, "sub")
		if err == nil && len(results) > 0 {
			scope := identityScope{query: title, mode: "sub"}
			if matched, ok := identityMatchProviderOption(results, &fresh, scope); ok {
				fresh.ProviderId = matched.Key
				fresh.ProviderName, _, _ = ParseProviderQualifiedID(matched.Key)
			} else {
				ranked := rankProviderSearchOptions(results, &fresh, title, nil)
				fresh.ProviderId = ranked[0].Key
				fresh.ProviderName, _, _ = ParseProviderQualifiedID(ranked[0].Key)
			}
			if u, r := tryResolve(fresh); u != "" {
				ch <- subResult{url: u, ref: r}
				return
			}
		}
		ch <- subResult{}
	}()

	select {
	case r := <-ch:
		return r.url, r.ref
	case <-time.After(6 * time.Second):
		return "", ""
	case <-ctx.Done():
		return "", ""
	}
}

func detectStreamIsHLS(ctx context.Context, rawURL, ref, userAgent, cookie string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.Contains(lower, ".m3u8") || strings.Contains(lower, "m3u8") {
		return true
	}
	if strings.Contains(lower, ".mp4") || strings.Contains(lower, ".mkv") || strings.Contains(lower, ".webm") {
		return false
	}
	// Extensionless signed CDN URLs (e.g. anipm, animex, custom sources) may serve HLS playlists or MP4s.
	pctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false
	}
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		ua = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Range", "bytes=0-63")
	if strings.TrimSpace(ref) != "" {
		req.Header.Set("Referer", strings.TrimSpace(ref))
	}
	if strings.TrimSpace(cookie) != "" {
		req.Header.Set("Cookie", strings.TrimSpace(cookie))
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "mpegurl") || strings.Contains(ct, "x-mpegurl") {
		return true
	}
	buf, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	return strings.HasPrefix(strings.TrimSpace(string(buf)), "#EXTM3U")
}

func webStreamOptionLabel(rawURL, providerName string, idx int, isHLS bool) string {
	lower := strings.ToLower(rawURL)
	qual := ""
	for _, q := range []string{"1080p", "720p", "480p", "360p", "1080", "720", "480", "360"} {
		if strings.Contains(lower, q) {
			if !strings.HasSuffix(q, "p") {
				q += "p"
			}
			qual = q
			break
		}
	}
	kind := "MP4"
	if isHLS {
		kind = "HLS"
	}
	base := strings.TrimSpace(providerName)
	if base == "" {
		base = fmt.Sprintf("Server %d", idx)
	}
	if qual != "" {
		return fmt.Sprintf("%s · %s (%s)", base, qual, kind)
	}
	if idx > 1 {
		return fmt.Sprintf("%s #%d (%s)", base, idx, kind)
	}
	return fmt.Sprintf("%s · Auto (%s)", base, kind)
}

func (b *webUIBridge) FetchAniSkip(ctx context.Context, malID, anilistID, episode int) webui.SkipTimes {
	if episode < 1 {
		return webui.SkipTimes{}
	}
	if malID <= 0 && anilistID > 0 {
		if resolved, err := GetAnimeMalID(anilistID); err == nil && resolved > 0 {
			malID = resolved
		}
	}
	if malID <= 0 {
		return webui.SkipTimes{}
	}
	raw, err := GetAniSkipData(malID, episode)
	if err != nil || raw == "" {
		return webui.SkipTimes{}
	}
	var tmp Anime
	if err := ParseAniSkipResponse(raw, &tmp, 0); err != nil {
		return webui.SkipTimes{}
	}
	var out webui.SkipTimes
	if tmp.Ep.SkipTimes.Op.End > tmp.Ep.SkipTimes.Op.Start {
		out.Op = &webui.SkipInterval{Start: tmp.Ep.SkipTimes.Op.Start, End: tmp.Ep.SkipTimes.Op.End}
	}
	if tmp.Ep.SkipTimes.Ed.End > tmp.Ep.SkipTimes.Ed.Start {
		out.Ed = &webui.SkipInterval{Start: tmp.Ep.SkipTimes.Ed.Start, End: tmp.Ep.SkipTimes.Ed.End}
	}
	return out
}

func (b *webUIBridge) LaunchExternalPlayer(req webui.PlayExternalRequest) (string, error) {
	cfg := *b.config
	if strings.EqualFold(strings.TrimSpace(req.Mode), "dub") {
		cfg.SubOrDub = "dub"
	} else {
		cfg.SubOrDub = "sub"
	}
	ep := req.Episode
	if ep < 1 {
		ep = 1
	}

	animeObj := animeFromTUIItem(req.Anime)
	if animeObj.Title.English == "" && animeObj.Title.Romaji == "" {
		animeObj.Title.English = req.Anime.DisplayTitle()
	}
	animeObj.Ep.Number = ep
	animeObj.SkipRemoteSync = IsPrivateSession() || animeObj.AnilistId <= 0

	if animeObj.ProviderId == "" {
		results, _, err := stackedSearchWithExpansion(&cfg, &animeObj, req.Anime.DisplayTitle(), cfg.SubOrDub)
		if err != nil && len(results) == 0 {
			return "", err
		}
		scope := identityScope{query: req.Anime.DisplayTitle(), mode: cfg.SubOrDub}
		if matched, ok := identityMatchProviderOption(results, &animeObj, scope); ok {
			animeObj.ProviderId = matched.Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(matched.Key)
		} else if len(results) > 0 {
			ranked := rankProviderSearchOptions(results, &animeObj, req.Anime.DisplayTitle(), nil)
			animeObj.ProviderId = ranked[0].Key
			animeObj.ProviderName, _, _ = ParseProviderQualifiedID(ranked[0].Key)
		}
	}

	res, err := ResolveEpisodeURLForPlayback(cfg, &animeObj, ep)
	if err != nil || len(res.Links) == 0 {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("no stream links found for %s ep %d", req.Anime.DisplayTitle(), ep)
	}
	bestLink := PrioritizeLinkForQuality(res.Links, cfg.StreamQuality)
	if hint, ok := res.LinkHints[bestLink]; ok {
		if hint.Referrer != "" {
			animeObj.Ep.StreamReferrer = hint.Referrer
		}
		if hint.Subtitle != "" {
			animeObj.Ep.SubtitleURL = hint.Subtitle
		}
	}
	if animeObj.Ep.StreamReferrer == "" && res.ProviderName != "" {
		animeObj.Ep.StreamReferrer = providers.Referrer(res.ProviderName)
	}

	playerName := strings.ToLower(strings.TrimSpace(cfg.Player))
	if playerName == "" {
		playerName = "mpv"
	}

	go func(c KaidyConfig, a Anime, link string) {
		a.Ep.Links = []string{link}
		sock := StartKaidy(&c, &a)
		if sock != "" && ShouldBroadcastDiscordPresence(&c, a) {
			_ = DiscordPresence(a, false, 0, 0, c.DiscordClientId)
		}
	}(cfg, animeObj, bestLink)

	return playerName, nil
}

func (b *webUIBridge) UpdateWatchingPresence(title string, episode, total int, coverURL string, anilistID, malID int) {
	if b.config == nil || IsPrivateSession() {
		return
	}
	a := Anime{
		Title:         AnimeTitle{English: title, Romaji: title},
		TotalEpisodes: total,
		CoverImage:    coverURL,
		AnilistId:     anilistID,
		MalId:         malID,
		Ep:            Episode{Number: episode},
	}
	if !ShouldBroadcastDiscordPresence(b.config, a) {
		return
	}
	go func(cid string, an Anime) {
		_ = DiscordPresence(an, false, 0, 0, cid)
	}(b.config.DiscordClientId, a)
}

func (b *webUIBridge) ClearWatchingPresence() {
	go func() {
		_ = LogoutClient()
	}()
}

func normalizeWebTrackerMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "local", "none":
		return TrackingRemoteNone, true
	case "anilist":
		return TrackingRemoteAniList, true
	case "myanimelist", "mal":
		return TrackingRemoteMyAnimeList, true
	case "anilist+myanimelist", "both":
		return TrackingRemoteBoth, true
	default:
		return "", false
	}
}

func (b *webUIBridge) buildTrackerStatusLocked() webui.TrackerStatus {
	if b.config == nil {
		return webui.TrackerStatus{
			Mode:                  TrackingRemoteNone,
			DisplayName:           "Local only",
			PrivateMode:           IsPrivateSession(),
			PrivateTrackingRemote: TrackingRemoteNone,
		}
	}

	mode := normalizeRemoteTracker(b.config.TrackingRemote)
	alConnected := false
	if tok, err := GetTokenFromFile(anilistTokenPath(b.config)); err == nil && strings.TrimSpace(tok) != "" {
		alConnected = true
	}

	malConnected := false
	if tok, err := loadToken(myAnimeListTokenPath(b.config)); err == nil && (isTokenValid(tok) || strings.TrimSpace(tok.RefreshToken) != "") {
		malConnected = true
	}

	clientID, clientSecret := myAnimeListClientCredentials(b.config)
	_, pendingErr := loadPendingMyAnimeListAuth(b.config)

	needsAuth := (UsesAniListTracking(b.config) && !alConnected) || (UsesMyAnimeListTracking(b.config) && !malConnected)

	return webui.TrackerStatus{
		Mode:                  mode,
		DisplayName:           ActiveTrackingDisplayName(b.config),
		PrivateMode:           IsPrivateSession(),
		PrivateTrackingRemote: EffectivePrivateTrackingRemote(b.config),
		AniListConnected:      alConnected,
		MyAnimeListConnected:  malConnected,
		HasMALClientID:        clientID != "",
		MALClientID:           clientID,
		HasMALClientSecret:    clientSecret != "",
		CanCrossSync:          alConnected && malConnected,
		PendingMALAuth:        pendingErr == nil,
		NeedsAuth:             needsAuth,
	}
}

func (b *webUIBridge) LoadTrackerStatus() webui.TrackerStatus {
	b.trackerMu.Lock()
	defer b.trackerMu.Unlock()
	return b.buildTrackerStatusLocked()
}

func (b *webUIBridge) refreshTrackerLibraryLocked() error {
	if b.config == nil || b.user == nil {
		return fmt.Errorf("tracker not initialized")
	}

	tok := ""
	switch normalizeRemoteTracker(b.config.TrackingRemote) {
	case TrackingRemoteAniList, TrackingRemoteBoth:
		if stored, err := GetTokenFromFile(anilistTokenPath(b.config)); err == nil {
			tok = stored
		}
	case TrackingRemoteMyAnimeList:
		if stored, err := GetMyAnimeListAccessToken(b.config); err == nil {
			tok = stored
		}
	}

	// Build a fresh User (Id=0) so account switches always re-resolve user ID/username
	// and never hold b.userMu across network I/O.
	tmpUser := &User{Token: tok}
	if err := RefreshUserAnimeList(b.config, tmpUser); err != nil {
		return err
	}

	b.userMu.Lock()
	b.user.Id = tmpUser.Id
	b.user.Username = tmpUser.Username
	b.user.Token = tmpUser.Token
	b.user.AnimeList = tmpUser.AnimeList
	if b.user.ListSync == nil {
		b.user.ListSync = NewAnimeListSync(tmpUser.AnimeList)
	} else {
		b.user.ListSync.Replace(tmpUser.AnimeList, true)
	}
	b.user.ListSync.MarkRefreshDone()
	b.userMu.Unlock()

	b.detailsMu.Lock()
	b.detailsCache = make(map[string]tui.AnimeItem)
	b.detailsMu.Unlock()
	return nil
}

func (b *webUIBridge) UpdateTrackerConfig(ctx context.Context, req webui.TrackerConfigUpdate) (webui.TrackerStatus, string, error) {
	b.trackerMu.Lock()
	defer b.trackerMu.Unlock()

	if b.config == nil {
		return webui.TrackerStatus{}, "", fmt.Errorf("missing config")
	}

	modeChanged := false
	if strings.TrimSpace(req.Mode) != "" {
		mode, ok := normalizeWebTrackerMode(req.Mode)
		if !ok {
			return b.buildTrackerStatusLocked(), "", fmt.Errorf("unsupported tracking mode: %s", req.Mode)
		}
		if normalizeRemoteTracker(b.config.TrackingRemote) != mode {
			modeChanged = true
		}
		b.config.TrackingLocal = true
		b.config.TrackingRemote = mode
		b.config.TrackingConfigured = true
		normalizeTrackingConfig(b.config)
	}

	if req.UpdateMALCreds {
		b.config.MyAnimeListClientID = strings.TrimSpace(req.MALClientID)
		if req.ClearMALSecret {
			b.config.MyAnimeListClientSecret = ""
		} else if strings.TrimSpace(req.MALClientSecret) != "" {
			b.config.MyAnimeListClientSecret = strings.TrimSpace(req.MALClientSecret)
		}
	}

	if strings.TrimSpace(req.PrivateTrackingRemote) != "" {
		privMode, ok := normalizeWebTrackerMode(req.PrivateTrackingRemote)
		if !ok {
			return b.buildTrackerStatusLocked(), "", fmt.Errorf("unsupported private tracking mode: %s", req.PrivateTrackingRemote)
		}
		b.config.PrivateTrackingRemote = privMode
		SetPrivateTrackerOverride(privMode)
	}

	if err := persistTrackingConfigAt(b.configPath, b.config); err != nil {
		return b.buildTrackerStatusLocked(), "", fmt.Errorf("failed to save tracking config: %w", err)
	}
	SetGlobalConfig(b.config)

	status := b.buildTrackerStatusLocked()
	notice := "Tracker settings saved."
	if modeChanged {
		notice = fmt.Sprintf("Tracker switched to %s.", status.DisplayName)
	} else if req.UpdateMALCreds {
		notice = "MyAnimeList credentials saved."
	}

	if !status.NeedsAuth {
		if err := b.refreshTrackerLibraryLocked(); err != nil {
			Log("Failed to refresh library after tracker update: " + err.Error())
			notice += " (Library refresh failed: " + err.Error() + ")"
		}
	} else if modeChanged {
		notice += " Sign in below to sync your list."
	}

	return b.buildTrackerStatusLocked(), notice, nil
}

func (b *webUIBridge) ContinueWatching(lib tui.LibrarySnapshot) []tui.AnimeItem {
	out := make([]tui.AnimeItem, 0, len(lib.Watching)+len(lib.Rewatching)+8)
	seenID := make(map[int]struct{})
	seenTitle := make(map[string]struct{})
	skipID := make(map[int]struct{})

	for _, item := range lib.Completed {
		if item.AnilistID > 0 {
			skipID[item.AnilistID] = struct{}{}
		}
	}
	for _, item := range lib.Dropped {
		if item.AnilistID > 0 {
			skipID[item.AnilistID] = struct{}{}
		}
	}

	addItem := func(item tui.AnimeItem) {
		if item.AnilistID > 0 {
			if _, ok := seenID[item.AnilistID]; ok {
				return
			}
			seenID[item.AnilistID] = struct{}{}
		}
		norm := strings.ToLower(strings.TrimSpace(item.DisplayTitle()))
		if norm != "" {
			if _, ok := seenTitle[norm]; ok {
				return
			}
			seenTitle[norm] = struct{}{}
		}
		out = append(out, item)
	}

	for _, item := range lib.Watching {
		addItem(item)
	}
	for _, item := range lib.Rewatching {
		addItem(item)
	}

	if b.config != nil && !IsPrivateSession() {
		localList := BuildLocalAnimeList(b.config.StoragePath)
		localSnap := b.snapshotFromAnimeList(localList)
		for _, item := range localSnap.Watching {
			if item.AnilistID > 0 {
				if _, done := skipID[item.AnilistID]; done {
					continue
				}
			}
			addItem(item)
		}
	}

	return out
}

func (b *webUIBridge) activateConnectedTrackerLocked(provider string) {
	if b.config == nil {
		return
	}
	cur := normalizeRemoteTracker(b.config.TrackingRemote)
	next := cur
	switch provider {
	case "anilist":
		switch cur {
		case TrackingRemoteNone:
			next = TrackingRemoteAniList
		case TrackingRemoteMyAnimeList:
			next = TrackingRemoteBoth
		}
	case "myanimelist":
		switch cur {
		case TrackingRemoteNone:
			next = TrackingRemoteMyAnimeList
		case TrackingRemoteAniList:
			next = TrackingRemoteBoth
		}
	}
	if next != cur || !b.config.TrackingConfigured {
		b.config.TrackingLocal = true
		b.config.TrackingRemote = next
		b.config.TrackingConfigured = true
		normalizeTrackingConfig(b.config)
		if err := persistTrackingConfigAt(b.configPath, b.config); err != nil {
			Log("Failed to persist activated tracker mode: " + err.Error())
		}
		SetGlobalConfig(b.config)
	}
}

func (b *webUIBridge) ConnectTracker(ctx context.Context, req webui.TrackerConnectRequest) (webui.TrackerStatus, string, error) {
	b.trackerMu.Lock()
	defer b.trackerMu.Unlock()

	if b.config == nil {
		return webui.TrackerStatus{}, "", fmt.Errorf("missing config")
	}

	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	switch provider {
	case "anilist":
		tok, err := authenticateAniListWeb(ctx, anilistTokenPath(b.config), req.Force)
		if err != nil {
			return b.buildTrackerStatusLocked(), "", err
		}
		b.userMu.Lock()
		if b.user != nil {
			b.user.Token = tok
		}
		b.userMu.Unlock()
		b.activateConnectedTrackerLocked("anilist")
		msg := "AniList connected."
		if UsesAniListTracking(b.config) {
			if err := b.refreshTrackerLibraryLocked(); err != nil {
				Log("Failed to refresh library after AniList connect: " + err.Error())
				msg = "AniList connected (refresh failed: " + err.Error() + ")."
			}
		}
		return b.buildTrackerStatusLocked(), msg, nil

	case "myanimelist", "mal":
		credChanged := false
		if strings.TrimSpace(req.MALClientID) != "" {
			b.config.MyAnimeListClientID = strings.TrimSpace(req.MALClientID)
			credChanged = true
		}
		if strings.TrimSpace(req.MALClientSecret) != "" {
			b.config.MyAnimeListClientSecret = strings.TrimSpace(req.MALClientSecret)
			credChanged = true
		}
		if credChanged {
			if err := persistTrackingConfigAt(b.configPath, b.config); err != nil {
				return b.buildTrackerStatusLocked(), "", fmt.Errorf("failed to save MyAnimeList credentials: %w", err)
			}
			SetGlobalConfig(b.config)
		}

		if _, err := authenticateMyAnimeListWeb(ctx, b.config, myAnimeListTokenPath(b.config), req.Force, req.CallbackInput); err != nil {
			return b.buildTrackerStatusLocked(), "", err
		}
		b.activateConnectedTrackerLocked("myanimelist")
		msg := "MyAnimeList connected."
		if UsesMyAnimeListTracking(b.config) {
			if err := b.refreshTrackerLibraryLocked(); err != nil {
				Log("Failed to refresh library after MyAnimeList connect: " + err.Error())
				msg = "MyAnimeList connected (refresh failed: " + err.Error() + ")."
			}
		}
		return b.buildTrackerStatusLocked(), msg, nil

	default:
		return b.buildTrackerStatusLocked(), "", fmt.Errorf("unsupported tracker provider: %s", req.Provider)
	}
}

func (b *webUIBridge) DisconnectTracker(ctx context.Context, provider string) (webui.TrackerStatus, string, error) {
	b.trackerMu.Lock()
	defer b.trackerMu.Unlock()

	if b.config == nil {
		return webui.TrackerStatus{}, "", fmt.Errorf("missing config")
	}

	var msg string
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anilist":
		clearStoredTokenFile(anilistTokenPath(b.config))
		b.userMu.Lock()
		if b.user != nil {
			b.user.Token = ""
			b.user.Id = 0
			b.user.Username = ""
		}
		b.userMu.Unlock()
		msg = "AniList disconnected."
	case "myanimelist", "mal":
		clearStoredTokenFile(myAnimeListTokenPath(b.config))
		clearPendingMyAnimeListAuth(b.config)
		msg = "MyAnimeList disconnected."
	default:
		return b.buildTrackerStatusLocked(), "", fmt.Errorf("unsupported tracker provider: %s", provider)
	}

	status := b.buildTrackerStatusLocked()
	if !status.NeedsAuth {
		_ = b.refreshTrackerLibraryLocked()
	}
	return b.buildTrackerStatusLocked(), msg, nil
}

func (b *webUIBridge) SyncTrackers(ctx context.Context, action string) (webui.TrackerSyncResult, error) {
	b.trackerMu.Lock()
	defer b.trackerMu.Unlock()

	if b.config == nil {
		return webui.TrackerSyncResult{}, fmt.Errorf("missing config")
	}

	act := strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		act = "refresh"
	}

	var (
		backupPath string
		msg        string
		err        error
	)

	switch act {
	case "refresh":
		st := b.buildTrackerStatusLocked()
		if st.NeedsAuth {
			return webui.TrackerSyncResult{Action: act, Status: st}, fmt.Errorf("sign in to %s first to refresh your list", st.DisplayName)
		}
		if err = b.refreshTrackerLibraryLocked(); err != nil {
			return webui.TrackerSyncResult{Action: act, Status: b.buildTrackerStatusLocked()}, err
		}
		msg = "Library refreshed from " + b.buildTrackerStatusLocked().DisplayName + "."

	case "merge":
		backupPath, err = mergeRemoteListsNonInteractive(b.config)
		if err != nil {
			return webui.TrackerSyncResult{Action: act, BackupPath: backupPath, Status: b.buildTrackerStatusLocked()}, err
		}
		_ = b.refreshTrackerLibraryLocked()
		msg = "Merged AniList and MyAnimeList (backup saved)."

	case "anilist_to_mal":
		backupPath, err = replaceMyAnimeListWithAniListNonInteractive(b.config)
		if err != nil {
			return webui.TrackerSyncResult{Action: act, BackupPath: backupPath, Status: b.buildTrackerStatusLocked()}, err
		}
		_ = b.refreshTrackerLibraryLocked()
		msg = "Replaced MyAnimeList with AniList (backup saved)."

	case "mal_to_anilist":
		backupPath, err = replaceAniListWithMyAnimeListNonInteractive(b.config)
		if err != nil {
			return webui.TrackerSyncResult{Action: act, BackupPath: backupPath, Status: b.buildTrackerStatusLocked()}, err
		}
		_ = b.refreshTrackerLibraryLocked()
		msg = "Replaced AniList with MyAnimeList (backup saved)."

	default:
		return webui.TrackerSyncResult{Action: act, Status: b.buildTrackerStatusLocked()}, fmt.Errorf("unsupported sync action: %s", action)
	}

	return webui.TrackerSyncResult{
		Action:     act,
		Message:    msg,
		BackupPath: backupPath,
		Status:     b.buildTrackerStatusLocked(),
	}, nil
}

// AllThemes returns all 18 Kaidy themes sourced directly from internal/theme presets.
func (b *webUIBridge) AllThemes() []webui.ThemePalette {
	names := theme.PresetNames()
	out := make([]webui.ThemePalette, 0, len(names))
	for _, name := range names {
		p := theme.Preset(name)
		mode := strings.TrimSpace(p.Mode)
		if mode != "light" && mode != "dark" {
			mode = "dark"
		}
		accent := p.BorderActive
		if accent == "" {
			accent = p.Accent
		}
		accent2 := p.Accent
		if accent2 == "" || accent2 == accent {
			accent2 = p.AccentSecondary
		}
		out = append(out, webui.ThemePalette{
			Name:     name,
			Mode:     mode,
			Bg:       p.Background,
			Surface:  p.Surface,
			Surface2: p.Surface2,
			Border:   p.BorderInactive,
			Text:     p.Foreground,
			Muted:    p.Muted,
			Accent:   accent,
			Accent2:  accent2,
			AccentFg: p.TableSelectedFg,
			BadgeNew: p.BadgeNew,
			BadgeSub: p.BadgeSub,
			BadgeDub: p.BadgeDub,
			Success:  p.Success,
			Warning:  p.Warning,
			Error:    p.Error,
		})
	}
	return out
}
