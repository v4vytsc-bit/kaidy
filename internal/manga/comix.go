package manga

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultComixBaseURL = "https://comix.li"
	comixCacheTTL       = 30 * time.Minute
)

var (
	// ComixBaseURL can be overridden in unit tests or config for a fixed Comix mirror.
	ComixBaseURL = defaultComixBaseURL
	// ComixDirectoryURL hosts the official active mirror list for Comix.
	ComixDirectoryURL = "https://mycomix.info"

	defaultComixMirrors = []string{
		"https://comix.li",
		"https://comix.st",
		"https://comix.ws",
	}

	comixDataCopyRE = regexp.MustCompile(`(?i)data-copy=["'](https?://[^"']+)["']`)
	comixDomainHref = regexp.MustCompile(`(?i)href=["'](https?://(?:[a-z0-9-]+\.)*comix\.[a-z0-9.-]+)["']`)

	comixDomainCache struct {
		mu        sync.RWMutex
		domains   []string
		fetchedAt time.Time
	}
)

// ResetComixDomainCache clears the cached mycomix.info domain list (used in tests).
func ResetComixDomainCache() {
	comixDomainCache.mu.Lock()
	defer comixDomainCache.mu.Unlock()
	comixDomainCache.domains = nil
	comixDomainCache.fetchedAt = time.Time{}
}

// ResolveComixDomains discovers currently active Comix domains from mycomix.info
// with a 30-minute TTL cache and static mirror fallbacks.
func ResolveComixDomains(ctx context.Context, client *http.Client) []string {
	trimmed := strings.TrimRight(strings.TrimSpace(ComixBaseURL), "/")
	if trimmed != "" && trimmed != defaultComixBaseURL {
		return []string{trimmed}
	}
	if sess, ok := GetSiteSession("comix"); ok && sess.BaseURL != "" {
		return []string{strings.TrimRight(sess.BaseURL, "/")}
	}

	comixDomainCache.mu.RLock()
	if len(comixDomainCache.domains) > 0 && time.Since(comixDomainCache.fetchedAt) < comixCacheTTL {
		out := append([]string(nil), comixDomainCache.domains...)
		comixDomainCache.mu.RUnlock()
		return out
	}
	comixDomainCache.mu.RUnlock()

	if client == nil {
		client = http.DefaultClient
	}
	dirURL := strings.TrimRight(strings.TrimSpace(ComixDirectoryURL), "/")
	if dirURL != "" {
		if body, err := doMangaGETForSite(ctx, client, dirURL, dirURL+"/", ""); err == nil {
			if parsed := parseComixDirectoryHTML(string(body)); len(parsed) > 0 {
				comixDomainCache.mu.Lock()
				comixDomainCache.domains = parsed
				comixDomainCache.fetchedAt = time.Now()
				comixDomainCache.mu.Unlock()
				return append([]string(nil), parsed...)
			}
		}
	}

	return append([]string(nil), defaultComixMirrors...)
}

