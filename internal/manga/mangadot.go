package manga

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const defaultMangaDotBaseURL = "https://mangadot.net"

// MangaDotBaseURL can be overridden in unit tests for mock MangaDot servers.
var MangaDotBaseURL = defaultMangaDotBaseURL

func mangaDotMirrors() []string {
	trimmed := strings.TrimRight(strings.TrimSpace(MangaDotBaseURL), "/")
	if trimmed != "" && trimmed != defaultMangaDotBaseURL {
		return []string{trimmed}
	}
	if sess, ok := GetSiteSession("mangadot"); ok && sess.BaseURL != "" {
		return []string{strings.TrimRight(sess.BaseURL, "/")}
	}
	return []string{defaultMangaDotBaseURL, "https://mangadot.to"}
}

func decodeTurboStream(raw []byte) (map[string]any, error) {
	var arr []any
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, err
	}
	if len(arr) == 0 {
		return nil, fmt.Errorf("empty turbo-stream payload")
	}

	asInt := func(v any) (int, bool) {
		switch x := v.(type) {
		case float64:
			if math.Trunc(x) != x {
				return 0, false
			}
			return int(x), true
		case int:
			return x, true
		default:
			return 0, false
		}
	}

	var resolveRef func(v any, depth int) any
	var resolveNode func(v any, depth int) any

	resolveRef = func(v any, depth int) any {
		idx, ok := asInt(v)
		if !ok {
			return v
		}
		if idx < 0 {
			return nil
		}
		if idx >= len(arr) {
			return v
		}
		return resolveNode(arr[idx], depth+1)
	}

	resolveNode = func(node any, depth int) any {
		if depth > 16 {
			return node
		}
		switch n := node.(type) {
		case []any:
			out := make([]any, len(n))
			for i, elem := range n {
				out[i] = resolveRef(elem, depth)
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(n))
			for k, val := range n {
				if strings.HasPrefix(k, "_") {
					if keyIdx, err := strconv.Atoi(k[1:]); err == nil && keyIdx >= 0 && keyIdx < len(arr) {
						keyName := fmt.Sprint(arr[keyIdx])
						out[keyName] = resolveRef(val, depth)
						continue
					}
				}
				out[k] = resolveNode(val, depth+1)
			}
			return out
		default:
			return node
		}
	}

	decoded, ok := resolveNode(arr[0], 0).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unexpected turbo-stream root type")
	}
	return decoded, nil
}

