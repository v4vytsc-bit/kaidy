//go:build !android

package internal

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
)

const (
	webProbeMaxBodyBytes  = 2 << 20
	webProbeReqTimeout    = 10 * time.Second
	webProbeRequiredAnime = 5
	webProbeMaxCandidates = 8
)

// WebProbeSample summarizes one anime verified during a website source compatibility probe.
type WebProbeSample struct {
	Title    string `json:"title"`
	URL      string `json:"url"`
	Episodes int    `json:"episodes"`
}

// WebProbeResult reports whether a website URL is low-security and scrapable for anime & episodes.
type WebProbeResult struct {
	OK          bool             `json:"ok"`
	URL         string           `json:"url"`
	BaseURL     string           `json:"base_url"`
	Name        string           `json:"name"`
	Reason      string           `json:"reason,omitempty"`
	SearchPath  string           `json:"search_path,omitempty"`
	SearchParam string           `json:"search_param,omitempty"`
	Samples     []WebProbeSample `json:"samples,omitempty"`
}

type webAnimeLink struct {
	Title string
	URL   string
	Cover string
}

type webEpisodeLink struct {
	Number int
	Label  string
	URL    string
}

var (
	reAnchorTag     = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	reFormBlock     = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	reInputTag      = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	reIframeTag     = regexp.MustCompile(`(?is)<iframe\b([^>]*)>`)
	reMediaTag      = regexp.MustCompile(`(?is)<(?:source|video)\b([^>]*)>`)
	rePageHeading   = regexp.MustCompile(`(?is)<(?:title|h[12])\b[^>]*>(.*?)</(?:title|h[12])\s*>`)
	reHTMLTags      = regexp.MustCompile(`(?is)<[^>]+>`)
	reWhitespace    = regexp.MustCompile(`\s+`)
	reAttrHref      = regexp.MustCompile(`(?i)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrSrc       = regexp.MustCompile(`(?i)\b(?:src|data-src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrAction    = regexp.MustCompile(`(?i)\baction\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrName      = regexp.MustCompile(`(?i)\bname\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrType      = regexp.MustCompile(`(?i)\btype\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrDataEp    = regexp.MustCompile(`(?i)\bdata-(?:number|ep|episode)\s*=\s*(?:"([0-9]+)"|'([0-9]+)'|([0-9]+))`)
	reAttrTitle     = regexp.MustCompile(`(?i)\b(?:title|aria-label)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reAttrAlt       = regexp.MustCompile(`(?i)\balt\s*=\s*(?:"([^"]+)"|'([^']+)')`)
	reAttrImgSrc    = regexp.MustCompile(`(?i)\b(?:data-src|data-lazy-src|data-original|src)\s*=\s*(?:"([^"]+)"|'([^']+)')`)
	reImgTag        = regexp.MustCompile(`(?is)<img\b([^>]*)>`)
	reBadgeOnly     = regexp.MustCompile(`(?i)^(?:\d{3,4}p|hd|fhd|uhd|4k|sd|cc|sub|dub|raw|new|hot|ep\.?\s*\d+|\d+:\d+|\s|[/|+·\-•])+$`)
	reNonContent    = regexp.MustCompile(`(?i)\b(?:category\s+hero(?:\s+background)?|hero\s+(?:background|banner|image)|background\s+(?:image|art)|site\s+logo|placeholder\s+(?:image|poster))\s*$`)
	reCodeArtifact  = regexp.MustCompile(`(?i)(?:function\s*\(|=>\s*\{|document\.|window\.|var\s+\w+\s*=|const\s+\w+\s*=|let\s+\w+\s*=)`)
	reEpInURL       = regexp.MustCompile(`(?i)(?:episode[-_/=]?|ep[-_/=])([0-9]{1,4})(?:\b|[/?#._-])`)
	reEpInText      = regexp.MustCompile(`(?i)(?:\bepisode\b|\bep\.?)\s*#?\s*([0-9]{1,4})\b`)
	reDirectMedia   = regexp.MustCompile(`(?i)https?://[^"'\s<>\\]+\.(?:m3u8|mp4)(?:\?[^"'\s<>\\]*)?`)
	reJSFileField   = regexp.MustCompile(`(?i)(?:file|src|url)\s*[:=]\s*["']([^"']+\.(?:m3u8|mp4)[^"']*)["']`)
	reAnimePathHint = regexp.MustCompile(`(?i)/(?:anime|watch|series|category|info|detail|details|show|shows|title|titles|v|a)/`)
	reExcludedPath  = regexp.MustCompile(`(?i)^/(?:login|signin|sign-in|register|signup|sign-up|auth|genre|genres|tag|tags|dmca|privacy|terms|tos|about|contact|schedule|news|blog|user|profile|account|faq|donate|discord|telegram|app|apk|request)/?`)
)

func firstAttrMatch(re *regexp.Regexp, attrs string) string {
	m := re.FindStringSubmatch(attrs)
	for i := 1; i < len(m); i++ {
		if strings.TrimSpace(m[i]) != "" {
			return html.UnescapeString(strings.TrimSpace(m[i]))
		}
	}
	return ""
}

func cleanHTMLText(raw string) string {
	txt := reHTMLTags.ReplaceAllString(raw, " ")
	txt = html.UnescapeString(txt)
	txt = reWhitespace.ReplaceAllString(txt, " ")
	return strings.TrimSpace(txt)
}

func sameWebsiteHost(a, b string) bool {
	ha := strings.TrimPrefix(strings.ToLower(a), "www.")
	hb := strings.TrimPrefix(strings.ToLower(b), "www.")
	if ha == "" || hb == "" {
		return false
	}
	return ha == hb
}

// NormalizeWebSourceURL validates and canonicalizes a user-supplied website URL.
func NormalizeWebSourceURL(raw string) (fullURL string, baseURL string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", fmt.Errorf("website URL is empty")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, parseErr := url.Parse(s)
	if parseErr != nil {
		return "", "", fmt.Errorf("invalid website URL: %w", parseErr)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("only http and https websites are supported")
	}
	if strings.TrimSpace(u.Hostname()) == "" {
		return "", "", fmt.Errorf("website URL must include a domain name")
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	base := &url.URL{Scheme: scheme, Host: u.Host}
	return u.String(), strings.TrimRight(base.String(), "/"), nil
}

// DeriveSourceNameFromURL extracts a clean provider identifier from a website hostname.
func DeriveSourceNameFromURL(rawURL string) string {
	_, base, err := NormalizeWebSourceURL(rawURL)
	if err != nil {
		return "customweb"
	}
	u, err := url.Parse(base)
	if err != nil {
		return "customweb"
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	for _, suf := range []string{".com", ".to", ".tv", ".net", ".org", ".io", ".gg", ".su", ".me", ".watch", ".site", ".xyz", ".anime", ".cc", ".co", ".lol", ".pe"} {
		if strings.HasSuffix(host, suf) && len(host) > len(suf) {
			host = strings.TrimSuffix(host, suf)
			break
		}
	}
	// Strip any remaining short TLD segment if multi-label (e.g. site.co.uk -> site).
	if parts := strings.Split(host, "."); len(parts) > 1 {
		host = parts[0]
	}
	name := NormalizeCustomSourceName(host)
	if name == "" {
		return "customweb"
	}
	if len(name) > 24 {
		name = name[:24]
	}
	return name
}

func detectAntiBotOrBlock(status int, headers http.Header, body string) string {
	lower := strings.ToLower(body)
	if headers != nil {
		if strings.EqualFold(strings.TrimSpace(headers.Get("Cf-Mitigated")), "challenge") {
			return "Protected by Cloudflare / anti-bot challenge (only low-security open sites are supported)"
		}
	}
	if strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "challenge-platform/h/") {
		return "Protected by Cloudflare anti-bot check (only low-security open sites are supported)"
	}
	// Sites may load reCAPTCHA/Turnstile scripts for login or comment forms on open pages.
	// Only treat the page as a CAPTCHA/anti-bot wall when the visible heading itself is a challenge.
	for _, match := range rePageHeading.FindAllStringSubmatch(lower, -1) {
		heading := cleanHTMLText(match[1])
		switch {
		case heading == "just a moment...", heading == "just a moment…", heading == "attention required! | cloudflare":
			return "Protected by Cloudflare anti-bot check (only low-security open sites are supported)"
		case heading == "ddos-guard", heading == "captcha required", strings.Contains(heading, "verify you are human"), strings.Contains(heading, "verify that you are human"):
			return "Protected by CAPTCHA or anti-bot wall (only low-security open sites are supported)"
		}
	}
	switch status {
	case http.StatusUnauthorized:
		return "Website requires login authentication (HTTP 401)"
	case http.StatusForbidden:
		return "Access blocked by website security (HTTP 403)"
	case http.StatusTooManyRequests:
		return "Rate-limited / blocked by website (HTTP 429)"
	case http.StatusServiceUnavailable:
		return "Website blocked requests or unavailable (HTTP 503)"
	}
	if status >= 400 {
		return fmt.Sprintf("Website returned HTTP %d", status)
	}
	return ""
}

func fetchWebHTML(ctx context.Context, client *http.Client, targetURL string) (finalURL string, body string, reason string) {
	if client == nil {
		client = sharedHTTPClient
	}
	if client == nil {
		client = &http.Client{Timeout: webProbeReqTimeout}
	}
	reqCtx, cancel := context.WithTimeout(ctx, webProbeReqTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", fmt.Sprintf("Invalid URL request: %v", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Kaidy/1.1")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", "", "Website timed out while loading"
		}
		return "", "", fmt.Sprintf("Could not reach website: %v", err)
	}
	defer resp.Body.Close()

	rawBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, webProbeMaxBodyBytes))
	if readErr != nil {
		return "", "", fmt.Sprintf("Failed reading website response: %v", readErr)
	}
	htmlStr := string(rawBytes)
	if block := detectAntiBotOrBlock(resp.StatusCode, resp.Header, htmlStr); block != "" {
		return "", "", block
	}
	final := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	return final, htmlStr, ""
}

func resolveSameHostURL(base *url.URL, rawHref string) (string, bool) {
	rawHref = strings.TrimSpace(rawHref)
	if rawHref == "" || strings.HasPrefix(rawHref, "#") {
		return "", false
	}
	lower := strings.ToLower(rawHref)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") {
		return "", false
	}
	ref, err := url.Parse(rawHref)
	if err != nil {
		return "", false
	}
	abs := base.ResolveReference(ref)
	if abs.Scheme != "http" && abs.Scheme != "https" {
		return "", false
	}
	if !sameWebsiteHost(abs.Hostname(), base.Hostname()) {
		return "", false
	}
	abs.Fragment = ""
	return abs.String(), true
}

