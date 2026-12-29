package webui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

//go:embed assets/*
var embeddedAssets embed.FS

// Options configures the local Web Streaming UI server.
type Options struct {
	WindowMode string // "app", "browser", or "none"
	Addr       string // optional bind address; defaults to "127.0.0.1:0"
	HTTPClient *http.Client
	OnReady    func(url string)
}

type cachedDetails struct {
	payload   map[string]any
	fetchedAt time.Time
}

type cachedSkip struct {
	times     SkipTimes
	fetchedAt time.Time
}

type cachedServerProbe struct {
	providers  []string
	byProvider map[string]ResolvedPlayback
	fetchedAt  time.Time
}

type cachedSearch struct {
	items     []tui.AnimeItem
	mode      string
	fetchedAt time.Time
}

// Server serves Kaidy's embedded Anikoto-style streaming web app and local HLS/MP4 proxy on localhost.
type Server struct {
	backend    Backend
	proxy      *streamProxy
	mux        *http.ServeMux
	httpSrv    *http.Server
	baseURL    string
	shutdownCh chan struct{}
	closeOnce  sync.Once

	cacheMu          sync.RWMutex
	detailsCache     map[string]cachedDetails
	skipCache        map[string]cachedSkip
	serverProbeCache map[string]cachedServerProbe
	searchCache      map[string]cachedSearch
}

// NewServer creates a ready-to-serve Web UI server bound to backend.
func NewServer(backend Backend, client *http.Client) (*Server, error) {
	if backend == nil {
		return nil, fmt.Errorf("nil webui backend")
	}
	s := &Server{
		backend:          backend,
		proxy:            newStreamProxy(client),
		mux:              http.NewServeMux(),
		shutdownCh:       make(chan struct{}),
		detailsCache:     make(map[string]cachedDetails, 32),
		skipCache:        make(map[string]cachedSkip, 64),
		serverProbeCache: make(map[string]cachedServerProbe, 32),
		searchCache:      make(map[string]cachedSearch, 32),
	}
	if err := s.registerRoutes(); err != nil {
		return nil, err
	}
	return s, nil
}

// Handler exposes the HTTP handler for unit tests.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() error {
	subFS, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return err
	}
	fileSrv := http.FileServer(http.FS(subFS))

	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		s.serveOTAOverlay(w, r, fileSrv)
	})

	s.mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	s.mux.HandleFunc("/api/home", s.handleHome)
	s.mux.HandleFunc("/api/search", s.handleSearch)
	s.mux.HandleFunc("/api/library", s.handleLibrary)
	s.mux.HandleFunc("/api/anime/details", s.handleAnimeDetails)
	s.mux.HandleFunc("/api/stream/resolve", s.guardPOST(s.handleResolveStream))
	s.mux.HandleFunc("/api/stream/servers", s.guardPOST(s.handleProbeServers))
	s.mux.HandleFunc("/api/aniskip", s.handleAniSkip)
	s.mux.HandleFunc("/api/play/external", s.guardPOST(s.handlePlayExternal))
	s.mux.HandleFunc("/api/progress", s.guardPOST(s.handleUpdateProgress))
	s.mux.HandleFunc("/api/tracker", s.handleTrackerStatus)
	s.mux.HandleFunc("/api/tracker/config", s.guardPOST(s.handleTrackerConfig))
	s.mux.HandleFunc("/api/tracker/connect", s.guardPOST(s.handleTrackerConnect))
	s.mux.HandleFunc("/api/tracker/disconnect", s.guardPOST(s.handleTrackerDisconnect))
	s.mux.HandleFunc("/api/tracker/sync", s.guardPOST(s.handleTrackerSync))
	s.mux.HandleFunc("/api/tracker/entry", s.guardPOST(s.handleSaveTrackerEntry))
	s.mux.HandleFunc("/api/presence", s.guardPOST(s.handlePresence))
	s.mux.HandleFunc("/api/downloads", s.handleDownloads)
	s.mux.HandleFunc("/api/downloads/queue", s.guardPOST(s.handleQueueDownload))
	s.mux.HandleFunc("/api/downloads/action", s.guardPOST(s.handleDownloadAction))
	s.mux.HandleFunc("/api/settings", s.handleSettings)
	s.mux.HandleFunc("/api/sources", s.handleSources)
	s.mux.HandleFunc("/api/sources/probe", s.guardPOST(s.handleSourcesProbe))
	s.mux.HandleFunc("/api/sources/reset-stats", s.guardPOST(s.handleSourcesResetStats))
	s.mux.HandleFunc("/api/ota/status", s.handleOTAStatus)
	s.mux.HandleFunc("/api/ota/apply", s.guardPOST(s.handleOTAApply))
	s.mux.HandleFunc("/api/ota/reset", s.guardPOST(s.handleOTAReset))
	s.mux.HandleFunc("/api/shutdown", s.guardPOST(s.handleShutdown))

	s.mux.HandleFunc("/api/proxy/media", s.proxy.ServeMedia)
	s.mux.HandleFunc("/api/proxy/sub", s.proxy.ServeSubtitle)
	return nil
}

