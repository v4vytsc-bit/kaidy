package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/v4vytsc-bit/kaidy/internal/downloader"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

type mockWebBackend struct {
	upstreamURL string
	subURL      string
	settings    tui.SettingsState
	tracker     TrackerStatus
	dm          *downloader.Manager
	lastConfig  TrackerConfigUpdate
	lastConnect TrackerConnectRequest
	lastDisc    string
	lastSync    string
	sources     tui.SourcesState
}

func (m *mockWebBackend) LoadLibrary() tui.LibrarySnapshot {
	return tui.LibrarySnapshot{
		Watching: []tui.AnimeItem{{Title: "Frieren", AnilistID: 154587, Progress: 12, TotalEpisodes: 28}},
	}
}
func (m *mockWebBackend) Recommendations(context.Context) (string, []tui.AnimeItem) {
	return "AniList Trending", []tui.AnimeItem{{Title: "Frieren", AnilistID: 154587, TotalEpisodes: 28, CommunityScore: 9.0}}
}
func (m *mockWebBackend) SearchTracked(context.Context, string) ([]tui.AnimeItem, error) {
	return []tui.AnimeItem{{Title: "Frieren", AnilistID: 154587}}, nil
}
func (m *mockWebBackend) SearchProviders(context.Context, string, string) ([]tui.AnimeItem, error) {
	return []tui.AnimeItem{{Title: "Frieren", ProviderID: "anikoto:frieren"}}, nil
}
func (m *mockWebBackend) FetchEpisodes(context.Context, tui.AnimeItem) ([]tui.EpisodeItem, []tui.EpisodeItem, string, string, error) {
	return []tui.EpisodeItem{{Number: 1, Label: "1", Mode: "sub"}}, nil, "anikoto:frieren", "anikoto", nil
}
func (m *mockWebBackend) FetchDetails(_ context.Context, item tui.AnimeItem) (tui.AnimeItem, error) {
	return item, nil
}
func (m *mockWebBackend) ResolveEpisodePlayback(context.Context, tui.AnimeItem, int, string, string) (ResolvedPlayback, error) {
	return ResolvedPlayback{
		ProviderID:   "anikoto:frieren",
		ProviderName: "anikoto",
		Mode:         "sub",
		Episode:      1,
		SelectedIdx:  0,
		Streams: []StreamOption{{
			Label:       "anikoto · 1080p (HLS)",
			URL:         m.upstreamURL,
			Referrer:    "https://anikoto.example/",
			SubtitleURL: m.subURL,
			IsHLS:       true,
		}},
	}, nil
}
func (m *mockWebBackend) FetchAniSkip(context.Context, int, int, int) SkipTimes {
	return SkipTimes{Op: &SkipInterval{Start: 85, End: 175}}
}
func (m *mockWebBackend) LaunchExternalPlayer(PlayExternalRequest) (string, error) { return "mpv", nil }
func (m *mockWebBackend) UpdateProgress(context.Context, tui.AnimeItem, int) error { return nil }
func (m *mockWebBackend) SaveTrackerEntry(context.Context, tui.TrackerEntryUpdate) error {
	return nil
}
func (m *mockWebBackend) UpdateWatchingPresence(string, int, int, string, int, int) {}
func (m *mockWebBackend) ClearWatchingPresence()                                    {}
func (m *mockWebBackend) LoadTrackerStatus() TrackerStatus                          { return m.tracker }
func (m *mockWebBackend) UpdateTrackerConfig(_ context.Context, req TrackerConfigUpdate) (TrackerStatus, string, error) {
	m.lastConfig = req
	if req.Mode != "" {
		m.tracker.Mode = req.Mode
		m.tracker.DisplayName = req.Mode
	}
	if req.PrivateTrackingRemote != "" {
		m.tracker.PrivateTrackingRemote = req.PrivateTrackingRemote
	}
	if req.UpdateMALCreds {
		m.tracker.MALClientID = req.MALClientID
		m.tracker.HasMALClientID = req.MALClientID != ""
		if req.ClearMALSecret {
			m.tracker.HasMALClientSecret = false
		} else if req.MALClientSecret != "" {
			m.tracker.HasMALClientSecret = true
		}
	}
	return m.tracker, "Tracker updated", nil
}
func (m *mockWebBackend) ConnectTracker(_ context.Context, req TrackerConnectRequest) (TrackerStatus, string, error) {
	m.lastConnect = req
	if req.Provider == "anilist" {
		m.tracker.AniListConnected = true
	} else if req.Provider == "myanimelist" {
		m.tracker.MyAnimeListConnected = true
	}
	m.tracker.CanCrossSync = m.tracker.AniListConnected && m.tracker.MyAnimeListConnected
	return m.tracker, "Connected " + req.Provider, nil
}
func (m *mockWebBackend) DisconnectTracker(_ context.Context, provider string) (TrackerStatus, string, error) {
	m.lastDisc = provider
	if provider == "anilist" {
		m.tracker.AniListConnected = false
	} else if provider == "myanimelist" {
		m.tracker.MyAnimeListConnected = false
	}
	m.tracker.CanCrossSync = m.tracker.AniListConnected && m.tracker.MyAnimeListConnected
	return m.tracker, "Disconnected " + provider, nil
}
func (m *mockWebBackend) SyncTrackers(_ context.Context, action string) (TrackerSyncResult, error) {
	m.lastSync = action
	return TrackerSyncResult{Action: action, Message: "Synced " + action, Status: m.tracker}, nil
}
func (m *mockWebBackend) ContinueLast() (*tui.AnimeItem, int, bool) { return nil, 0, false }
func (m *mockWebBackend) LoadSettings() tui.SettingsState                           { return m.settings }
func (m *mockWebBackend) SaveSettings(s tui.SettingsState) error {
	m.settings = s
	return nil
}
func (m *mockWebBackend) LoadSources() tui.SourcesState { return m.sources }
func (m *mockWebBackend) SaveSources(s tui.SourcesState) error {
	m.sources = s
	return nil
}
func (m *mockWebBackend) ResetSourceStats() error { return nil }
func (m *mockWebBackend) ProbeWebSource(_ context.Context, rawURL string) tui.WebProbeResult {
	return tui.WebProbeResult{OK: true, URL: rawURL, BaseURL: rawURL, Name: "probe-site"}
}
func (m *mockWebBackend) DownloadManager() *downloader.Manager { return m.dm }
func (m *mockWebBackend) AllThemes() []ThemePalette {
	return []ThemePalette{{Name: "kaidy", Mode: "dark", Bg: "#0f1018", Accent: "#9b6dff"}}
}
func (m *mockWebBackend) Version() string         { return "1.1.22" }
func (m *mockWebBackend) AvailableUpdate() string { return "" }
func (m *mockWebBackend) PrivateMode() bool       { return false }

