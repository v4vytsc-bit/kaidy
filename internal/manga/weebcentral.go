package manga

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// WeebCentralBaseURL can be overridden in unit tests for mock WeebCentral servers.
var WeebCentralBaseURL = "https://weebcentral.com"

var (
	wcArticleSplitRE = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	wcSeriesLinkRE   = regexp.MustCompile(`(?is)href=["'](?:https?://[^"']+)?/series/([A-Za-z0-9_-]+)[^"']*["']`)
	wcChapterLinkRE  = regexp.MustCompile(`(?is)<a\b[^>]*href=["'](?:https?://[^"']+)?/chapters/([A-Za-z0-9_-]+)[^"']*["'][^>]*>(.*?)</a>`)
	wcTitleTagRE     = regexp.MustCompile(`(?is)(?:alt=["']([^"']+)["']|<div[^>]*class=["'][^"']*text-ellipsis[^"']*["'][^>]*>(.*?)</div>|<h[1-6][^>]*>(.*?)</h[1-6]>)`)
	wcImgSrcRE       = regexp.MustCompile(`(?is)<img\b[^>]*\bsrc=["']([^"']+)["']`)
	wcSrcSetRE       = regexp.MustCompile(`(?is)<source\b[^>]*\bsrcset=["']([^\s"']+)`)
	wcChapterNumRE   = regexp.MustCompile(`(?i)(?:chapter|ch\.?|episode|ep\.?|#)\s*([0-9]+(?:\.[0-9]+)?)`)
	wcAnyNumRE       = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)`)
	wcHTMLTagRE      = regexp.MustCompile(`<[^>]+>`)
)

// SearchWeebCentral queries WeebCentral's English catalog via /search/data.
func SearchWeebCentral(ctx context.Context, client *http.Client, query string, limit int) ([]Manga, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	base := strings.TrimRight(WeebCentralBaseURL, "/")
	u := fmt.Sprintf(
		"%s/search/data?text=%s&sort=Best+Match&order=Descending&official=Any&anime=Any&adult=False&display_mode=Full+Display&limit=%d&offset=0",
		base, url.QueryEscape(strings.TrimSpace(query)), limit,
	)

	body, err := doMangaGETForSite(ctx, client, u, base+"/", "weebcentral")
	if err != nil {
		return nil, fmt.Errorf("WeebCentral search: %w", err)
	}

	out := parseWeebCentralSearchHTML(string(body), base)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func parseWeebCentralSearchHTML(rawHTML, baseURL string) []Manga {
	var results []Manga
	seen := make(map[string]bool)

	chunks := wcArticleSplitRE.FindAllStringSubmatch(rawHTML, -1)
	if len(chunks) == 0 {
		chunks = [][]string{{rawHTML, rawHTML}}
	}

	for _, chunk := range chunks {
		block := chunk[1]
		matches := wcSeriesLinkRE.FindAllStringSubmatch(block, -1)
		for _, m := range matches {
			seriesID := strings.TrimSpace(m[1])
			if seriesID == "" || seen[seriesID] {
				continue
			}
			title := extractWCTitle(block)
			if title == "" {
				continue
			}
			seen[seriesID] = true

			var cover string
			if sm := wcSrcSetRE.FindStringSubmatch(block); len(sm) > 1 {
				cover = resolveURL(baseURL, sm[1])
			} else if im := wcImgSrcRE.FindStringSubmatch(block); len(im) > 1 {
				cover = resolveURL(baseURL, im[1])
			}

			results = append(results, Manga{
				ID:            "wc:" + seriesID,
				Provider:      "weebcentral",
				ProviderID:    seriesID,
				Title:         title,
				Status:        "ENGLISH",
				ContentRating: "PG-13",
				CoverURL:      cover,
				Source:        "WeebCentral",
			})
		}
	}
	return results
}

func extractWCTitle(block string) string {
	for _, tm := range wcTitleTagRE.FindAllStringSubmatch(block, -1) {
		for i := 1; i < len(tm); i++ {
			cleaned := cleanHTMLText(tm[i])
			cleaned = strings.TrimSuffix(cleaned, " cover")
			if cleaned != "" {
				return cleaned
			}
		}
	}
	return cleanHTMLText(block)
}

// ListWeebCentralChapters retrieves the full English chapter list for a WeebCentral series.
func ListWeebCentralChapters(ctx context.Context, client *http.Client, seriesID string) ([]Chapter, error) {
	if client == nil {
		client = http.DefaultClient
	}
	seriesID = strings.TrimSpace(seriesID)
	if seriesID == "" {
		return nil, fmt.Errorf("missing WeebCentral series ID")
	}
	base := strings.TrimRight(WeebCentralBaseURL, "/")
	u := fmt.Sprintf("%s/series/%s/full-chapter-list", base, url.PathEscape(seriesID))

	body, err := doMangaGETForSite(ctx, client, u, base+"/series/"+url.PathEscape(seriesID), "weebcentral")
	if err != nil {
		return nil, fmt.Errorf("WeebCentral chapters: %w", err)
	}

	return parseWeebCentralChaptersHTML(string(body), base), nil
}

func parseWeebCentralChaptersHTML(rawHTML, baseURL string) []Chapter {
	byNum := make(map[string]Chapter)
	matches := wcChapterLinkRE.FindAllStringSubmatch(rawHTML, -1)
	for idx, m := range matches {
		chID := strings.TrimSpace(m[1])
		if chID == "" {
			continue
		}
		label := cleanHTMLText(m[2])
		numStr, numF := parseChapterNumber(label, idx+1)
		if _, exists := byNum[numStr]; exists {
			continue
		}
		byNum[numStr] = Chapter{
			ID:       chID,
			Number:   numStr,
			NumFloat: numF,
			Title:    label,
			Language: "en",
			Source:   "weebcentral",
			Referer:  baseURL + "/chapters/" + chID,
		}
	}

	out := make([]Chapter, 0, len(byNum))
	for _, ch := range byNum {
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NumFloat != out[j].NumFloat {
			return out[i].NumFloat < out[j].NumFloat
		}
		return out[i].Number < out[j].Number
	})
	return out
}

// FetchWeebCentralPages resolves ordered page image URLs for one WeebCentral chapter.
func FetchWeebCentralPages(ctx context.Context, client *http.Client, chapterID string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	chapterID = strings.TrimSpace(chapterID)
	if chapterID == "" {
		return nil, fmt.Errorf("missing WeebCentral chapter ID")
	}
	base := strings.TrimRight(WeebCentralBaseURL, "/")
	u := fmt.Sprintf("%s/chapters/%s/images?is_prev=False&current_page=1&reading_style=long_strip", base, url.PathEscape(chapterID))

	body, err := doMangaGETForSite(ctx, client, u, base+"/chapters/"+url.PathEscape(chapterID), "weebcentral")
	if err != nil {
		return nil, fmt.Errorf("WeebCentral pages: %w", err)
	}

	var pages []string
	seen := make(map[string]bool)
	for _, m := range wcImgSrcRE.FindAllStringSubmatch(string(body), -1) {
		src := resolveURL(base, strings.TrimSpace(m[1]))
		if src == "" || seen[src] {
			continue
		}
		low := strings.ToLower(src)
		if strings.Contains(low, "avatar") || strings.Contains(low, "logo") || strings.HasSuffix(low, ".svg") {
			continue
		}
		seen[src] = true
		pages = append(pages, src)
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no image pages found for WeebCentral chapter %s", chapterID)
	}
	return pages, nil
}

func doMangaGET(ctx context.Context, client *http.Client, targetURL, referer string) ([]byte, error) {
	return doMangaGETForSite(ctx, client, targetURL, referer, "")
}

func doMangaGETForSite(ctx context.Context, client *http.Client, targetURL, referer, site string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultMangaUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if site != "" {
		ApplySiteAuth(req, site)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func cleanHTMLText(s string) string {
	s = wcHTMLTagRE.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

func resolveURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	if strings.HasPrefix(ref, "//") {
		return "https:" + ref
	}
	if strings.HasPrefix(ref, "/") {
		return strings.TrimRight(base, "/") + ref
	}
	return strings.TrimRight(base, "/") + "/" + ref
}

func parseChapterNumber(label string, fallback int) (string, float64) {
	if m := wcChapterNumRE.FindStringSubmatch(label); len(m) > 1 {
		f, _ := strconv.ParseFloat(m[1], 64)
		return m[1], f
	}
	if m := wcAnyNumRE.FindStringSubmatch(label); len(m) > 1 {
		f, _ := strconv.ParseFloat(m[1], 64)
		return m[1], f
	}
	return strconv.Itoa(fallback), float64(fallback)
}
