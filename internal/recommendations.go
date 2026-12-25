package internal

import (
	"context"
	"net/http"
	"strings"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

// SourceHomepageRecommendations fetches deduplicated catalog/homepage titles
// strictly from the currently enabled sources (works in both normal and -nh mode).
func SourceHomepageRecommendations(ctx context.Context, sources []tui.SourceEntry, client *http.Client) (string, []tui.AnimeItem) {
	if client == nil {
		client = sharedHTTPClient
	}
	var out []tui.AnimeItem
	seenTitles := make(map[string]int)
	var firstSource string

	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		baseURL := strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
		if baseURL == "" {
			baseURL = strings.TrimRight(strings.TrimSpace(src.Referrer), "/")
		}
		if baseURL == "" || (!strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://")) {
			continue
		}
		_, body, reason := fetchWebHTML(ctx, client, baseURL+"/")
		if reason != "" || body == "" {
			continue
		}
		cards := extractAnimeCandidates(baseURL, body)
		if len(cards) == 0 {
			continue
		}
		if firstSource == "" {
			firstSource = src.Name
		}
		for _, c := range cards {
			key := normalizeCatalogTitleKey(c.Title)
			if key == "" {
				continue
			}
			if idx, exists := seenTitles[key]; exists {
				if out[idx].CoverURL == "" && c.Cover != "" {
					out[idx].CoverURL = c.Cover
				}
				continue
			}
			seenTitles[key] = len(out)
			out = append(out, tui.AnimeItem{
				Title:        c.Title,
				CoverURL:     c.Cover,
				ProviderID:   c.URL,
				ProviderName: src.Name,
			})
		}
		if len(out) >= 40 {
			break
		}
	}
	return firstSource, out
}