func discoverSearchForm(baseURL, htmlBody string) (searchPath, searchParam string) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "/search", "keyword"
	}
	for _, fm := range reFormBlock.FindAllStringSubmatch(htmlBody, 12) {
		attrs, inner := fm[1], fm[2]
		action := firstAttrMatch(reAttrAction, attrs)
		var paramCandidate string
		for _, im := range reInputTag.FindAllStringSubmatch(inner, 10) {
			iAttrs := im[1]
			iName := strings.TrimSpace(firstAttrMatch(reAttrName, iAttrs))
			iType := strings.ToLower(strings.TrimSpace(firstAttrMatch(reAttrType, iAttrs)))
			if iName == "" || iType == "hidden" || iType == "submit" || iType == "checkbox" || iType == "radio" {
				continue
			}
			lowerName := strings.ToLower(iName)
			if iType == "search" || lowerName == "keyword" || lowerName == "q" || lowerName == "s" ||
				lowerName == "search" || lowerName == "query" || lowerName == "term" ||
				strings.Contains(strings.ToLower(iAttrs), "search") {
				paramCandidate = iName
				break
			}
		}
		if paramCandidate != "" {
			sp := "/search"
			if action != "" {
				if abs, ok := resolveSameHostURL(base, action); ok {
					if au, err := url.Parse(abs); err == nil && au.Path != "" {
						sp = au.Path
					}
				}
			} else if lowerName := strings.ToLower(paramCandidate); lowerName == "s" {
				sp = "/"
			}
			return sp, paramCandidate
		}
	}
	return "/search", "keyword"
}

