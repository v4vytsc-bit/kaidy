package downloader

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	hlsBandwidthRE  = regexp.MustCompile(`BANDWIDTH=(\d+)`)
	hlsResolutionRE = regexp.MustCompile(`RESOLUTION=(\d+)x(\d+)`)
	hlsKeyMethodRE  = regexp.MustCompile(`METHOD=([A-Za-z0-9-]+)`)
	hlsKeyURIRE     = regexp.MustCompile(`URI="([^"]+)"`)
	hlsKeyIVRE      = regexp.MustCompile(`IV=0[xX]([0-9a-fA-F]+)`)
)

func isHLSURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	lower := strings.ToLower(parsed.Path)
	return strings.HasSuffix(lower, ".m3u8") || strings.Contains(lower, ".m3u8")
}

type hlsKeySpec struct {
	method string
	uri    string
	iv     []byte
}

type hlsSegment struct {
	url string
	seq uint64
	key *hlsKeySpec
}

func downloadHLS(
	ctx context.Context,
	client *http.Client,
	stream ResolvedStream,
	dstMP4Path string,
	quality string,
	useFFmpeg bool,
	waitIfPaused func(context.Context) error,
	onProgress func(progressUpdate),
) (string, error) {
	masterBody, finalMasterURL, err := fetchHLSText(ctx, client, stream, stream.URL)
	if err != nil {
		return "", fmt.Errorf("fetch HLS playlist: %w", err)
	}
	if !strings.Contains(masterBody, "#EXTM3U") {
		return "", fmt.Errorf("invalid HLS manifest (missing #EXTM3U)")
	}

	mediaURL := finalMasterURL
	mediaBody := masterBody
	if strings.Contains(masterBody, "#EXT-X-STREAM-INF") {
		variantURL, err := selectHLSVariantForQuality(finalMasterURL, masterBody, quality)
		if err != nil {
			return "", err
		}
		mediaBody, mediaURL, err = fetchHLSText(ctx, client, stream, variantURL)
		if err != nil {
			return "", fmt.Errorf("fetch HLS media playlist: %w", err)
		}
	}

	segments, err := parseHLSSegments(mediaURL, mediaBody)
	if err != nil {
		return "", err
	}
	if len(segments) == 0 {
		return "", fmt.Errorf("HLS playlist contains no media segments")
	}

	tsPartPath := strings.TrimSuffix(dstMP4Path, filepath.Ext(dstMP4Path)) + ".ts.part"
	out, err := os.Create(tsPartPath)
	if err != nil {
		return "", fmt.Errorf("create HLS temp file: %w", err)
	}
	cleanupTS := true
	defer func() {
		_ = out.Close()
		if cleanupTS {
			_ = os.Remove(tsPartPath)
		}
	}()

	keyCache := make(map[string][]byte)
	var written int64
	startTime := time.Now()
	totalSegs := len(segments)

	for i, seg := range segments {
		if err := waitIfPaused(ctx); err != nil {
			return "", err
		}

		segData, err := fetchHLSBytes(ctx, client, stream, seg.url, 32<<20)
		if err != nil {
			return "", fmt.Errorf("download HLS segment %d/%d: %w", i+1, totalSegs, err)
		}

		if seg.key != nil && strings.EqualFold(seg.key.method, "AES-128") && seg.key.uri != "" {
			keyBytes, ok := keyCache[seg.key.uri]
			if !ok {
				keyBytes, err = fetchHLSBytes(ctx, client, stream, seg.key.uri, 1024)
				if err != nil {
					return "", fmt.Errorf("fetch HLS AES key: %w", err)
				}
				keyCache[seg.key.uri] = keyBytes
			}
			segData, err = decryptAES128CBC(segData, keyBytes, seg.key.iv, seg.seq)
			if err != nil {
				return "", fmt.Errorf("decrypt HLS segment %d: %w", i+1, err)
			}
		}

		if _, err := out.Write(segData); err != nil {
			return "", fmt.Errorf("write HLS segment %d: %w", i+1, err)
		}
		written += int64(len(segData))

		elapsed := time.Since(startTime).Seconds()
		speed := 0.0
		if elapsed > 0 {
			speed = float64(written) / elapsed
		}
		onProgress(progressUpdate{
			percent:   float64(i+1) / float64(totalSegs),
			bytesDone: written,
			totalSize: 0,
			speedBPS:  speed,
		})
	}

	if err := out.Close(); err != nil {
		return "", fmt.Errorf("close HLS temp file: %w", err)
	}

	// Lossless remux to MP4 when ffmpeg is available.
	if useFFmpeg {
		if ffmpegPath, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
			mp4Part := dstMP4Path + ".part"
			cmd := exec.CommandContext(ctx, ffmpegPath,
				"-y", "-loglevel", "error",
				"-i", tsPartPath,
				"-c", "copy",
				"-movflags", "+faststart",
				"-f", "mp4",
				mp4Part,
			)
			if remuxErr := cmd.Run(); remuxErr == nil {
				if renameErr := os.Rename(mp4Part, dstMP4Path); renameErr == nil {
					_ = os.Remove(tsPartPath)
					cleanupTS = false
					return dstMP4Path, nil
				}
			}
			_ = os.Remove(mp4Part)
		}
	}

	// Fallback: save cleanly as .ts without losing downloaded data.
	tsFinal := strings.TrimSuffix(dstMP4Path, filepath.Ext(dstMP4Path)) + ".ts"
	if err := os.Rename(tsPartPath, tsFinal); err != nil {
		return "", fmt.Errorf("finalize HLS file: %w", err)
	}
	cleanupTS = false
	return tsFinal, nil
}