func (s *Server) guardPOST(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "POST required")
			return
		}
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && !isLoopbackOrigin(origin) {
			writeJSONError(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		next(w, r)
	}
}

func isLoopbackOrigin(origin string) bool {
	lower := strings.ToLower(strings.TrimSpace(origin))
	return strings.HasPrefix(lower, "http://127.0.0.1:") ||
		strings.HasPrefix(lower, "http://localhost:") ||
		lower == "http://127.0.0.1" ||
		lower == "http://localhost"
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(dst)
}

// SupportEmail can be injected at build time via
// -ldflags "-X github.com/v4vytsc-bit/kaidy/internal/webui.SupportEmail=..."
// (or overridden via KAIDY_SUPPORT_EMAIL) so private builds keep admin contact
// addresses out of the public repository.
var SupportEmail = ""

func resolvedSupportEmail() string {
	if env := strings.TrimSpace(os.Getenv("KAIDY_SUPPORT_EMAIL")); env != "" {
		return env
	}
	return strings.TrimSpace(SupportEmail)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	settings := s.backend.LoadSettings()
	contItem, contEp, hasCont := s.backend.ContinueLast()
	var contPayload any
	if hasCont && contItem != nil {
		contPayload = map[string]any{
			"anime":   contItem,
			"episode": contEp,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":         s.backend.Version(),
		"availableUpdate": s.backend.AvailableUpdate(),
		"privateMode":     s.backend.PrivateMode(),
		"isAndroid":       runtime.GOOS == "android" || os.Getenv("KAIDY_ANDROID") == "1",
		"supportEmail":    resolvedSupportEmail(),
		"settings":        settings,
		"tracker":         s.backend.LoadTrackerStatus(),
		"themes":          s.backend.AllThemes(),
		"sources":         s.backend.LoadSources(),
		"continueLast":    contPayload,
	})
}