func normalizeCatalogTitleKey(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func isLowSignalCardTitle(title string) bool {
	t := strings.TrimSpace(title)
	if len([]rune(t)) < 2 || len([]rune(t)) > 140 {
		return true
	}
	if reBadgeOnly.MatchString(t) || reNonContent.MatchString(t) || reCodeArtifact.MatchString(t) {
		return true
	}
	lower := strings.ToLower(t)
	switch lower {
	case "home", "search", "login", "register", "next", "prev", "more", "view all", "sign in", "sign up", "menu":
		return true
	}
	return false
}

func extractCardCoverURL(base *url.URL, inner string) string {
	for _, im := range reImgTag.FindAllStringSubmatch(inner, 4) {
		raw := strings.TrimSpace(firstAttrMatch(reAttrImgSrc, im[1]))
		if raw == "" || strings.HasPrefix(strings.ToLower(raw), "data:") {
			continue
		}
		if resolved, ok := resolveSameHostURL(base, raw); ok {
			return resolved
		}
		if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return u.String()
		}
	}
	return ""
}

func extractCardImgAlt(inner string) string {
	for _, im := range reImgTag.FindAllStringSubmatch(inner, 4) {
		if alt := cleanHTMLText(firstAttrMatch(reAttrAlt, im[1])); !isLowSignalCardTitle(alt) {
			return alt
		}
	}
	return ""
}