func parseComixDirectoryHTML(rawHTML string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(raw string) {
		u := strings.TrimRight(strings.TrimSpace(raw), "/")
		low := strings.ToLower(u)
		if u == "" || !strings.HasPrefix(low, "http") || strings.Contains(low, "mycomix.info") {
			return
		}
		if !strings.Contains(low, "comix.") {
			return
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, m := range comixDataCopyRE.FindAllStringSubmatch(rawHTML, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	for _, m := range comixDomainHref.FindAllStringSubmatch(rawHTML, -1) {
		if len(m) > 1 {
			add(m[1])
		}
	}
	return out
}

func doComixAPI(ctx context.Context, client *http.Client, apiSuffix string) ([]byte, string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	domains := ResolveComixDomains(ctx, client)
	versions := []string{"/api/v1", "/api/v2"}
	if strings.TrimRight(ComixBaseURL, "/") != defaultComixBaseURL {
		versions = []string{"/api/v2", "/api/v1"}
	}

	var lastErr error
	for _, base := range domains {
		for _, ver := range versions {
			fullURL := base + ver + apiSuffix
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
			if err != nil {
				lastErr = err
				continue
			}
			req.Header.Set("User-Agent", defaultMangaUA)
			req.Header.Set("Accept", "application/json, text/plain, */*")
			req.Header.Set("Referer", base+"/")
			ApplySiteAuth(req, "comix")
			if sess, ok := GetSiteSession("comix"); ok && sess.Token != "" && req.Header.Get("X-Token") == "" {
				req.Header.Set("X-Token", sess.Token)
			}

			resp, err := client.Do(req)
			if err != nil {
				lastErr = err
				break // transport error on this mirror -> try next mirror
			}
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			resp.Body.Close()
			if readErr != nil {
				lastErr = readErr
				continue
			}

			if resp.StatusCode == http.StatusNotFound {
				lastErr = fmt.Errorf("HTTP 404")
				continue // try alternate API version path (/api/v1 <-> /api/v2)
			}
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
				strings.Contains(string(body), `"missing_token"`) {
				return nil, base, fmt.Errorf("comix requires a session token/cookie (run 'kaidy -manga-login comix')")
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
				break
			}
			return body, base, nil
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no active Comix mirror reachable")
	}
	return nil, defaultComixBaseURL, lastErr
}

type comixSearchResponse struct {
	Result struct {
		Items []comixMangaItem `json:"items"`
	} `json:"result"`
	Data []comixMangaItem `json:"data"`
}

type comixMangaItem struct {
	HashID        string   `json:"hash_id"`
	HID           string   `json:"hid"`
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Slug          string   `json:"slug"`
	Synopsis      string   `json:"synopsis"`
	Description   string   `json:"description"`
	Status        string   `json:"status"`
	Year          int      `json:"year"`
	LatestChapter float64  `json:"latest_chapter"`
	IsNSFW        bool     `json:"is_nsfw"`
	Genres        []string `json:"genres"`
	Poster        struct {
		Large  string `json:"large"`
		Medium string `json:"medium"`
	} `json:"poster"`
}

type comixChaptersResponse struct {
	Result struct {
		Items []comixChapterItem `json:"items"`
	} `json:"result"`
	Data []comixChapterItem `json:"data"`
}

type comixChapterItem struct {
	ChapterID  json.RawMessage `json:"chapter_id"`
	HashID     string          `json:"hash_id"`
	HID        string          `json:"hid"`
	Number     json.RawMessage `json:"number"`
	Name       string          `json:"name"`
	Title      string          `json:"title"`
	Volume     json.RawMessage `json:"volume"`
	Language   string          `json:"language"`
	Images     int             `json:"images_count"`
	Scanlation struct {
		Name string `json:"name"`
	} `json:"scanlation_group"`
}

type comixPagesResponse struct {
	Result struct {
		Images []json.RawMessage `json:"images"`
	} `json:"result"`
	Images []json.RawMessage `json:"images"`
}

// SearchComix queries Comix mirrors (resolved via mycomix.info) for English manga/manhwa.
func SearchComix(ctx context.Context, client *http.Client, query string, limit int) ([]Manga, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	suffix := fmt.Sprintf("/manga?keyword=%s&limit=%d&order[relevance]=desc",
		url.QueryEscape(strings.TrimSpace(query)), limit)

	body, _, err := doComixAPI(ctx, client, suffix)
	if err != nil {
		return nil, fmt.Errorf("comix search: %w", err)
	}

	var parsed comixSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix search decode: %w", err)
	}
	items := parsed.Result.Items
	if len(items) == 0 {
		items = parsed.Data
	}

	out := make([]Manga, 0, len(items))
	for _, it := range items {
		hid := firstNonEmpty(it.HashID, it.HID, it.ID)
		title := strings.TrimSpace(it.Title)
		if hid == "" || title == "" {
			continue
		}
		rating := "PG-13"
		if it.IsNSFW {
			rating = "18+"
		}
		out = append(out, Manga{
			ID:            "cx:" + hid,
			Provider:      "comix",
			ProviderID:    hid,
			Title:         title,
			Description:   firstNonEmpty(it.Synopsis, it.Description),
			Status:        strings.ToUpper(strings.TrimSpace(it.Status)),
			ContentRating: rating,
			Genres:        it.Genres,
			CoverURL:      firstNonEmpty(it.Poster.Large, it.Poster.Medium),
			TotalChapters: int(it.LatestChapter),
			Year:          it.Year,
			Source:        "Comix",
		})
	}
	return out, nil
}

// ListComixChapters lists English chapters for a Comix manga hash_id sorted ascending.
func ListComixChapters(ctx context.Context, client *http.Client, hashID, lang string) ([]Chapter, error) {
	if client == nil {
		client = http.DefaultClient
	}
	hashID = strings.TrimSpace(hashID)
	if hashID == "" {
		return nil, fmt.Errorf("missing comix hash ID")
	}
	if strings.TrimSpace(lang) == "" {
		lang = "en"
	}

	suffix := fmt.Sprintf("/manga/%s/chapters?limit=100&page=1&order[number]=asc", url.PathEscape(hashID))
	body, base, err := doComixAPI(ctx, client, suffix)
	if err != nil {
		return nil, fmt.Errorf("comix chapters: %w", err)
	}

	var parsed comixChaptersResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix chapters decode: %w", err)
	}
	items := parsed.Result.Items
	if len(items) == 0 {
		items = parsed.Data
	}

	byNum := make(map[string]Chapter)
	for _, raw := range items {
		chLang := strings.ToLower(strings.TrimSpace(raw.Language))
		if chLang != "" && !strings.HasPrefix(chLang, strings.ToLower(lang)) {
			continue
		}
		chID := firstNonEmpty(raw.HashID, raw.HID, rawJSONScalar(raw.ChapterID))
		if chID == "" {
			continue
		}
		numStr := rawJSONScalar(raw.Number)
		if numStr == "" {
			numStr = "0"
		}
		numF, _ := strconv.ParseFloat(numStr, 64)
		title := firstNonEmpty(raw.Name, raw.Title)
		if chLang == "" {
			chLang = lang
		}

		ch := Chapter{
			ID:       chID,
			Number:   numStr,
			NumFloat: numF,
			Title:    title,
			Volume:   rawJSONScalar(raw.Volume),
			Pages:    raw.Images,
			Group:    strings.TrimSpace(raw.Scanlation.Name),
			Language: chLang,
			Source:   "comix",
			Referer:  base + "/",
		}
		if prev, exists := byNum[numStr]; !exists || ch.Pages > prev.Pages {
			byNum[numStr] = ch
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
	return out, nil
}

// FetchComixPages resolves ordered page image URLs for one Comix chapter.
func FetchComixPages(ctx context.Context, client *http.Client, chapterID string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	chapterID = strings.TrimSpace(chapterID)
	if chapterID == "" {
		return nil, fmt.Errorf("missing comix chapter ID")
	}

	suffix := fmt.Sprintf("/chapters/%s", url.PathEscape(chapterID))
	body, base, err := doComixAPI(ctx, client, suffix)
	if err != nil {
		return nil, fmt.Errorf("comix pages: %w", err)
	}

	var parsed comixPagesResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix pages decode: %w", err)
	}
	rawImages := parsed.Result.Images
	if len(rawImages) == 0 {
		rawImages = parsed.Images
	}

	pages := make([]string, 0, len(rawImages))
	for _, item := range rawImages {
		var strURL string
		if err := json.Unmarshal(item, &strURL); err == nil && strings.TrimSpace(strURL) != "" {
			pages = append(pages, resolveURL(base, strURL))
			continue
		}
		var obj struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(item, &obj); err == nil && strings.TrimSpace(obj.URL) != "" {
			pages = append(pages, resolveURL(base, obj.URL))
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no image pages found for comix chapter %s", chapterID)
	}
	return pages, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func rawJSONScalar(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return strings.TrimSpace(str)
	}
	return strings.Trim(s, `"`)
}
