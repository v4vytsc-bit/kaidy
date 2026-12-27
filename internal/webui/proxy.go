package webui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	maxProxyEntries  = 1024
	maxManifestBytes = 4 << 20 // 4 MiB
	maxSubtitleBytes = 4 << 20 // 4 MiB
	defaultProxyUA   = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

type proxyEntry struct {
	targetURL string
	referer   string
	userAgent string
	cookie    string
}

// streamProxy is a token-scoped local media/subtitle proxy that only forwards
// URLs explicitly registered by Kaidy's stream resolver (preventing open SSRF)
// and rewrites HLS manifests so segments, keys, and subtitles play cleanly in-browser.
type streamProxy struct {
	mu      sync.RWMutex
	entries map[string]proxyEntry
	byKey   map[string]string
	order   []string
	client  *http.Client
}

func newStreamProxy(client *http.Client) *streamProxy {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &streamProxy{
		entries: make(map[string]proxyEntry, 64),
		byKey:   make(map[string]string, 64),
		order:   make([]string, 0, 64),
		client:  client,
	}
}

func (p *streamProxy) Register(targetURL, referer, userAgent string) string {
	return p.RegisterWithHeaders(targetURL, referer, userAgent, "")
}

func (p *streamProxy) RegisterWithHeaders(targetURL, referer, userAgent, cookie string) string {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return ""
	}
	referer = strings.TrimSpace(referer)
	userAgent = strings.TrimSpace(userAgent)
	cookie = strings.TrimSpace(cookie)
	if userAgent == "" {
		userAgent = defaultProxyUA
	}
	cacheKey := targetURL + "\x00" + referer + "\x00" + userAgent + "\x00" + cookie

	p.mu.Lock()
	defer p.mu.Unlock()
	if existing, ok := p.byKey[cacheKey]; ok {
		return existing
	}

	var raw [16]byte
	_, _ = rand.Read(raw[:])
	tok := hex.EncodeToString(raw[:])

	if len(p.order) >= maxProxyEntries {
		evict := p.order[0]
		p.order = p.order[1:]
		if old, ok := p.entries[evict]; ok {
			delete(p.byKey, old.targetURL+"\x00"+old.referer+"\x00"+old.userAgent+"\x00"+old.cookie)
			delete(p.entries, evict)
		}
	}
	p.entries[tok] = proxyEntry{
		targetURL: targetURL,
		referer:   referer,
		userAgent: userAgent,
		cookie:    cookie,
	}
	p.byKey[cacheKey] = tok
	p.order = append(p.order, tok)
	return tok
}

func (p *streamProxy) lookup(tok string) (proxyEntry, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	e, ok := p.entries[strings.TrimSpace(tok)]
	return e, ok
}

func applyUpstreamHeaders(req *http.Request, e proxyEntry) {
	if e.userAgent != "" {
		req.Header.Set("User-Agent", e.userAgent)
	}
	if e.cookie != "" {
		req.Header.Set("Cookie", e.cookie)
	}
	if e.referer != "" {
		req.Header.Set("Referer", e.referer)
		if u, err := url.Parse(e.referer); err == nil && u.Scheme != "" && u.Host != "" {
			req.Header.Set("Origin", u.Scheme+"://"+u.Host)
		}
	}
}

func isHLSContent(targetURL, contentType string, peek []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "mpegurl") || strings.Contains(ct, "x-mpegurl") {
		return true
	}
	if strings.Contains(strings.ToLower(targetURL), ".m3u8") {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(string(peek)), "#EXTM3U")
}

var hlsAttrURIRe = regexp.MustCompile(`URI="([^"]+)"`)

func (p *streamProxy) rewriteHLSPlaylist(baseURLStr string, body string, e proxyEntry) string {
	baseURL, err := url.Parse(baseURLStr)
	if err != nil {
		return body
	}
	resolveAndProxy := func(rawRef string) string {
		rawRef = strings.TrimSpace(rawRef)
		if rawRef == "" || strings.HasPrefix(rawRef, "data:") {
			return rawRef
		}
		refURL, parseErr := url.Parse(rawRef)
		if parseErr != nil {
			return rawRef
		}
		abs := baseURL.ResolveReference(refURL).String()
		tok := p.RegisterWithHeaders(abs, e.referer, e.userAgent, e.cookie)
		return "/api/proxy/media?tok=" + url.QueryEscape(tok)
	}

	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, rawLine := range lines {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.Contains(trimmed, `URI="`) {
				line = hlsAttrURIRe.ReplaceAllStringFunc(line, func(match string) string {
					sub := hlsAttrURIRe.FindStringSubmatch(match)
					if len(sub) < 2 {
						return match
					}
					return `URI="` + resolveAndProxy(sub[1]) + `"`
				})
			}
			out = append(out, line)
			continue
		}
		out = append(out, resolveAndProxy(trimmed))
	}
	return strings.Join(out, "\n")
}