func dedupeWebAnimeLinks(items []webAnimeLink) []webAnimeLink {
	if len(items) <= 1 {
		return items
	}
	out := make([]webAnimeLink, 0, len(items))
	idxByTitle := make(map[string]int, len(items))
	for _, it := range items {
		key := normalizeCatalogTitleKey(it.Title)
		if key == "" {
			continue
		}
		if prevIdx, exists := idxByTitle[key]; exists {
			if out[prevIdx].Cover == "" && it.Cover != "" {
				out[prevIdx].Cover = it.Cover
			}
			continue
		}
		idxByTitle[key] = len(out)
		out = append(out, it)
	}
	return out
}

func extractAnimeCandidates(baseURL, htmlBody string) []webAnimeLink {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil
	}
	byURL := make(map[string]*webAnimeLink)
	var prefOrder []string
	var fallOrder []string

	for _, m := range reAnchorTag.FindAllStringSubmatch(htmlBody, 500) {
		attrs, inner := m[1], m[2]
		href := firstAttrMatch(reAttrHref, attrs)
		absStr, ok := resolveSameHostURL(base, href)
		if !ok {
			continue
		}
		u, err := url.Parse(absStr)
		if err != nil {
			continue
		}
		p := u.Path
		if p == "" || p == "/" || reExcludedPath.MatchString(p) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(p), "/page/") {
			continue
		}
		isEpLink := reEpInURL.MatchString(p+"?"+u.RawQuery) && !reAnimePathHint.MatchString(p)
		if isEpLink {
			continue
		}

		cover := extractCardCoverURL(base, inner)
		title := cleanHTMLText(inner)
		if isLowSignalCardTitle(title) {
			title = extractCardImgAlt(inner)
		}
		if isLowSignalCardTitle(title) {
			title = cleanHTMLText(firstAttrMatch(reAttrTitle, attrs))
		}

		// Split-card merge: if the same URL appears twice (e.g., poster anchor
		// and title anchor), combine both fields instead of dropping the second.
		if existing, seen := byURL[absStr]; seen {
			if existing.Cover == "" && cover != "" {
				existing.Cover = cover
			}
			if isLowSignalCardTitle(existing.Title) && !isLowSignalCardTitle(title) {
				existing.Title = title
			}
			continue
		}

		entry := &webAnimeLink{Title: title, URL: absStr, Cover: cover}
		byURL[absStr] = entry
		if reAnimePathHint.MatchString(p) {
			prefOrder = append(prefOrder, absStr)
		} else if len(strings.Split(strings.Trim(p, "/"), "/")) >= 1 && !strings.HasPrefix(p, "/css") && !strings.HasPrefix(p, "/js") {
			fallOrder = append(fallOrder, absStr)
		}
	}

	collect := func(urls []string) []webAnimeLink {
		out := make([]webAnimeLink, 0, len(urls))
		for _, u := range urls {
			it := byURL[u]
			if it == nil || isLowSignalCardTitle(it.Title) {
				continue
			}
			out = append(out, *it)
		}
		return dedupeWebAnimeLinks(out)
	}

	preferred := collect(prefOrder)
	if len(preferred) >= webProbeRequiredAnime {
		return preferred
	}
	return dedupeWebAnimeLinks(append(preferred, collect(fallOrder)...))
}

