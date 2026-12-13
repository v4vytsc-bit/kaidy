package internal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
	"golang.org/x/term"
)

// FetchRelatedAnimeForPostPlay fetches related anime for the final-episode post-play menu.
func FetchRelatedAnimeForPostPlay(ctx context.Context, config *KaidyConfig, user *User, anime Anime) []tui.RelatedAnime {
	if anime.AnilistId <= 0 && anime.MalId <= 0 {
		return nil
	}
	bridge := NewTUIBridge(config, "", user, nil, "")
	defer bridge.Close()

	details, err := bridge.FetchDetails(ctx, tui.AnimeItem{
		AnilistID:    anime.AnilistId,
		MalID:        anime.MalId,
		Title:        GetAnimeName(anime),
		EnglishTitle: anime.Title.English,
		RomajiTitle:  anime.Title.Romaji,
	})
	if err != nil {
		Log("Post-play related anime fetch failed: " + err.Error())
		return nil
	}
	return details.Related
}

// BuildPostPlayOptions constructs themed options (including related anime on final episodes
// and Back when returning to a previous search/library page is available).
func BuildPostPlayOptions(config *KaidyConfig, configPath string, user *User, anime Anime, watchedSec, durationSec int, completed, hasBack bool, backLabel string) tui.PostPlayOptions {
	isLast := anime.TotalEpisodes > 0 && anime.Ep.Number >= anime.TotalEpisodes
	var related []tui.RelatedAnime
	if isLast {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		related = FetchRelatedAnimeForPostPlay(ctx, config, user, anime)
		cancel()
	}

	subOrDub := "sub"
	nameLang := "english"
	themeName := "kaizen"
	uiScale := "normal"
	if config != nil {
		if strings.EqualFold(strings.TrimSpace(config.SubOrDub), "dub") {
			subOrDub = "dub"
		}
		nameLang = NormalizeAnimeNameLanguage(config.AnimeNameLanguage)
		themeName = config.Theme
		uiScale = NormalizeUIScale(config.UIScale)
	}
	themeDir := ""
	if strings.TrimSpace(configPath) != "" {
		themeDir = filepath.Dir(os.ExpandEnv(configPath))
	}

	return tui.PostPlayOptions{
		ThemeConfigDir:  themeDir,
		Theme:           themeName,
		UIScale:         uiScale,
		Title:           GetAnimeName(anime),
		AnimeNameLang:   nameLang,
		EpisodeNumber:   anime.Ep.Number,
		TotalEpisodes:   anime.TotalEpisodes,
		SubOrDub:        subOrDub,
		WatchedSeconds:  watchedSec,
		DurationSeconds: durationSec,
		Completed:       completed,
		IsLastEpisode:   isLast,
		Related:         related,
		HasBack:         hasBack,
		BackLabel:       backLabel,
	}
}

// RunPostPlaybackPrompt displays the post-playback prompt (Next Episode, Replay/Resume,
// Related Anime on last episode, Back, Back to Homepage, or Quit) and returns the chosen action.
func RunPostPlaybackPrompt(config *KaidyConfig, configPath string, user *User, anime Anime, watchedSec, durationSec int, completed, hasBack bool, backLabel string) (tui.PostPlayResult, error) {
	opts := BuildPostPlayOptions(config, configPath, user, anime, watchedSec, durationSec, completed, hasBack, backLabel)
	useRofi := config != nil && config.RofiSelection

	if !useRofi && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
		res, err := tui.RunPostPlayPrompt(opts)
		ClearScreen()
		return res, err
	}

	return runPostPlayDynamicSelect(opts)
}

func runPostPlayDynamicSelect(opts tui.PostPlayOptions) (tui.PostPlayResult, error) {
	ep := opts.EpisodeNumber
	if ep < 1 {
		ep = 1
	}
	var selectOpts []SelectionOption
	if opts.IsLastEpisode {
		for i, rel := range opts.Related {
			if tui.IsUnreleasedStatus(rel.Status) {
				continue
			}
			selectOpts = append(selectOpts, SelectionOption{
				Key:   fmt.Sprintf("related:%d", i),
				Label: fmt.Sprintf("Related [%s]: %s", rel.RelationType, rel.DisplayTitle(opts.AnimeNameLang)),
			})
		}
	} else {
		selectOpts = append(selectOpts, SelectionOption{
			Key:   "next",
			Label: fmt.Sprintf("Play Next Episode (Ep %d)", ep+1),
		})
	}
	replayLbl := fmt.Sprintf("Replay Episode %d", ep)
	if !opts.Completed && opts.WatchedSeconds > 5 {
		replayLbl = fmt.Sprintf("Resume Episode %d", ep)
	}
	selectOpts = append(selectOpts,
		SelectionOption{Key: "replay", Label: replayLbl},
	)
	if opts.HasBack {
		backLbl := "Back"
		if lbl := strings.TrimSpace(opts.BackLabel); lbl != "" {
			backLbl = "Back (" + lbl + ")"
		}
		selectOpts = append(selectOpts, SelectionOption{Key: "back", Label: backLbl})
	}
	selectOpts = append(selectOpts,
		SelectionOption{Key: "home", Label: "Back to Homepage"},
		SelectionOption{Key: "quit", Label: "Quit Kaidy"},
	)

	chosen, err := DynamicSelect(selectOpts)
	if err != nil {
		return tui.PostPlayResult{Action: tui.PostPlayHome}, err
	}
	chosen = NormalizeSelectionKey(chosen)
	switch {
	case chosen.Key == "next":
		return tui.PostPlayResult{Action: tui.PostPlayNext}, nil
	case chosen.Key == "replay":
		return tui.PostPlayResult{Action: tui.PostPlayReplay}, nil
	case chosen.Key == "back":
		return tui.PostPlayResult{Action: tui.PostPlayBack}, nil
	case strings.HasPrefix(chosen.Key, "related:"):
		idx, convErr := strconv.Atoi(strings.TrimPrefix(chosen.Key, "related:"))
		if convErr == nil && idx >= 0 && idx < len(opts.Related) {
			rel := opts.Related[idx]
			return tui.PostPlayResult{Action: tui.PostPlayRelated, Related: &rel}, nil
		}
		return tui.PostPlayResult{Action: tui.PostPlayHome}, nil
	case chosen.Key == "quit" || SelectionMeansQuit(chosen):
		return tui.PostPlayResult{Action: tui.PostPlayQuit}, nil
	default:
		return tui.PostPlayResult{Action: tui.PostPlayHome}, nil
	}
}

