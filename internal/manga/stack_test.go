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

func TestWeebCentralAndComixScrapers(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search/data":
			_, _ = w.Write([]byte(`
				<article>
					<a href="/series/01J7ABC123/chainsaw-man">
						<img src="/covers/csm.jpg" alt="Chainsaw Man cover" />
						<div class="text-ellipsis">Chainsaw Man</div>
					</a>
				</article>
			`))
		case r.URL.Path == "/series/01J7ABC123/full-chapter-list":
			_, _ = w.Write([]byte(`
				<a href="/chapters/WC_CH_2">Chapter 2</a>
				<a href="/chapters/WC_CH_1">Chapter 1</a>
			`))
		case r.URL.Path == "/chapters/WC_CH_1/images":
			_, _ = w.Write([]byte(`
				<img src="/logo.svg" />
				<img src="` + srv.URL + `/cdn/wc_01.png" />
				<img src="` + srv.URL + `/cdn/wc_02.png" />
			`))
		case strings.HasPrefix(r.URL.Path, "/cdn/wc_"):
			if r.Header.Get("Referer") == "" {
				http.Error(w, "missing referer", http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("WCPAGE"))
		case r.URL.Path == "/api/v2/manga":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{
					"items": []map[string]any{
						{
							"hash_id":        "cx99",
							"title":          "Solo Leveling",
							"synopsis":       "Weakest hunter rises.",
							"status":         "finished",
							"latest_chapter": 200,
							"poster":         map[string]string{"large": srv.URL + "/poster.jpg"},
						},
					},
				},
			})
		case r.URL.Path == "/api/v2/manga/cx99/chapters":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{
					"items": []map[string]any{
						{"hash_id": "cx-es-1", "number": 1, "name": "Spanish", "language": "es", "images_count": 20},
						{"hash_id": "cx-en-1", "number": 1, "name": "E-Rank Hunter", "language": "en", "images_count": 25},
					},
				},
			})
		case r.URL.Path == "/api/v2/chapters/cx-en-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{
					"images": []map[string]string{
						{"url": srv.URL + "/cdn/cx_01.png"},
					},
				},
			})
		case r.URL.Path == "/cdn/cx_01.png":
			_, _ = w.Write([]byte("CXPAGE"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevWC := WeebCentralBaseURL
	prevCX := ComixBaseURL
	WeebCentralBaseURL = srv.URL
	ComixBaseURL = srv.URL
	defer func() {
		WeebCentralBaseURL = prevWC
		ComixBaseURL = prevCX
	}()

	wcRes, err := SearchWeebCentral(context.Background(), srv.Client(), "chainsaw man", 10)
	if err != nil || len(wcRes) != 1 || wcRes[0].Provider != "weebcentral" || wcRes[0].Title != "Chainsaw Man" {
		t.Fatalf("unexpected SearchWeebCentral result: %+v err=%v", wcRes, err)
	}
	wcChaps, err := ListWeebCentralChapters(context.Background(), srv.Client(), "01J7ABC123")
	if err != nil || len(wcChaps) != 2 || wcChaps[0].Number != "1" || wcChaps[1].Number != "2" {
		t.Fatalf("unexpected ListWeebCentralChapters result: %+v err=%v", wcChaps, err)
	}

	dir, pages, err := DownloadChapterStack(context.Background(), srv.Client(), "Chainsaw Man", wcChaps[0], t.TempDir())
	if err != nil || len(pages) != 2 {
		t.Fatalf("DownloadChapterStack WeebCentral failed: err=%v pages=%v", err, pages)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "001.png")); statErr != nil {
		t.Fatalf("expected downloaded page 001.png: %v", statErr)
	}

	cxRes, err := SearchComix(context.Background(), srv.Client(), "solo leveling", 10)
	if err != nil || len(cxRes) != 1 || cxRes[0].ProviderID != "cx99" {
		t.Fatalf("unexpected SearchComix result: %+v err=%v", cxRes, err)
	}
	cxChaps, err := ListComixChapters(context.Background(), srv.Client(), "cx99", "en")
	if err != nil || len(cxChaps) != 1 || cxChaps[0].ID != "cx-en-1" {
		t.Fatalf("expected strict English comix.to filter (1 chap), got %+v err=%v", cxChaps, err)
	}
	_, cxPages, err := DownloadChapterStack(context.Background(), srv.Client(), "Solo Leveling", cxChaps[0], t.TempDir())
	if err != nil || len(cxPages) != 1 {
		t.Fatalf("DownloadChapterStack comix.to failed: err=%v pages=%v", err, cxPages)
	}
}

func TestMangaStackFallbackOnDMCAGaps(t *testing.T) {
	// MangaDex has series entry but 0 English chapters (DMCA gap).
	mdSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/manga":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id":         "md-dmca",
						"attributes": map[string]any{"title": map[string]string{"en": "Dandadan"}},
					},
				},
			})
		case "/manga/md-dmca/feed":
			// Only non-English or empty chapters remain on MangaDex.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{
						"id": "md-es",
						"attributes": map[string]any{
							"chapter":            "1",
							"pages":              20,
							"translatedLanguage": "es",
						},
					},
				},
			})
		}
	}))
	defer mdSrv.Close()

	var wcFail bool
	wcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wcFail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		if r.URL.Path == "/search/data" {
			_, _ = w.Write([]byte(`<article><a href="/series/WC_DAN/dandadan"><div class="text-ellipsis">Dandadan</div></a></article>`))
			return
		}
		if r.URL.Path == "/series/WC_DAN/full-chapter-list" {
			_, _ = w.Write([]byte(`<a href="/chapters/WC_D_1">Chapter 1</a>`))
			return
		}
		http.NotFound(w, r)
	}))
	defer wcSrv.Close()

	cxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/manga":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{"items": []map[string]any{{"hash_id": "cx-dan", "title": "Dandadan"}}},
			})
		case "/api/v2/manga/cx-dan/chapters":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": map[string]any{"items": []map[string]any{{"hash_id": "cx-d-1", "number": 1, "language": "en", "images_count": 30}}},
			})
		}
	}))
	defer cxSrv.Close()

	prevMD, prevWC, prevCX := BaseURL, WeebCentralBaseURL, ComixBaseURL
	BaseURL, WeebCentralBaseURL, ComixBaseURL = mdSrv.URL, wcSrv.URL, cxSrv.URL
	defer func() { BaseURL, WeebCentralBaseURL, ComixBaseURL = prevMD, prevWC, prevCX }()

	item := Manga{ID: "al-manga:1", Title: "Dandadan"}

	// Case A: MangaDex has 0 en chapters -> falls back to WeebCentral.
	chaps, prov, _, err := FetchChaptersStack(context.Background(), mdSrv.Client(), item, "stacked", "en")
	if err != nil || prov != "weebcentral" || len(chaps) != 1 {
		t.Fatalf("expected WeebCentral fallback, got prov=%q len=%d err=%v", prov, len(chaps), err)
	}

	// Case B: WeebCentral also fails -> falls back to comix.to.
	wcFail = true
	chaps, prov, _, err = FetchChaptersStack(context.Background(), mdSrv.Client(), item, "stacked", "en")
	if err != nil || prov != "comix" || len(chaps) != 1 {
		t.Fatalf("expected comix.to fallback, got prov=%q len=%d err=%v", prov, len(chaps), err)
	}
}
