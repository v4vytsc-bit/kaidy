package internal

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWaitForMPVFileReadyRetriesUntilPropertiesExist(t *testing.T) {
	pathCalls := 0
	sender := func(_ string, command []interface{}) (interface{}, error) {
		switch command[1] {
		case "path":
			pathCalls++
			if pathCalls < 3 {
				return nil, errors.New("property unavailable")
			}
			return "https://cdn.example/episode.m3u8", nil
		case "duration":
			return float64(1440), nil
		default:
			return nil, errors.New("unexpected command")
		}
	}
	if err := waitForMPVFileReadyWith(sender, "socket", "https://cdn.example/episode.m3u8", 100*time.Millisecond, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if pathCalls != 3 {
		t.Fatalf("path queried %d times, want 3", pathCalls)
	}
}

func TestPrepareLocalSubtitleFileSniffsAndFallsBackHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ass":
			if r.Header.Get("Origin") != "" {
				http.Error(w, "no origin allowed", http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("[Script Info]\nTitle: Test\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,Hello\n"))
		case "/vtt":
			_, _ = w.Write([]byte("\uFEFFWEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHi\n"))
		case "/srt":
			_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nYo\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prev := subtitleHTTPClient
	subtitleHTTPClient = srv.Client()
	t.Cleanup(func() { subtitleHTTPClient = prev })

	// Local file passes through untouched.
	if got := prepareLocalSubtitleFile("/tmp/already-local.ass", "https://ref.example/"); got != "/tmp/already-local.ass" {
		t.Fatalf("expected local path untouched, got %q", got)
	}

	// Extensionless URLs get sniffed extensions and retry without Origin on 403.
	cases := map[string]string{
		"/ass": ".ass",
		"/vtt": ".vtt",
		"/srt": ".srt",
	}
	for path, wantExt := range cases {
		out := prepareLocalSubtitleFile(srv.URL+path, "https://embed.example/")
		if filepath.Ext(out) != wantExt {
			t.Fatalf("%s: got ext %q (%q), want %q", path, filepath.Ext(out), out, wantExt)
		}
		data, err := os.ReadFile(out)
		if err != nil || len(strings.TrimSpace(string(data))) == 0 {
			t.Fatalf("%s: expected readable staged file at %q, err=%v", path, out, err)
		}
		_ = os.Remove(out)
	}
}

func TestConsumePrefetchedNextEpisodePreservesSubtitleHints(t *testing.T) {
	link := "https://cdn.example/ep2.m3u8"
	anime := &Anime{
		ProviderName: "anipm",
		ProviderId:   "anipm:show",
		Ep: Episode{
			Number: 2,
			NextEpisode: NextEpisode{
				Number:       2,
				Links:        []string{link},
				ProviderName: "anipm",
				ProviderId:   "anipm:show",
				Mode:         "sub",
				LinkHints: map[string]StreamPlaybackHint{
					link: {
						Referrer: "https://embed.example/",
						Subtitle: "https://cdn.example/subs/en.ass",
					},
				},
			},
		},
	}

	if !consumePrefetchedNextEpisode(anime, true) {
		t.Fatal("expected prefetched next episode to be consumed")
	}
	if anime.Ep.StreamReferrer != "https://embed.example/" {
		t.Fatalf("expected referrer preserved, got %q", anime.Ep.StreamReferrer)
	}
	if anime.Ep.SubtitleURL != "https://cdn.example/subs/en.ass" {
		t.Fatalf("expected subtitle URL preserved, got %q", anime.Ep.SubtitleURL)
	}
}
