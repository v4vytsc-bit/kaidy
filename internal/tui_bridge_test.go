package internal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

func TestEffectiveMetadataSource(t *testing.T) {
	tests := []struct {
		name     string
		cfg      KaidyConfig
		expected string
	}{
		{
			name:     "auto with anilist",
			cfg:      KaidyConfig{MetadataSource: "auto", TrackingRemote: TrackingRemoteAniList},
			expected: "anilist",
		},
		{
			name:     "auto with myanimelist",
			cfg:      KaidyConfig{MetadataSource: "auto", TrackingRemote: TrackingRemoteMyAnimeList},
			expected: "myanimelist",
		},
		{
			name:     "auto with dual defaults to anilist",
			cfg:      KaidyConfig{MetadataSource: "auto", TrackingRemote: TrackingRemoteBoth},
			expected: "anilist",
		},
		{
			name:     "explicit anilist overrides mal login",
			cfg:      KaidyConfig{MetadataSource: "anilist", TrackingRemote: TrackingRemoteMyAnimeList},
			expected: "anilist",
		},
		{
			name:     "explicit mal overrides anilist login",
			cfg:      KaidyConfig{MetadataSource: "myanimelist", TrackingRemote: TrackingRemoteAniList},
			expected: "myanimelist",
		},
		{
			name:     "mal shorthand alias",
			cfg:      KaidyConfig{MetadataSource: "mal", TrackingRemote: TrackingRemoteAniList},
			expected: "myanimelist",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectiveMetadataSource(&tc.cfg); got != tc.expected {
				t.Fatalf("EffectiveMetadataSource(%+v) = %q, want %q", tc.cfg, got, tc.expected)
			}
		})
	}
}

func TestFetchDetailsMALAndCache(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if r.URL.Path != "/anime/30831/full" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"mal_id":   30831,
				"score":    8.11,
				"rank":     512,
				"season":   "winter",
				"year":     2016,
				"episodes": 10,
				"type":     "TV",
				"status":   "Finished Airing",
				"rating":   "PG-13 - Teens 13 or older",
				"synopsis": "Kazuma Satou is transported to a fantasy world. [Written by MAL Rewrite]",
				"genres": []map[string]string{
					{"name": "Adventure"},
					{"name": "Comedy"},
				},
				"studios": []map[string]string{
					{"name": "Studio Deen"},
				},
				"relations": []map[string]any{
					{
						"relation": "Adaptation",
						"entry": []map[string]any{
							{"mal_id": 60553, "type": "novel", "name": "KonoSuba Light Novel"},
						},
					},
					{
						"relation": "Sequel",
						"entry": []map[string]any{
							{"mal_id": 32937, "type": "anime", "name": "KonoSuba Season 2"},
						},
					},
					{
						"relation": "Prequel",
						"entry": []map[string]any{
							{"mal_id": 30000, "type": "anime", "name": "KonoSuba Prologue OVA"},
						},
					},
				},
				"images": map[string]any{
					"jpg": map[string]string{
						"large_image_url": "https://cdn.example.com/konosuba.jpg",
					},
				},
			},
		})
	}))
	defer srv.Close()

	prevJikan := jikanBaseURL
	jikanBaseURL = srv.URL
	defer func() { jikanBaseURL = prevJikan }()

	cfg := KaidyConfig{
		TrackingRemote: TrackingRemoteMyAnimeList,
		MetadataSource: "auto",
		StreamQuality:  "best",
	}

	bridge := NewTUIBridge(&cfg, "", nil, nil, "1.0.1-test")
	defer bridge.Close()

	in := tui.AnimeItem{
		ID:        "mal:30831",
		AnilistID: 21202,
		MalID:     30831,
		Title:     "KonoSuba",
		Score:     9.0, // Personal user score must be preserved.
		Progress:  4,
	}

	got, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("FetchDetails MAL failed: %v", err)
	}
	if got.MetaSource != "MAL" {
		t.Fatalf("MetaSource = %q, want MAL", got.MetaSource)
	}
	if got.Rating != "PG-13" {
		t.Fatalf("Rating = %q, want PG-13", got.Rating)
	}
	if got.CommunityScore != 8.11 || got.Rank != 512 {
		t.Fatalf("unexpected score/rank: %v / #%d", got.CommunityScore, got.Rank)
	}
	if got.Score != 9.0 {
		t.Fatalf("personal score overwritten: got %v, want 9.0", got.Score)
	}
	if len(got.Studios) != 1 || got.Studios[0] != "Studio Deen" {
		t.Fatalf("Studios = %v, want [Studio Deen]", got.Studios)
	}
	if !strings.Contains(got.Description, "Kazuma Satou") {
		t.Fatalf("Description missing expected text: %q", got.Description)
	}
	if !got.DetailsLoaded {
		t.Fatalf("expected DetailsLoaded=true")
	}
	if len(got.Related) != 2 || got.Related[0].RelationType != "PREQUEL" || got.Related[1].RelationType != "SEQUEL" || got.Related[1].MalID != 32937 {
		t.Fatalf("expected sorted anime-only relations (PREQUEL before SEQUEL), got %+v", got.Related)
	}

	// Second call must hit cache without calling Jikan again.
	got2, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("cached FetchDetails failed: %v", err)
	}
	if got2.CommunityScore != 8.11 || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("expected cache hit (hits=%d)", atomic.LoadInt32(&hits))
	}
}

