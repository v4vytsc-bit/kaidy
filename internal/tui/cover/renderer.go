package cover

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

const (
	maxCoverBytes     = 8 << 20 // 8 MiB
	defaultMaxEntries = 192
)

// RenderedCover holds the ready-to-display cover string and metadata.
type RenderedCover struct {
	URL      string
	Protocol Protocol
	Output   string
	FilePath string
	Cols     int
	Rows     int
	ImageID  uint32
}

// Renderer fetches, disk-caches, resizes, and encodes cover art across protocols.
type Renderer struct {
	mu         sync.RWMutex
	cache      map[string]RenderedCover
	order      []string
	maxEntries int
	cacheDir   string
	httpClient *http.Client
}

// NewRenderer creates a thread-safe cover Renderer sharing cacheDir on disk.
func NewRenderer(cacheDir string, client *http.Client) *Renderer {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &Renderer{
		cache:      make(map[string]RenderedCover, defaultMaxEntries),
		order:      make([]string, 0, defaultMaxEntries),
		maxEntries: defaultMaxEntries,
		cacheDir:   cacheDir,
		httpClient: client,
	}
}

func (r *Renderer) cacheKey(url string, proto Protocol, cols, rows int, imageID uint32) string {
	return fmt.Sprintf("%s|%s|%dx%d|%d", url, proto, cols, rows, imageID)
}

func (r *Renderer) getCached(key string) (RenderedCover, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.cache[key]
	return v, ok
}

func (r *Renderer) putCached(key string, val RenderedCover) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.cache[key]; exists {
		r.cache[key] = val
		return
	}
	if len(r.order) >= r.maxEntries {
		oldest := r.order[0]
		r.order[0] = ""
		r.order = r.order[1:]
		delete(r.cache, oldest)
	}
	r.order = append(r.order, key)
	r.cache[key] = val
}

// RenderURL downloads (or loads from disk cache) and encodes imgURL for proto using DefaultKittyImageID.
func (r *Renderer) RenderURL(ctx context.Context, imgURL string, proto Protocol, cols, rows int) (RenderedCover, error) {
	return r.RenderURLWithID(ctx, imgURL, proto, cols, rows, DefaultKittyImageID)
}

// RenderURLWithID downloads (or loads from disk cache) and encodes imgURL for proto into a specific Kitty image slot.
func (r *Renderer) RenderURLWithID(ctx context.Context, imgURL string, proto Protocol, cols, rows int, imageID uint32) (RenderedCover, error) {
	imgURL = strings.TrimSpace(imgURL)
	if imageID == 0 {
		imageID = DefaultKittyImageID
	}
	if proto == ProtocolOff {
		return RenderedCover{URL: imgURL, Protocol: ProtocolOff}, nil
	}
	if imgURL == "" || proto == ProtocolASCII {
		return RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolASCII,
			Output:   KaidyJapaneseASCII(),
			Cols:     cols,
			Rows:     rows,
		}, nil
	}
	if cols < 2 {
		cols = 18
	}
	if rows < 2 {
		rows = 10
	}

	key := r.cacheKey(imgURL, proto, cols, rows, imageID)
	if cached, ok := r.getCached(key); ok {
		return cached, nil
	}

	raw, diskPath, err := r.loadImageBytes(ctx, imgURL, proto == ProtocolUeberzug)
	if err != nil {
		return RenderedCover{}, err
	}
	if proto == ProtocolUeberzug {
		if _, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw)); cfgErr != nil {
			return RenderedCover{}, fmt.Errorf("decode cover header: %w", cfgErr)
		}
		rendered := RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolUeberzug,
			FilePath: diskPath,
			Cols:     cols,
			Rows:     rows,
		}
		r.putCached(key, rendered)
		return rendered, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return RenderedCover{}, fmt.Errorf("decode cover image: %w", err)
	}

	rendered, err := RenderImageWithID(img, imgURL, proto, cols, rows, imageID)
	if err != nil {
		return RenderedCover{}, err
	}
	rendered.FilePath = diskPath
	r.putCached(key, rendered)
	return rendered, nil
}

// RenderImage encodes an already-decoded image.Image using DefaultKittyImageID.
func RenderImage(img image.Image, imgURL string, proto Protocol, cols, rows int) (RenderedCover, error) {
	return RenderImageWithID(img, imgURL, proto, cols, rows, DefaultKittyImageID)
}

// RenderImageWithID encodes an already-decoded image.Image into a specific Kitty image slot.
func RenderImageWithID(img image.Image, imgURL string, proto Protocol, cols, rows int, imageID uint32) (RenderedCover, error) {
	if imageID == 0 {
		imageID = DefaultKittyImageID
	}
	switch proto {
	case ProtocolKitty:
		out, err := EncodeKitty(img, imageID, cols, rows)
		if err != nil {
			return RenderedCover{}, err
		}
		return RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolKitty,
			Output:   out,
			Cols:     cols,
			Rows:     rows,
			ImageID:  imageID,
		}, nil
	case ProtocolSixel:
		out := EncodeSixel(img, cols*10, rows*20)
		return RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolSixel,
			Output:   out,
			Cols:     cols,
			Rows:     rows,
		}, nil
	case ProtocolHalfBlock:
		out := EncodeHalfBlock(img, cols, rows)
		return RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolHalfBlock,
			Output:   out,
			Cols:     cols,
			Rows:     rows,
		}, nil
	case ProtocolASCII:
		return RenderedCover{
			URL:      imgURL,
			Protocol: ProtocolASCII,
			Output:   KaidyJapaneseASCII(),
			Cols:     cols,
			Rows:     rows,
		}, nil
	default:
		return RenderedCover{URL: imgURL, Protocol: ProtocolOff}, nil
	}
}

func (r *Renderer) loadImageBytes(ctx context.Context, imgURL string, requireFile bool) ([]byte, string, error) {
	cacheDir := r.cacheDir
	if cacheDir == "" && requireFile {
		cacheDir = filepath.Join(os.TempDir(), "kaidy-covers")
	}
	var diskPath string
	if cacheDir != "" {
		sum := md5.Sum([]byte(imgURL))
		diskPath = filepath.Join(cacheDir, hex.EncodeToString(sum[:])+".jpg")
		if data, err := os.ReadFile(diskPath); err == nil && len(data) > 0 {
			return data, diskPath, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Kaidy/1.0")
	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("cover fetch HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes))
	if err != nil {
		return nil, "", err
	}

	if diskPath != "" && len(data) > 0 {
		if err := os.MkdirAll(cacheDir, 0o755); err == nil {
			tmp := diskPath + ".part"
			if writeErr := os.WriteFile(tmp, data, 0o644); writeErr == nil {
				_ = os.Rename(tmp, diskPath)
			}
		}
	}
	return data, diskPath, nil
}

// ClearCache releases in-memory encoded cover buffers while keeping disk cache files intact.
func (r *Renderer) ClearCache() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache = make(map[string]RenderedCover)
	r.order = nil
}

// resizeImage scales src cleanly to targetW x targetH RGBA using CatmullRom.
func resizeImage(src image.Image, targetW, targetH int) *image.RGBA {
	if targetW < 1 {
		targetW = 1
	}
	if targetH < 1 {
		targetH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}
