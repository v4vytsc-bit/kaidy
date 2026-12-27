package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

// FetchAniListTrendingHomepage fetches currently trending anime from AniList's
// public GraphQL endpoint so the Watch tab auto-loads with rich metadata even
// when no custom web catalog sources are configured.
func FetchAniListTrendingHomepage(ctx context.Context, hideMature bool, client *http.Client) (string, []tui.AnimeItem) {
	if client == nil {
		client = sharedHTTPClient
	}
	const query = `
query ($isAdult: Boolean) {
	Page(page: 1, perPage: 30) {
		media(type: ANIME, sort: TRENDING_DESC, status_in: [RELEASING, FINISHED], isAdult: $isAdult) {
			id
			idMal
			episodes
			averageScore
			format
			status
			season
			seasonYear
			isAdult
			genres
			description(asHtml: false)
			title {
				romaji
				english
			}
			coverImage {
				large
			}
			studios(isMain: true) {
				nodes {
					name
				}
			}
		}
	}
}`
	vars := map[string]interface{}{}
	if hideMature {
		vars["isAdult"] = false
	}
	bodyBytes, err := json.Marshal(map[string]interface{}{
		"query":     query,
		"variables": vars,
	})
	if err != nil {
		return "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graphql.anilist.co", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", nil
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if readErr != nil || resp.StatusCode != http.StatusOK {
		return "", nil
	}

	var parsed struct {
		Data struct {
			Page struct {
				Media []struct {
					ID           int      `json:"id"`
					IDMal        int      `json:"idMal"`
					Episodes     int      `json:"episodes"`
					AverageScore int      `json:"averageScore"`
					Format       string   `json:"format"`
					Status       string   `json:"status"`
					Season       string   `json:"season"`
					SeasonYear   int      `json:"seasonYear"`
					IsAdult      bool     `json:"isAdult"`
					Genres       []string `json:"genres"`
					Description  string   `json:"description"`
					Title        struct {
						Romaji  string `json:"romaji"`
						English string `json:"english"`
					} `json:"title"`
					CoverImage struct {
						Large string `json:"large"`
					} `json:"coverImage"`
					Studios struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"studios"`
				} `json:"media"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", nil
	}

	out := make([]tui.AnimeItem, 0, len(parsed.Data.Page.Media))
	for _, m := range parsed.Data.Page.Media {
		if m.ID <= 0 {
			continue
		}
		if tui.IsUnreleasedStatus(m.Status) {
			continue
		}
		if hideMature && m.IsAdult {
			continue
		}
		title := strings.TrimSpace(m.Title.English)
		if title == "" {
			title = strings.TrimSpace(m.Title.Romaji)
		}
		if title == "" {
			continue
		}
		var studios []string
		for _, st := range m.Studios.Nodes {
			if name := strings.TrimSpace(st.Name); name != "" {
				studios = append(studios, name)
			}
		}
		out = append(out, tui.AnimeItem{
			AnilistID:      m.ID,
			MalID:          m.IDMal,
			Title:          title,
			EnglishTitle:   strings.TrimSpace(m.Title.English),
			RomajiTitle:    strings.TrimSpace(m.Title.Romaji),
			TotalEpisodes:  m.Episodes,
			CommunityScore: float64(m.AverageScore) / 10.0,
			Format:         strings.TrimSpace(m.Format),
			Status:         strings.TrimSpace(m.Status),
			Season:         strings.TrimSpace(m.Season),
			Year:           m.SeasonYear,
			IsAdult:        m.IsAdult,
			Genres:         m.Genres,
			Description:    strings.TrimSpace(m.Description),
			CoverURL:       strings.TrimSpace(m.CoverImage.Large),
			Studios:        studios,
			MetaSource:     "AniList",
		})
	}
	if len(out) == 0 {
		return "", nil
	}
	return "AniList Trending", out
}

// SourceHomepageRecommendations fetches deduplicated catalog/homepage titles
// from user-configured custom web sources (never burning startup latency scraping
// built-in streaming provider referer domains).
func SourceHomepageRecommendations(ctx context.Context, sources []tui.SourceEntry, client *http.Client) (string, []tui.AnimeItem) {
	if client == nil {
		client = sharedHTTPClient
	}
	var out []tui.AnimeItem
	seenTitles := make(map[string]int)
	var firstSource string

	for _, src := range sources {
		if !src.Enabled || !src.Custom || !strings.EqualFold(strings.TrimSpace(src.Type), "web") {
			continue
		}
		baseURL := strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
		if baseURL == "" || (!strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://")) {
			continue
		}
		srcCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		cards := fetchCustomWebHomepageCards(srcCtx, client, baseURL)
		cancel()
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
			qid := QualifyProviderID(src.Name, c.URL)
			out = append(out, tui.AnimeItem{
				ID:           "prov:" + qid,
				Title:        c.Title,
				CoverURL:     c.Cover,
				ProviderID:   qid,
				ProviderName: src.Name,
				Format:       src.Name,
				Status:       "PROVIDER",
			})
		}
		if len(out) >= 40 {
			break
		}
	}
	return firstSource, out
}