func looksLikeSubtitleMediaURL(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.Contains(lower, ".vtt") ||
		strings.Contains(lower, ".srt") ||
		strings.Contains(lower, ".ass") ||
		strings.Contains(lower, "sub") ||
		strings.Contains(lower, "caption")
}

func (p *streamProxy) doMediaRequest(r *http.Request, entry proxyEntry) (*http.Response, error) {
	streamClient := &http.Client{Transport: p.client.Transport}
	attempts := []struct {
		sendReferer bool
		sendOrigin  bool
	}{
		{sendReferer: true, sendOrigin: true},
		{sendReferer: true, sendOrigin: false},
		{sendReferer: false, sendOrigin: false},
	}

	var lastResp *http.Response
	for idx, att := range attempts {
		if idx > 0 && entry.referer == "" {
			break
		}
		upReq, err := http.NewRequestWithContext(r.Context(), r.Method, entry.targetURL, nil)
		if err != nil {
			return nil, err
		}
		if entry.userAgent != "" {
			upReq.Header.Set("User-Agent", entry.userAgent)
		}
		if entry.cookie != "" {
			upReq.Header.Set("Cookie", entry.cookie)
		}
		if att.sendReferer && entry.referer != "" {
			upReq.Header.Set("Referer", entry.referer)
			if att.sendOrigin {
				if u, uErr := url.Parse(entry.referer); uErr == nil && u.Scheme != "" && u.Host != "" {
					upReq.Header.Set("Origin", u.Scheme+"://"+u.Host)
				}
			}
		}
		if rng := r.Header.Get("Range"); rng != "" {
			upReq.Header.Set("Range", rng)
		}
		resp, err := streamClient.Do(upReq)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusForbidden || idx == len(attempts)-1 {
			return resp, nil
		}
		resp.Body.Close()
		lastResp = resp
	}
	return lastResp, nil
}

