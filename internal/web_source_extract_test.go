package internal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

func TestExtractAnimeCandidatesSplitCardAndDedupe(t *testing.T) {
	html := `
		<div class="card">
			<a href="/anime/solo-leveling"><img data-src="/img/solo.jpg" alt="1080p" /><span>1080p CC</span></a>
			<a href="/anime/solo-leveling">Solo Leveling</a>
		</div>
		<div class="card">
			<a href="/anime/solo-leveling-dup">Solo Leveling</a>
		</div>
		<div class="card">
			<a href="/anime/frieren"><img src="/img/frieren.jpg" alt="Frieren: Beyond Journey's End" /></a>
		</div>
		<div class="card">
			<a href="/anime/bad">function() { document.write('ad'); }</a>
		</div>
		<div class="card">
			<a href="/anime/hero">Category Hero Background</a>
		</div>
	`
	got := extractAnimeCandidates("https://example.com", html)
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated cards, got %d: %+v", len(got), got)
	}
	if got[0].Title != "Solo Leveling" || got[0].Cover != "https://example.com/img/solo.jpg" {
		t.Fatalf("unexpected split-card merge result: %+v", got[0])
	}
	if got[1].Title != "Frieren: Beyond Journey's End" || got[1].Cover != "https://example.com/img/frieren.jpg" {
		t.Fatalf("unexpected alt-recovered card: %+v", got[1])
	}
}

func TestSourceHomepageRecommendationsScopedToEnabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`
			<a href="/anime/alpha"><img src="/alpha.jpg" alt="Alpha Show" />Alpha Show</a>
			<a href="/anime/alpha-2">Alpha Show</a>
		`))
	}))
	defer srv.Close()

	sources := []tui.SourceEntry{
		{Name: "disabledsrc", Enabled: false, Custom: true, Type: "web", BaseURL: "http://127.0.0.1:1"},
		{Name: "builtinsrc", Enabled: true, Custom: false, Type: "builtin", BaseURL: "http://127.0.0.1:1"},
		{Name: "enabledsrc", Enabled: true, Custom: true, Type: "web", BaseURL: srv.URL},
	}
	srcName, items := SourceHomepageRecommendations(context.Background(), sources, srv.Client())
	if srcName != "enabledsrc" {
		t.Fatalf("got source %q, want enabledsrc", srcName)
	}
	if len(items) != 1 || items[0].Title != "Alpha Show" || items[0].CoverURL != srv.URL+"/alpha.jpg" {
		t.Fatalf("unexpected homepage items: %+v", items)
	}
}
