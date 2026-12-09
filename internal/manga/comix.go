package manga

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// ComixBaseURL can be overridden in unit tests for mock comix.to servers.
var ComixBaseURL = "https://comix.to"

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

// SearchComix queries comix.to for English manga, manhwa, and webtoons.
func SearchComix(ctx context.Context, client *http.Client, query string, limit int) ([]Manga, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	base := strings.TrimRight(ComixBaseURL, "/")
	u := fmt.Sprintf("%s/api/v2/manga?keyword=%s&limit=%d&order[relevance]=desc",
		base, url.QueryEscape(strings.TrimSpace(query)), limit)

	body, err := doMangaGET(ctx, client, u, base+"/")
	if err != nil {
		return nil, fmt.Errorf("comix.to search: %w", err)
	}

	var parsed comixSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix.to search decode: %w", err)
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
			Source:        "comix.to",
		})
	}
	return out, nil
}

// ListComixChapters lists English chapters for a comix.to manga hash_id sorted ascending.
func ListComixChapters(ctx context.Context, client *http.Client, hashID, lang string) ([]Chapter, error) {
	if client == nil {
		client = http.DefaultClient
	}
	hashID = strings.TrimSpace(hashID)
	if hashID == "" {
		return nil, fmt.Errorf("missing comix.to hash ID")
	}
	if strings.TrimSpace(lang) == "" {
		lang = "en"
	}

	base := strings.TrimRight(ComixBaseURL, "/")
	u := fmt.Sprintf("%s/api/v2/manga/%s/chapters?limit=100&page=1&order[number]=asc", base, url.PathEscape(hashID))
	body, err := doMangaGET(ctx, client, u, base+"/")
	if err != nil {
		return nil, fmt.Errorf("comix.to chapters: %w", err)
	}

	var parsed comixChaptersResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix.to chapters decode: %w", err)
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

// FetchComixPages resolves ordered page image URLs for one comix.to chapter.
func FetchComixPages(ctx context.Context, client *http.Client, chapterID string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	chapterID = strings.TrimSpace(chapterID)
	if chapterID == "" {
		return nil, fmt.Errorf("missing comix.to chapter ID")
	}
	base := strings.TrimRight(ComixBaseURL, "/")
	u := fmt.Sprintf("%s/api/v2/chapters/%s", base, url.PathEscape(chapterID))

	body, err := doMangaGET(ctx, client, u, base+"/")
	if err != nil {
		return nil, fmt.Errorf("comix.to pages: %w", err)
	}

	var parsed comixPagesResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("comix.to pages decode: %w", err)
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
		return nil, fmt.Errorf("no image pages found for comix.to chapter %s", chapterID)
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