func fetchHLSText(ctx context.Context, client *http.Client, stream ResolvedStream, rawURL string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", err
	}
	applyStreamHeaders(req, stream)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", "", err
	}
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return string(data), finalURL, nil
}

func fetchHLSBytes(ctx context.Context, client *http.Client, stream ResolvedStream, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	applyStreamHeaders(req, stream)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func resolveHLSRelative(baseRaw, refRaw string) (string, error) {
	base, err := url.Parse(baseRaw)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(strings.TrimSpace(refRaw))
	if err != nil {
		return "", err
	}
	return base.ResolveReference(ref).String(), nil
}

type hlsVariant struct {
	uri       string
	height    int
	bandwidth int
}

func targetQualityHeight(quality string) int {
	switch strings.ToLower(strings.TrimSpace(quality)) {
	case "", "1080", "1080p", "fhd":
		return 1080
	case "720", "720p", "hd":
		return 720
	case "480", "480p", "sd":
		return 480
	case "360", "360p":
		return 360
	case "worst", "min", "lowest":
		return -1
	case "best", "max", "highest", "auto":
		return 0
	default:
		return 1080
	}
}

func selectHLSVariantForQuality(masterURL, body, quality string) (string, error) {
	lines := strings.Split(body, "\n")
	var variants []hlsVariant
	var pending *hlsVariant

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			v := &hlsVariant{}
			if m := hlsBandwidthRE.FindStringSubmatch(line); len(m) == 2 {
				v.bandwidth, _ = strconv.Atoi(m[1])
			}
			if m := hlsResolutionRE.FindStringSubmatch(line); len(m) == 3 {
				v.height, _ = strconv.Atoi(m[2])
			}
			pending = v
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if pending != nil {
			pending.uri = line
			variants = append(variants, *pending)
			pending = nil
		}
	}
	if len(variants) == 0 {
		return "", fmt.Errorf("no variant stream found in HLS master playlist")
	}

	target := targetQualityHeight(quality)
	best := variants[0]
	for _, v := range variants[1:] {
		if hlsVariantBetter(v, best, target) {
			best = v
		}
	}
	return resolveHLSRelative(masterURL, best.uri)
}

func hlsVariantBetter(a, b hlsVariant, target int) bool {
	switch target {
	case 0: // best
		if a.height != b.height {
			return a.height > b.height
		}
		return a.bandwidth > b.bandwidth
	case -1: // worst
		if a.height > 0 && b.height > 0 && a.height != b.height {
			return a.height < b.height
		}
		if a.bandwidth > 0 && b.bandwidth > 0 && a.bandwidth != b.bandwidth {
			return a.bandwidth < b.bandwidth
		}
		return false
	default:
		sa := scoreHLSHeight(a.height, target)
		sb := scoreHLSHeight(b.height, target)
		if sa != sb {
			return sa > sb
		}
		return a.bandwidth > b.bandwidth
	}
}

func scoreHLSHeight(h, target int) int {
	if h <= 0 {
		return 0
	}
	if h == target {
		return 100000
	}
	if h < target {
		return 50000 - (target - h)
	}
	return 10000 - (h - target)
}

func parseHLSSegments(mediaURL, body string) ([]hlsSegment, error) {
	lines := strings.Split(body, "\n")
	var seq uint64
	var currentKey *hlsKeySpec
	segments := make([]hlsSegment, 0, 128)

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"))
			if parsed, err := strconv.ParseUint(val, 10, 64); err == nil {
				seq = parsed
			}
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-KEY:") {
			spec := &hlsKeySpec{}
			if m := hlsKeyMethodRE.FindStringSubmatch(line); len(m) == 2 {
				spec.method = m[1]
			}
			if strings.EqualFold(spec.method, "NONE") {
				currentKey = nil
				continue
			}
			if m := hlsKeyURIRE.FindStringSubmatch(line); len(m) == 2 {
				if resolved, err := resolveHLSRelative(mediaURL, m[1]); err == nil {
					spec.uri = resolved
				}
			}
			if m := hlsKeyIVRE.FindStringSubmatch(line); len(m) == 2 {
				hexStr := m[1]
				if len(hexStr)%2 == 1 {
					hexStr = "0" + hexStr
				}
				if decoded, err := hex.DecodeString(hexStr); err == nil {
					iv := make([]byte, 16)
					if len(decoded) >= 16 {
						copy(iv, decoded[len(decoded)-16:])
					} else {
						copy(iv[16-len(decoded):], decoded)
					}
					spec.iv = iv
				}
			}
			currentKey = spec
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		segURL, err := resolveHLSRelative(mediaURL, line)
		if err != nil {
			continue
		}
		var keyCopy *hlsKeySpec
		if currentKey != nil {
			cp := *currentKey
			keyCopy = &cp
		}
		segments = append(segments, hlsSegment{
			url: segURL,
			seq: seq,
			key: keyCopy,
		})
		seq++
	}
	return segments, nil
}

func decryptAES128CBC(ciphertext, key, explicitIV []byte, seq uint64) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("invalid AES-128 key length %d", len(key))
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("invalid AES-CBC payload length %d", len(ciphertext))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, aes.BlockSize)
	if len(explicitIV) == aes.BlockSize {
		copy(iv, explicitIV)
	} else {
		binary.BigEndian.PutUint64(iv[8:], seq)
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)

	// Remove PKCS#7 padding if valid.
	pad := int(plain[len(plain)-1])
	if pad > 0 && pad <= aes.BlockSize && pad <= len(plain) {
		valid := true
		for i := len(plain) - pad; i < len(plain); i++ {
			if int(plain[i]) != pad {
				valid = false
				break
			}
		}
		if valid {
			plain = plain[:len(plain)-pad]
		}
	}
	return plain, nil
}