func isCustomOnlySources(sources []tui.SourceEntry) bool {
	hasEnabledCustom := false
	hasEnabledBuiltIn := false
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		if src.Custom {
			hasEnabledCustom = true
		} else {
			hasEnabledBuiltIn = true
		}
	}
	return hasEnabledCustom && !hasEnabledBuiltIn
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("refresh") == "1" {
		if clearer, ok := s.backend.(interface{ ClearHomeCache() }); ok {
			clearer.ClearHomeCache()
		}
		s.clearDetailsCache()
	}

	customOnly := isCustomOnlySources(s.backend.LoadSources().Sources)
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()

	var (
		wg        sync.WaitGroup
		recSource string
		trending  []tui.AnimeItem
		lib       tui.LibrarySnapshot
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		recSource, trending = s.backend.Recommendations(ctx)
	}()
	go func() {
		defer wg.Done()
		lib = s.backend.LoadLibrary()
	}()
	wg.Wait()

	spotlight := trending
	if len(spotlight) > 6 {
		spotlight = spotlight[:6]
	}

	var continueWatching []tui.AnimeItem
	if !customOnly {
		continueWatching = lib.Watching
		if cwProvider, ok := s.backend.(interface {
			ContinueWatching(tui.LibrarySnapshot) []tui.AnimeItem
		}); ok {
			continueWatching = cwProvider.ContinueWatching(lib)
		}
	}
	if continueWatching == nil {
		continueWatching = []tui.AnimeItem{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sourceLabel":      recSource,
		"customOnlyMode":   customOnly,
		"spotlight":        spotlight,
		"trending":         trending,
		"continueWatching": continueWatching,
		"libraryCounts": map[string]int{
			"watching":   len(lib.Watching),
			"planning":   len(lib.Planning),
			"completed":  len(lib.Completed),
			"paused":     len(lib.Paused),
			"dropped":    len(lib.Dropped),
			"rewatching": len(lib.Rewatching),
		},
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"items": []tui.AnimeItem{}, "mode": "anilist"})
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode != "providers" && isCustomOnlySources(s.backend.LoadSources().Sources) {
		mode = "providers"
	}
	audio := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("audio")))
	if audio != "dub" {
		audio = "sub"
	}
	if mode != "providers" {
		mode = "anilist"
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	cacheKey := mode + "|" + audio + "|" + strings.ToLower(q)
	if !forceRefresh {
		s.cacheMu.RLock()
		hit, ok := s.searchCache[cacheKey]
		s.cacheMu.RUnlock()
		if ok && time.Since(hit.fetchedAt) < 3*time.Minute {
			writeJSON(w, http.StatusOK, map[string]any{
				"items":  hit.items,
				"mode":   hit.mode,
				"query":  q,
				"cached": true,
			})
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()

	var (
		items []tui.AnimeItem
		err   error
	)
	if mode == "providers" {
		items, err = s.backend.SearchProviders(ctx, q, audio)
	} else {
		items, err = s.backend.SearchTracked(ctx, q)
	}
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	if items == nil {
		items = []tui.AnimeItem{}
	}
	if len(items) > 0 {
		s.cacheMu.Lock()
		if len(s.searchCache) >= 64 {
			s.searchCache = make(map[string]cachedSearch, 32)
		}
		s.searchCache[cacheKey] = cachedSearch{
			items:     items,
			mode:      mode,
			fetchedAt: time.Now(),
		}
		s.cacheMu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"mode":  mode,
		"query": q,
	})
}

func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.backend.LoadLibrary())
}

