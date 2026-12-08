package downloader

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

type progressUpdate struct {
	percent   float64
	bytesDone int64
	totalSize int64
	speedBPS  float64
}

func applyStreamHeaders(req *http.Request, stream ResolvedStream) {
	ua := strings.TrimSpace(stream.UserAgent)
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	if ref := strings.TrimSpace(stream.Referrer); ref != "" {
		req.Header.Set("Referer", ref)
	}
}

func downloadDirect(
	ctx context.Context,
	client *http.Client,
	stream ResolvedStream,
	dstPath string,
	waitIfPaused func(context.Context) error,
	onProgress func(progressUpdate),
) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stream.URL, nil)
	if err != nil {
		return fmt.Errorf("build download request: %w", err)
	}
	applyStreamHeaders(req, stream)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download HTTP %d", resp.StatusCode)
	}

	partPath := dstPath + ".part"
	out, err := os.Create(partPath)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	cleanupPart := true
	defer func() {
		_ = out.Close()
		if cleanupPart {
			_ = os.Remove(partPath)
		}
	}()

	totalSize := resp.ContentLength
	buf := make([]byte, 32*1024)
	var written int64
	startTime := time.Now()
	lastReport := time.Time{}

	for {
		if err := waitIfPaused(ctx); err != nil {
			return err
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				return fmt.Errorf("write output file: %w", wErr)
			}
			written += int64(n)

			now := time.Now()
			if now.Sub(lastReport) >= 120*time.Millisecond {
				lastReport = now
				elapsed := now.Sub(startTime).Seconds()
				speed := 0.0
				if elapsed > 0 {
					speed = float64(written) / elapsed
				}
				pct := 0.0
				if totalSize > 0 {
					pct = float64(written) / float64(totalSize)
					if pct > 1 {
						pct = 1
					}
				}
				onProgress(progressUpdate{
					percent:   pct,
					bytesDone: written,
					totalSize: totalSize,
					speedBPS:  speed,
				})
			}
		}

		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read stream: %w", readErr)
		}
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("close output file: %w", err)
	}
	if err := os.Rename(partPath, dstPath); err != nil {
		return fmt.Errorf("finalize download: %w", err)
	}
	cleanupPart = false

	elapsed := time.Since(startTime).Seconds()
	speed := 0.0
	if elapsed > 0 {
		speed = float64(written) / elapsed
	}
	onProgress(progressUpdate{
		percent:   1.0,
		bytesDone: written,
		totalSize: written,
		speedBPS:  speed,
	})
	return nil
}

func downloadSubtitle(ctx context.Context, client *http.Client, stream ResolvedStream, videoPath string) string {
	subURL := strings.TrimSpace(stream.SubtitleURL)
	if subURL == "" {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, subURL, nil)
	if err != nil {
		return ""
	}
	applyStreamHeaders(req, stream)

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || len(data) == 0 {
		return ""
	}

	ext := ".vtt"
	if parsed, err := url.Parse(subURL); err == nil {
		lower := strings.ToLower(parsed.Path)
		switch {
		case strings.HasSuffix(lower, ".ass"):
			ext = ".ass"
		case strings.HasSuffix(lower, ".srt"):
			ext = ".srt"
		case strings.HasSuffix(lower, ".vtt"):
			ext = ".vtt"
		}
	}
	subPath := strings.TrimSuffix(videoPath, filepath.Ext(videoPath)) + ext
	if err := os.WriteFile(subPath, data, 0o644); err != nil {
		return ""
	}
	return subPath
}
