package manga

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

const defaultMangaUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

// ProviderOrder returns the ordered list of manga providers to query.
// Default ("stacked") order: MangaDex (en) -> WeebCentral -> MangaDot -> Comix.
func ProviderOrder(configured string) []string {
	switch strings.ToLower(strings.TrimSpace(configured)) {
	case "mangadex", "md":
		return []string{"mangadex"}
	case "weebcentral", "weeb-central", "wc":
		return []string{"weebcentral"}
	case "mangadot", "mangadot.net", "mangadot.to", "mdot":
		return []string{"mangadot"}
	case "comix", "comix.li", "comix.st", "comix.ws", "comix.to", "cx":
		return []string{"comix"}
	default:
		return []string{"mangadex", "weebcentral", "mangadot", "comix"}
	}
}

// SearchStack searches configured manga providers in priority order and returns
// the first non-empty result list along with the winning provider name.
func SearchStack(ctx context.Context, client *http.Client, query, configured string, limit int) ([]Manga, string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	order := ProviderOrder(configured)
	var lastErr error
	for _, prov := range order {
		items, err := searchProvider(ctx, client, prov, query, limit)
		if err != nil {
			lastErr = err
			continue
		}
		if len(items) > 0 {
			return items, prov, nil
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", fmt.Errorf("no manga results found for %q", strings.TrimSpace(query))
}

// FetchChaptersStack retrieves English chapters for item using its assigned provider
// or automatic stack fallback (MangaDex -> WeebCentral -> comix.to on DMCA/missing chapters).
func FetchChaptersStack(ctx context.Context, client *http.Client, item Manga, configured, lang string) ([]Chapter, string, string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(lang) == "" {
		lang = "en"
	}

	var order []string
	seen := make(map[string]bool)
	addProv := func(p string) {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" && !seen[p] {
			seen[p] = true
			order = append(order, p)
		}
	}

	baseOrder := ProviderOrder(configured)
	if len(baseOrder) == 1 {
		addProv(baseOrder[0])
	} else {
		if item.Provider != "" {
			addProv(item.Provider)
		}
		for _, p := range baseOrder {
			addProv(p)
		}
	}

	var lastErr error
	for _, prov := range order {
		provID := ""
		if strings.EqualFold(item.Provider, prov) && strings.TrimSpace(item.ProviderID) != "" {
			provID = strings.TrimSpace(item.ProviderID)
		} else if prov == "mangadex" && strings.TrimSpace(item.MangaDexID) != "" {
			provID = strings.TrimSpace(item.MangaDexID)
		}

		if provID == "" {
			results, err := searchProvider(ctx, client, prov, item.Title, 8)
			if err != nil {
				lastErr = err
				continue
			}
			if len(results) == 0 {
				continue
			}
			matched := pickBestMangaMatch(results, item.Title, item.AltTitle)
			provID = matched.ProviderID
			if provID == "" {
				provID = matched.MangaDexID
			}
		}
		if provID == "" {
			continue
		}

		chapters, err := listProviderChapters(ctx, client, prov, provID, lang)
		if err != nil {
			lastErr = err
			continue
		}
		if len(chapters) > 0 {
			return chapters, prov, provID, nil
		}
	}

	if lastErr != nil {
		return nil, "", "", lastErr
	}
	return nil, "", "", fmt.Errorf("no English chapters found for %q across MangaDex, WeebCentral, MangaDot, or Comix", item.Title)
}

// DownloadChapterStack resolves page URLs for ch according to ch.Source and downloads
// them concurrently with appropriate Referer/User-Agent headers.
func DownloadChapterStack(ctx context.Context, client *http.Client, mangaTitle string, ch Chapter, baseDir string) (string, []string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	var (
		pages   []string
		referer string
		err     error
	)
	switch strings.ToLower(strings.TrimSpace(ch.Source)) {
	case "weebcentral":
		pages, err = FetchWeebCentralPages(ctx, client, ch.ID)
		referer = firstNonEmpty(ch.Referer, strings.TrimRight(WeebCentralBaseURL, "/")+"/")
	case "mangadot", "mangadot.net", "mangadot.to", "mdot":
		pages, err = FetchMangaDotPages(ctx, client, ch.ID)
		referer = firstNonEmpty(ch.Referer, strings.TrimRight(MangaDotBaseURL, "/")+"/")
	case "comix", "comix.li", "comix.st", "comix.ws", "comix.to":
		pages, err = FetchComixPages(ctx, client, ch.ID)
		referer = firstNonEmpty(ch.Referer, strings.TrimRight(ComixBaseURL, "/")+"/")
	default:
		pages, err = FetchChapterPages(ctx, client, ch.ID)
	}
	if err != nil {
		return "", nil, err
	}
	return DownloadPages(ctx, client, mangaTitle, ch, pages, referer, baseDir)
}

func searchProvider(ctx context.Context, client *http.Client, prov, query string, limit int) ([]Manga, error) {
	switch prov {
	case "weebcentral":
		return SearchWeebCentral(ctx, client, query, limit)
	case "mangadot":
		return SearchMangaDot(ctx, client, query, limit)
	case "comix":
		return SearchComix(ctx, client, query, limit)
	default:
		return Search(ctx, client, query, limit)
	}
}

func listProviderChapters(ctx context.Context, client *http.Client, prov, provID, lang string) ([]Chapter, error) {
	switch prov {
	case "weebcentral":
		return ListWeebCentralChapters(ctx, client, provID)
	case "mangadot":
		return ListMangaDotChapters(ctx, client, provID, lang)
	case "comix":
		return ListComixChapters(ctx, client, provID, lang)
	default:
		return ListChapters(ctx, client, provID, lang)
	}
}

func pickBestMangaMatch(results []Manga, title, altTitle string) Manga {
	t := strings.ToLower(strings.TrimSpace(title))
	a := strings.ToLower(strings.TrimSpace(altTitle))
	for _, r := range results {
		rt := strings.ToLower(strings.TrimSpace(r.Title))
		if rt == t || (a != "" && rt == a) {
			return r
		}
	}
	return results[0]
}