func TestWebUIServerHLSProxySubtitleAndCSRF(t *testing.T) {
	// Mock upstream media + subtitle server verifying Referer header forwarding.
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlist.m3u8":
			if r.Header.Get("Referer") != "https://anikoto.example/" {
				http.Error(w, "missing referer", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:6.0,\nseg01.ts\n"))
		case "/seg01.ts":
			w.Header().Set("Content-Type", "video/mp2t")
			_, _ = w.Write([]byte("SEGMENT_BYTES"))
		case "/subs.srt":
			_, _ = w.Write([]byte("1\r\n00:00:01,000 --> 00:00:03,500\r\nHello Frieren!\r\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()

	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()

	backend := &mockWebBackend{
		upstreamURL: up.URL + "/playlist.m3u8",
		subURL:      up.URL + "/subs.srt",
		settings:    tui.SettingsState{Theme: "kaidy", DefaultMode: "web"},
		dm:          dm,
	}

	srv, err := NewServer(backend, up.Client())
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	h := srv.Handler()

	// 1. Embedded assets (including PWA manifest & service worker) serve cleanly.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Kaidy — Anime Stream") {
		t.Fatalf("GET /: status=%d bodyLen=%d", rec.Code, rec.Body.Len())
	}
	for _, asset := range []string{"/manifest.webmanifest", "/sw.js"} {
		aRec := httptest.NewRecorder()
		h.ServeHTTP(aRec, httptest.NewRequest(http.MethodGet, asset, nil))
		if aRec.Code != http.StatusOK || aRec.Body.Len() == 0 {
			t.Fatalf("GET %s: status=%d bodyLen=%d", asset, aRec.Code, aRec.Body.Len())
		}
	}

	// 2. Cross-origin POST is rejected (CSRF protection).
	csrfReq := httptest.NewRequest(http.MethodPost, "/api/stream/resolve", strings.NewReader(`{}`))
	csrfReq.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, csrfReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", rec.Code)
	}

	// 3. Unregistered proxy token returns 404 (no open SSRF).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/proxy/media?tok=invalid", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown proxy token, got %d", rec.Code)
	}

	// 4. Resolve stream -> proxied HLS manifest rewrites key + segment URLs & forwards Referer.
	body := bytes.NewBufferString(`{"anime":{"Title":"Frieren"},"episode":1,"mode":"sub"}`)
	resReq := httptest.NewRequest(http.MethodPost, "/api/stream/resolve", body)
	resReq.Header.Set("Origin", "http://127.0.0.1:9999")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, resReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resolved struct {
		Streams []struct {
			StreamURL   string `json:"streamUrl"`
			SubtitleURL string `json:"subtitleUrl"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resolved); err != nil || len(resolved.Streams) != 1 {
		t.Fatalf("bad resolve response: err=%v body=%s", err, rec.Body.String())
	}

	// Fetch proxied HLS playlist.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, resolved.Streams[0].StreamURL, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("proxied playlist failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	pl := rec.Body.String()
	if !strings.Contains(pl, `URI="/api/proxy/media?tok=`) || strings.Contains(pl, "seg01.ts") {
		t.Fatalf("expected HLS playlist URIs rewritten to proxy, got:\n%s", pl)
	}

	// Fetch proxied SRT subtitle -> converted cleanly to WEBVTT.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, resolved.Streams[0].SubtitleURL, nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "WEBVTT") || !strings.Contains(rec.Body.String(), "00:00:01.000 --> 00:00:03.500") {
		t.Fatalf("expected SRT->VTT subtitle, got status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestWebUISettingsPartialMergePreservesOtherFields(t *testing.T) {
	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()
	backend := &mockWebBackend{
		settings: tui.SettingsState{
			Theme:             "kaidy",
			DefaultMode:       "web",
			SubOrDub:          "sub",
			StreamQuality:     "720p",
			SkipOp:            true,
			SkipEd:            true,
			HideMatureContent: true,
		},
		dm: dm,
	}
	srv, err := NewServer(backend, http.DefaultClient)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{"Theme":"nord"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/settings failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.settings.Theme != "nord" {
		t.Fatalf("expected Theme=nord, got %q", backend.settings.Theme)
	}
	if backend.settings.SubOrDub != "sub" || backend.settings.StreamQuality != "720p" || !backend.settings.SkipOp || !backend.settings.SkipEd || !backend.settings.HideMatureContent || backend.settings.DefaultMode != "web" {
		t.Fatalf("partial POST /api/settings clobbered omitted fields: %+v", backend.settings)
	}
}

func TestWebUISubtitleProxyRetriesWithoutOriginOrReferer(t *testing.T) {
	// Simulate a subtitle CDN that rejects requests carrying Origin or Referer with 403.
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" || r.Header.Get("Referer") != "" {
			http.Error(w, "forbidden with origin/referer", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("WEBVTT\n\n00:00.000 --> 00:02.000\nClean subtitle!\n"))
	}))
	defer up.Close()

	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()
	backend := &mockWebBackend{
		upstreamURL: up.URL + "/video.mp4",
		subURL:      up.URL + "/sub.vtt",
		settings:    tui.SettingsState{Theme: "kaidy"},
		dm:          dm,
	}
	srv, err := NewServer(backend, up.Client())
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	tok := srv.proxy.Register(up.URL+"/sub.vtt", "https://anilight.live/", "")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/proxy/sub?tok="+tok, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Clean subtitle!") {
		t.Fatalf("expected 200 after header fallback, got status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestWebUITrackerRoutesAndCSRF(t *testing.T) {
	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()
	backend := &mockWebBackend{
		settings: tui.SettingsState{Theme: "kaidy"},
		tracker:  TrackerStatus{Mode: "anilist", DisplayName: "AniList", PrivateTrackingRemote: "none"},
		dm:       dm,
	}
	srv, err := NewServer(backend, http.DefaultClient)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	h := srv.Handler()

	// Bootstrap includes tracker status.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tracker"`) || !strings.Contains(rec.Body.String(), `"mode":"anilist"`) {
		t.Fatalf("GET /api/bootstrap missing tracker: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// GET /api/tracker works; POST returns 405.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/tracker", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"displayName":"AniList"`) {
		t.Fatalf("GET /api/tracker failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/tracker", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /api/tracker, got %d", rec.Code)
	}

	// Cross-origin POST to /api/tracker/config blocked.
	csrf := httptest.NewRequest(http.MethodPost, "/api/tracker/config", strings.NewReader(`{"mode":"none"}`))
	csrf.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, csrf)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 CSRF on /api/tracker/config, got %d", rec.Code)
	}

	// Config update with MAL credentials.
	req := httptest.NewRequest(http.MethodPost, "/api/tracker/config", strings.NewReader(`{"mode":"anilist+myanimelist","privateTrackingRemote":"anilist","updateMalCreds":true,"malClientId":"cid123","malClientSecret":"sec456"}`))
	req.Header.Set("Origin", "http://127.0.0.1:4321")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || backend.tracker.Mode != "anilist+myanimelist" || !backend.tracker.HasMALClientSecret {
		t.Fatalf("POST /api/tracker/config failed: status=%d body=%s tracker=%+v", rec.Code, rec.Body.String(), backend.tracker)
	}
	if strings.Contains(rec.Body.String(), "sec456") {
		t.Fatalf("MAL client secret leaked in JSON response: %s", rec.Body.String())
	}

	// Connect both trackers -> canCrossSync becomes true.
	for _, p := range []string{"anilist", "myanimelist"} {
		req = httptest.NewRequest(http.MethodPost, "/api/tracker/connect", strings.NewReader(`{"provider":"`+p+`","force":true}`))
		req.Header.Set("Origin", "http://localhost:4321")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("connect %s failed: status=%d body=%s", p, rec.Code, rec.Body.String())
		}
	}
	if !backend.tracker.CanCrossSync {
		t.Fatalf("expected canCrossSync=true after connecting both trackers")
	}

	// Sync action.
	req = httptest.NewRequest(http.MethodPost, "/api/tracker/sync", strings.NewReader(`{"action":"merge"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || backend.lastSync != "merge" {
		t.Fatalf("sync merge failed: status=%d body=%s lastSync=%q", rec.Code, rec.Body.String(), backend.lastSync)
	}

	// Disconnect AniList.
	req = httptest.NewRequest(http.MethodPost, "/api/tracker/disconnect", strings.NewReader(`{"provider":"anilist"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || backend.tracker.AniListConnected || backend.tracker.CanCrossSync {
		t.Fatalf("disconnect failed: status=%d body=%s tracker=%+v", rec.Code, rec.Body.String(), backend.tracker)
	}
}

func TestConvertSubtitleToVTTFormats(t *testing.T) {
	ass := "[Script Info]\nTitle: Frieren\n\n[Events]\n" +
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
		"Dialogue: 0,0:01:02.34,0:01:05.67,Default,,0,0,0,,{\\an8}Hello,\\hworld!\\NLine two\n" +
		"Dialogue: 0,0:01:06.00,0:01:07.00,Draw,,0,0,0,,{\\p1}m 0 0 l 100 100\n"
	gotASS := convertSubtitleToVTT(ass)
	if !strings.HasPrefix(gotASS, "WEBVTT\n\n") {
		t.Fatalf("missing WEBVTT header: %q", gotASS)
	}
	if !strings.Contains(gotASS, "00:01:02.340 --> 00:01:05.670\nHello, world!\nLine two") {
		t.Fatalf("unexpected converted ASS cue: %q", gotASS)
	}
	if strings.Contains(gotASS, "m 0 0 l 100 100") || strings.Contains(gotASS, `\an8`) {
		t.Fatalf("expected drawing cues and override tags stripped: %q", gotASS)
	}

	srt := "1\r\n0:00:01,250 --> 0:00:03,500\r\nHi there!\r\n"
	gotSRT := convertSubtitleToVTT(srt)
	if !strings.Contains(gotSRT, "00:00:01.250 --> 00:00:03.500\nHi there!") {
		t.Fatalf("unexpected converted SRT cue: %q", gotSRT)
	}

	vtt := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nAlready VTT\n"
	if got := convertSubtitleToVTT(vtt); got != vtt {
		t.Fatalf("expected WebVTT passthrough, got %q", got)
	}
}

func TestWebUIBootstrapAndroidFlag(t *testing.T) {
	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()
	backend := &mockWebBackend{settings: tui.SettingsState{Theme: "kaidy"}, dm: dm}
	srv, err := NewServer(backend, http.DefaultClient)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}

	t.Setenv("KAIDY_ANDROID", "")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	var boot struct {
		IsAndroid bool `json:"isAndroid"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &boot); err != nil {
		t.Fatalf("unmarshal bootstrap: %v", err)
	}
	if boot.IsAndroid {
		t.Fatalf("expected isAndroid=false on desktop, got true")
	}

	t.Setenv("KAIDY_ANDROID", "1")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &boot); err != nil {
		t.Fatalf("unmarshal bootstrap: %v", err)
	}
	if !boot.IsAndroid {
		t.Fatalf("expected isAndroid=true with KAIDY_ANDROID=1, got false")
	}
}

func TestConvertASSToVTT(t *testing.T) {
	ass := `[Script Info]
Title: Test

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.25,0:00:04.50,Default,,0,0,0,,{\i1}Hello\NWorld!{\i0}
Dialogue: 0,0:00:05.00,0:00:06.00,Signs,,0,0,0,,{\p1}m 0 0 l 10 10
`
	vtt := convertSubtitleToVTT(ass)
	if !strings.HasPrefix(vtt, "WEBVTT\n\n") {
		t.Fatalf("expected WEBVTT header, got %q", vtt)
	}
	if !strings.Contains(vtt, "00:00:01.250 --> 00:00:04.500\nHello\nWorld!") {
		t.Fatalf("expected converted dialogue cue, got %q", vtt)
	}
	if strings.Contains(vtt, "m 0 0 l 10 10") {
		t.Fatalf("expected vector drawing cue to be stripped, got %q", vtt)
	}
	vttWithMap := "WEBVTT\nX-TIMESTAMP-MAP=MPEGTS:137261,LOCAL:00:00:00.000\n\n00:02.000 --> 00:04.000\nHi\n"
	cleaned := convertSubtitleToVTT(vttWithMap)
	if strings.Contains(cleaned, "X-TIMESTAMP-MAP") || !strings.Contains(cleaned, "00:02.000 --> 00:04.000") {
		t.Fatalf("expected X-TIMESTAMP-MAP stripped, got %q", cleaned)
	}
}

func TestWebUISourcesEndpoints(t *testing.T) {
	dm := downloader.NewManager(downloader.Options{BaseDir: t.TempDir()})
	defer dm.Close()
	backend := &mockWebBackend{
		settings: tui.SettingsState{Theme: "kaidy"},
		sources: tui.SourcesState{
			OrderMode: "auto",
			Sources:   []tui.SourceEntry{{Name: "anikoto", Enabled: true}},
		},
		dm: dm,
	}
	srv, err := NewServer(backend, http.DefaultClient)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sources", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "anikoto") {
		t.Fatalf("GET /api/sources failed: status=%d body=%s", rec.Code, rec.Body.String())
	}

	body := `{"OrderMode":"manual","Sources":[{"Name":"anikoto","Enabled":true},{"Name":"mysrc","Enabled":true,"Custom":true,"Type":"web","BaseURL":"https://anime.example"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/sources", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || backend.sources.OrderMode != "manual" || len(backend.sources.Sources) != 2 {
		t.Fatalf("POST /api/sources failed: status=%d body=%s state=%+v", rec.Code, rec.Body.String(), backend.sources)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/sources/probe", strings.NewReader(`{"url":"https://anime.example"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "probe-site") {
		t.Fatalf("POST /api/sources/probe failed: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