func (s *Server) handleAnimeDetails(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	anilistID, _ := strconv.Atoi(strings.TrimSpace(q.Get("anilistId")))
	malID, _ := strconv.Atoi(strings.TrimSpace(q.Get("malId")))
	item := tui.AnimeItem{
		ID:           strings.TrimSpace(q.Get("id")),
		Title:        strings.TrimSpace(q.Get("title")),
		EnglishTitle: strings.TrimSpace(q.Get("englishTitle")),
		RomajiTitle:  strings.TrimSpace(q.Get("romajiTitle")),
		ProviderID:   strings.TrimSpace(q.Get("providerId")),
		ProviderName: strings.TrimSpace(q.Get("providerName")),
		CoverURL:     strings.TrimSpace(q.Get("coverUrl")),
		AnilistID:    anilistID,
		MalID:        malID,
	}
	if item.Title == "" && item.EnglishTitle == "" && item.RomajiTitle == "" && item.AnilistID == 0 && item.ProviderID == "" {
		writeJSONError(w, http.StatusBadRequest, "missing anime identifier or title")
		return
	}

	cacheKey := fmt.Sprintf("%d|%d|%s|%s", item.AnilistID, item.MalID, item.ProviderID, strings.ToLower(item.DisplayTitle()))
	s.cacheMu.RLock()
	if hit, ok := s.detailsCache[cacheKey]; ok && time.Since(hit.fetchedAt) < 10*time.Minute {
		s.cacheMu.RUnlock()
		writeJSON(w, http.StatusOK, hit.payload)
		return
	}
	s.cacheMu.RUnlock()

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	var (
		wg       sync.WaitGroup
		details  tui.AnimeItem
		detErr   error
		subEps   []tui.EpisodeItem
		dubEps   []tui.EpisodeItem
		provID   string
		provName string
		epErr    error
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		details, detErr = s.backend.FetchDetails(ctx, item)
	}()
	go func() {
		defer wg.Done()
		subEps, dubEps, provID, provName, epErr = s.backend.FetchEpisodes(ctx, item)
	}()
	wg.Wait()

	if detErr != nil {
		details = item
	}
	if provID != "" {
		details.ProviderID = provID
	}
	if provName != "" {
		details.ProviderName = provName
	}
	if subEps == nil {
		subEps = []tui.EpisodeItem{}
	}
	if dubEps == nil {
		dubEps = []tui.EpisodeItem{}
	}
	epErrStr := ""
	if epErr != nil {
		epErrStr = epErr.Error()
	}

	payload := map[string]any{
		"anime":         details,
		"subEpisodes":   subEps,
		"dubEpisodes":   dubEps,
		"providerId":    details.ProviderID,
		"providerName":  details.ProviderName,
		"episodesError": epErrStr,
	}
	if len(subEps) > 0 || len(dubEps) > 0 {
		s.cacheMu.Lock()
		if len(s.detailsCache) >= 64 {
			s.detailsCache = make(map[string]cachedDetails, 32)
		}
		s.detailsCache[cacheKey] = cachedDetails{payload: payload, fetchedAt: time.Now()}
		s.cacheMu.Unlock()
	}

	writeJSON(w, http.StatusOK, payload)
}

func serverProbeKey(item tui.AnimeItem, ep int, mode string) string {
	return fmt.Sprintf("%d|%d|%s|%d|%s", item.AnilistID, item.MalID, strings.ToLower(strings.TrimSpace(item.DisplayTitle())), ep, strings.ToLower(strings.TrimSpace(mode)))
}

