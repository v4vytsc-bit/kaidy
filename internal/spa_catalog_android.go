//go:build android

package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Generic SPA catalog enrichment: many JS-only sites (western, 18+)
// serve an empty HTML shell but expose their catalog as JSON — commonly at
// /api/home. The HTML scrape still yields correct title links; this index
// adds the artwork by title so coverless catalogs still show covers.
// No site names are hardcoded — the JSON shape is matched generically.

var (
	reCatalogParenYear = regexp.MustCompile(`\((?:19|20)[0-9]{2}\)`)
	reTMDBImage        = regexp.MustCompile(`^/[A-Za-z0-9]{15,30}\.(?:jpg|jpeg|png|webp)$`)
)

// spaCatalogCoverIndex fetches {base}/api/home and indexes normalized
// title → cover URL for every catalog entry it finds. Returns nil when the
// site has no such endpoint or the JSON carries no titled artwork.
func spaCatalogCoverIndex(ctx context.Context, client *http.Client, baseURL string) map[string]string {
	if client == nil {
		client = safeClientFor(sharedHTTPClient)
	}
	base, err := url.Parse(strings.TrimRight(baseURL, "/") + "/api/home")
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", webBrowserUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if client == nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return nil
	}
	var payload any
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}

	index := make(map[string]string, 64)
	siteBase, _ := url.Parse(strings.TrimRight(baseURL, "/") + "/")
	walkCatalogJSON(payload, siteBase, index)
	if len(index) == 0 {
		return nil
	}
	return index
}

var catalogTitleKeys = []string{"title", "name", "title_en", "romaji", "english", "label"}
var catalogCoverKeys = []string{"poster", "portrait", "cover", "coverImage", "image", "thumbnail", "backdrop", "img"}

func walkCatalogJSON(node any, siteBase *url.URL, index map[string]string) {
	nodes := 0
	var walk func(any, int)
	walk = func(node any, depth int) {
		if depth > 8 || nodes > 6000 {
			return
		}
		switch v := node.(type) {
		case map[string]any:
			nodes++
			title, cover := "", ""
			for _, key := range catalogTitleKeys {
				if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
					title = strings.TrimSpace(s)
					break
				}
			}
			for _, key := range catalogCoverKeys {
				if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
					if resolved := resolveCatalogImage(siteBase, strings.TrimSpace(s)); resolved != "" {
						cover = resolved
						break
					}
				}
			}
			if title != "" && cover != "" {
				key := normalizeCatalogTitleKey(title)
				if key != "" {
					if _, exists := index[key]; !exists {
						index[key] = cover
					}
				}
			}
			for _, child := range v {
				walk(child, depth+1)
			}
		case []any:
			nodes++
			for _, child := range v {
				walk(child, depth+1)
			}
		}
	}
	walk(node, 0)
}

// resolveCatalogImage turns a catalog JSON image value into an absolute URL.
// TMDB-style paths ("/abc123….jpg") resolve against the TMDB image CDN;
// anything else resolves against the site itself.
func resolveCatalogImage(siteBase *url.URL, raw string) string {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "/\\") {
		return ""
	}
	if reTMDBImage.MatchString(raw) {
		return "https://image.tmdb.org/t/p/w500" + raw
	}
	if siteBase != nil {
		base := *siteBase
		if !strings.HasSuffix(base.Path, "/") {
			base.Path = strings.TrimRight(base.Path, "/") + "/"
		}
		ref, err := url.Parse(raw)
		if err == nil {
			return base.ResolveReference(ref).String()
		}
		return ""
	}
	return ""
}

// normalizeCatalogTitleKey folds a catalog title to a comparison key:
// lowercase, parenthetical years dropped, punctuation removed.
func normalizeCatalogTitleKey(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	lower = reCatalogParenYear.ReplaceAllString(lower, " ")
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// enrichCoversFromSpaJSON attaches catalog JSON artwork to items that have
// no cover yet, matching by normalized title. itemCover/itemTitle operate on
// the caller's item shape; returns the number of items enriched.
func enrichCoversFromSpaJSON(ctx context.Context, client *http.Client, baseURL string, count int, itemTitle func(int) string, setCover func(int, string)) int {
	if count == 0 {
		return 0
	}
	index := spaCatalogCoverIndex(ctx, client, baseURL)
	if len(index) == 0 {
		return 0
	}
	enriched := 0
	for i := 0; i < count; i++ {
		key := normalizeCatalogTitleKey(itemTitle(i))
		if key == "" {
			continue
		}
		if cover, ok := index[key]; ok {
			setCover(i, cover)
			enriched++
		}
	}
	if enriched > 0 {
		Log(fmt.Sprintf("SPA catalog JSON enriched %d/%d covers for %s", enriched, count, baseURL))
	}
	return enriched
}
