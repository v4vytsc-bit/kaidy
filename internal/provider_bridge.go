package internal

import (
	"net/http"
	"sync"

	_ "github.com/v4vytsc-bit/kaidy/internal/loadproviders"

	"github.com/v4vytsc-bit/kaidy/internal/kaidyhost"
	"github.com/v4vytsc-bit/kaidy/internal/providers"
)

// promptMu serializes interactive prompts issued from provider code so
// concurrent resolutions (stacked fallback races) never drive the TUI
// selector at the same time. Concurrent prompts are possible when several
// providers reach an undecided choice simultaneously; the mutex forces them
// to ask one at a time (a remembered choice answers the rest silently).
var promptMu sync.Mutex

func init() {
	kaidyhost.HTTPClient = func() *http.Client { return sharedHTTPClient }
	kaidyhost.Log = func(msg string) { _ = Log(msg) }
	kaidyhost.Out = func(msg string) { KaidyOut(msg) }
	kaidyhost.PromptSelect = func(options []kaidyhost.PromptOption) (kaidyhost.PromptOption, error) {
		mapped := make([]SelectionOption, 0, len(options))
		for _, option := range options {
			mapped = append(mapped, SelectionOption{
				Key:   option.Key,
				Label: option.Label,
			})
		}
		// Held across the prompt so concurrent resolutions serialize here;
		// released by defer so a panicking selector cannot poison the mutex.
		promptMu.Lock()
		defer promptMu.Unlock()
		selected, err := promptSelect(mapped)
		if err != nil {
			return kaidyhost.PromptOption{}, err
		}
		return kaidyhost.PromptOption{Key: selected.Key, Label: selected.Label}, nil
	}
	kaidyhost.PersistSubStylePreference = persistSubStylePreference
	kaidyhost.CurrentSubStyle = func() string {
		if cfg := GetGlobalConfig(); cfg != nil {
			return cfg.SubStyle
		}
		return ""
	}
	kaidyhost.StoragePath = GetStoragePath
	kaidyhost.AnimeNameLanguage = func() string {
		if cfg := GetGlobalConfig(); cfg != nil {
			return cfg.AnimeNameLanguage
		}
		return "english"
	}
	kaidyhost.SetCookiesForAnimepahe = SetCookiesForAnimepahe
}

func normalizeTranslationType(mode string) string {
	return providers.NormalizeTranslationType(mode)
}

func alternateTranslationType(mode string) string {
	return providers.AlternateTranslationType(mode)
}

func toInternalSelectionOptions(options []providers.SelectionOption) []SelectionOption {
	if len(options) == 0 {
		return nil
	}
	result := make([]SelectionOption, 0, len(options))
	for _, option := range options {
		result = append(result, SelectionOption{
			Key:       option.Key,
			Label:     option.Label,
			Title:     option.Title,
			Thumbnail: option.Thumbnail,
			ExtraData: option.ExtraData,
		})
	}
	return result
}

func toProviderSelectionOptions(options []SelectionOption) []providers.SelectionOption {
	if len(options) == 0 {
		return nil
	}
	result := make([]providers.SelectionOption, 0, len(options))
	for _, option := range options {
		result = append(result, providers.SelectionOption{
			Key:       option.Key,
			Label:     option.Label,
			Title:     option.Title,
			Thumbnail: option.Thumbnail,
			ExtraData: option.ExtraData,
		})
	}
	return result
}

func toPlaybackConfig(config KaidyConfig) providers.PlaybackConfig {
	return providers.PlaybackConfig{
		SubOrDub: config.SubOrDub,
		SubStyle: config.SubStyle,
	}
}

func fromStreamHints(hints map[string]providers.StreamPlaybackHint) map[string]StreamPlaybackHint {
	if len(hints) == 0 {
		return nil
	}
	result := make(map[string]StreamPlaybackHint, len(hints))
	for key, hint := range hints {
		result[key] = StreamPlaybackHint{
			Referrer: hint.Referrer,
			Subtitle: hint.Subtitle,
		}
	}
	return result
}

type providerAdapter struct {
	inner providers.Provider
}

func (a *providerAdapter) Name() string {
	return a.inner.Name()
}

func (a *providerAdapter) SearchAnime(query, mode string) ([]SelectionOption, error) {
	options, err := a.inner.SearchAnime(query, mode)
	return toInternalSelectionOptions(options), err
}

func (a *providerAdapter) EpisodesList(showID, mode string) ([]string, error) {
	return a.inner.EpisodesList(showID, mode)
}

func (a *providerAdapter) GetEpisodeURL(config KaidyConfig, id string, epNo int) ([]string, error) {
	return a.inner.GetEpisodeURL(toPlaybackConfig(config), id, epNo)
}

func (a *providerAdapter) GetEpisodeURLForMode(config KaidyConfig, id string, epNo int, mode string) ([]string, error) {
	if resolver, ok := a.inner.(providers.ModeResolver); ok {
		return resolver.GetEpisodeURLForMode(toPlaybackConfig(config), id, epNo, mode)
	}
	return a.inner.GetEpisodeURL(toPlaybackConfig(config), id, epNo)
}

func (a *providerAdapter) GetEpisodeURLForModeWithHints(config KaidyConfig, id string, epNo int, mode string) ([]string, map[string]StreamPlaybackHint, error) {
	if resolver, ok := a.inner.(providers.HintResolver); ok {
		links, hints, err := resolver.GetEpisodeURLForModeWithHints(toPlaybackConfig(config), id, epNo, mode)
		return links, fromStreamHints(hints), err
	}
	links, err := a.GetEpisodeURLForMode(config, id, epNo, mode)
	return links, nil, err
}

func resolveProviderID(provider Provider, providerID, query string) (string, error) {
	inner := unwrapProvider(provider)
	if inner == nil {
		return providerID, nil
	}
	if resolver, ok := inner.(providers.IDResolver); ok {
		return resolver.ResolveProviderID(providerID, query)
	}
	return providerID, nil
}

func wrapProvider(provider providers.Provider) Provider {
	return &providerAdapter{inner: provider}
}

func unwrapProvider(provider Provider) providers.Provider {
	if adapter, ok := provider.(*providerAdapter); ok {
		return adapter.inner
	}
	return nil
}

func applyStreamPlaybackHints(anime *Anime, links []string, hints map[string]StreamPlaybackHint) {
	if anime == nil || len(links) == 0 {
		return
	}
	quality := ""
	if cfg := GetGlobalConfig(); cfg != nil {
		quality = cfg.StreamQuality
	}
	selected := PrioritizeLinkForQuality(links, quality)
	if selected == "" {
		selected = PrioritizeLink(links)
	}
	if hint, ok := hints[selected]; ok {
		anime.Ep.StreamReferrer = hint.Referrer
		anime.Ep.SubtitleURL = hint.Subtitle
		if anime.Ep.SubtitleURL == "" {
			for _, h := range hints {
				if h.Subtitle != "" {
					anime.Ep.SubtitleURL = h.Subtitle
					break
				}
			}
		}
		return
	}
	for _, h := range hints {
		if h.Referrer != "" || h.Subtitle != "" {
			anime.Ep.StreamReferrer = h.Referrer
			anime.Ep.SubtitleURL = h.Subtitle
			return
		}
	}
	anime.Ep.StreamReferrer = ""
	anime.Ep.SubtitleURL = ""
}
