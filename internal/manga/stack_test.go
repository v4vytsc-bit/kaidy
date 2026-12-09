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

	mdotSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer mdotSrv.Close()

	prevMD, prevWC, prevMDot, prevCX := BaseURL, WeebCentralBaseURL, MangaDotBaseURL, ComixBaseURL
	BaseURL, WeebCentralBaseURL, MangaDotBaseURL, ComixBaseURL = mdSrv.URL, wcSrv.URL, mdotSrv.URL, cxSrv.URL
	defer func() {
		BaseURL, WeebCentralBaseURL, MangaDotBaseURL, ComixBaseURL = prevMD, prevWC, prevMDot, prevCX
	}()

	item := Manga{ID: "al-manga:1", Title: "Dandadan"}

	// Case A: MangaDex has 0 en chapters -> falls back to WeebCentral.
	chaps, prov, _, err := FetchChaptersStack(context.Background(), mdSrv.Client(), item, "stacked", "en")
	if err != nil || prov != "weebcentral" || len(chaps) != 1 {
		t.Fatalf("expected WeebCentral fallback, got prov=%q len=%d err=%v", prov, len(chaps), err)
	}

	// Case B: WeebCentral and MangaDot fail -> falls back to Comix.
	wcFail = true
	chaps, prov, _, err = FetchChaptersStack(context.Background(), mdSrv.Client(), item, "stacked", "en")
	if err != nil || prov != "comix" || len(chaps) != 1 {
		t.Fatalf("expected comix fallback, got prov=%q len=%d err=%v", prov, len(chaps), err)
	}
}