func extractEpisodeLinks(baseURL, pageURL, htmlBody string) []webEpisodeLink {
	base, err := url.Parse(pageURL)
	if err != nil {
		base, err = url.Parse(baseURL)
		if err != nil {
			return nil
		}
	}
	byNum := make(map[int]webEpisodeLink)

	for _, m := range reAnchorTag.FindAllStringSubmatch(htmlBody, 600) {
		attrs, inner := m[1], m[2]
		href := firstAttrMatch(reAttrHref, attrs)
		absStr, ok := resolveSameHostURL(base, href)
		if !ok {
			continue
		}
		text := cleanHTMLText(inner)
		epNo := 0
		if dm := reAttrDataEp.FindStringSubmatch(attrs); len(dm) > 0 {
			for i := 1; i < len(dm); i++ {
				if dm[i] != "" {
					epNo, _ = strconv.Atoi(dm[i])
					break
				}
			}
		}
		if epNo <= 0 {
			if em := reEpInURL.FindStringSubmatch(absStr); len(em) > 1 {
				epNo, _ = strconv.Atoi(em[1])
			}
		}
		if epNo <= 0 {
			if tm := reEpInText.FindStringSubmatch(text); len(tm) > 1 {
				epNo, _ = strconv.Atoi(tm[1])
			}
		}
		if epNo <= 0 || epNo > 5000 {
			continue
		}
		if _, exists := byNum[epNo]; !exists {
			byNum[epNo] = webEpisodeLink{
				Number: epNo,
				Label:  strconv.Itoa(epNo),
				URL:    absStr,
			}
		}
	}

	out := make([]webEpisodeLink, 0, len(byNum))
	for _, ep := range byNum {
		out = append(out, ep)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Number < out[j].Number
	})
	return out
}

func extractDirectStreams(pageURL, htmlBody string) []string {
	base, _ := url.Parse(pageURL)
	seen := make(map[string]bool)
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(strings.Trim(raw, `"'`))
		if raw == "" {
			return
		}
		if base != nil {
			if ref, err := url.Parse(raw); err == nil {
				raw = base.ResolveReference(ref).String()
			}
		}
		if !strings.HasPrefix(strings.ToLower(raw), "http://") && !strings.HasPrefix(strings.ToLower(raw), "https://") {
			return
		}
		if !seen[raw] {
			seen[raw] = true
			out = append(out, raw)
		}
	}

	for _, mm := range reMediaTag.FindAllStringSubmatch(htmlBody, 20) {
		src := firstAttrMatch(reAttrSrc, mm[1])
		if src != "" {
			add(src)
		}
	}
	for _, fm := range reJSFileField.FindAllStringSubmatch(htmlBody, 20) {
		add(fm[1])
	}
	for _, dm := range reDirectMedia.FindAllString(htmlBody, 20) {
		add(dm)
	}
	return out
}

func extractFirstIframeURL(pageURL, htmlBody string) string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	for _, m := range reIframeTag.FindAllStringSubmatch(htmlBody, 6) {
		src := firstAttrMatch(reAttrSrc, m[1])
		if src == "" {
			continue
		}
		ref, err := url.Parse(src)
		if err != nil {
			continue
		}
		abs := base.ResolveReference(ref)
		if abs.Scheme == "http" || abs.Scheme == "https" {
			return abs.String()
		}
	}
	return ""
}

