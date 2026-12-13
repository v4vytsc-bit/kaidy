package internal

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeWebSourceSuccessAndRuntimeScraping(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprint(w, `
			<html><body>
				<form action="/find"><input type="search" name="q" /></form>
				<a href="/anime/frieren">Frieren Beyond</a>
				<a href="/anime/dandadan">Dan Da Dan</a>
				<a href="/anime/bleach">Bleach TYBW</a>
				<a href="/anime/sololeveling">Solo Leveling</a>
				<a href="/anime/apocalypse">Apocalypse Hotel</a>
			</body></html>`)
	})
	mux.HandleFunc("/find", func(w http.ResponseWriter, r *http.Request) {
		q := strings.ToLower(r.URL.Query().Get("q"))
		if strings.Contains(q, "frieren") {
			_, _ = fmt.Fprint(w, `<html><body><a href="/anime/frieren">Frieren Beyond</a></body></html>`)
			return
		}
		_, _ = fmt.Fprint(w, `<html><body></body></html>`)
	})
	mux.HandleFunc("/anime/", func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimPrefix(r.URL.Path, "/anime/")
		_, _ = fmt.Fprintf(w, `
			<html><body>
				<a href="/watch/%s-episode-1">Episode 1</a>
				<a href="/watch/%s-episode-2">Episode 2</a>
			</body></html>`, slug, slug)
	})
	var serverURL string
	mux.HandleFunc("/watch/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `<html><body><video><source src="%s/cdn/stream.m3u8" /></video></body></html>`, serverURL)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	serverURL = srv.URL

	res := ProbeWebSource(context.Background(), srv.URL, srv.Client())
	if !res.OK {
		t.Fatalf("expected ProbeWebSource OK, got reason=%q", res.Reason)
	}
	if len(res.Samples) != 5 {
		t.Fatalf("expected 5 verified anime samples, got %d (%+v)", len(res.Samples), res.Samples)
	}
	if res.SearchPath != "/find" || res.SearchParam != "q" {
		t.Fatalf("expected discovered search /find?q=, got %q / %q", res.SearchPath, res.SearchParam)
	}

	prov := &customProvider{
		cfg: CustomSourceConfig{
			Name:        res.Name,
			Type:        "web",
			BaseURL:     res.BaseURL,
			SearchPath:  res.SearchPath,
			SearchParam: res.SearchParam,
			Enabled:     true,
		},
		httpClient: srv.Client(),
	}

	opts, err := prov.SearchAnime("frieren", "sub")
	if err != nil || len(opts) != 1 || opts[0].Title != "Frieren Beyond" {
		t.Fatalf("unexpected searchWeb results: opts=%+v err=%v", opts, err)
	}

	eps, err := prov.EpisodesList(opts[0].Key, "sub")
	if err != nil || len(eps) != 2 || eps[0] != "1" || eps[1] != "2" {
		t.Fatalf("unexpected episodesWeb results: eps=%+v err=%v", eps, err)
	}

	links, err := prov.streamWeb(opts[0].Key, 2)
	if err != nil || len(links) != 1 || links[0] != srv.URL+"/cdn/stream.m3u8" {
		t.Fatalf("unexpected streamWeb results: links=%+v err=%v", links, err)
	}
}

func TestProbeWebSourceRejectsCloudflareAndInsufficientAnime(t *testing.T) {
	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `<title>Just a moment...</title>`)
	}))
	defer cfSrv.Close()

	resCF := ProbeWebSource(context.Background(), cfSrv.URL, cfSrv.Client())
	if resCF.OK || !strings.Contains(strings.ToLower(resCF.Reason), "cloudflare") {
		t.Fatalf("expected Cloudflare rejection reason, got %+v", resCF)
	}

	smallSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><a href="/anime/one">Only One Anime</a><a href="/anime/two">Two</a></body></html>`)
	}))
	defer smallSrv.Close()

	resSmall := ProbeWebSource(context.Background(), smallSrv.URL, smallSrv.Client())
	if resSmall.OK || !strings.Contains(resSmall.Reason, "2/5 anime") {
		t.Fatalf("expected 2/5 anime rejection reason, got %+v", resSmall)
	}

	noEpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			_, _ = fmt.Fprint(w, `
				<html><body>
					<a href="/anime/a">Anime A</a><a href="/anime/b">Anime B</a>
					<a href="/anime/c">Anime C</a><a href="/anime/d">Anime D</a>
					<a href="/anime/e">Anime E</a>
				</body></html>`)
			return
		}
		_, _ = fmt.Fprint(w, `<html><body><p>No episodes loaded without JS</p></body></html>`)
	}))
	defer noEpSrv.Close()

	resNoEp := ProbeWebSource(context.Background(), noEpSrv.URL, noEpSrv.Client())
	if resNoEp.OK || !strings.Contains(resNoEp.Reason, "0/5 anime") {
		t.Fatalf("expected 0/5 episode verification failure, got %+v", resNoEp)
	}
}
