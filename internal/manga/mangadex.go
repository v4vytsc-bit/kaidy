package manga

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// BaseURL and UploadsURL can be overridden in unit tests for mock MangaDex servers.
var (
	BaseURL    = "https://api.mangadex.org"
	UploadsURL = "https://uploads.mangadex.org"
)

// Manga represents a manga series returned by MangaDex, WeebCentral, comix.to, or AniList.
type Manga struct {
	ID            string
	AnilistID     int
	MangaDexID    string
	Provider      string
	ProviderID    string
	Title         string
	AltTitle      string
	Description   string
	Status        string
	ContentRating string
	Genres        []string
	CoverURL      string
	TotalChapters int
	Progress      int
	Score         float64
	ListStatus    string
	Year          int
	Source        string
}

// Chapter represents one readable chapter entry from a manga source.
type Chapter struct {
	ID       string
	Number   string
	NumFloat float64
	Title    string
	Volume   string
	Pages    int
	Group    string
	Language string
	Source   string
	Referer  string
}

type mdSearchResponse struct {
	Data []mdMangaData `json:"data"`
}

type mdMangaData struct {
	ID         string `json:"id"`
	Attributes struct {
		Title         map[string]string   `json:"title"`
		AltTitles     []map[string]string `json:"altTitles"`
		Description   map[string]string   `json:"description"`
		Status        string              `json:"status"`
		Year          int                 `json:"year"`
		ContentRating string              `json:"contentRating"`
		LastChapter   string              `json:"lastChapter"`
		Tags          []struct {
			Attributes struct {
				Name map[string]string `json:"name"`
			} `json:"attributes"`
		} `json:"tags"`
	} `json:"attributes"`
	Relationships []struct {
		Type       string `json:"type"`
		Attributes struct {
			FileName string `json:"fileName"`
		} `json:"attributes"`
	} `json:"relationships"`
}

// Search queries MangaDex by title and returns normalized Manga records.
func Search(ctx context.Context, client *http.Client, query string, limit int) ([]Manga, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	u := fmt.Sprintf("%s/manga?title=%s&limit=%d&includes[]=cover_art&contentRating[]=safe&contentRating[]=suggestive&order[relevance]=desc",
		strings.TrimRight(BaseURL, "/"), url.QueryEscape(strings.TrimSpace(query)), limit)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	ApplySiteAuth(req, "mangadex")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MangaDex search HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed mdSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	out := make([]Manga, 0, len(parsed.Data))
	for _, d := range parsed.Data {
		title := pickLocaleText(d.Attributes.Title)
		if title == "" {
			continue
		}
		var alt string
		for _, m := range d.Attributes.AltTitles {
			if s := pickLocaleText(m); s != "" && s != title {
				alt = s
				break
			}
		}
		var coverURL string
		for _, rel := range d.Relationships {
			if rel.Type == "cover_art" && rel.Attributes.FileName != "" {
				coverURL = fmt.Sprintf("%s/covers/%s/%s.256.jpg",
					strings.TrimRight(UploadsURL, "/"), d.ID, rel.Attributes.FileName)
				break
			}
		}
		var genres []string
		for _, tag := range d.Attributes.Tags {
			if g := pickLocaleText(tag.Attributes.Name); g != "" {
				genres = append(genres, g)
			}
		}
		totalCh, _ := strconv.Atoi(strings.TrimSpace(d.Attributes.LastChapter))
		out = append(out, Manga{
			ID:            "md:" + d.ID,
			MangaDexID:    d.ID,
			Provider:      "mangadex",
			ProviderID:    d.ID,
			Title:         title,
			AltTitle:      alt,
			Description:   pickLocaleText(d.Attributes.Description),
			Status:        strings.ToUpper(strings.TrimSpace(d.Attributes.Status)),
			ContentRating: d.Attributes.ContentRating,
			Genres:        genres,
			CoverURL:      coverURL,
			TotalChapters: totalCh,
			Year:          d.Attributes.Year,
			Source:        "MangaDex",
		})
	}
	return out, nil
}