func buildSearchURL(baseURL, searchPath, searchParam, query string) string {
	if strings.TrimSpace(searchPath) == "" {
		searchPath = "/search"
	}
	if strings.TrimSpace(searchParam) == "" {
		searchParam = "keyword"
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	base.Path = searchPath
	q := base.Query()
	q.Set(searchParam, query)
	base.RawQuery = q.Encode()
	return base.String()
}

// ProbeWebSource checks whether rawURL is a low-security anime site and verifies
// at least 5 anime entries along with readable episode links.
func ProbeWebSource(ctx context.Context, rawURL string, client *http.Client) WebProbeResult {
	fullURL, baseURL, err := NormalizeWebSourceURL(rawURL)
	res := WebProbeResult{
		URL:     strings.TrimSpace(rawURL),
		BaseURL: baseURL,
		Name:    DeriveSourceNameFromURL(rawURL),
	}
	if err != nil {
		res.Reason = err.Error()
		return res
	}
	res.URL = fullURL

	finalHome, homeHTML, reason := fetchWebHTML(ctx, client, fullURL)
	if reason != "" {
		res.Reason = reason
		return res
	}
	if finalHome != "" {
		if u, uErr := url.Parse(finalHome); uErr == nil && u.Hostname() != "" {
			res.BaseURL = strings.TrimRight((&url.URL{Scheme: u.Scheme, Host: u.Host}).String(), "/")
			res.Name = DeriveSourceNameFromURL(res.BaseURL)
		}
	}

	searchPath, searchParam := discoverSearchForm(res.BaseURL, homeHTML)
	res.SearchPath = searchPath
	res.SearchParam = searchParam

	candidates := extractAnimeCandidates(res.BaseURL, homeHTML)
	if len(candidates) < webProbeRequiredAnime {
		for _, probeQuery := range []string{"a", "naruto"} {
			if ctx.Err() != nil {
				break
			}
			su := buildSearchURL(res.BaseURL, searchPath, searchParam, probeQuery)
			if su == "" {
				continue
			}
			if _, sHTML, sReason := fetchWebHTML(ctx, client, su); sReason == "" {
				more := extractAnimeCandidates(res.BaseURL, sHTML)
				seen := make(map[string]bool, len(candidates))
				for _, c := range candidates {
					seen[c.URL] = true
				}
				for _, c := range more {
					if !seen[c.URL] {
						seen[c.URL] = true
						candidates = append(candidates, c)
					}
				}
				if len(candidates) >= webProbeRequiredAnime {
					break
				}
			}
		}
	}

	if len(candidates) < webProbeRequiredAnime {
		res.Reason = fmt.Sprintf("Found only %d/%d anime links on this website (site may rely on JavaScript rendering or unsupported layout)", len(candidates), webProbeRequiredAnime)
		return res
	}

	limit := len(candidates)
	if limit > webProbeMaxCandidates {
		limit = webProbeMaxCandidates
	}

	var samples []WebProbeSample
	lastFailure := ""
	for i := 0; i < limit && len(samples) < webProbeRequiredAnime; i++ {
		if ctx.Err() != nil {
			res.Reason = "Website testing timed out or was cancelled"
			return res
		}
		cand := candidates[i]
		pFinal, pHTML, pReason := fetchWebHTML(ctx, client, cand.URL)
		if pReason != "" {
			// Immediately stop and surface anti-bot / block errors.
			if strings.Contains(strings.ToLower(pReason), "cloudflare") ||
				strings.Contains(strings.ToLower(pReason), "captcha") ||
				strings.Contains(strings.ToLower(pReason), "anti-bot") ||
				strings.Contains(strings.ToLower(pReason), "403") ||
				strings.Contains(strings.ToLower(pReason), "401") {
				res.Reason = pReason
				return res
			}
			lastFailure = pReason
			continue
		}
		eps := extractEpisodeLinks(res.BaseURL, pFinal, pHTML)
		if len(eps) > 0 {
			samples = append(samples, WebProbeSample{
				Title:    cand.Title,
				URL:      cand.URL,
				Episodes: len(eps),
			})
		}
	}

	if len(samples) < webProbeRequiredAnime {
		if lastFailure != "" && len(samples) == 0 {
			res.Reason = lastFailure
		} else {
			res.Reason = fmt.Sprintf("Could only verify episodes for %d/%d anime on this website", len(samples), webProbeRequiredAnime)
		}
		return res
	}

	res.OK = true
	res.Samples = samples
	return res
}

func (p *customProvider) webHTTPClient() *http.Client {
	if p.httpClient != nil {
		return p.httpClient
	}
	if sharedHTTPClient != nil {
		return sharedHTTPClient
	}
	return &http.Client{Timeout: webProbeReqTimeout}
}

func (p *customProvider) searchWeb(query string) ([]providers.SelectionOption, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("web source %q has empty base_url", p.cfg.Name)
	}
	ctx := context.Background()
	client := p.webHTTPClient()

	sp := p.cfg.SearchPath
	sq := p.cfg.SearchParam
	var candidates []webAnimeLink
	seen := make(map[string]bool)
	addAll := func(list []webAnimeLink) {
		for _, it := range list {
			if !seen[it.URL] {
				seen[it.URL] = true
				candidates = append(candidates, it)
			}
		}
	}

	if su := buildSearchURL(baseURL, sp, sq, query); su != "" {
		if _, body, reason := fetchWebHTML(ctx, client, su); reason == "" {
			addAll(extractAnimeCandidates(baseURL, body))
		}
	}
	if len(candidates) == 0 {
		if _, body, reason := fetchWebHTML(ctx, client, baseURL+"/"); reason == "" {
			qLower := strings.ToLower(strings.TrimSpace(query))
			for _, it := range extractAnimeCandidates(baseURL, body) {
				if qLower == "" || strings.Contains(strings.ToLower(it.Title), qLower) {
					addAll([]webAnimeLink{it})
				}
			}
		} else if len(candidates) == 0 {
			return nil, errors.New(reason)
		}
	}

	candidates = dedupeWebAnimeLinks(candidates)
	opts := make([]providers.SelectionOption, 0, len(candidates))
	for _, c := range candidates {
		opts = append(opts, providers.SelectionOption{
			Key:       c.URL,
			Title:     c.Title,
			Label:     c.Title,
			Thumbnail: c.Cover,
		})
	}
	return opts, nil
}