func (s *Server) handleResolveStream(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Anime    tui.AnimeItem `json:"anime"`
		Episode  int           `json:"episode"`
		Mode     string        `json:"mode"`
		Quality  string        `json:"quality"`
		Provider string        `json:"provider"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Episode < 1 {
		req.Episode = 1
	}
	if req.Mode != "dub" {
		req.Mode = "sub"
	}
	requestedProv := strings.TrimSpace(req.Provider)
	if requestedProv != "" {
		req.Anime.ProviderName = requestedProv
		req.Anime.ProviderID = ""
	}

	probeKey := serverProbeKey(req.Anime, req.Episode, req.Mode)
	var (
		resolved ResolvedPlayback
		err      error
		fromHit  bool
	)
	if requestedProv != "" {
		s.cacheMu.RLock()
		if hit, ok := s.serverProbeCache[probeKey]; ok && time.Since(hit.fetchedAt) < 10*time.Minute {
			if cachedRes, found := hit.byProvider[strings.ToLower(requestedProv)]; found && len(cachedRes.Streams) > 0 {
				resolved = cachedRes
				fromHit = true
			}
		}
		s.cacheMu.RUnlock()
	}

	if !fromHit {
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		resolved, err = s.backend.ResolveEpisodePlayback(ctx, req.Anime, req.Episode, req.Mode, req.Quality)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
	}

	type proxiedStream struct {
		Label       string `json:"label"`
		StreamURL   string `json:"streamUrl"`
		SubtitleURL string `json:"subtitleUrl,omitempty"`
		IsHLS       bool   `json:"isHls"`
	}
	proxied := make([]proxiedStream, 0, len(resolved.Streams))
	for _, st := range resolved.Streams {
		ua := st.UserAgent
		if ua == "" {
			ua = defaultProxyUA
		}
		mediaTok := s.proxy.RegisterWithHeaders(st.URL, st.Referrer, ua, st.Cookie)
		subProxy := ""
		if strings.TrimSpace(st.SubtitleURL) != "" {
			subRef := st.SubtitleReferrer
			if subRef == "" {
				subRef = st.Referrer
			}
			subTok := s.proxy.Register(st.SubtitleURL, subRef, defaultProxyUA)
			subProxy = "/api/proxy/sub?tok=" + subTok
		}
		proxied = append(proxied, proxiedStream{
			Label:       st.Label,
			StreamURL:   "/api/proxy/media?tok=" + mediaTok,
			SubtitleURL: subProxy,
			IsHLS:       st.IsHLS,
		})
	}

	// Only return providers already verified as working for this specific anime & episode,
	// preserving their stable probe order so pills never jump around when switching servers.
	verifiedProviders := []string{}
	seenProv := make(map[string]bool)
	addProv := func(name string) {
		name = strings.TrimSpace(name)
		low := strings.ToLower(name)
		if name == "" || seenProv[low] {
			return
		}
		seenProv[low] = true
		verifiedProviders = append(verifiedProviders, name)
	}
	s.cacheMu.RLock()
	if hit, ok := s.serverProbeCache[probeKey]; ok && time.Since(hit.fetchedAt) < 10*time.Minute {
		for _, p := range hit.providers {
			addProv(p)
		}
	}
	s.cacheMu.RUnlock()
	addProv(resolved.ProviderName)

	writeJSON(w, http.StatusOK, map[string]any{
		"providerId":   resolved.ProviderID,
		"providerName": resolved.ProviderName,
		"providers":    verifiedProviders,
		"mode":         resolved.Mode,
		"episode":      resolved.Episode,
		"selectedIdx":  resolved.SelectedIdx,
		"streams":      proxied,
	})
}

func (s *Server) handleProbeServers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Anime          tui.AnimeItem `json:"anime"`
		Episode        int           `json:"episode"`
		Mode           string        `json:"mode"`
		Quality        string        `json:"quality"`
		ActiveProvider string        `json:"activeProvider"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Episode < 1 {
		req.Episode = 1
	}
	if req.Mode != "dub" {
		req.Mode = "sub"
	}

	probeKey := serverProbeKey(req.Anime, req.Episode, req.Mode)
	s.cacheMu.RLock()
	if hit, ok := s.serverProbeCache[probeKey]; ok && time.Since(hit.fetchedAt) < 10*time.Minute {
		provs := append([]string(nil), hit.providers...)
		s.cacheMu.RUnlock()
		writeJSON(w, http.StatusOK, map[string]any{"providers": provs})
		return
	}
	s.cacheMu.RUnlock()

	srcState := s.backend.LoadSources()
	activeLow := strings.ToLower(strings.TrimSpace(req.ActiveProvider))
	if req.Anime.AnilistID <= 0 && req.Anime.MalID <= 0 && activeLow != "" {
		for _, src := range srcState.Sources {
			if src.Custom && strings.EqualFold(strings.TrimSpace(src.Name), activeLow) {
				writeJSON(w, http.StatusOK, map[string]any{"providers": []string{strings.TrimSpace(req.ActiveProvider)}})
				return
			}
		}
	}
	candidates := make([]string, 0, len(srcState.Sources))
	for _, src := range srcState.Sources {
		if !src.Enabled {
			continue
		}
		name := strings.TrimSpace(src.Name)
		if name == "" || strings.ToLower(name) == activeLow {
			continue
		}
		candidates = append(candidates, name)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()

	type probeOut struct {
		idx  int
		name string
		res  ResolvedPlayback
		ok   bool
	}
	ch := make(chan probeOut, len(candidates))
	for i, name := range candidates {
		go func(idx int, pName string) {
			item := req.Anime
			item.ProviderName = pName
			item.ProviderID = ""
			res, err := s.backend.ResolveEpisodePlayback(ctx, item, req.Episode, req.Mode, req.Quality)
			ok := err == nil && len(res.Streams) > 0 && strings.EqualFold(strings.TrimSpace(res.ProviderName), pName)
			ch <- probeOut{idx: idx, name: pName, res: res, ok: ok}
		}(i, name)
	}

	results := make([]probeOut, len(candidates))
	received := 0
probeLoop:
	for received < len(candidates) {
		select {
		case out := <-ch:
			results[out.idx] = out
			received++
		case <-ctx.Done():
			break probeLoop
		}
	}

	working := make([]string, 0, len(candidates)+1)
	byProv := make(map[string]ResolvedPlayback, len(candidates))
	if ap := strings.TrimSpace(req.ActiveProvider); ap != "" {
		working = append(working, ap)
	}
	for _, out := range results {
		if !out.ok {
			continue
		}
		working = append(working, out.name)
		byProv[strings.ToLower(out.name)] = out.res
	}

	s.cacheMu.Lock()
	if len(s.serverProbeCache) >= 64 {
		s.serverProbeCache = make(map[string]cachedServerProbe, 32)
	}
	s.serverProbeCache[probeKey] = cachedServerProbe{
		providers:  working,
		byProvider: byProv,
		fetchedAt:  time.Now(),
	}
	s.cacheMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"providers": working})
}

