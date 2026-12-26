package internal

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeStreamQuality(t *testing.T) {
	cases := map[string]string{
		"":        "best",
		"1080":    "1080p",
		"1080p":   "1080p",
		"720":     "720p",
		"720p":    "720p",
		"HD":      "720p",
		"480":     "480p",
		"360p":    "360p",
		"best":    "best",
		"max":     "best",
		"worst":   "worst",
		"unknown": "best",
	}
	for in, want := range cases {
		if got := NormalizeStreamQuality(in); got != want {
			t.Fatalf("NormalizeStreamQuality(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrioritizeLinkForQuality(t *testing.T) {
	links := []string{
		"https://cdn.example/ep1_360p.mp4",
		"https://cdn.example/ep1_720p.mp4",
		"https://cdn.example/ep1_1080p.mp4",
	}
	if got := PrioritizeLinkForQuality(links, "1080p"); got != "https://cdn.example/ep1_1080p.mp4" {
		t.Fatalf("1080p picked %q", got)
	}
	if got := PrioritizeLinkForQuality(links, "720p"); got != "https://cdn.example/ep1_720p.mp4" {
		t.Fatalf("720p picked %q", got)
	}
	if got := PrioritizeLinkForQuality(links, "480p"); got != "https://cdn.example/ep1_360p.mp4" {
		t.Fatalf("480p fallback should prefer <=480p (360p), picked %q", got)
	}
	if got := PrioritizeLinkForQuality(links, "worst"); got != "https://cdn.example/ep1_360p.mp4" {
		t.Fatalf("worst picked %q", got)
	}
}

func TestSelectHLSVariantForQuality(t *testing.T) {
	master := `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
v360/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720
v720/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080
v1080/index.m3u8
`
	cases := []struct {
		quality string
		want    string
	}{
		{"1080p", "https://cdn.example/show/v1080/index.m3u8"},
		{"720p", "https://cdn.example/show/v720/index.m3u8"},
		{"480p", "https://cdn.example/show/v360/index.m3u8"},
		{"360p", "https://cdn.example/show/v360/index.m3u8"},
		{"best", "https://cdn.example/show/v1080/index.m3u8"},
		{"worst", "https://cdn.example/show/v360/index.m3u8"},
	}
	for _, tc := range cases {
		got, ok := SelectHLSVariantForQuality("https://cdn.example/show/master.m3u8", master, tc.quality)
		if !ok || got != tc.want {
			t.Fatalf("quality %q => (%q, %v), want (%q, true)", tc.quality, got, ok, tc.want)
		}
	}

	// Separate audio renditions must preserve master manifest.
	multiAudio := "#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",URI=\"ja.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720\nv720.m3u8\n"
	if _, ok := SelectHLSVariantForQuality("https://cdn.example/master.m3u8", multiAudio, "720p"); ok {
		t.Fatalf("expected multi-audio HLS master to be preserved rather than unwrapped")
	}

	// Separate subtitle renditions must also preserve master manifest.
	multiSubs := "#EXTM3U\n#EXT-X-MEDIA:TYPE=SUBTITLES,GROUP-ID=\"subs\",NAME=\"English\",LANGUAGE=\"en\",URI=\"en.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720,SUBTITLES=\"subs\"\nv720.m3u8\n"
	if _, ok := SelectHLSVariantForQuality("https://cdn.example/master.m3u8", multiSubs, "720p"); ok {
		t.Fatalf("expected subtitle-rendition HLS master to be preserved rather than unwrapped")
	}
}

func TestResolveHLSLinkForQualityLiveMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=2500000,RESOLUTION=1280x720\n720.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080\n1080.m3u8\n"))
	}))
	defer srv.Close()

	prevClient := sharedHTTPClient
	sharedHTTPClient = srv.Client()
	t.Cleanup(func() { sharedHTTPClient = prevClient })

	got, bitrate := ResolveHLSLinkForQuality(srv.URL+"/master.m3u8", "https://ref.example/", "720p")
	if got != srv.URL+"/720.m3u8" || bitrate != "" {
		t.Fatalf("got (%q, %q), want (%q, \"\")", got, bitrate, srv.URL+"/720.m3u8")
	}
}
