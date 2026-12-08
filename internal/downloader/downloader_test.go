package downloader

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSanitizeFilename(t *testing.T) {
	got := SanitizeFilename(`Re:ZERO / Starting Life? "Season 2"`)
	if strings.ContainsAny(got, `:/?"`) {
		t.Fatalf("expected sanitized filename, got %q", got)
	}
	if SanitizeFilename("   ") != "anime" {
		t.Fatalf("expected fallback 'anime'")
	}
}

func TestDirectMP4DownloadWithHeadersAndSubtitle(t *testing.T) {
	payload := bytes.Repeat([]byte("MP4DATA!"), 4096)
	subPayload := []byte("WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello\n")

	var gotRef, gotUA atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/video.mp4":
			gotRef.Store(r.Header.Get("Referer"))
			gotUA.Store(r.Header.Get("User-Agent"))
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(payload)
		case "/subs.vtt":
			w.Header().Set("Content-Type", "text/vtt")
			_, _ = w.Write(subPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outDir := t.TempDir()
	mgr := NewManager(Options{
		BaseDir:   outDir,
		UseFFmpeg: false,
		Client:    srv.Client(),
		Resolve: func(ctx context.Context, req JobRequest) (ResolvedStream, error) {
			return ResolvedStream{
				URL:          srv.URL + "/video.mp4",
				Referrer:     "https://embed.example.com/",
				SubtitleURL:  srv.URL + "/subs.vtt",
				ProviderName: "anilight",
			}, nil
		},
	})
	defer mgr.Close()

	id := mgr.Enqueue(JobRequest{
		AnimeTitle:    "Frieren: Beyond Journey's End",
		EpisodeNumber: 1,
		EpisodeLabel:  "1",
		Mode:          "sub",
	})

	snap := waitForJobTerminal(t, mgr, id, 5*time.Second)
	if snap.Status != StatusDone {
		t.Fatalf("expected StatusDone, got %s (err=%s)", snap.Status, snap.Error)
	}
	if gotRef.Load() != "https://embed.example.com/" {
		t.Fatalf("expected Referer header to be sent, got %v", gotRef.Load())
	}
	if ua, _ := gotUA.Load().(string); ua == "" {
		t.Fatalf("expected non-empty User-Agent header")
	}

	written, err := os.ReadFile(snap.OutputPath)
	if err != nil {
		t.Fatalf("read downloaded video: %v", err)
	}
	if !bytes.Equal(written, payload) {
		t.Fatalf("downloaded payload mismatch (%d vs %d bytes)", len(written), len(payload))
	}
	if snap.SubtitlePath == "" {
		t.Fatalf("expected subtitle sidecar to be saved")
	}
	subData, err := os.ReadFile(snap.SubtitlePath)
	if err != nil || !bytes.Equal(subData, subPayload) {
		t.Fatalf("subtitle sidecar mismatch: %v", err)
	}
}

func TestHLSDownloadWithAES128Decryption(t *testing.T) {
	key := []byte("0123456789abcdef")
	plainSeg0 := bytes.Repeat([]byte("A"), 32)
	plainSeg1 := bytes.Repeat([]byte("B"), 32)

	encrypt := func(plain []byte, seq uint64) []byte {
		block, _ := aes.NewCipher(key)
		iv := make([]byte, 16)
		binary.BigEndian.PutUint64(iv[8:], seq)
		// Add full PKCS#7 padding block (16 bytes of 0x10).
		padded := append(append([]byte{}, plain...), bytes.Repeat([]byte{16}, 16)...)
		out := make([]byte, len(padded))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
		return out
	}

	enc0 := encrypt(plainSeg0, 10)
	enc1 := encrypt(plainSeg1, 11)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/master.m3u8":
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=500000\nlow.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=2500000\nhigh.m3u8\n"))
		case "/high.m3u8":
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-MEDIA-SEQUENCE:10\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.bin\"\n#EXTINF:4.0,\nseg0.ts\n#EXTINF:4.0,\nseg1.ts\n#EXT-X-ENDLIST\n"))
		case "/key.bin":
			_, _ = w.Write(key)
		case "/seg0.ts":
			_, _ = w.Write(enc0)
		case "/seg1.ts":
			_, _ = w.Write(enc1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outDir := t.TempDir()
	mgr := NewManager(Options{
		BaseDir:   outDir,
		UseFFmpeg: false, // test pure-Go .ts fallback deterministically
		Client:    srv.Client(),
		Resolve: func(ctx context.Context, req JobRequest) (ResolvedStream, error) {
			return ResolvedStream{
				URL:          srv.URL + "/master.m3u8",
				Referrer:     "https://embed.settlar.io/",
				ProviderName: "anipm",
			}, nil
		},
	})
	defer mgr.Close()

	id := mgr.Enqueue(JobRequest{
		AnimeTitle:    "One Piece",
		EpisodeNumber: 1122,
		EpisodeLabel:  "1122",
		Mode:          "sub",
	})

	snap := waitForJobTerminal(t, mgr, id, 5*time.Second)
	if snap.Status != StatusDone {
		t.Fatalf("expected StatusDone, got %s (err=%s)", snap.Status, snap.Error)
	}
	if filepath.Ext(snap.OutputPath) != ".ts" {
		t.Fatalf("expected .ts output when UseFFmpeg=false, got %s", snap.OutputPath)
	}
	got, err := os.ReadFile(snap.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	want := append(plainSeg0, plainSeg1...)
	if !bytes.Equal(got, want) {
		t.Fatalf("decrypted HLS bytes mismatch: got %q, want %q", got, want)
	}
}

func TestCancelRemovesPartialFile(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10000000")
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write(bytes.Repeat([]byte("x"), 1024))
		if flusher != nil {
			flusher.Flush()
		}
		select {
		case <-started:
		default:
			close(started)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	outDir := t.TempDir()
	mgr := NewManager(Options{
		BaseDir:   outDir,
		UseFFmpeg: false,
		Client:    srv.Client(),
		Resolve: func(ctx context.Context, req JobRequest) (ResolvedStream, error) {
			return ResolvedStream{URL: srv.URL + "/slow.mp4", ProviderName: "test"}, nil
		},
	})
	defer mgr.Close()

	id := mgr.Enqueue(JobRequest{AnimeTitle: "CancelTest", EpisodeNumber: 1, EpisodeLabel: "1", Mode: "sub"})
	<-started
	if !mgr.Cancel(id) {
		t.Fatalf("expected Cancel to return true")
	}
	snap := waitForJobTerminal(t, mgr, id, 5*time.Second)
	if snap.Status != StatusCancelled {
		t.Fatalf("expected StatusCancelled, got %s", snap.Status)
	}
	// Ensure no leftover .part files remain.
	matches, _ := filepath.Glob(filepath.Join(outDir, "CancelTest", "*.part"))
	if len(matches) != 0 {
		t.Fatalf("expected .part files to be cleaned up, found %v", matches)
	}
}

func waitForJobTerminal(t *testing.T, mgr *Manager, id int, timeout time.Duration) JobSnapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, s := range mgr.Snapshots() {
			if s.ID == id && (s.Status == StatusDone || s.Status == StatusFailed || s.Status == StatusCancelled) {
				return s
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for download job %d", id)
	return JobSnapshot{}
}