type mdFeedResponse struct {
	Data []struct {
		ID         string `json:"id"`
		Attributes struct {
			Volume             string `json:"volume"`
			Chapter            string `json:"chapter"`
			Title              string `json:"title"`
			TranslatedLanguage string `json:"translatedLanguage"`
			Pages              int    `json:"pages"`
			ExternalURL        string `json:"externalUrl"`
		} `json:"attributes"`
		Relationships []struct {
			Type       string `json:"type"`
			Attributes struct {
				Name string `json:"name"`
			} `json:"attributes"`
		} `json:"relationships"`
	} `json:"data"`
}

// ListChapters fetches readable chapters from MangaDex sorted in ascending chapter order.
func ListChapters(ctx context.Context, client *http.Client, mangaID, lang string) ([]Chapter, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(mangaID) == "" {
		return nil, fmt.Errorf("missing MangaDex ID")
	}
	if strings.TrimSpace(lang) == "" {
		lang = "en"
	}

	u := fmt.Sprintf("%s/manga/%s/feed?translatedLanguage[]=%s&order[chapter]=asc&limit=100&includeExternalUrl=0&includes[]=scanlation_group",
		strings.TrimRight(BaseURL, "/"), url.PathEscape(mangaID), url.QueryEscape(lang))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	ApplySiteAuth(req, "mangadex")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MangaDex feed HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var parsed mdFeedResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	byNum := make(map[string]Chapter)
	for _, raw := range parsed.Data {
		if raw.Attributes.Pages <= 0 || strings.TrimSpace(raw.Attributes.ExternalURL) != "" {
			continue
		}
		if trLang := strings.TrimSpace(raw.Attributes.TranslatedLanguage); trLang != "" && !strings.EqualFold(trLang, lang) {
			continue
		}
		num := strings.TrimSpace(raw.Attributes.Chapter)
		if num == "" {
			num = "0"
		}
		numF, err := strconv.ParseFloat(num, 64)
		if err != nil {
			numF = 0
		}
		var group string
		for _, rel := range raw.Relationships {
			if rel.Type == "scanlation_group" && rel.Attributes.Name != "" {
				group = rel.Attributes.Name
				break
			}
		}
		ch := Chapter{
			ID:       raw.ID,
			Number:   num,
			NumFloat: numF,
			Title:    strings.TrimSpace(raw.Attributes.Title),
			Volume:   strings.TrimSpace(raw.Attributes.Volume),
			Pages:    raw.Attributes.Pages,
			Group:    group,
			Language: raw.Attributes.TranslatedLanguage,
			Source:   "mangadex",
		}
		if prev, exists := byNum[num]; !exists || ch.Pages > prev.Pages {
			byNum[num] = ch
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

type mdAtHomeResponse struct {
	BaseURL string `json:"baseUrl"`
	Chapter struct {
		Hash      string   `json:"hash"`
		Data      []string `json:"data"`
		DataSaver []string `json:"dataSaver"`
	} `json:"chapter"`
}

// FetchChapterPages resolves ordered image URLs for a MangaDex chapter via At-Home.
func FetchChapterPages(ctx context.Context, client *http.Client, chapterID string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(chapterID) == "" {
		return nil, fmt.Errorf("missing chapter ID")
	}
	u := fmt.Sprintf("%s/at-home/server/%s", strings.TrimRight(BaseURL, "/"), url.PathEscape(chapterID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	ApplySiteAuth(req, "mangadex")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MangaDex at-home HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var parsed mdAtHomeResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	files := parsed.Chapter.Data
	mode := "data"
	if len(files) == 0 && len(parsed.Chapter.DataSaver) > 0 {
		files = parsed.Chapter.DataSaver
		mode = "data-saver"
	}
	if len(files) == 0 || parsed.BaseURL == "" || parsed.Chapter.Hash == "" {
		return nil, fmt.Errorf("chapter has no image pages")
	}

	base := strings.TrimRight(parsed.BaseURL, "/")
	urls := make([]string, 0, len(files))
	for _, fn := range files {
		urls = append(urls, fmt.Sprintf("%s/%s/%s/%s", base, mode, parsed.Chapter.Hash, fn))
	}
	return urls, nil
}

// DownloadChapter downloads all pages for ch from MangaDex into <baseDir>/<manga>/ch_<num>/
// and returns the chapter directory along with ordered local file paths.
func DownloadChapter(ctx context.Context, client *http.Client, mangaTitle string, ch Chapter, baseDir string) (string, []string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	pageURLs, err := FetchChapterPages(ctx, client, ch.ID)
	if err != nil {
		return "", nil, err
	}
	return DownloadPages(ctx, client, mangaTitle, ch, pageURLs, "", baseDir)
}

// DownloadPages downloads ordered page image URLs concurrently into <baseDir>/<manga>/ch_<num>/
// setting optional Referer and browser User-Agent headers.
func DownloadPages(ctx context.Context, client *http.Client, mangaTitle string, ch Chapter, pageURLs []string, referer string, baseDir string) (string, []string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if len(pageURLs) == 0 {
		return "", nil, fmt.Errorf("chapter has no image pages")
	}

	expanded := os.ExpandEnv(strings.TrimSpace(baseDir))
	if expanded == "" {
		home, _ := os.UserHomeDir()
		expanded = filepath.Join(home, "Documents", "kaidy-manga")
	}
	numLabel := strings.TrimSpace(ch.Number)
	if numLabel == "" {
		numLabel = ch.ID
	}
	dir := filepath.Join(expanded, sanitizePathPart(mangaTitle), "ch_"+sanitizePathPart(numLabel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}

	paths := make([]string, len(pageURLs))
	errs := make([]error, len(pageURLs))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup

	for i, pageURL := range pageURLs {
		ext := strings.ToLower(filepath.Ext(strings.Split(pageURL, "?")[0]))
		if ext == "" || len(ext) > 6 {
			ext = ".jpg"
		}
		dest := filepath.Join(dir, fmt.Sprintf("%03d%s", i+1, ext))
		paths[i] = dest

		if info, statErr := os.Stat(dest); statErr == nil && info.Size() > 0 {
			continue
		}

		wg.Add(1)
		go func(idx int, src, dst string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errs[idx] = ctx.Err()
				return
			}

			req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
			if reqErr != nil {
				errs[idx] = reqErr
				return
			}
			req.Header.Set("User-Agent", defaultMangaUA)
			if strings.TrimSpace(referer) != "" {
				req.Header.Set("Referer", strings.TrimSpace(referer))
			}
			if ch.Source != "" {
				ApplySiteAuth(req, ch.Source)
			}
			resp, doErr := client.Do(req)
			if doErr != nil {
				errs[idx] = doErr
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				errs[idx] = fmt.Errorf("page %d HTTP %d", idx+1, resp.StatusCode)
				return
			}
			tmp := dst + ".part"
			f, fErr := os.Create(tmp)
			if fErr != nil {
				errs[idx] = fErr
				return
			}
			_, cpErr := io.Copy(f, io.LimitReader(resp.Body, 25<<20))
			closeErr := f.Close()
			if cpErr != nil {
				_ = os.Remove(tmp)
				errs[idx] = cpErr
				return
			}
			if closeErr != nil {
				_ = os.Remove(tmp)
				errs[idx] = closeErr
				return
			}
			if renErr := os.Rename(tmp, dst); renErr != nil {
				_ = os.Remove(tmp)
				errs[idx] = renErr
			}
		}(i, pageURL, dest)
	}
	wg.Wait()

	for _, e := range errs {
		if e != nil {
			return "", nil, e
		}
	}
	return dir, paths, nil
}

func pickLocaleText(m map[string]string) string {
	for _, key := range []string{"en", "en-us", "ja-ro", "ja"} {
		if v := strings.TrimSpace(m[key]); v != "" {
			return v
		}
	}
	for _, v := range m {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

var unsafePathChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func sanitizePathPart(s string) string {
	s = strings.TrimSpace(s)
	s = unsafePathChars.ReplaceAllString(s, "_")
	s = strings.Trim(s, ". ")
	if s == "" {
		return "manga"
	}
	return s
}
