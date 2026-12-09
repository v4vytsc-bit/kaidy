package internal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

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
							{"mal_id": 60553, "type": "manga", "name": "KonoSuba LN"},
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
									"type": "MANGA",
									"title": map[string]string{"english": "Frieren Manga"},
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