func TestFetchDetailsAniListAndFallbackToMAL(t *testing.T) {
	alSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"Media": map[string]any{
					"id":           154587,
					"idMal":        52991,
					"episodes":     28,
					"format":       "TV",
					"status":       "FINISHED",
					"averageScore": 91,
					"season":       "FALL",
					"seasonYear":   2023,
					"genres":       []string{"Adventure", "Drama", "Fantasy"},
					"description":  "An elf mage journeys after the Hero party disbands.",
					"studios": map[string]any{
						"nodes": []map[string]string{{"name": "Madhouse"}},
					},
					"relations": map[string]any{
						"edges": []map[string]any{
							{
								"relationType": "ADAPTATION",
								"node": map[string]any{
									"id":   118586,
									"type": "NOVEL",
									"title": map[string]string{"english": "Frieren Light Novel"},
								},
							},
							{
								"relationType": "SEQUEL",
								"node": map[string]any{
									"id":           182255,
									"idMal":        59978,
									"type":         "ANIME",
									"format":       "TV",
									"status":       "NOT_YET_RELEASED",
									"episodes":     24,
									"averageScore": 88,
									"seasonYear":   2026,
									"title":        map[string]string{"english": "Frieren Season 2", "romaji": "Sousou no Frieren 2"},
									"coverImage":   map[string]string{"large": "https://cdn.example.com/frieren2.jpg"},
								},
							},
						},
					},
					"title": map[string]string{
						"romaji":  "Sousou no Frieren",
						"english": "Frieren: Beyond Journey's End",
					},
					"coverImage": map[string]string{
						"extraLarge": "https://cdn.example.com/frieren-xl.jpg",
					},
				},
			},
		})
	}))
	defer alSrv.Close()

	jikanFailSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream error", http.StatusInternalServerError)
	}))
	defer jikanFailSrv.Close()

	prevAL := aniListGraphQLURL
	prevJikan := jikanBaseURL
	aniListGraphQLURL = alSrv.URL
	jikanBaseURL = jikanFailSrv.URL
	defer func() {
		aniListGraphQLURL = prevAL
		jikanBaseURL = prevJikan
	}()

	cfg := KaidyConfig{
		MetadataSource:    "anilist",
		StreamQuality:     "best",
		AnimeNameLanguage: "english",
	}
	bridge := NewTUIBridge(&cfg, "", nil, nil, "1.0.1-test")
	defer bridge.Close()

	in := tui.AnimeItem{
		ID:        "al:154587",
		AnilistID: 154587,
		Title:     "Frieren",
		Score:     10.0,
	}
	got, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("FetchDetails AniList failed: %v", err)
	}
	if got.MetaSource != "AniList" || got.CommunityScore != 9.1 || got.Season != "FALL" {
		t.Fatalf("unexpected AniList metadata: %+v", got)
	}
	if len(got.Studios) != 1 || got.Studios[0] != "Madhouse" {
		t.Fatalf("Studios = %v, want [Madhouse]", got.Studios)
	}
	if got.Score != 10.0 {
		t.Fatalf("personal score overwritten: %v", got.Score)
	}
	if len(got.Related) != 1 || got.Related[0].AnilistID != 182255 || got.Related[0].MalID != 59978 || got.Related[0].Title != "Frieren Season 2" || got.Related[0].Year != 2026 || got.Related[0].Score != 8.8 {
		t.Fatalf("unexpected AniList relations: %+v", got.Related)
	}

	// Switch to MAL where Jikan fails -> should cleanly fall back to AniList.
	if err := bridge.SaveSettings(tui.SettingsState{
		MetadataSource: "myanimelist",
		StreamQuality:  "best",
		ImageProtocol:  "ascii",
		Theme:          "kaizen",
		SubOrDub:       "sub",
		SubStyle:       "ask",
	}); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	fb, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("expected AniList fallback when Jikan returns 500, got error: %v", err)
	}
	if fb.Description == "" || fb.CommunityScore != 9.1 {
		t.Fatalf("unexpected fallback details: %+v", fb)
	}
}

