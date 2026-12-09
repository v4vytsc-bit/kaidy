package cover

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / w),
				G: uint8((y * 255) / h),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestDetectProtocol(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	cases := []struct {
		name string
		cfg  string
		env  map[string]string
		want Protocol
	}{
		{"explicit kitty", "kitty", nil, ProtocolKitty},
		{"explicit off", "off", map[string]string{"KITTY_WINDOW_ID": "1"}, ProtocolOff},
		{"auto kitty", "auto", map[string]string{"KITTY_WINDOW_ID": "1"}, ProtocolKitty},
		{"auto ghostty env", "auto", map[string]string{"GHOSTTY_RESOURCES_DIR": "/usr/share/ghostty"}, ProtocolKitty},
		{"auto ghostty", "auto", map[string]string{"TERM_PROGRAM": "ghostty"}, ProtocolKitty},
		{"auto konsole", "auto", map[string]string{"KONSOLE_VERSION": "240200"}, ProtocolKitty},
		{"auto wezterm", "auto", map[string]string{"WEZTERM_PANE": "0"}, ProtocolKitty},
		{"auto kitty inside tmux falls back to halfblock", "auto", map[string]string{"KITTY_WINDOW_ID": "1", "TMUX": "/tmp/tmux-1", "COLORTERM": "truecolor"}, ProtocolHalfBlock},
		{"auto foot sixel", "auto", map[string]string{"TERM": "foot"}, ProtocolSixel},
		{"auto windows terminal sixel", "auto", map[string]string{"WT_SESSION": "abc"}, ProtocolSixel},
		{"auto iterm sixel", "auto", map[string]string{"ITERM_SESSION_ID": "w0t0p0"}, ProtocolSixel},
		{"auto truecolor halfblock", "auto", map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}, ProtocolHalfBlock},
		{"auto dumb terminal ascii", "auto", map[string]string{"TERM": "dumb"}, ProtocolASCII},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectProtocol(tc.cfg, env(tc.env))
			if got != tc.want {
				t.Fatalf("DetectProtocol(%q) = %q, want %q", tc.cfg, got, tc.want)
			}
		})
	}
}

func TestEncoders(t *testing.T) {
	pngBytes := makeTestPNG(t, 48, 64)
	img, _, err := image.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatal(err)
	}

	kittyOut, err := EncodeKitty(img, DefaultKittyImageID, 12, 6)
	if err != nil {
		t.Fatalf("EncodeKitty failed: %v", err)
	}
	if !strings.HasPrefix(kittyOut, ClearKitty(DefaultKittyImageID)) || !strings.Contains(kittyOut, "\x1b_Gi=42,f=100,t=d,a=T,c=12,r=6") || !strings.HasSuffix(kittyOut, "\x1b\\") {
		t.Fatalf("unexpected kitty framing: %q", kittyOut[:min(80, len(kittyOut))])
	}
	if clr := ClearKitty(DefaultKittyImageID); !strings.Contains(clr, "a=d") {
		t.Fatalf("unexpected ClearKitty: %q", clr)
	}

	sixelOut := EncodeSixel(img, 48, 64)
	if !strings.HasPrefix(sixelOut, "\x1bPq") || !strings.HasSuffix(sixelOut, "\x1b\\") {
		t.Fatalf("unexpected sixel framing")
	}

	hbOut := EncodeHalfBlock(img, 10, 5)
	lines := strings.Split(hbOut, "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 halfblock rows, got %d", len(lines))
	}
	if !strings.Contains(hbOut, "▀") || !strings.Contains(hbOut, "\x1b[38;2;") {
		t.Fatalf("expected truecolor halfblock output")
	}
}

func TestRendererFetchDiskAndMemoryCache(t *testing.T) {
	pngBytes := makeTestPNG(t, 32, 48)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	r := NewRenderer(cacheDir, srv.Client())

	res1, err := r.RenderURL(context.Background(), srv.URL+"/poster.png", ProtocolHalfBlock, 12, 6)
	if err != nil {
		t.Fatalf("first RenderURL failed: %v", err)
	}
	if res1.Output == "" || hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit and non-empty output, got hits=%d", hits.Load())
	}

	// Second call hits memory cache.
	if _, err := r.RenderURL(context.Background(), srv.URL+"/poster.png", ProtocolHalfBlock, 12, 6); err != nil {
		t.Fatalf("second RenderURL failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected memory cache hit (hits=1), got %d", hits.Load())
	}

	// New renderer pointing at same disk cache hits disk without HTTP.
	r2 := NewRenderer(cacheDir, srv.Client())
	if _, err := r2.RenderURL(context.Background(), srv.URL+"/poster.png", ProtocolSixel, 12, 6); err != nil {
		t.Fatalf("disk-cached RenderURL failed: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected disk cache hit (hits=1), got %d", hits.Load())
	}
}