func (s *Server) handleAniSkip(w http.ResponseWriter, r *http.Request) {
	malID, _ := strconv.Atoi(r.URL.Query().Get("malId"))
	anilistID, _ := strconv.Atoi(r.URL.Query().Get("anilistId"))
	ep, _ := strconv.Atoi(r.URL.Query().Get("episode"))
	if ep < 1 {
		writeJSON(w, http.StatusOK, SkipTimes{})
		return
	}
	skipKey := fmt.Sprintf("%d|%d|%d", malID, anilistID, ep)
	s.cacheMu.RLock()
	if hit, ok := s.skipCache[skipKey]; ok && time.Since(hit.fetchedAt) < 30*time.Minute {
		s.cacheMu.RUnlock()
		writeJSON(w, http.StatusOK, hit.times)
		return
	}
	s.cacheMu.RUnlock()

	ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancel()
	times := s.backend.FetchAniSkip(ctx, malID, anilistID, ep)
	s.cacheMu.Lock()
	if len(s.skipCache) >= 128 {
		s.skipCache = make(map[string]cachedSkip, 64)
	}
	s.skipCache[skipKey] = cachedSkip{times: times, fetchedAt: time.Now()}
	s.cacheMu.Unlock()
	writeJSON(w, http.StatusOK, times)
}

func (s *Server) handlePlayExternal(w http.ResponseWriter, r *http.Request) {
	var req PlayExternalRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Episode < 1 {
		req.Episode = 1
	}
	if req.Mode != "dub" {
		req.Mode = "sub"
	}
	playerName, err := s.backend.LaunchExternalPlayer(req)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"player": playerName,
	})
}

func (s *Server) handleUpdateProgress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Anime    tui.AnimeItem `json:"anime"`
		Progress int           `json:"progress"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.backend.UpdateProgress(ctx, req.Anime, req.Progress); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "progress": req.Progress})
}

func (s *Server) clearDetailsCache() {
	s.cacheMu.Lock()
	s.detailsCache = make(map[string]cachedDetails, 32)
	s.searchCache = make(map[string]cachedSearch, 32)
	s.cacheMu.Unlock()
}

func (s *Server) handleTrackerStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tracker": s.backend.LoadTrackerStatus(),
	})
}

func (s *Server) handleTrackerConfig(w http.ResponseWriter, r *http.Request) {
	var req TrackerConfigUpdate
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid tracker config payload")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	status, notice, err := s.backend.UpdateTrackerConfig(ctx, req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.clearDetailsCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"tracker": status,
		"notice":  notice,
	})
}

func (s *Server) handleTrackerConnect(w http.ResponseWriter, r *http.Request) {
	var req TrackerConnectRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid tracker connect payload")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	status, notice, err := s.backend.ConnectTracker(ctx, req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.clearDetailsCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"tracker": status,
		"notice":  notice,
	})
}

func (s *Server) handleTrackerDisconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider string `json:"provider"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid disconnect payload")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	status, notice, err := s.backend.DisconnectTracker(ctx, req.Provider)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.clearDetailsCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"tracker": status,
		"notice":  notice,
	})
}

