package manga

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMangaDexSearchChaptersDownload(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manga":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id": "md-uuid-1",
						"attributes": map[string]any{
							"title":         map[string]string{"en": "Frieren at the Funeral"},
							"altTitles":     []map[string]string{{"ja-ro": "Sousou no Frieren"}},
							"description":   map[string]string{"en": "An elf journeys north."},
							"status":        "ongoing",
							"year":          2020,
							"contentRating": "safe",
							"lastChapter":   "130",
							"tags": []map[string]any{
								{"attributes": map[string]any{"name": map[string]string{"en": "Fantasy"}}},
							},
						},
						"relationships": []map[string]any{
							{
								"type":       "cover_art",
								"attributes": map[string]string{"fileName": "cover.jpg"},
							},
						},
					},
				},
			})
		case "/manga/md-uuid-1/feed":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id": "ch-2",
						"attributes": map[string]any{
							"chapter":            "2",
							"title":              "Second",
							"pages":              18,
							"translatedLanguage": "en",
						},
					},
					{
						"id": "ch-1-low",
						"attributes": map[string]any{
							"chapter":            "1",
							"title":              "The Journey's End",
							"pages":              12,
							"translatedLanguage": "en",
						},
					},
					{
						"id": "ch-1-high",
						"attributes": map[string]any{
							"chapter":            "1",
							"title":              "The Journey's End (HQ)",
							"pages":              24,
							"translatedLanguage": "en",
						},
					},
					{
						"id": "ch-ext",
						"attributes": map[string]any{
							"chapter":     "3",
							"pages":       10,
							"externalUrl": "https://mangaplus.example/3",
						},
					},
				},
			})
		case "/at-home/server/ch-1-high":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"baseUrl": srv.URL,
				"chapter": map[string]any{
					"hash": "abc123",
					"data": []string{"page1.png", "page2.png"},
				},
			})
		case "/data/abc123/page1.png", "/data/abc123/page2.png":
			_, _ = w.Write([]byte("FAKEPNGDATA"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevBase := BaseURL
	prevUp := UploadsURL
	BaseURL = srv.URL
	UploadsURL = srv.URL
	defer func() {
		BaseURL = prevBase
		UploadsURL = prevUp
	}()

	results, err := Search(context.Background(), srv.Client(), "frieren", 10)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(results) != 1 || results[0].MangaDexID != "md-uuid-1" || results[0].TotalChapters != 130 {
		t.Fatalf("unexpected MangaDex search result: %+v", results)
	}
	if !strings.Contains(results[0].CoverURL, "cover.jpg.256.jpg") {
		t.Fatalf("unexpected CoverURL: %q", results[0].CoverURL)
	}

	chapters, err := ListChapters(context.Background(), srv.Client(), "md-uuid-1", "en")
	if err != nil {
		t.Fatalf("ListChapters failed: %v", err)
	}
	if len(chapters) != 2 {
		t.Fatalf("expected 2 chapters (deduped + skipped external), got %d: %+v", len(chapters), chapters)
	}
	if chapters[0].ID != "ch-1-high" || chapters[1].Number != "2" {
		t.Fatalf("unexpected chapter sort/dedup: %+v", chapters)
	}

	outDir := t.TempDir()
	dir, pages, err := DownloadChapter(context.Background(), srv.Client(), "Frieren: Test", chapters[0], outDir)
	if err != nil {
		t.Fatalf("DownloadChapter failed: %v", err)
	}
	if len(pages) != 2 || !strings.HasSuffix(pages[0], "001.png") {
		t.Fatalf("unexpected downloaded pages: %v", pages)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "002.png")); statErr != nil {
		t.Fatalf("expected 002.png on disk: %v", statErr)
	}
}

func TestAniListMangaListAndUpdate(t *testing.T) {
	var updatedProg int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.Contains(body.Query, "SaveMediaListEntry") {
			if p, ok := body.Variables["progress"].(float64); ok {
				updatedProg = int(p)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"SaveMediaListEntry": map[string]any{"id": 1}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"MediaListCollection": map[string]any{
					"lists": []map[string]any{
						{
							"status": "CURRENT",
							"entries": []map[string]any{
								{
									"status":   "CURRENT",
									"progress": 42,
									"score":    9.0,
									"media": map[string]any{
										"id":       118586,
										"chapters": 135,
										"status":   "RELEASING",
										"genres":   []string{"Fantasy"},
										"title":    map[string]string{"english": "Frieren Manga"},
									},
								},
							},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	prev := AniListURL
	AniListURL = srv.URL
	defer func() { AniListURL = prev }()

	list, err := FetchAniListMangaList(context.Background(), srv.Client(), "tok", 77)
	if err != nil {
		t.Fatalf("FetchAniListMangaList failed: %v", err)
	}
	if len(list) != 1 || list[0].AnilistID != 118586 || list[0].Progress != 42 {
		t.Fatalf("unexpected AniList manga list: %+v", list)
	}

	if err := UpdateAniListMangaProgress(context.Background(), srv.Client(), "tok", 118586, 43); err != nil {
		t.Fatalf("UpdateAniListMangaProgress failed: %v", err)
	}
	if updatedProg != 43 {
		t.Fatalf("expected updatedProg=43, got %d", updatedProg)
	}
}
