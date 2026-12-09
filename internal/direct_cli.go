package internal

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

// PrepareDirectCLIPlayback resolves a CLI query + optional episode number into
// a ready PlaybackRequest without opening interactive menus.
func PrepareDirectCLIPlayback(config *KaidyConfig, query string, episodeNum int, anime *Anime, user *User, databaseAnimes *[]Anime) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return fmt.Errorf("missing anime search query")
	}

	bridge := NewTUIBridge(config, "", user, databaseAnimes, "")
	defer bridge.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var (
		results []tui.AnimeItem
		err     error
	)
	if UsesRemoteTracking(config) || strings.TrimSpace(config.TrackingRemote) == "" {
		results, err = bridge.SearchTracked(ctx, query)
	}
	if err != nil || len(results) == 0 {
		results, err = bridge.SearchProviders(ctx, query, config.SubOrDub)
	}
	if err != nil && len(results) == 0 {
		return fmt.Errorf("search failed for %q: %w", query, err)
	}
	if len(results) == 0 {
		return fmt.Errorf("no anime found for %q", query)
	}

	chosen := pickBestDirectMatch(results, query)

	// Merge saved provider mapping and progress if present.
	ep := episodeNum
	if ep <= 0 && user != nil && chosen.AnilistID > 0 {
		if entry, findErr := FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(chosen.AnilistID)); findErr == nil && entry != nil {
			ep = entry.Progress + 1
			if entry.Media.Episodes > 0 && ep > entry.Media.Episodes {
				ep = entry.Media.Episodes
			}
		}
	}
	if ep <= 0 && databaseAnimes != nil && chosen.AnilistID > 0 {
		if saved := LocalFindAnime(*databaseAnimes, chosen.AnilistID, ""); saved != nil && saved.Ep.Number > 0 {
			ep = saved.Ep.Number
		}
	}
	if ep <= 0 {
		ep = 1
	}

	mode := normalizeTranslationType(config.SubOrDub)
	prefix := "Direct launch"
	resume := episodeNum <= 0
	untracked := !chosen.IsTracked
	if IsPrivateSession() {
		prefix = "Private launch (-nh)"
		resume = false
		untracked = true
	}
	KaidyOut(fmt.Sprintf("%s: %s — Episode %d (%s)", prefix, chosen.DisplayTitle(), ep, strings.ToUpper(mode)))

	return PreparePlaybackFromTUI(config, &tui.PlaybackRequest{
		Anime: chosen,
		Episode: tui.EpisodeItem{
			Number: ep,
			Label:  strconv.Itoa(ep),
			Mode:   mode,
		},
		Resume:    resume,
		Untracked: untracked,
	}, anime, user, databaseAnimes)
}

func pickBestDirectMatch(results []tui.AnimeItem, query string) tui.AnimeItem {
	q := strings.ToLower(strings.TrimSpace(query))
	for _, it := range results {
		if strings.EqualFold(strings.TrimSpace(it.Title), q) ||
			strings.EqualFold(strings.TrimSpace(it.EnglishTitle), q) ||
			strings.EqualFold(strings.TrimSpace(it.RomajiTitle), q) {
			return it
		}
	}
	return results[0]
}