func (s *Server) handleTrackerSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid sync payload")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	res, err := s.backend.SyncTrackers(ctx, req.Action)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.clearDetailsCache()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"result":  res,
		"tracker": res.Status,
		"notice":  res.Message,
	})
}

func (s *Server) handleSaveTrackerEntry(w http.ResponseWriter, r *http.Request) {
	var req tui.TrackerEntryUpdate
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.backend.SaveTrackerEntry(ctx, req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.clearDetailsCache()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePresence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Active    bool   `json:"active"`
		Title     string `json:"title"`
		Episode   int    `json:"episode"`
		Total     int    `json:"total"`
		CoverURL  string `json:"coverUrl"`
		AnilistID int    `json:"anilistId"`
		MalID     int    `json:"malId"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Active {
		s.backend.UpdateWatchingPresence(req.Title, req.Episode, req.Total, req.CoverURL, req.AnilistID, req.MalID)
	} else {
		s.backend.ClearWatchingPresence()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDownloads(w http.ResponseWriter, r *http.Request) {
	dm := s.backend.DownloadManager()
	var jobs []downloader.JobSnapshot
	if dm != nil {
		jobs = dm.Snapshots()
	}
	if jobs == nil {
		jobs = []downloader.JobSnapshot{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jobs":        jobs,
		"downloadDir": s.backend.LoadSettings().DownloadDir,
	})
}

func (s *Server) handleQueueDownload(w http.ResponseWriter, r *http.Request) {
	dm := s.backend.DownloadManager()
	if dm == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "download manager unavailable")
		return
	}
	var req downloader.JobRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid download request")
		return
	}
	if req.EpisodeNumber < 1 {
		req.EpisodeNumber = 1
	}
	if strings.TrimSpace(req.EpisodeLabel) == "" {
		req.EpisodeLabel = strconv.Itoa(req.EpisodeNumber)
	}
	if req.Mode != "dub" {
		req.Mode = "sub"
	}
	id := dm.Enqueue(req)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
}

func (s *Server) handleDownloadAction(w http.ResponseWriter, r *http.Request) {
	dm := s.backend.DownloadManager()
	if dm == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "download manager unavailable")
		return
	}
	var req struct {
		Action string `json:"action"` // "pause", "cancel", "clear"
		ID     int    `json:"id"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid action request")
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "pause", "resume", "toggle":
		dm.PauseToggle(req.ID)
	case "cancel":
		dm.Cancel(req.ID)
	case "clear":
		dm.ClearFinished()
	default:
		writeJSONError(w, http.StatusBadRequest, "unknown download action")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "jobs": dm.Snapshots()})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"settings": s.backend.LoadSettings(),
			"tracker":  s.backend.LoadTrackerStatus(),
			"themes":   s.backend.AllThemes(),
		})
	case http.MethodPost:
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && !isLoopbackOrigin(origin) {
			writeJSONError(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		next := s.backend.LoadSettings()
		if err := decodeJSONBody(r, &next); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid settings payload")
			return
		}
		err := s.backend.SaveSettings(next)
		s.clearDetailsCache()
		saved := s.backend.LoadSettings()
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":       true,
				"notice":   err.Error(),
				"settings": saved,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"settings": saved,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"sources": s.backend.LoadSources(),
		})
	case http.MethodPost:
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && !isLoopbackOrigin(origin) {
			writeJSONError(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		var next tui.SourcesState
		if err := decodeJSONBody(r, &next); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid sources payload")
			return
		}
		if err := s.backend.SaveSources(next); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.cacheMu.Lock()
		s.detailsCache = make(map[string]cachedDetails, 32)
		s.serverProbeCache = make(map[string]cachedServerProbe, 32)
		s.searchCache = make(map[string]cachedSearch, 32)
		s.cacheMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"sources": s.backend.LoadSources(),
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "GET or POST required")
	}
}

