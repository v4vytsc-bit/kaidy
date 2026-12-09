package internal

import "testing"

func TestIsMatureContentAndFilter(t *testing.T) {
	if !IsMatureContent(true, "", nil) {
		t.Fatal("isAdult=true should be flagged mature")
	}
	for _, r := range []string{"18+", "Rx", "R+", "Hentai", "erotica", "NSFW"} {
		if !IsMatureContent(false, r, nil) {
			t.Fatalf("rating %q should be flagged mature", r)
		}
	}
	for _, r := range []string{"PG-13", "PG", "All Ages", ""} {
		if IsMatureContent(false, r, []string{"Action", "Fantasy"}) {
			t.Fatalf("safe rating %q should not be flagged mature", r)
		}
	}
	if !IsMatureContent(false, "PG-13", []string{"Romance", "Hentai"}) {
		t.Fatal("Hentai genre should be flagged mature")
	}

	entries := []Entry{
		{Media: Media{ID: 1, Title: AnimeTitle{English: "Safe Show"}}},
		{Media: Media{ID: 2, IsAdult: true, Title: AnimeTitle{English: "Adult Show"}}},
		{Media: Media{ID: 3, Genres: []string{"Action", "Hentai"}, Title: AnimeTitle{English: "Tagged Show"}}},
	}
	filtered := FilterAnimeEntries(entries, true)
	if len(filtered) != 1 || filtered[0].Media.ID != 1 {
		t.Fatalf("expected only safe show when hideMature=true, got %+v", filtered)
	}
	unfiltered := FilterAnimeEntries(entries, false)
	if len(unfiltered) != 3 {
		t.Fatalf("expected all 3 when hideMature=false, got %d", len(unfiltered))
	}
}

func TestParseUserDataCapturesIsAdultAndGenres(t *testing.T) {
	raw := map[string]interface{}{
		"data": map[string]interface{}{
			"MediaListCollection": map[string]interface{}{
				"lists": []interface{}{
					map[string]interface{}{
						"name":         "Watching",
						"isCustomList": false,
						"entries": []interface{}{
							map[string]interface{}{
								"id":       10,
								"status":   "CURRENT",
								"progress": 1,
								"media": map[string]interface{}{
									"id":      500,
									"isAdult": true,
									"genres":  []interface{}{"Drama", "Hentai"},
									"title":   map[string]interface{}{"english": "Hidden Title"},
								},
							},
						},
					},
				},
			},
		},
	}

	list := ParseAnimeList(raw)
	if len(list.Watching) != 1 {
		t.Fatalf("expected 1 watching entry, got %d", len(list.Watching))
	}
	if !list.Watching[0].Media.IsAdult || !IsMatureMedia(list.Watching[0].Media) {
		t.Fatalf("expected Media.IsAdult & Genres parsed, got %+v", list.Watching[0].Media)
	}
}