func doMangaDotGET(ctx context.Context, client *http.Client, pathAndQuery, refererSuffix string) ([]byte, string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	var lastErr error
	for _, base := range mangaDotMirrors() {
		fullURL := strings.TrimRight(base, "/") + pathAndQuery
		ref := strings.TrimRight(base, "/") + refererSuffix
		body, err := doMangaGETForSite(ctx, client, fullURL, ref, "mangadot")
		if err == nil {
			return body, strings.TrimRight(base, "/"), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no reachable MangaDot mirror")
	}
	return nil, defaultMangaDotBaseURL, lastErr
}

// SearchMangaDot searches MangaDot via its SSR React Router search.data endpoint.
func SearchMangaDot(ctx context.Context, client *http.Client, query string, limit int) ([]Manga, error) {
	if limit <= 0 || limit > 40 {
		limit = 20
	}
	q := url.QueryEscape(strings.TrimSpace(query))
	body, base, err := doMangaDotGET(ctx, client, "/search.data?search="+q, "/search")
	if err != nil {
		return nil, fmt.Errorf("MangaDot search: %w", err)
	}

	root, err := decodeTurboStream(body)
	if err != nil {
		return nil, fmt.Errorf("MangaDot search decode: %w", err)
	}

	listRaw := nestedSlice(root, "pages/SearchPage", "data", "payload", "manga_list")
	if len(listRaw) == 0 {
		return nil, nil
	}

	out := make([]Manga, 0, minIntLocal(len(listRaw), limit))
	for _, rawItem := range listRaw {
		m, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		idStr := anyScalarString(m["id"])
		title := strings.TrimSpace(anyScalarString(m["title"]))
		if idStr == "" || title == "" {
			continue
		}
		alt := strings.TrimSpace(anyScalarString(m["title_romanized"]))
		if strings.EqualFold(alt, title) {
			alt = ""
		}

		rating := normalizeMangaDotRating(anyScalarString(m["content_rating"]), anyBool(m["is_adult"]))
		var genres []string
		if rawGenres, ok := m["genres"].([]any); ok {
			for _, g := range rawGenres {
				if gs := strings.TrimSpace(anyScalarString(g)); gs != "" {
					genres = append(genres, gs)
				}
			}
		}

		out = append(out, Manga{
			ID:            "mdot:" + idStr,
			Provider:      "mangadot",
			ProviderID:    idStr,
			Title:         title,
			AltTitle:      alt,
			Description:   strings.TrimSpace(anyScalarString(m["description"])),
			Status:        strings.ToUpper(strings.TrimSpace(anyScalarString(m["status"]))),
			ContentRating: rating,
			Genres:        genres,
			CoverURL:      resolveURL(base, anyScalarString(m["photo"])),
			TotalChapters: int(math.Round(anyFloat(m["latest_chapter_number"]))),
			Year:          int(anyFloat(m["year"])),
			Score:         anyFloat(m["avg_rating"]),
			Source:        "MangaDot",
		})
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// ListMangaDotChapters retrieves English chapters for a MangaDot series sorted ascending.
func ListMangaDotChapters(ctx context.Context, client *http.Client, mangaID, lang string) ([]Chapter, error) {
	if client == nil {
		client = http.DefaultClient
	}
	mangaID = strings.TrimSpace(mangaID)
	if mangaID == "" {
		return nil, fmt.Errorf("missing MangaDot series ID")
	}
	if strings.TrimSpace(lang) == "" {
		lang = "en"
	}

	// Optional authenticated API pagination when user configured a MangaDot session.
	if sess, ok := GetSiteSession("mangadot"); ok && (sess.Cookie != "" || sess.Token != "") {
		apiPath := fmt.Sprintf("/api/manga/%s/chapters?lang=%s&page=1&limit=100",
			url.PathEscape(mangaID), url.QueryEscape(lang))
		if body, base, err := doMangaDotGET(ctx, client, apiPath, "/manga/"+url.PathEscape(mangaID)); err == nil {
			if rows := extractMangaDotAPIRows(body); len(rows) > 0 {
				if chaps := buildMangaDotChapters(rows, mangaID, lang, base); len(chaps) > 0 {
					return chaps, nil
				}
			}
		}
	}

	body, base, err := doMangaDotGET(ctx, client,
		fmt.Sprintf("/manga/%s.data?language=%s", url.PathEscape(mangaID), url.QueryEscape(lang)),
		"/manga/"+url.PathEscape(mangaID))
	if err != nil {
		return nil, fmt.Errorf("MangaDot chapters: %w", err)
	}

	root, err := decodeTurboStream(body)
	if err != nil {
		return nil, fmt.Errorf("MangaDot chapters decode: %w", err)
	}

	rowsRaw := nestedSlice(root, "pages/MangaDetailPage", "data", "chapterHead", "rows")
	rows := make([]map[string]any, 0, len(rowsRaw))
	for _, r := range rowsRaw {
		if m, ok := r.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return buildMangaDotChapters(rows, mangaID, lang, base), nil
}

func extractMangaDotAPIRows(raw []byte) []map[string]any {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return list
	}
	var wrapped struct {
		Rows     []map[string]any `json:"rows"`
		Data     []map[string]any `json:"data"`
		Items    []map[string]any `json:"items"`
		Chapters []map[string]any `json:"chapters"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil {
		switch {
		case len(wrapped.Rows) > 0:
			return wrapped.Rows
		case len(wrapped.Chapters) > 0:
			return wrapped.Chapters
		case len(wrapped.Items) > 0:
			return wrapped.Items
		case len(wrapped.Data) > 0:
			return wrapped.Data
		}
	}
	return nil
}

func buildMangaDotChapters(rows []map[string]any, mangaID, lang, base string) []Chapter {
	byNum := make(map[string]Chapter)
	wantLang := strings.ToLower(strings.TrimSpace(lang))

	for _, r := range rows {
		chLang := strings.ToLower(strings.TrimSpace(anyScalarString(r["language"])))
		if chLang != "" && wantLang != "" && !strings.HasPrefix(chLang, wantLang) {
			continue
		}
		chID := strings.TrimSpace(anyScalarString(r["id"]))
		if chID == "" {
			continue
		}
		src := strings.TrimSpace(anyScalarString(r["source"]))
		if src == "" {
			src = "user"
		}
		numVal := anyFloat(r["chapter_number"])
		numStr := strconv.FormatFloat(numVal, 'f', -1, 64)
		title := strings.TrimSpace(anyScalarString(r["chapter_title"]))
		vol := strings.TrimSpace(anyScalarString(r["volume_number"]))
		group := firstNonEmpty(anyScalarString(r["group_name"]), anyScalarString(r["scanlator_name"]))
		pages := int(anyFloat(r["page_count"]))
		if chLang == "" {
			chLang = wantLang
		}

		ch := Chapter{
			ID:       chID + "|" + src,
			Number:   numStr,
			NumFloat: numVal,
			Title:    title,
			Volume:   vol,
			Pages:    pages,
			Group:    strings.TrimSpace(group),
			Language: chLang,
			Source:   "mangadot",
			Referer:  base + "/manga/" + mangaID,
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
	return out
}

// FetchMangaDotPages resolves ordered page image URLs for one MangaDot chapter.
func FetchMangaDotPages(ctx context.Context, client *http.Client, chapterID string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	rawID := strings.TrimSpace(chapterID)
	if rawID == "" {
		return nil, fmt.Errorf("missing MangaDot chapter ID")
	}
	idPart := rawID
	sourcePart := "user"
	if idx := strings.IndexByte(rawID, '|'); idx > 0 {
		idPart = strings.TrimSpace(rawID[:idx])
		if s := strings.TrimSpace(rawID[idx+1:]); s != "" {
			sourcePart = s
		}
	}

	path := fmt.Sprintf("/chapter/%s.data?source=%s", url.PathEscape(idPart), url.QueryEscape(sourcePart))
	ref := fmt.Sprintf("/chapter/%s?source=%s", url.PathEscape(idPart), url.QueryEscape(sourcePart))
	body, base, err := doMangaDotGET(ctx, client, path, ref)
	if err != nil {
		return nil, fmt.Errorf("MangaDot pages: %w", err)
	}

	root, err := decodeTurboStream(body)
	if err != nil {
		return nil, fmt.Errorf("MangaDot pages decode: %w", err)
	}

	imagesRaw := nestedSlice(root, "pages/ChapterReaderPage", "data", "chapter", "images")
	pages := make([]string, 0, len(imagesRaw))
	for _, rawImg := range imagesRaw {
		if imgMap, ok := rawImg.(map[string]any); ok {
			if u := resolveURL(base, anyScalarString(imgMap["url"])); u != "" {
				pages = append(pages, u)
			}
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no image pages found for MangaDot chapter %s", idPart)
	}
	return pages, nil
}

func normalizeMangaDotRating(raw string, isAdult bool) string {
	if isAdult {
		return "18+"
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "erotica", "pornographic":
		return "18+"
	case "suggestive":
		return "PG-13"
	case "safe":
		return "PG"
	default:
		if raw == "" {
			return "PG-13"
		}
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func nestedSlice(m map[string]any, keys ...string) []any {
	var cur any = m
	for _, k := range keys {
		asMap, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = asMap[k]
	}
	slice, _ := cur.([]any)
	return slice
}

func anyScalarString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		if math.Trunc(x) == x {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return fmt.Sprint(x)
	}
}

func anyFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}

func anyBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func minIntLocal(a, b int) int {
	if a < b {
		return a
	}
	return b
}