func TestRelatedAnimeLanguageAndSynonymEnrichment(t *testing.T) {
	alSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(body.Query, "idMal_in") {
			_, _ = w.Write([]byte(`{
				"data": {
					"Page": {
						"media": [
							{
								"id": 9001,
								"idMal": 33333,
								"format": "OVA",
								"status": "FINISHED",
								"episodes": 1,
								"averageScore": 59,
								"seasonYear": 2016,
								"isAdult": false,
								"synonyms": ["Girls Beyond the Wasteland OVA"],
								"title": {
									"romaji": "Shoujo-tachi wa Kouya wo Mezasu: Iubeki Monokashira",
									"english": "",
									"native": "少女たちは荒野を目指す OVA"
								},
								"coverImage": {"extraLarge": "https://img/ova.jpg"}
							}
						]
					}
				}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"data": {
				"Media": {
					"id": 1001,
					"idMal": 31914,
					"episodes": 12,
					"format": "TV",
					"status": "FINISHED",
					"averageScore": 60,
					"season": "WINTER",
					"seasonYear": 2016,
					"title": {
						"romaji": "Shoujo-tachi wa Kouya wo Mezasu",
						"english": "Girls Beyond the Wasteland",
						"native": "少女たちは荒野を目指す"
					},
					"relations": {
						"edges": [
							{
								"relationType": "SEQUEL",
								"node": {
									"id": 182255,
									"idMal": 59978,
									"type": "ANIME",
									"format": "TV",
									"status": "FINISHED",
									"episodes": 24,
									"averageScore": 88,
									"seasonYear": 2026,
									"isAdult": false,
									"synonyms": [],
									"title": {
										"romaji": "Sousou no Frieren 2",
										"english": "Frieren Season 2",
										"native": "葬送のフリーレン 2"
									}
								}
							},
							{
								"relationType": "OTHER",
								"node": {
									"id": 9001,
									"idMal": 33333,
									"type": "ANIME",
									"format": "OVA",
									"status": "FINISHED",
									"episodes": 1,
									"averageScore": 59,
									"seasonYear": 2016,
									"isAdult": false,
									"synonyms": ["少女たちは荒野を目指す OVA", "Girls Beyond the Wasteland OVA"],
									"title": {
										"romaji": "Shoujo-tachi wa Kouya wo Mezasu: Iubeki Monokashira",
										"english": "",
										"native": "少女たちは荒野を目指す OVA"
									}
								}
							}
						]
					}
				}
			}
		}`))
	}))
	defer alSrv.Close()

	jikanSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"mal_id": 31914,
				"title_english": "Girls Beyond the Wasteland",
				"score": 5.9,
				"synopsis": "MAL synopsis.",
				"relations": [
					{
						"relation": "Other",
						"entry": [
							{"mal_id": 33333, "type": "anime", "name": "Shoujo-tachi wa Kouya wo Mezasu: Iubeki Monokashira"}
						]
					}
				]
			}
		}`))
	}))
	defer jikanSrv.Close()

	prevAL := aniListGraphQLURL
	prevJikan := jikanBaseURL
	aniListGraphQLURL = alSrv.URL
	jikanBaseURL = jikanSrv.URL
	defer func() {
		aniListGraphQLURL = prevAL
		jikanBaseURL = prevJikan
	}()

	cfg := KaidyConfig{
		MetadataSource:    "anilist",
		StreamQuality:     "best",
		AnimeNameLanguage: "english",
		HideMatureContent: true,
	}
	bridge := NewTUIBridge(&cfg, "", nil, nil, "1.1.7-test")
	defer bridge.Close()

	in := tui.AnimeItem{ID: "al:1001", AnilistID: 1001, MalID: 31914, Title: "Girls Beyond the Wasteland"}
	gotEN, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("FetchDetails AniList EN failed: %v", err)
	}
	if len(gotEN.Related) != 2 {
		t.Fatalf("expected 2 related entries, got %+v", gotEN.Related)
	}
	if gotEN.Related[0].Title != "Frieren Season 2" || gotEN.Related[0].RomajiTitle != "Sousou no Frieren 2" {
		t.Fatalf("unexpected sequel titles in EN mode: %+v", gotEN.Related[0])
	}
	if gotEN.Related[1].Title != "Girls Beyond the Wasteland OVA" || gotEN.Related[1].EnglishTitle != "Girls Beyond the Wasteland OVA" {
		t.Fatalf("expected parent-English synonym fallback for OVA, got %+v", gotEN.Related[1])
	}

	// Switching AnimeNameLanguage to romaji clears cache and returns Romaji titles.
	if err := bridge.SaveSettings(tui.SettingsState{
		MetadataSource:    "anilist",
		AnimeNameLanguage: "romaji",
		StreamQuality:     "best",
		ImageProtocol:     "ascii",
		Theme:             "kaizen",
		SubOrDub:          "sub",
		SubStyle:          "ask",
	}); err != nil {
		t.Fatalf("SaveSettings romaji failed: %v", err)
	}
	gotRO, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("FetchDetails AniList RO failed: %v", err)
	}
	if gotRO.Related[0].Title != "Sousou no Frieren 2" || gotRO.Related[1].Title != "Shoujo-tachi wa Kouya wo Mezasu: Iubeki Monokashira" {
		t.Fatalf("expected Romaji related titles, got %+v", gotRO.Related)
	}

	// Switching to MAL in English mode enriches Jikan relation titles via AniList batch query.
	if err := bridge.SaveSettings(tui.SettingsState{
		MetadataSource:    "myanimelist",
		AnimeNameLanguage: "english",
		StreamQuality:     "best",
		ImageProtocol:     "ascii",
		Theme:             "kaizen",
		SubOrDub:          "sub",
		SubStyle:          "ask",
	}); err != nil {
		t.Fatalf("SaveSettings MAL failed: %v", err)
	}
	gotMAL, err := bridge.FetchDetails(context.Background(), in)
	if err != nil {
		t.Fatalf("FetchDetails MAL failed: %v", err)
	}
	if len(gotMAL.Related) != 1 || gotMAL.Related[0].Title != "Girls Beyond the Wasteland OVA" {
		t.Fatalf("expected MAL related entry enriched with English title, got %+v", gotMAL.Related)
	}
}

func TestSearchTrackedHidesUnreleasedWhileRelatedKeepsThem(t *testing.T) {
	var seenSearchQuery string
	alSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(body.Query, "search:") {
			seenSearchQuery = body.Query
			_, _ = w.Write([]byte(`{
				"data": {
					"Page": {
						"media": [
							{
								"id": 154587,
								"idMal": 52991,
								"format": "TV",
								"status": "FINISHED",
								"episodes": 28,
								"averageScore": 90,
								"title": {"english": "Frieren: Beyond Journey's End", "romaji": "Sousou no Frieren"}
							},
							{
								"id": 990001,
								"idMal": 990001,
								"format": "TV",
								"status": "NOT_YET_RELEASED",
								"episodes": 0,
								"title": {"english": "Unreleased Sequel", "romaji": "Mada Desu"}
							},
							{
								"id": 990002,
								"idMal": 990002,
								"format": "ONA",
								"status": "CANCELLED",
								"episodes": 0,
								"title": {"english": "Cancelled Special", "romaji": "Cancelled"}
							}
						]
					}
				}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"data": {
				"Media": {
					"id": 154587,
					"idMal": 52991,
					"format": "TV",
					"status": "FINISHED",
					"episodes": 28,
					"averageScore": 90,
					"title": {"english": "Frieren: Beyond Journey's End", "romaji": "Sousou no Frieren"},
					"relations": {
						"edges": [
							{
								"relationType": "SEQUEL",
								"node": {
									"id": 990001,
									"idMal": 990001,
									"type": "ANIME",
									"format": "TV",
									"status": "NOT_YET_RELEASED",
									"seasonYear": 2028,
									"title": {"english": "Unreleased Sequel", "romaji": "Mada Desu"}
								}
							}
						]
					}
				}
			}
		}`))
	}))
	defer alSrv.Close()

	prevAL := aniListGraphQLURL
	aniListGraphQLURL = alSrv.URL
	defer func() { aniListGraphQLURL = prevAL }()

	cfg := KaidyConfig{
		MetadataSource:    "anilist",
		AnimeNameLanguage: "english",
		HideMatureContent: true,
	}
	bridge := NewTUIBridge(&cfg, "", nil, nil, "1.1.9-test")
	defer bridge.Close()

	results, err := bridge.SearchTracked(context.Background(), "frieren")
	if err != nil {
		t.Fatalf("SearchTracked failed: %v", err)
	}
	if !strings.Contains(seenSearchQuery, "status_not_in: [NOT_YET_RELEASED, CANCELLED]") {
		t.Fatalf("expected GraphQL search filter status_not_in, got:\n%s", seenSearchQuery)
	}
	if len(results) != 1 || results[0].AnilistID != 154587 {
		t.Fatalf("expected only released anime in SearchTracked results, got %+v", results)
	}

	det, err := bridge.FetchDetails(context.Background(), results[0])
	if err != nil {
		t.Fatalf("FetchDetails failed: %v", err)
	}
	if len(det.Related) != 1 || det.Related[0].AnilistID != 990001 || det.Related[0].Status != "NOT_YET_RELEASED" {
		t.Fatalf("expected NOT_YET_RELEASED sequel preserved in Related Anime, got %+v", det.Related)
	}
}

func TestPreparePlaybackFromTUIWritesCorrectHistoryColumns(t *testing.T) {
	storageDir := t.TempDir()
	cfg := KaidyConfig{
		StoragePath:       storageDir,
		AnimeNameLanguage: "english",
		SubOrDub:          "sub",
	}
	var db []Anime
	var out Anime

	err := PreparePlaybackFromTUI(&cfg, &tui.PlaybackRequest{
		Anime: tui.AnimeItem{
			AnilistID:     154587,
			Title:         "Frieren",
			EnglishTitle:  "Frieren",
			TotalEpisodes: 28,
			ProviderID:    "frieren-123",
			ProviderName:  "anipm",
		},
		Episode: tui.EpisodeItem{Number: 4, Mode: "sub"},
	}, &out, nil, &db)
	if err != nil {
		t.Fatalf("PreparePlaybackFromTUI failed: %v", err)
	}

	historyPath := filepath.Join(storageDir, "kaidy_history.txt")
	entries := LocalGetAllAnime(historyPath)
	if len(entries) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(entries))
	}
	if entries[0].ProviderName != "anipm" {
		t.Fatalf("expected ProviderName 'anipm' (not anime title), got %q", entries[0].ProviderName)
	}
	if entries[0].Title.English != "Frieren" {
		t.Fatalf("expected anime title 'Frieren' (not provider name), got %q", entries[0].Title.English)
	}
}

func TestUpdateProgressSyncsListSyncAndStatus(t *testing.T) {
	oldUpdater := progressUpdater
	progressUpdater = func(string, int, int) error { return nil }
	defer func() { progressUpdater = oldUpdater }()

	initial := AnimeList{
		Planning: []Entry{
			{
				Status:   "PLANNING",
				Progress: 0,
				Media: Media{
					ID:       77,
					Episodes: 12,
					Title:    AnimeTitle{English: "Test Show", Romaji: "Test Show"},
				},
			},
		},
	}
	user := User{
		Token:     "tok",
		AnimeList: initial,
		ListSync:  NewAnimeListSync(initial),
	}
	cfg := KaidyConfig{TrackingRemote: TrackingRemoteNone}
	bridge := NewTUIBridge(&cfg, "", &user, nil, "1.1.13")
	defer bridge.Close()

	item := tui.AnimeItem{AnilistID: 77, TotalEpisodes: 12, IsTracked: true}
	if err := bridge.UpdateProgress(context.Background(), item, 1); err != nil {
		t.Fatalf("UpdateProgress ep 1 failed: %v", err)
	}
	FlushProgressQueue(2 * time.Second)

	cur := user.ListSync.Current()
	if len(cur.Watching) != 1 || cur.Watching[0].Progress != 1 || cur.Watching[0].Status != "CURRENT" {
		t.Fatalf("expected entry moved from PLANNING to Watching ep 1, got %+v", cur)
	}

	if err := bridge.UpdateProgress(context.Background(), item, 12); err != nil {
		t.Fatalf("UpdateProgress ep 12 failed: %v", err)
	}
	FlushProgressQueue(2 * time.Second)

	cur = user.ListSync.Current()
	if len(cur.Completed) != 1 || cur.Completed[0].Progress != 12 || cur.Completed[0].Status != "COMPLETED" {
		t.Fatalf("expected entry moved to Completed at 12/12, got %+v", cur)
	}
}

func TestContinueLastEnrichesFromUserList(t *testing.T) {
	storageDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(storageDir, "kaidy_id"), []byte("154587\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	list := AnimeList{
		Watching: []Entry{
			{
				Progress:   3,
				CoverImage: "https://img.example/frieren.jpg",
				Media: Media{
					ID:       154587,
					MalID:    52991,
					Episodes: 28,
					Title:    AnimeTitle{English: "Frieren: Beyond Journey's End", Romaji: "Sousou no Frieren"},
					Genres:   []string{"Adventure", "Fantasy"},
				},
			},
		},
	}
	user := User{AnimeList: list, ListSync: NewAnimeListSync(list)}
	db := []Anime{
		{
			AnilistId:    154587,
			ProviderId:   "frieren-123",
			ProviderName: "anipm",
			Title:        AnimeTitle{English: "anipm"}, // simulate previously swapped column
			Ep:           Episode{Number: 4, Player: playingVideo{PlaybackTime: 185}},
		},
	}
	cfg := KaidyConfig{StoragePath: storageDir, AnimeNameLanguage: "english"}
	bridge := NewTUIBridge(&cfg, "", &user, &db, "1.1.13")
	defer bridge.Close()

	item, ep, ok := bridge.ContinueLast()
	if !ok || item == nil || ep != 4 {
		t.Fatalf("expected ContinueLast ep 4, got ok=%v ep=%d item=%+v", ok, ep, item)
	}
	if item.Title != "Frieren: Beyond Journey's End" || item.TotalEpisodes != 28 || item.ResumeSeconds != 185 || item.MalID != 52991 {
		t.Fatalf("expected enriched metadata from AnimeList, got %+v", item)
	}
}

func TestSaveSettingsUpdatesDownloadManagerTarget(t *testing.T) {
	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "kaidy.conf")
	cfg := PopulateConfig(map[string]string{
		"DownloadDir": "/tmp/kaidy-dl-1",
	})
	bridge := NewTUIBridge(&cfg, cfgPath, nil, nil, "1.1.13")
	defer bridge.Close()

	s := bridge.LoadSettings()
	s.DownloadDir = "/tmp/kaidy-dl-2"
	s.DownloadToWorkingDirectory = true
	if err := bridge.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	gotDir, gotCWD := bridge.DownloadManager().OutputConfig()
	if gotDir != "/tmp/kaidy-dl-2" || !gotCWD {
		t.Fatalf("expected DownloadManager updated live to (/tmp/kaidy-dl-2, true), got (%q, %v)", gotDir, gotCWD)
	}
}

func TestSaveSourcesPrivateModeSessionOnlyAndOptIn(t *testing.T) {
	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "kaidy.conf")
	cfg := PopulateConfig(map[string]string{})
	if err := SaveConfigToFile(cfgPath, map[string]string{
		"NoSaveCustomSourcesInPrivate": "true",
	}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		SetPrivateSession(false)
		CleanupPrivateSession()
		RegisterCustomSources(nil)
	})
	SetPrivateSession(true)

	bridge := NewTUIBridge(&cfg, cfgPath, nil, nil, "1.1.14")
	defer bridge.Close()

	st := bridge.LoadSources()
	if !st.PrivateMode || !st.NoSaveCustomSourcesInPrivate {
		t.Fatalf("expected PrivateMode=true and NoSaveCustomSourcesInPrivate=true by default, got %+v", st)
	}

	// Add a session-only custom source while NoSaveCustomSourcesInPrivate is ON.
	st.Sources = append([]tui.SourceEntry{{
		Name:    "nhsessionweb",
		Enabled: true,
		Custom:  true,
		Type:    "web",
		BaseURL: "https://private-session.example",
		Healthy: true,
	}}, st.Sources...)
	if err := bridge.SaveSources(st); err != nil {
		t.Fatalf("SaveSources in -nh session-only mode failed: %v", err)
	}

	// custom_sources.json must NOT be created on disk, and kaidy.conf must be untouched.
	customFile := CustomSourcesFilePath(cfgDir)
	if _, err := os.Stat(customFile); !os.IsNotExist(err) {
		t.Fatalf("expected custom_sources.json NOT written in -nh mode when NoSaveCustomSourcesInPrivate=true, stat err=%v", err)
	}

	// Still registered in memory and returned by LoadSources during this session!
	reloaded := bridge.LoadSources()
	found := false
	for _, src := range reloaded.Sources {
		if src.Name == "nhsessionweb" && src.Custom {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected session-only custom source 'nhsessionweb' visible in memory during -nh session")
	}

	// Opt-in: toggle NoSaveCustomSourcesInPrivate=false -> custom_sources.json IS persisted.
	reloaded.NoSaveCustomSourcesInPrivate = false
	if err := bridge.SaveSources(reloaded); err != nil {
		t.Fatalf("SaveSources opt-in disk save failed: %v", err)
	}
	onDisk, err := LoadCustomSources(cfgDir)
	if err != nil || len(onDisk) != 1 || onDisk[0].Name != "nhsessionweb" {
		t.Fatalf("expected custom_sources.json persisted when NoSaveCustomSourcesInPrivate=false, got err=%v data=%+v", err, onDisk)
	}
}