func (p *streamProxy) ServeMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok := r.URL.Query().Get("tok")
	entry, ok := p.lookup(tok)
	if !ok {
		http.Error(w, "unknown or expired stream token", http.StatusNotFound)
		return
	}

	resp, err := p.doMediaRequest(r, entry)
	if err != nil {
		http.Error(w, fmt.Sprintf("upstream stream error: %v", err), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	ctLow := strings.ToLower(ct)
	urlLow := strings.ToLower(entry.targetURL)
	maybeHLS := strings.Contains(urlLow, ".m3u8") ||
		strings.Contains(urlLow, "m3u8") ||
		strings.Contains(urlLow, ".txt") ||
		strings.Contains(ctLow, "mpegurl") ||
		strings.Contains(ctLow, "text/plain") ||
		ctLow == "" ||
		(strings.Contains(ctLow, "octet-stream") && (resp.ContentLength < 0 || resp.ContentLength <= maxManifestBytes))
	if (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) && r.Method == http.MethodGet && maybeHLS {
		// Peek only 64 bytes first so large binary octet-stream MP4s stream directly without buffering 4MB.
		var peekBuf [64]byte
		peekN, peekErr := io.ReadFull(resp.Body, peekBuf[:])
		if peekErr != nil && peekErr != io.EOF && peekErr != io.ErrUnexpectedEOF {
			http.Error(w, "failed reading upstream stream", http.StatusBadGateway)
			return
		}
		peek := peekBuf[:peekN]
		if isHLSContent(entry.targetURL, ct, peek) {
			rest, readErr := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1-int64(len(peek))))
			if readErr != nil {
				http.Error(w, "failed reading upstream playlist", http.StatusBadGateway)
				return
			}
			raw := append(peek, rest...)
			if len(raw) <= maxManifestBytes {
				finalURL := entry.targetURL
				if resp.Request != nil && resp.Request.URL != nil {
					finalURL = resp.Request.URL.String()
				}
				// If a Range header caused a truncated 206 manifest response, re-fetch the complete playlist.
				if resp.StatusCode == http.StatusPartialContent {
					fullReq, fErr := http.NewRequestWithContext(r.Context(), http.MethodGet, finalURL, nil)
					if fErr == nil {
						applyUpstreamHeaders(fullReq, entry)
						if fullResp, doErr := p.client.Do(fullReq); doErr == nil {
							if fullResp.StatusCode == http.StatusOK {
								if fullRaw, rErr := io.ReadAll(io.LimitReader(fullResp.Body, maxManifestBytes+1)); rErr == nil && len(fullRaw) <= maxManifestBytes {
									raw = fullRaw
								}
							}
							fullResp.Body.Close()
						}
					}
				}
				rewritten := p.rewriteHLSPlaylist(finalURL, string(raw), entry)
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, rewritten)
				return
			}
			for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
				if val := resp.Header.Get(hdr); val != "" {
					w.Header().Set(hdr, val)
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(raw)
			_, _ = io.Copy(w, resp.Body)
			return
		}
		for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
			if val := resp.Header.Get(hdr); val != "" {
				w.Header().Set(hdr, val)
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(peek)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if val := resp.Header.Get(hdr); val != "" {
			w.Header().Set(hdr, val)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

var (
	srtTimeRe      = regexp.MustCompile(`(\d{1,2}:\d{2}:\d{2}),(\d{3})`)
	srtShortTimeRe = regexp.MustCompile(`(?m)^(\d{2}:\d{2}),(\d{3})`)
	assTagRe       = regexp.MustCompile(`\{[^}]*\}`)
	assDrawingTag  = regexp.MustCompile(`\\p[1-9]`)
)

// convertSubtitleToVTT converts SubRip (.srt) and SubStation Alpha (.ass/.ssa)
// subtitle files into browser-compatible WebVTT, passing existing WebVTT through.
func convertSubtitleToVTT(raw string) string {
	text := strings.TrimPrefix(raw, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "WEBVTT") {
		return stripVTTTimestampMap(text)
	}
	if strings.Contains(trimmed, "[Events]") || strings.Contains(trimmed, "Dialogue:") || strings.HasPrefix(trimmed, "[Script Info]") {
		if converted := convertASSToVTT(text); converted != "" {
			return converted
		}
	}
	text = srtTimeRe.ReplaceAllStringFunc(text, func(m string) string {
		parts := srtTimeRe.FindStringSubmatch(m)
		if len(parts) < 3 {
			return m
		}
		hms := parts[1]
		if len(hms) == 7 { // H:MM:SS -> 0H:MM:SS
			hms = "0" + hms
		}
		return hms + "." + parts[2]
	})
	text = srtShortTimeRe.ReplaceAllString(text, "00:${1}.${2}")
	return "WEBVTT\n\n" + text
}

// convertSRTToVTT preserves compatibility with existing callers/tests.
func convertSRTToVTT(raw string) string {
	return convertSubtitleToVTT(raw)
}

func stripVTTTimestampMap(vtt string) string {
	if !strings.Contains(vtt, "X-TIMESTAMP-MAP") {
		return vtt
	}
	lines := strings.Split(vtt, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "X-TIMESTAMP-MAP") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func formatASSTime(raw string) string {
	raw = strings.TrimSpace(raw)
	// ASS format: H:MM:SS.cc (centiseconds)
	colonParts := strings.Split(raw, ":")
	if len(colonParts) != 3 {
		return ""
	}
	h := colonParts[0]
	if len(h) == 1 {
		h = "0" + h
	}
	m := colonParts[1]
	if len(m) == 1 {
		m = "0" + m
	}
	secPart := colonParts[2]
	sec, ms := secPart, "000"
	if dot := strings.IndexByte(secPart, '.'); dot >= 0 {
		sec = secPart[:dot]
		frac := secPart[dot+1:]
		for len(frac) < 3 {
			frac += "0"
		}
		ms = frac[:3]
	}
	if len(sec) == 1 {
		sec = "0" + sec
	}
	return h + ":" + m + ":" + sec + "." + ms
}

func convertASSToVTT(raw string) string {
	lines := strings.Split(raw, "\n")
	startIdx, endIdx, textIdx := 1, 2, 9
	fieldCount := 10
	inEvents := false
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	cues := 0

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "[") && strings.HasSuffix(trim, "]") {
			inEvents = strings.EqualFold(trim, "[Events]")
			continue
		}
		if inEvents && strings.HasPrefix(trim, "Format:") {
			cols := strings.Split(strings.TrimPrefix(trim, "Format:"), ",")
			fieldCount = len(cols)
			for i, c := range cols {
				switch strings.ToLower(strings.TrimSpace(c)) {
				case "start":
					startIdx = i
				case "end":
					endIdx = i
				case "text":
					textIdx = i
				}
			}
			continue
		}
		if !strings.HasPrefix(trim, "Dialogue:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(trim, "Dialogue:"))
		cols := strings.SplitN(rest, ",", fieldCount)
		if len(cols) <= textIdx || len(cols) <= startIdx || len(cols) <= endIdx {
			continue
		}
		start := formatASSTime(cols[startIdx])
		end := formatASSTime(cols[endIdx])
		if start == "" || end == "" {
			continue
		}
		body := cols[textIdx]
		// Skip vector drawing lines like {\p1}m 0 0 l 100 100
		isDrawing := false
		for _, tag := range assTagRe.FindAllString(body, -1) {
			if assDrawingTag.MatchString(tag) {
				isDrawing = true
				break
			}
		}
		if isDrawing {
			continue
		}
		body = assTagRe.ReplaceAllString(body, "")
		body = strings.ReplaceAll(body, `\N`, "\n")
		body = strings.ReplaceAll(body, `\n`, "\n")
		body = strings.ReplaceAll(body, `\h`, " ")
		body = strings.TrimSpace(body)
		if body == "" {
			continue
		}
		b.WriteString(start)
		b.WriteString(" --> ")
		b.WriteString(end)
		b.WriteByte('\n')
		b.WriteString(body)
		b.WriteString("\n\n")
		cues++
	}
	if cues == 0 {
		return ""
	}
	return b.String()
}

func (p *streamProxy) ServeSubtitle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	entry, ok := p.lookup(r.URL.Query().Get("tok"))
	if !ok {
		http.Error(w, "unknown or expired subtitle token", http.StatusNotFound)
		return
	}

	// Some subtitle CDNs reject requests carrying an Origin header or provider Referer,
	// while others require the Referer. Try the strictest headers first, then relax.
	attempts := []struct {
		sendReferer bool
		sendOrigin  bool
	}{
		{sendReferer: true, sendOrigin: true},
		{sendReferer: true, sendOrigin: false},
		{sendReferer: false, sendOrigin: false},
	}

	var raw []byte
	lastStatus := 0
	var lastErr error
	fetched := false
	for idx, att := range attempts {
		if idx > 0 && entry.referer == "" {
			break
		}
		upReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, entry.targetURL, nil)
		if err != nil {
			http.Error(w, "invalid subtitle URL", http.StatusBadGateway)
			return
		}
		if entry.userAgent != "" {
			upReq.Header.Set("User-Agent", entry.userAgent)
		}
		if att.sendReferer && entry.referer != "" {
			upReq.Header.Set("Referer", entry.referer)
			if att.sendOrigin {
				if u, uErr := url.Parse(entry.referer); uErr == nil && u.Scheme != "" && u.Host != "" {
					upReq.Header.Set("Origin", u.Scheme+"://"+u.Host)
				}
			}
		}

		resp, err := p.client.Do(upReq)
		if err != nil {
			lastErr = err
			continue
		}
		status := resp.StatusCode
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxSubtitleBytes))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if status >= 200 && status < 300 {
			raw = body
			fetched = true
			break
		}
		lastStatus = status
	}

	if !fetched {
		if lastStatus > 0 {
			http.Error(w, fmt.Sprintf("subtitle upstream status %d", lastStatus), http.StatusBadGateway)
			return
		}
		http.Error(w, fmt.Sprintf("subtitle fetch error: %v", lastErr), http.StatusBadGateway)
		return
	}

	vtt := convertSubtitleToVTT(string(raw))
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, vtt)
}