func (p *customProvider) resolveWebAnimeURL(showID string) string {
	showID = strings.TrimSpace(showID)
	if strings.HasPrefix(showID, "http://") || strings.HasPrefix(showID, "https://") {
		return showID
	}
	baseURL := strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/")
	if strings.HasPrefix(showID, "/") {
		return baseURL + showID
	}
	return baseURL + "/" + showID
}

func (p *customProvider) episodesWeb(showID string) ([]string, error) {
	target := p.resolveWebAnimeURL(showID)
	finalURL, body, reason := fetchWebHTML(context.Background(), p.webHTTPClient(), target)
	if reason != "" {
		return nil, errors.New(reason)
	}
	eps := extractEpisodeLinks(p.cfg.BaseURL, finalURL, body)
	out := make([]string, 0, len(eps))
	for _, ep := range eps {
		out = append(out, ep.Label)
	}
	return out, nil
}

func (p *customProvider) streamWeb(showID string, epNo int) ([]string, error) {
	ctx := context.Background()
	client := p.webHTTPClient()
	animeURL := p.resolveWebAnimeURL(showID)
	finalAnime, animeHTML, reason := fetchWebHTML(ctx, client, animeURL)
	if reason != "" {
		return nil, errors.New(reason)
	}
	eps := extractEpisodeLinks(p.cfg.BaseURL, finalAnime, animeHTML)
	var watchURL string
	for _, ep := range eps {
		if ep.Number == epNo {
			watchURL = ep.URL
			break
		}
	}
	if watchURL == "" {
		return nil, fmt.Errorf("episode %d not found on %s", epNo, p.cfg.Name)
	}

	watchFinal, watchHTML, wReason := fetchWebHTML(ctx, client, watchURL)
	if wReason != "" {
		return nil, errors.New(wReason)
	}
	if streams := extractDirectStreams(watchFinal, watchHTML); len(streams) > 0 {
		return streams, nil
	}
	if iframeURL := extractFirstIframeURL(watchFinal, watchHTML); iframeURL != "" {
		iFinal, iHTML, iReason := fetchWebHTML(ctx, client, iframeURL)
		if iReason == "" {
			if streams := extractDirectStreams(iFinal, iHTML); len(streams) > 0 {
				return streams, nil
			}
		}
	}
	return nil, fmt.Errorf("no direct playable stream found for %s episode %d", p.cfg.Name, epNo)
}
