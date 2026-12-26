package internal

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	qualityHLSBandwidthRE  = regexp.MustCompile(`BANDWIDTH=(\d+)`)
	qualityHLSResolutionRE = regexp.MustCompile(`RESOLUTION=(\d+)x(\d+)`)
)

// DefaultStreamQuality is the base default resolution when unspecified ("best"
// picks 1080p/highest available without failing on 720p-only streams).
const DefaultStreamQuality = "best"

// ValidStreamQualities lists supported quality presets in cycling order.
var ValidStreamQualities = []string{"best", "1080p", "720p", "480p", "360p", "worst"}

// NormalizeStreamQuality canonicalizes user input into one of ValidStreamQualities.
func NormalizeStreamQuality(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "best", "max", "highest", "auto":
		return "best"
	case "1080", "1080p", "fhd":
		return "1080p"
	case "720", "720p", "hd":
		return "720p"
	case "480", "480p", "sd":
		return "480p"
	case "360", "360p":
		return "360p"
	case "worst", "min", "lowest":
		return "worst"
	default:
		return DefaultStreamQuality
	}
}

// TargetQualityHeight returns the target vertical pixel height for a preset (0 for best, -1 for worst).
func TargetQualityHeight(quality string) int {
	switch NormalizeStreamQuality(quality) {
	case "1080p":
		return 1080
	case "720p":
		return 720
	case "480p":
		return 480
	case "360p":
		return 360
	case "worst":
		return -1
	default:
		return 0 // "best"
	}
}

// mpvHLSBitrateForQuality returns an optional --hls-bitrate cap used as fallback
// when an HLS master playlist has separate audio renditions and cannot be unwrapped.
func mpvHLSBitrateForQuality(quality string) string {
	switch NormalizeStreamQuality(quality) {
	case "720p":
		return "3000000"
	case "480p":
		return "1500000"
	case "360p":
		return "800000"
	case "worst":
		return "min"
	default:
		return ""
	}
}

type hlsVariantCandidate struct {
	uri       string
	height    int
	bandwidth int
}

// SelectHLSVariantForQuality parses an HLS master playlist and picks the variant
// URL best matching quality ("1080p", "720p", "480p", "360p", "best", "worst").
// Returns ("", false) when the playlist is not a master playlist or has separate
// audio renditions (#EXT-X-MEDIA TYPE=AUDIO) that require keeping the master manifest.
func SelectHLSVariantForQuality(masterURL, body, quality string) (string, bool) {
	if !strings.Contains(body, "#EXT-X-STREAM-INF") {
		return "", false
	}
	// Preserve master manifest when audio or subtitles are delivered in separate renditions.
	if strings.Contains(body, "#EXT-X-MEDIA:") && (strings.Contains(body, "TYPE=AUDIO") || strings.Contains(body, "TYPE=SUBTITLES")) {
		return "", false
	}

	lines := strings.Split(body, "\n")
	var candidates []hlsVariantCandidate
	var pending *hlsVariantCandidate

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			c := &hlsVariantCandidate{}
			if m := qualityHLSBandwidthRE.FindStringSubmatch(line); len(m) == 2 {
				c.bandwidth, _ = strconv.Atoi(m[1])
			}
			if m := qualityHLSResolutionRE.FindStringSubmatch(line); len(m) == 3 {
				c.height, _ = strconv.Atoi(m[2])
			}
			pending = c
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if pending != nil {
			pending.uri = line
			candidates = append(candidates, *pending)
			pending = nil
		}
	}

	if len(candidates) == 0 {
		return "", false
	}

	best := pickHLSVariantCandidate(candidates, quality)
	base, err := url.Parse(masterURL)
	if err != nil {
		return "", false
	}
	ref, err := url.Parse(strings.TrimSpace(best.uri))
	if err != nil {
		return "", false
	}
	return base.ResolveReference(ref).String(), true
}

func pickHLSVariantCandidate(candidates []hlsVariantCandidate, quality string) hlsVariantCandidate {
	target := TargetQualityHeight(quality)

	best := candidates[0]
	for _, c := range candidates[1:] {
		if variantBetterThan(c, best, target) {
			best = c
		}
	}
	return best
}

func variantBetterThan(a, b hlsVariantCandidate, target int) bool {
	switch target {
	case 0: // "best": highest height, then highest bandwidth
		if a.height != b.height {
			return a.height > b.height
		}
		return a.bandwidth > b.bandwidth
	case -1: // "worst": lowest positive height, then lowest positive bandwidth
		if a.height > 0 && b.height > 0 && a.height != b.height {
			return a.height < b.height
		}
		if a.bandwidth > 0 && b.bandwidth > 0 && a.bandwidth != b.bandwidth {
			return a.bandwidth < b.bandwidth
		}
		return false
	default: // Specific height target (e.g. 1080, 720, 480, 360)
		sa := scoreVariantForTarget(a, target)
		sb := scoreVariantForTarget(b, target)
		if sa != sb {
			return sa > sb
		}
		return a.bandwidth > b.bandwidth
	}
}

func scoreVariantForTarget(c hlsVariantCandidate, target int) int {
	if c.height <= 0 {
		return 0
	}
	if c.height == target {
		return 100000
	}
	// Prefer closest resolution at or below target (so 720p target never accidentally picks 1080p when 720p/480p exists).
	if c.height < target {
		return 50000 - (target - c.height)
	}
	// Above target: prefer the smallest resolution above target rather than jumping to 4K.
	return 10000 - (c.height - target)
}

// ResolveHLSLinkForQuality resolves an HLS master link to the variant matching
// quality, falling back transparently to link on any error or non-HLS stream.
// Returns (resolvedLink, usedMasterFallbackBitrate).
func ResolveHLSLinkForQuality(link, referrer, quality string) (string, string) {
	q := NormalizeStreamQuality(quality)
	if q == "best" || !isHTTPStreamLink(link) {
		return link, ""
	}
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !strings.Contains(strings.ToLower(parsed.Path), ".m3u8") {
		return link, ""
	}

	client := &http.Client{Timeout: 4 * time.Second}
	if sharedHTTPClient != nil {
		client.Transport = sharedHTTPClient.Transport
	}
	req, err := http.NewRequest(http.MethodGet, link, nil)
	if err != nil {
		return link, mpvHLSBitrateForQuality(q)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	if strings.TrimSpace(referrer) != "" {
		req.Header.Set("Referer", referrer)
	}

	resp, err := client.Do(req)
	if err != nil {
		return link, mpvHLSBitrateForQuality(q)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return link, mpvHLSBitrateForQuality(q)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return link, mpvHLSBitrateForQuality(q)
	}

	finalMaster := link
	if resp.Request != nil && resp.Request.URL != nil {
		finalMaster = resp.Request.URL.String()
	}
	if variantURL, ok := SelectHLSVariantForQuality(finalMaster, string(body), q); ok {
		return variantURL, ""
	}
	return link, mpvHLSBitrateForQuality(q)
}
