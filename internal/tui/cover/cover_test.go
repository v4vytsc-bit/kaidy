package cover

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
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
	prevUeberzug := ueberzugAvailable
	ueberzugAvailable = func() bool { return false }
	t.Cleanup(func() { ueberzugAvailable = prevUeberzug })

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
		{"explicit ueberzug", "ueberzugpp", nil, ProtocolUeberzug},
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

func TestDetectProtocolUeberzug(t *testing.T) {
	prevUeberzug := ueberzugAvailable
	ueberzugAvailable = func() bool { return true }
	t.Cleanup(func() { ueberzugAvailable = prevUeberzug })

	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	cases := []struct {
		name string
		env  map[string]string
		want Protocol
	}{
		{"x11 uses ueberzug", map[string]string{"DISPLAY": ":0", "COLORTERM": "truecolor"}, ProtocolUeberzug},
		{"hyprland wayland uses ueberzug", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "HYPRLAND_INSTANCE_SIGNATURE": "abc", "COLORTERM": "truecolor"}, ProtocolUeberzug},
		{"sway wayland uses ueberzug", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "SWAYSOCK": "/run/sway.sock", "COLORTERM": "truecolor"}, ProtocolUeberzug},
		{"unsupported wayland compositor falls back to halfblock", map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_CURRENT_DESKTOP": "KDE", "COLORTERM": "truecolor"}, ProtocolHalfBlock},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectProtocol("auto", env(tc.env))
			if got != tc.want {
				t.Fatalf("DetectProtocol(auto) = %q, want %q", got, tc.want)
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
	if !strings.HasPrefix(sixelOut, "\x1b7\x1bPq") || !strings.HasSuffix(sixelOut, "\x1b\\\x1b8") {
		t.Fatalf("unexpected sixel framing (missing cursor save/restore or DCS)")
	}

	hbOut := EncodeHalfBlock(img, 10, 5)
	lines := strings.Split(hbOut, "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 quadrant rows, got %d", len(lines))
	}
	if !strings.Contains(hbOut, "\x1b[38;2;") {
		t.Fatalf("expected truecolor ANSI sequences")
	}

	// 2x2 diagonal checkerboard should pick quadrant '▚' for a 1-cell render if dimensions match exact pixels,
	// or test bestQuadrantCell directly across exact diagonal subpixels.
	diag := [4]color.RGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 0, B: 255, A: 255},
		{R: 0, G: 0, B: 255, A: 255},
		{R: 255, G: 0, B: 0, A: 255},
	}
	ch, _, _ := bestQuadrantCell(diag)
	if ch != '▚' {
		t.Fatalf("expected diagonal quadrant '▚', got %q", ch)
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

func TestRendererUeberzugCachesDiskPath(t *testing.T) {
	pngBytes := makeTestPNG(t, 24, 36)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer srv.Close()

	cacheDir := t.TempDir()
	r := NewRenderer(cacheDir, srv.Client())
	res, err := r.RenderURL(context.Background(), srv.URL+"/poster.png", ProtocolUeberzug, 28, 16)
	if err != nil {
		t.Fatalf("RenderURL ueberzug failed: %v", err)
	}
	if res.Protocol != ProtocolUeberzug || res.FilePath == "" {
		t.Fatalf("expected FilePath for ueberzug, got %#v", res)
	}
	if _, statErr := os.Stat(res.FilePath); statErr != nil {
		t.Fatalf("cached file missing at %q: %v", res.FilePath, statErr)
	}
}

func TestKaidyLogoASCIICompact(t *testing.T) {
	art := KaidyJapaneseASCII()
	if strings.TrimSpace(art) == "" {
		t.Fatal("expected non-empty Kaidy terminal logo")
	}
	if !strings.Contains(art, "█▄▀") {
		t.Fatalf("expected stylized block 'KAIDY' wordmark in terminal logo:\n%s", art)
	}
	lower := strings.ToLower(art)
	if strings.Contains(lower, "curd") || strings.Contains(lower, "kaizen") {
		t.Fatalf("expected no engine/ui credit subtitle in terminal logo:\n%s", art)
	}
	lines := strings.Split(art, "\n")
	if len(lines) > 18 {
		t.Fatalf("expected compact logo height <= 18 lines, got %d", len(lines))
	}
	for i, ln := range lines {
		if w := utf8.RuneCountInString(ln); w > 44 {
			t.Fatalf("line %d too wide (%d runes > 44): %q", i, w, ln)
		}
	}
}