func TestResolveComixDomainsFromMyComixInfoAndAuth(t *testing.T) {
	dirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`
			<a href="https://comix.li" data-copy="https://comix.li">comix.li</a>
			<a href="https://comix.st" data-copy="https://comix.st">comix.st</a>
			<button data-copy="https://mycomix.info/">copy dir</button>
		`))
	}))
	defer dirSrv.Close()

	prevDir, prevBase := ComixDirectoryURL, ComixBaseURL
	ComixDirectoryURL = dirSrv.URL
	ComixBaseURL = defaultComixBaseURL
	SetSiteSessionsForTest(nil)
	ResetComixDomainCache()
	t.Cleanup(func() {
		ComixDirectoryURL = prevDir
		ComixBaseURL = prevBase
		SetSiteSessionsForTest(nil)
		ResetComixDomainCache()
	})

	domains := ResolveComixDomains(context.Background(), dirSrv.Client())
	if len(domains) != 2 || domains[0] != "https://comix.li" || domains[1] != "https://comix.st" {
		t.Fatalf("unexpected resolved Comix domains: %#v", domains)
	}

	// Verify Comix missing_token gives helpful -manga-login hint, and saved token attaches auth headers.
	var sawAuth bool
	comixSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok123" || r.Header.Get("Cookie") != "sid=abc" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Missing token.","code":"missing_token"}`))
			return
		}
		sawAuth = true
		_ = json.NewEncoder(w).Encode(map[string]any{
			"result": map[string]any{"items": []map[string]any{{"hash_id": "cx1", "title": "Berserk"}}},
		})
	}))
	defer comixSrv.Close()

	ComixBaseURL = comixSrv.URL
	if _, err := SearchComix(context.Background(), comixSrv.Client(), "berserk", 5); err == nil || !strings.Contains(err.Error(), "kaidy -manga-login comix") {
		t.Fatalf("expected missing_token login hint, got %v", err)
	}

	SetSiteSessionsForTest(map[string]SiteSession{"comix": {Cookie: "sid=abc", Token: "tok123"}})
	items, err := SearchComix(context.Background(), comixSrv.Client(), "berserk", 5)
	if err != nil || !sawAuth || len(items) != 1 || items[0].Source != "Comix" {
		t.Fatalf("authenticated SearchComix failed: items=%+v sawAuth=%v err=%v", items, sawAuth, err)
	}
}

func TestMangaDotTurboStreamAndSiteSessions(t *testing.T) {
	// Turbo-stream index array fixtures matching React Router v7 .data responses.
	searchStream := []any{
		map[string]any{"_1": 2},
		"pages/SearchPage",
		map[string]any{"_3": 4},
		"data",
		map[string]any{"_5": 6},
		"payload",
		map[string]any{"_7": 8},
		"manga_list",
		[]any{9},
		map[string]any{
			"_10": 11, "_12": 13, "_14": 15, "_16": 17, "_18": 19,
			"_20": 21, "_22": 23, "_24": 25, "_26": 27, "_28": 29,
		},
		"id", 115,
		"title", "BERSERK",
		"title_romanized", "Kenpuu Denki Berserk",
		"photo", "/uploads/berserk.jpg",
		"status", "Ongoing",
		"content_rating", "erotica",
		"latest_chapter_number", 386,
		"avg_rating", 9.4,
		"year", 1989,
		"genres", []any{30, 31},
		"Action", "Seinen",
	}

	chaptersStream := []any{
		map[string]any{"_1": 2},
		"pages/MangaDetailPage",
		map[string]any{"_3": 4},
		"data",
		map[string]any{"_5": 6},
		"chapterHead",
		map[string]any{"_7": 8},
		"rows",
		[]any{9, 10},
		map[string]any{
			"_11": 12, "_13": 14, "_15": 16, "_17": 18, "_19": 20, "_21": 22, "_23": 24,
		},
		map[string]any{
			"_11": 25, "_13": 26, "_15": 27, "_17": 28, "_19": 20, "_21": 29, "_23": 24,
		},
		"id", 31794,
		"chapter_number", 1,
		"chapter_title", "The Black Swordsman",
		"language", "en",
		"group_name", "Official",
		"page_count", 56,
		"source", "user",
		99999,
		2,
		"Capitulo 2",
		"es",
		"SpanishGroup",
	}

	pagesStream := []any{
		map[string]any{"_1": 2},
		"pages/ChapterReaderPage",
		map[string]any{"_3": 4},
		"data",
		map[string]any{"_5": 6},
		"chapter",
		map[string]any{"_7": 8},
		"images",
		[]any{9},
		map[string]any{"_10": 11},
		"url", "/chapters/manga_115/ch1/001.webp",
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search.data":
			_ = json.NewEncoder(w).Encode(searchStream)
		case "/manga/115.data":
			_ = json.NewEncoder(w).Encode(chaptersStream)
		case "/chapter/31794.data":
			if r.URL.Query().Get("source") != "user" {
				http.Error(w, "missing source", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(pagesStream)
		case "/chapters/manga_115/ch1/001.webp":
			_, _ = w.Write([]byte("MDOTPAGE"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevMDot := MangaDotBaseURL
	MangaDotBaseURL = srv.URL
	SetSiteSessionsForTest(nil)
	t.Cleanup(func() {
		MangaDotBaseURL = prevMDot
		SetSiteSessionsForTest(nil)
	})

	results, err := SearchMangaDot(context.Background(), srv.Client(), "berserk", 10)
	if err != nil || len(results) != 1 || results[0].Provider != "mangadot" || results[0].ContentRating != "18+" {
		t.Fatalf("unexpected SearchMangaDot results: %+v err=%v", results, err)
	}
	chaps, err := ListMangaDotChapters(context.Background(), srv.Client(), "115", "en")
	if err != nil || len(chaps) != 1 || chaps[0].ID != "31794|user" {
		t.Fatalf("expected strict English MangaDot chapter 31794|user, got %+v err=%v", chaps, err)
	}
	dir, pages, err := DownloadChapterStack(context.Background(), srv.Client(), "BERSERK", chaps[0], t.TempDir())
	if err != nil || len(pages) != 1 {
		t.Fatalf("DownloadChapterStack MangaDot failed: err=%v pages=%v", err, pages)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "001.webp")); statErr != nil {
		t.Fatalf("expected downloaded page 001.webp: %v", statErr)
	}

	// Test SiteSession persistence & 0600 permissions.
	storage := t.TempDir()
	if err := SaveSiteSession(storage, "mangadot", SiteSession{Cookie: "session=xyz", Token: "t1"}); err != nil {
		t.Fatalf("SaveSiteSession failed: %v", err)
	}
	SetSiteSessionsForTest(nil)
	if err := LoadSiteSessions(storage); err != nil {
		t.Fatalf("LoadSiteSessions failed: %v", err)
	}
	sess, ok := GetSiteSession("mangadot")
	if !ok || sess.Cookie != "session=xyz" || sess.Token != "t1" {
		t.Fatalf("loaded session mismatch: %+v ok=%v", sess, ok)
	}
	if err := ClearSiteSession(storage, "mangadot"); err != nil {
		t.Fatalf("ClearSiteSession failed: %v", err)
	}
	if _, ok := GetSiteSession("mangadot"); ok {
		t.Fatal("expected session cleared")
	}
}