// PreparePlaybackFromRelated resolves a RelatedAnime choice from the post-playback
// prompt into an Anime ready to play.
func PreparePlaybackFromRelated(config *KaidyConfig, rel tui.RelatedAnime, anime *Anime, user *User, databaseAnimes *[]Anime) error {
	lang := "english"
	mode := "sub"
	if config != nil {
		lang = NormalizeAnimeNameLanguage(config.AnimeNameLanguage)
		if strings.EqualFold(strings.TrimSpace(config.SubOrDub), "dub") {
			mode = "dub"
		}
	}

	ep := 1
	isTracked := false
	isAdult := false
	var genres []string
	if user != nil && rel.AnilistID > 0 {
		if entry, err := FindAnimeByAnilistID(user.AnimeList, strconv.Itoa(rel.AnilistID)); err == nil && entry != nil {
			isTracked = true
			if entry.Media.IsAdult {
				isAdult = true
			}
			if len(entry.Media.Genres) > 0 {
				genres = append([]string(nil), entry.Media.Genres...)
			}
			if entry.Progress > 0 {
				ep = entry.Progress + 1
				if entry.Media.Episodes > 0 && ep > entry.Media.Episodes {
					ep = entry.Media.Episodes
				}
			}
		}
	}
	if ep <= 1 && !IsPrivateSession() && databaseAnimes != nil && rel.AnilistID > 0 {
		if saved := LocalFindAnime(*databaseAnimes, rel.AnilistID, ""); saved != nil && saved.Ep.Number > 0 {
			ep = saved.Ep.Number
		}
	}

	title := rel.DisplayTitle(lang)
	item := tui.AnimeItem{
		ID:            fmt.Sprintf("al:%d", rel.AnilistID),
		AnilistID:     rel.AnilistID,
		MalID:         rel.MalID,
		Title:         title,
		EnglishTitle:  rel.EnglishTitle,
		RomajiTitle:   rel.RomajiTitle,
		CoverURL:      rel.CoverURL,
		Format:        rel.Format,
		Status:        rel.Status,
		Score:         rel.Score,
		TotalEpisodes: rel.TotalEpisodes,
		Genres:        genres,
		IsAdult:       isAdult,
		IsTracked:     isTracked,
	}

	untracked := IsPrivateSession() || !isTracked || rel.AnilistID <= 0
	return PreparePlaybackFromTUI(config, &tui.PlaybackRequest{
		Anime: item,
		Episode: tui.EpisodeItem{
			Number: ep,
			Label:  strconv.Itoa(ep),
			Mode:   mode,
		},
		Resume:    !IsPrivateSession(),
		Untracked: untracked,
	}, anime, user, databaseAnimes)
}

// ApplyLocalProgressToUserList immediately updates user.AnimeList (and user.ListSync) after an
// episode completes so Library progress and status stay current without waiting for a full remote sync.
func ApplyLocalProgressToUserList(user *User, anilistID, completedEp, totalEps int) {
	if user == nil || anilistID <= 0 || completedEp <= 0 {
		return
	}
	list := user.AnimeList
	if user.ListSync != nil {
		list = user.ListSync.Current()
	}
	existing, err := FindAnimeByAnilistID(list, strconv.Itoa(anilistID))
	if err != nil || existing == nil {
		return
	}
	updated := *existing
	if completedEp > updated.Progress {
		updated.Progress = completedEp
	}
	if totalEps > 0 && updated.Progress >= totalEps && strings.ToUpper(strings.TrimSpace(updated.Status)) != "COMPLETED" {
		updated.Status = "COMPLETED"
	} else if strings.ToUpper(strings.TrimSpace(updated.Status)) == "PLANNING" {
		updated.Status = "CURRENT"
	}
	UpsertEntryInAnimeList(&list, updated)
	user.AnimeList = list
	if user.ListSync != nil {
		user.ListSync.Replace(list, true)
	}
}
