package internal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"github.com/v4vytsc-bit/kaidy/internal/webui"
)

type webUIBridge struct {
	*TUIBridge
}

// RunWebUI starts Kaidy's local Anikoto-style streaming web app (-web) and blocks until closed.
func RunWebUI(ctx context.Context, config *KaidyConfig, configPath string, user *User, databaseAnimes *[]Anime, version, windowMode string) error {
	_ = theme.EnsureDefaultFile(filepath.Dir(configPath))

	tb := NewTUIBridge(config, configPath, user, databaseAnimes, version)
	defer tb.Close()

	// Pre-warm AniList/MAL library & Trending feed asynchronously while the window opens
	// so startup is instantaneous instead of blocking before the HTTP server binds.
	go func() {
		if err := InitializeUserAnimeList(config, user); err != nil {
			Log("Warning initializing anime list for Web UI: " + err.Error())
		}
	}()
	go func() {
		pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		_, _ = tb.Recommendations(pctx)
	}()

	bridge := &webUIBridge{TUIBridge: tb}
	return webui.Run(ctx, bridge, webui.Options{
		WindowMode: windowMode,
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
		lower := strings.ToLower(link)
		isHLS := strings.Contains(lower, ".m3u8") || strings.Contains(lower, "m3u8")
		streams = append(streams, webui.StreamOption{
			Label:       webStreamOptionLabel(link, res.ProviderName, i+1, isHLS),
			URL:         link,
			Referrer:    ref,
			SubtitleURL: subURL,
			IsHLS:       isHLS,
		})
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

// AllThemes returns all 18 Kaidy themes with derived dark/light web surfaces matching each preset.
func (b *webUIBridge) AllThemes() []webui.ThemePalette {
	names := theme.PresetNames()
	surfaceOverrides := map[string][4]string{
		"kaizen":          {"dark", "#0f1018", "#161724", "#1f2134"},
		"catppuccin":      {"dark", "#181825", "#1e1e2e", "#292a3d"},
		"tokyo-night":     {"dark", "#16161e", "#1a1b26", "#24283b"},
		"nord":            {"dark", "#242933", "#2e3440", "#3b4252"},
		"dracula":         {"dark", "#1e1f29", "#282a36", "#343746"},
		"gruvbox":         {"dark", "#1d2021", "#282828", "#3c3836"},
		"rose-pine":       {"dark", "#191724", "#1f1d2e", "#26233a"},
		"kanagawa":        {"dark", "#16161d", "#1f1f28", "#2a2a37"},
		"monokai":         {"dark", "#1e1f1c", "#272822", "#3e3d32"},
		"latte":           {"light", "#eff1f5", "#ffffff", "#e6e9ef"},
		"daylight":        {"light", "#f8fafc", "#ffffff", "#e2e8f0"},
		"paper":           {"light", "#fbf9f5", "#ffffff", "#f1ede4"},
		"sakura":          {"light", "#fff5f7", "#ffffff", "#fce4ec"},
		"mint":            {"light", "#f0fdfa", "#ffffff", "#ddf1ec"},
		"lavender":        {"light", "#f5f3ff", "#ffffff", "#ede9fe"},
		"nord-light":      {"light", "#eceff4", "#ffffff", "#e5e9f0"},
		"solarized-light": {"light", "#fdf6e3", "#fffdf5", "#eee8d5"},
		"peach":           {"light", "#fff7ed", "#ffffff", "#ffedd5"},
	}

	out := make([]webui.ThemePalette, 0, len(names))
	for _, name := range names {
		p := theme.Preset(name)
		meta, ok := surfaceOverrides[name]
		if !ok {
			meta = [4]string{"dark", "#11121a", "#171826", "#1f2133"}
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
			Mode:     meta[0],
			Bg:       meta[1],
			Surface:  meta[2],
			Surface2: meta[3],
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