func (s *Server) handleSourcesProbe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL       string `json:"url"`
		SkipCheck bool   `json:"skipCheck"`
	}
	if err := decodeJSONBody(r, &req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeJSONError(w, http.StatusBadRequest, "website url is required")
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	if req.SkipCheck {
		normalized := rawURL
		if !strings.HasPrefix(strings.ToLower(normalized), "http://") && !strings.HasPrefix(strings.ToLower(normalized), "https://") {
			normalized = "https://" + normalized
		}
		base := normalized
		name := "custom"
		if u, err := url.Parse(normalized); err == nil && u.Host != "" {
			base = u.Scheme + "://" + u.Host
			host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
			if dot := strings.IndexByte(host, '.'); dot > 0 {
				host = host[:dot]
			}
			var clean strings.Builder
			for _, ch := range host {
				if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
					clean.WriteRune(ch)
				}
			}
			if clean.Len() > 0 {
				name = clean.String()
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": tui.WebProbeResult{
				OK:      true,
				URL:     normalized,
				BaseURL: base,
				Name:    name,
				Reason:  "5-anime verification skipped — ready to save",
			},
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	res := s.backend.ProbeWebSource(ctx, rawURL)
	writeJSON(w, http.StatusOK, map[string]any{
		"result": res,
	})
}

func (s *Server) handleSourcesResetStats(w http.ResponseWriter, r *http.Request) {
	if err := s.backend.ResetSourceStats(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"sources": s.backend.LoadSources(),
	})
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	s.closeOnce.Do(func() {
		close(s.shutdownCh)
	})
}

// Run binds localhost, launches the chosen window mode, and serves until closed or interrupted.
func Run(ctx context.Context, backend Backend, opts Options) error {
	srv, err := NewServer(backend, opts.HTTPClient)
	if err != nil {
		return err
	}

	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	var ln net.Listener
	if addr != "127.0.0.1:0" {
		for attempt := 0; attempt < 5; attempt++ {
			ln, err = net.Listen("tcp", addr)
			if err == nil {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if err != nil {
			ln, err = net.Listen("tcp", "127.0.0.1:0")
		}
	} else {
		ln, err = net.Listen("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("start Web UI listener: %w", err)
	}
	srv.baseURL = "http://" + ln.Addr().String()
	srv.httpSrv = &http.Server{
		Handler:           srv.mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErrCh := make(chan error, 1)
	go func() {
		if sErr := srv.httpSrv.Serve(ln); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			serveErrCh <- sErr
		}
		close(serveErrCh)
	}()

	if opts.OnReady != nil {
		opts.OnReady(srv.baseURL)
	}

	windowMode := strings.ToLower(strings.TrimSpace(opts.WindowMode))
	if windowMode == "" {
		windowMode = "app"
	}
	cmd, openedVia, cleanupProfile, openErr := OpenWindow(srv.baseURL, windowMode, backend.PrivateMode())
	defer cleanupProfile()
	if openErr != nil {
		fmt.Fprintf(os.Stderr, "Kaidy Web UI (-web) running at %s (open manually: %v)\n", srv.baseURL, openErr)
	} else {
		fmt.Printf("Kaidy Web UI (-web) running at %s [%s]\nPress Ctrl+C in this terminal to stop.\n", srv.baseURL, openedVia)
	}

	winClosedCh := make(chan struct{})
	if cmd != nil {
		startedAt := time.Now()
		go func() {
			_ = cmd.Wait()
			if time.Since(startedAt) > 2*time.Second {
				close(winClosedCh)
			}
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case <-ctx.Done():
	case <-sigCh:
	case <-srv.shutdownCh:
	case <-winClosedCh:
	case err := <-serveErrCh:
		if err != nil {
			return err
		}
	}

	backend.ClearWatchingPresence()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.httpSrv.Shutdown(shutCtx)
	return nil
}
