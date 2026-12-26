//go:build android

package internal

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/tui"
)

const (
	webProbeMaxBodyBytes  = 2 << 20
	webProbeReqTimeout    = 10 * time.Second
	webProbeRequiredAnime = 5
	webProbeMaxCandidates = 8
	// webBrowserUserAgent mirrors a desktop browser: several streaming sites
	// serve a challenge page to branded/custom user agents.
	webBrowserUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	// webResolveBudget keeps one web-source resolve inside the host's 30s
	// stacked-resolve deadline so abandoned work cannot linger in the
	// background after the stack has already moved on.
	webResolveBudget  = 27 * time.Second
	webEpisodesBudget = 20 * time.Second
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
	// Cover is a same-host artwork URL scraped from the catalog card, when
	// the site renders one (18+ and non-anime sites do too).
	Cover string
	// Episodes is the episode total advertised by the card/API, when present.
	// Zero means unknown; callers may resolve it later.
	Episodes int
}

type webEpisodeLink struct {
	Number int
	Label  string
	URL    string
	// Mode records an explicit sub/dub tag found on the episode link
	// (anchor text, title attribute, or URL). Empty means the site does not
	// distinguish translations for that entry.
	Mode string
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
	reAttrHref      = regexp.MustCompile(`(?i)(?:^|\s)href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrSrc       = regexp.MustCompile(`(?i)(?:^|\s)(?:src|data-src)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrAction    = regexp.MustCompile(`(?i)(?:^|\s)action\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrName      = regexp.MustCompile(`(?i)(?:^|\s)name\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrType      = regexp.MustCompile(`(?i)(?:^|\s)type\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrDataEp    = regexp.MustCompile(`(?i)(?:^|\s)data-(?:number|ep|episode)\s*=\s*(?:"([0-9]+)"|'([0-9]+)'|([0-9]+))`)
	reAttrTitle     = regexp.MustCompile(`(?i)(?:^|\s)(?:title|aria-label)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reAttrAlt       = regexp.MustCompile(`(?i)(?:^|\s)alt\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAttrWidth     = regexp.MustCompile(`(?i)(?:^|\s)width\s*=\s*(?:"([0-9]+)"|'([0-9]+)'|([0-9]+))`)
	reAttrHeight    = regexp.MustCompile(`(?i)(?:^|\s)height\s*=\s*(?:"([0-9]+)"|'([0-9]+)'|([0-9]+))`)
	reHeadingTag    = regexp.MustCompile(`(?is)<h[1-6]\b[^>]*>(.*?)</h[1-6]>`)
	reEpInURL       = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:episode[-_/=]?|ep[-_/=])([0-9]{1,4})(?:\b|[/?#._-])`)
	reEpInText      = regexp.MustCompile(`(?i)(?:\bepisode\b|\bep\.?)\s*#?\s*([0-9]{1,4})\b`)
	reSeasonEpText  = regexp.MustCompile(`(?i)\bs[0-9]{1,2}\s*e\.?\s*([0-9]{1,4})\b`)
	reDirectMedia   = regexp.MustCompile(`(?i)https?://[^"'\s<>\\]+\.(?:m3u8|mp4)[^"'\s<>\\]*`)
	reJSFileField   = regexp.MustCompile(`(?i)(?:file|src|url)\s*[:=]\s*["']([^"']+\.(?:m3u8|mp4)[^"']*)["']`)
	reAnimePathHint = regexp.MustCompile(`(?i)/(?:anime|watch|series|category|info|detail|details|show|shows|title|titles|v|a)/`)
	reExcludedPath  = regexp.MustCompile(`(?i)^/(?:login|signin|sign-in|register|signup|sign-up|auth|genre|genres|tag|tags|dmca|privacy|terms|tos|about|contact|schedule|news|blog|user|profile|account|faq|donate|discord|telegram|app|apk|request|porn-maker|pornstar|pornstars|model|models|channel|channels|creator|creators|studio|studios|actor|actors|performer|performers)/?`)
	// JS template artifacts like "getTitle(anime)" leak from SPA shells.
	reJSArtifact = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*\([^()]{0,40}\)$`)
	// Inline script statements occasionally become card text when a thumbnail
	// anchor wraps <script>document.write(...)</script> instead of a title.
	reCodeArtifactTitle = regexp.MustCompile(`(?i)(?:document\.[a-z0-9_$]+\s*\(|window\.[a-z0-9_$]+\s*\(|console\.[a-z0-9_$]+\s*\(|\.replace[a-z0-9_$]*\s*\(|\.innerhtml\b|\.textcontent\b|=>\s*[\{(]|function\s*\([^)]*\)\s*\{|<script\b|;\s*$)`)
	// Exact list/navigation paths: bare anchors pointing here are catalog
	// chrome (a "Filters" link, site title link to /home), not titles.
	reNavListPath = regexp.MustCompile(`(?i)^/(?:search|filter|filters|home|discover|explore|browse|latest|trending|popular|movies|movie|series|tv|tv-shows|shows|anime|donghua|genres?|tags?|categories)/?$`)
	// Prefix variants cover filter/sort URLs like /search/hits/<query> that
	// appear as cards on search pages but are never catalog entries.
	reCatalogNavPrefix = regexp.MustCompile(`(?i)^/(?:search|filter|filters|sort|sorts|tag|tags|category|categories|genre|genres|page|pages|top|latest|trending|popular|random|year|month|week|day)(?:/|$)`)
	// Taxonomy/listing routes are site chrome, not titles: a search result that
	// points at /browse/tags/… or /genre/… would otherwise be offered as a show.
	reTaxonomyPath = regexp.MustCompile(`(?i)^/(?:[a-z0-9_-]+/)?(?:tags?|genres?|categories)(?:/|$)`)
	// /browse subtrees are taxonomy/listing pages on sites that keep video
	// details under a separate route (e.g. /videos/<slug> or /watch/<slug>).
	reBrowseListingPath = regexp.MustCompile(`(?i)^/browse(?:/(?:tags?|genres?|categories|brands?|studios?|seasons?|trending|random|images?|new|latest|popular|recent|top|upcoming|channels?|series|movies?|shows?))?(?:/|$)`)
	// Profile/contest hubs, photo galleries, and community routes are listings
	// or non-playable media, never a title the player can resolve.
	reTaxonomyPrefix = regexp.MustCompile(`(?i)^/(?:albums?|photos?|galleries|gallery|gifs?|contest|contests|contest_hub|collections?|channels?|models?|pornstars?|creators?|studios?|users?|members?|profiles?|community|forums?|blogs?|articles?|help|support|dmca|terms|privacy|about|contact|login|signin|register|signup|premium|pricing|upload)(?:/|$)`)
	// Ad/redirect targets that appear inside catalog grids (image creatives,
	// affiliate hops). They are never titles, even when the creative has
	// artwork that would otherwise satisfy the cross-host card rule.
	reAdURL = regexp.MustCompile(`(?i)(?:[?&](?:creative|clickid|click_id|gclid|fbclid|adid|ad_id|campaign|affiliate|aff)=|/click(?:/|\?|$)|/redirect(?:/|\?|$))`)
	// Opaque UUID landings are ad/click trackers, not catalog detail routes.
	// Real mirror links keep a readable content path (/watch/…, /anime/…).
	reOpaqueIDPath = regexp.MustCompile(`(?i)^/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/?$`)
)

// navTitleWords are generic site-chrome labels: anchors whose text matches
// one of these are navigation, not catalog titles. Kept site-agnostic on
// purpose — user-added sources (18+, western, and similar) share the same chrome.
var navTitleWords = map[string]bool{
	"home": true, "search": true, "login": true, "log in": true, "register": true,
	"sign in": true, "sign up": true, "create account": true, "menu": true,
	"help": true, "help center": true, "next": true, "prev": true, "more": true,
	"view all": true, "movie": true, "movies": true, "tv": true, "tv shows": true,
	"tv series": true, "anime": true, "browse": true, "discover": true,
	"upcoming": true, "latest": true, "latest episodes": true, "trending": true,
	"most popular": true, "settings": true, "eula": true, "cookies": true,
	"cookies policy": true, "privacy": true, "privacy policy": true, "terms": true,
	"terms of service": true, "about": true, "contact": true, "faq": true,
	"dmca": true, "blog": true, "news": true, "schedule": true, "genres": true,
	"genre": true, "categories": true, "category": true, "account": true,
	"watchlist": true, "my list": true, "favorites": true, "support": true,
	"logo": true, "premium": true, "premium membership": true, "index": true,
	"filters": true, "filter": true, "sort": true, "sort by": true,
	"place an advert": true, "advertise": true, "advertise with us": true,
	"sponsor": true, "donate": true, "watch now": true, "watch online": true,
}

// isYearOnlyTitle reports whether the title is just a four-digit year
// (catalog filter labels like "2026", not film titles).
func isYearOnlyTitle(title string) bool {
	if len(title) != 4 {
		return false
	}
	year, err := strconv.Atoi(title)
	if err != nil {
		return false
	}
	return year >= 1900 && year <= 2099
}

func firstAttrMatch(re *regexp.Regexp, attrs string) string {
	m := re.FindStringSubmatch(attrs)
	for i := 1; i < len(m); i++ {
		if strings.TrimSpace(m[i]) != "" {
			return html.UnescapeString(strings.TrimSpace(m[i]))
		}
	}
	return ""
}

// catalogTitleNeedsUpgrade reports whether a candidate title is low quality
// (badge, year, generic action or code) and should yield to a duplicate card's
// real title.
func catalogTitleNeedsUpgrade(title string) bool {
	t := strings.TrimSpace(title)
	if len([]rune(t)) < 2 {
		return true
	}
	low := strings.ToLower(t)
	return isGenericActionTitle(t) || isBadgeOnlyTitle(t) || isYearOnlyTitle(t) ||
		isCodeArtifactTitle(t) || navTitleWords[low]
}

// anchorCoverImage extracts the artwork URL from a catalog anchor's inner
// HTML so generic web sources (including 18+ and non-anime sites) pick up
// cover art the same way built-in providers do.
func anchorCoverImage(inner string, base *url.URL) string {
	for _, m := range catalogImage.FindAllStringSubmatch(inner, 3) {
		if cover := catalogCoverURL(base, m[1]); cover != "" {
			return cover
		}
	}
	return ""
}

func cleanHTMLText(raw string) string {
	txt := reHTMLScriptStyle.ReplaceAllString(raw, " ")
	txt = reHTMLTags.ReplaceAllString(txt, " ")
	txt = html.UnescapeString(txt)
	txt = reWhitespace.ReplaceAllString(txt, " ")
	return strings.TrimSpace(txt)
}

// isCodeArtifactTitle reports whether a recovered title is actually inline
// JavaScript or template code rather than content.
func isCodeArtifactTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return false
	}
	return reJSArtifact.MatchString(t) || reCodeArtifactTitle.MatchString(t)
}

func sameWebsiteHost(a, b string) bool {
	ha := strings.TrimPrefix(strings.ToLower(a), "www.")
	hb := strings.TrimPrefix(strings.ToLower(b), "www.")
	if ha == "" || hb == "" {
		return false
	}
	return ha == hb
}

// webOriginKey returns a canonical scheme://host:port key for strict origin
// comparisons (case-insensitive scheme/host, explicit default ports, trailing
// dot ignored). Callers validate supported schemes first.
func webOriginKey(u *url.URL) string {
	if u == nil {
		return ""
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if scheme == "" || host == "" {
		return ""
	}
	port := strings.TrimSpace(u.Port())
	if port == "" {
		switch scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return scheme + "://" + host + ":" + port
}

func sameWebOrigin(a, b *url.URL) bool {
	ka := webOriginKey(a)
	return ka != "" && ka == webOriginKey(b)
}

// resolveSameOriginURL resolves rawHref against base and accepts it only when
// the resolved URL stays on the base scheme+host+port.
func resolveSameOriginURL(base *url.URL, rawHref string) (string, bool) {
	abs, ok := resolveAnyURL(base, rawHref)
	if !ok {
		return "", false
	}
	parsed, err := url.Parse(abs)
	if err != nil || parsed.User != nil || !sameWebOrigin(base, parsed) {
		return "", false
	}
	return abs, true
}

// sanitizeSearchPathForBase rejects persisted search paths/templates that point
// at another origin (or carry userinfo or unsupported schemes), so stored
// source configs cannot smuggle cross-origin search targets.
func sanitizeSearchPathForBase(baseURL, searchPath string) string {
	searchPath = strings.TrimSpace(searchPath)
	if searchPath == "" {
		return ""
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return ""
	}
	ref, err := url.Parse(searchPath)
	if err != nil {
		return ""
	}
	if ref.User != nil {
		return ""
	}
	if ref.IsAbs() || ref.Host != "" {
		scheme := strings.ToLower(strings.TrimSpace(ref.Scheme))
		if scheme == "" {
			scheme = strings.ToLower(strings.TrimSpace(base.Scheme))
		}
		if scheme != "http" && scheme != "https" {
			return ""
		}
		candidate := &url.URL{Scheme: scheme, Host: ref.Host}
		if !sameWebOrigin(base, candidate) {
			return ""
		}
	}
	return searchPath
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
	if u.User != nil {
		return "", "", fmt.Errorf("website URL must not contain credentials")
	}
	if strings.ContainsAny(u.Host, "\r\n\t ") {
		return "", "", fmt.Errorf("website URL contains invalid host characters")
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	} else if !strings.HasSuffix(u.Path, "/") {
		// A configured website subpath (https://site.example/catalog) is a
		// directory root: fetch it as /catalog/ so relative form/action/card
		// links resolve inside the subpath like they do in a browser.
		u.Path += "/"
	}
	u.RawPath = ""
	basePath := strings.TrimRight(u.Path, "/")
	base := &url.URL{Scheme: scheme, Host: u.Host, Path: basePath}
	return u.String(), strings.TrimRight(base.String(), "/"), nil
}

// webOriginPreservingBasePath updates baseURL to the scheme/host that actually
// answered while keeping a configured subpath (for example a source rooted at
// https://site.example/catalog). Only same-origin hops should update the base;
// mirror relocations use the same helper with the new origin.
func webOriginPreservingBasePath(baseURL, finalURL string) string {
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Host == "" {
		return strings.TrimRight(strings.TrimSpace(baseURL), "/")
	}
	fin, err := url.Parse(strings.TrimSpace(finalURL))
	if err != nil || fin.Host == "" || (fin.Scheme != "http" && fin.Scheme != "https") {
		return strings.TrimRight(base.String(), "/")
	}
	base.Scheme = fin.Scheme
	base.Host = fin.Host
	base.RawQuery = ""
	base.Fragment = ""
	return strings.TrimRight(base.String(), "/")
}

// webResolvePageBase returns the URL relative links on a fetched page should
// be resolved against. The final page URL is authoritative (it carries the
// real subpath); the configured base only fills in when the transport did not
// report one.
func webResolvePageBase(finalURL, baseURL string) string {
	finalURL = strings.TrimSpace(finalURL)
	if strings.HasPrefix(finalURL, "http://") || strings.HasPrefix(finalURL, "https://") {
		return finalURL
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return ""
	}
	return baseURL + "/"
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
	if isReservedCustomSourceName(name) {
		if runes := []rune(name); len(runes) > 20 {
			name = string(runes[:20])
		}
		name += "web"
	}
	if runes := []rune(name); len(runes) > 24 {
		name = string(runes[:24])
	}
	return name
}

func detectAntiBotOrBlock(status int, headers http.Header, body string) string {
	lower := strings.ToLower(body)
	const sourceHelp = ". Use a built-in provider or an authorized API."
	if strings.EqualFold(strings.TrimSpace(headers.Get("Cf-Mitigated")), "challenge") {
		return "Cloudflare returned a browser challenge" + sourceHelp
	}
	if strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "challenge-platform/h/") {
		// Real Cloudflare challenges serve /cdn-cgi/challenge-platform/h/...
		// orchestrate scripts. The bare "challenge-platform" substring also
		// matches the passive JSD beacon (/cdn-cgi/challenge-platform/scripts/
		// jsd/main.js) that ordinary pages embed, so do not match on it alone.
		return "Cloudflare returned a browser challenge" + sourceHelp
	}
	// Sites can load CAPTCHA widgets for login or comments alongside public content.
	// Use the page's visible challenge heading instead of the widget's name.
	for _, match := range rePageHeading.FindAllStringSubmatch(lower, -1) {
		heading := cleanHTMLText(match[1])
		switch {
		case heading == "just a moment...", heading == "just a moment…", heading == "attention required! | cloudflare":
			return "Cloudflare returned a browser challenge" + sourceHelp
		case heading == "ddos-guard", heading == "captcha required", strings.Contains(heading, "verify you are human"), strings.Contains(heading, "verify that you are human"):
			return "Website requires CAPTCHA or browser verification" + sourceHelp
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
	client = safeClientFor(client)
	if client == nil {
		client = getSafeWebHTTPClient()
	}
	reqCtx, cancel := context.WithTimeout(ctx, webProbeReqTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", "", fmt.Sprintf("Invalid URL request: %v", err)
	}
	req.Header.Set("User-Agent", webBrowserUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", "", "Website timed out while loading"
		}
		return "", "", fmt.Sprintf("Could not reach website: %v", err)
	}

	// Some sites link ".html" URLs in their own catalogs but only serve the
	// extensionless form. Retry once without the extension on a bare 404 so
	// catalog links keep working.
	if resp.StatusCode == http.StatusNotFound {
		if alt, ok := withoutHTMLExtension(targetURL); ok {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<12))
			resp.Body.Close()
			retryReq, retryErr := http.NewRequestWithContext(reqCtx, http.MethodGet, alt, nil)
			if retryErr == nil {
				retryReq.Header.Set("User-Agent", webBrowserUserAgent)
				retryReq.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
				retryReq.Header.Set("Accept-Language", "en-US,en;q=0.9")
				resp, retryErr = client.Do(retryReq)
				if retryErr != nil {
					if errors.Is(retryErr, context.DeadlineExceeded) {
						return "", "", "Website timed out while loading"
					}
					return "", "", fmt.Sprintf("Could not reach website: %v", retryErr)
				}
			}
		}
	}

	defer resp.Body.Close()

	rawBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, webProbeMaxBodyBytes+1))
	if readErr != nil {
		return "", "", fmt.Sprintf("Failed reading website response: %v", readErr)
	}
	if len(rawBytes) > webProbeMaxBodyBytes {
		return "", "", fmt.Sprintf("Website response exceeds %d bytes", webProbeMaxBodyBytes)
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

// withoutHTMLExtension returns the URL with a trailing .html/.htm/.shtml
// removed, when it carries one. Some sites link extensioned catalog URLs but
// only serve the bare form; the 404 retry in fetchWebHTML uses this.
func withoutHTMLExtension(rawURL string) (string, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}
	lower := strings.ToLower(u.Path)
	var trimmed string
	switch {
	case strings.HasSuffix(lower, ".html"):
		trimmed = u.Path[:len(u.Path)-len(".html")]
	case strings.HasSuffix(lower, ".shtml"):
		trimmed = u.Path[:len(u.Path)-len(".shtml")]
	case strings.HasSuffix(lower, ".htm"):
		trimmed = u.Path[:len(u.Path)-len(".htm")]
	default:
		return "", false
	}
	if trimmed == "" || trimmed == "/" {
		return "", false
	}
	u.Path = trimmed
	return u.String(), true
}

func resolveSameHostURL(base *url.URL, rawHref string) (string, bool) {
	abs, ok := resolveAnyURL(base, rawHref)
	if !ok {
		return "", false
	}
	parsed, err := url.Parse(abs)
	if err != nil || parsed.User != nil || !sameWebOrigin(base, parsed) {
		return "", false
	}
	return abs, true
}

// isCategoryListingURL reports browse/taxonomy pages that catalog grids also
// link: tag/genre/category routes, query-only category listings such as
// /video?c=28, profile/contest hubs, and photo/gif album galleries. Detail
// pages carry a title id/key instead.
func isCategoryListingURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	p := strings.TrimSuffix(strings.ToLower(u.Path), "/")
	if reTaxonomyPath.MatchString(p) || reTaxonomyPrefix.MatchString(p) || reBrowseListingPath.MatchString(p) {
		return true
	}
	switch p {
	case "/videos", "/photos", "/albums", "/lists":
		return true
	case "/video", "/photo", "/album":
		// A bare singular route is a browse page; when it carries a video
		// key/id it is a detail page and must survive.
		q := u.Query()
		for _, key := range []string{"viewkey", "video_id", "videoid", "vid", "v", "id"} {
			if strings.TrimSpace(q.Get(key)) != "" {
				return false
			}
		}
		return true
	}
	return false
}

// isRootCategorySlug reports one-word root routes that are taxonomy chips
// ("/transgender", "/mature"). Real detail pages either keep a multi-segment
// content path or an id/query; a root slug that only repeats its own title is
// a category listing.
func isRootCategorySlug(u *url.URL, title string) bool {
	if u == nil {
		return false
	}
	p := strings.Trim(u.Path, "/")
	if p == "" || strings.Contains(p, "/") || strings.Contains(p, ".") || strings.TrimSpace(u.RawQuery) != "" {
		return false
	}
	// Hyphenated paths are usually real slugs ("/a-real-title"); single-word
	// root routes are the shape tube sites use for category chips.
	if strings.ContainsAny(p, "-_ ") {
		return false
	}
	for _, r := range p {
		if r >= '0' && r <= '9' {
			return false
		}
	}
	return normalizedSlugText(p) == normalizedSlugText(title)
}

func normalizedSlugText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// resolveAnyURL resolves an href against the page URL regardless of host.
// Callers must decide whether a cross-host target is content (e.g. mirror
// domains) or chrome (social/footer links).
func resolveAnyURL(base *url.URL, rawHref string) (string, bool) {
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
	abs.Fragment = ""
	return abs.String(), true
}

func discoverSearchForm(baseURL, htmlBody string) (searchPath, searchParam string) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "/search", "q"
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
				if abs, ok := resolveSameOriginURL(base, action); ok {
					if au, err := url.Parse(abs); err == nil && au.Path != "" {
						sp = au.Path
						if au.RawQuery != "" {
							sp += "?" + au.RawQuery
						}
					}
				}
			} else if lowerName := strings.ToLower(paramCandidate); lowerName == "s" {
				sp = "/"
			}
			return sp, paramCandidate
		}
	}
	// Schema.org SearchAction templates cover sites whose search box is
	// rendered client-side or lives in a JS app.
	if p, q := discoverSearchFromJSONLD(base, htmlBody); p != "" && q != "" {
		return p, q
	}
	// Client-side search UIs usually expose only a link to their search
	// route in the server-rendered shell. Follow that route and use the
	// common query parameter; rendering will fill in the results.
	if p := discoverSearchPath(base, htmlBody); p != "" {
		return p, "q"
	}
	return "/search", "q"
}

// discoverSearchPath finds a same-host search route linked from the page
// (for example a header icon pointing at /search) when there is no form.
func discoverSearchPath(base *url.URL, htmlBody string) string {
	if base == nil {
		return ""
	}
	for _, mi := range reAnchorTag.FindAllStringSubmatchIndex(htmlBody, 400) {
		href := firstAttrMatch(reAttrHref, htmlBody[mi[2]:mi[3]])
		if href == "" {
			continue
		}
		abs, same := resolveSameOriginURL(base, href)
		if !same {
			continue
		}
		u, err := url.Parse(abs)
		if err != nil {
			continue
		}
		path := strings.ToLower(strings.TrimRight(u.Path, "/"))
		if path == "/search" || strings.HasSuffix(path, "/search") {
			sp := u.Path
			if u.RawQuery != "" {
				sp += "?" + u.RawQuery
			}
			return sp
		}
	}
	return ""
}

// Landing pages sometimes only carry site navigation while the catalog lives
// under a generic /home (or /index, /browse, ...) link. Follow one such
// same-host landing path when the root yields no content cards.
func findLandingPageURL(baseURL, htmlBody string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	trimmedBase := strings.TrimRight(baseURL, "/")
	for _, mi := range reAnchorTag.FindAllStringSubmatchIndex(htmlBody, 400) {
		attrs := htmlBody[mi[2]:mi[3]]
		href := firstAttrMatch(reAttrHref, attrs)
		abs, same := resolveSameHostURL(base, href)
		if !same {
			continue
		}
		u, err := url.Parse(abs)
		if err != nil || u.Path == "" {
			continue
		}
		if !reLandingPath.MatchString(strings.ToLower(u.Path)) {
			continue
		}
		if strings.TrimRight(abs, "/") == trimmedBase && (u.Path == "/" || u.Path == "") {
			continue
		}
		if abs == "" || abs == trimmedBase || abs == trimmedBase+"/" {
			continue
		}
		return abs
	}
	return ""
}

var reLandingPath = regexp.MustCompile(`^/(?:home|index|catalog|browse|movies|series|shows|explore|library)/?$`)

// fetchHomeWithLanding fetches a source's homepage and, when the root has no
// catalog cards, follows its same-host landing/catalog link once.
func (p *customProvider) fetchHomeWithLanding(ctx context.Context, client *http.Client, baseURL string) (string, string, string) {
	trimmedBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	homeURL := trimmedBase + "/"
	finalHome, body, reason := fetchWebHTML(ctx, client, homeURL)
	if reason != "" {
		return finalHome, body, reason
	}
	resolveBase := webResolvePageBase(finalHome, trimmedBase)
	if resolveBase == "" {
		resolveBase = trimmedBase + "/"
	}
	if len(extractAnimeCandidates(resolveBase, body)) < 2 {
		if landing := findLandingPageURL(resolveBase, body); landing != "" {
			if lf, lb, lr := fetchWebHTML(ctx, client, landing); lr == "" && lb != "" {
				return lf, lb, ""
			}
		}
	}
	return finalHome, body, ""
}

var (
	reHTMLScriptStyle = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>`)
	reHTMLTagsPlain   = regexp.MustCompile(`(?s)<[^>]+>`)
	reVisibleDomain   = regexp.MustCompile(`(?i)\b((?:www\.)?[a-z0-9][a-z0-9-]{1,62}\.[a-z]{2,12})\b`)
	// JSON season metadata carrying a usable episode count. A movie page can
	// mention "number_of_episodes": 0 in recommendations; only positive counts
	// mean the current page is a series.
	rePositiveEpisodeCount = regexp.MustCompile(`(?i)"(?:episode_count|number_of_episodes|total_episodes|episodes_count)"\s*:\s*[1-9][0-9]*`)
)

// detectRelocatedSite looks for an explicit "we moved / new address" notice
// in rendered text and returns the new origin when it shares the same site
// label (e.g. example.st -> example.bz). Generic domain migration heuristic;
// bounded to a single follow-up request by the caller.
func detectRelocatedSite(pageURL, htmlBody string) string {
	base, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return ""
	}
	curHost := strings.ToLower(strings.TrimPrefix(base.Hostname(), "www."))
	if curHost == "" {
		return ""
	}
	curLabel := curHost
	if i := strings.Index(curLabel, "."); i > 0 {
		curLabel = curLabel[:i]
	}
	stripped := reHTMLScriptStyle.ReplaceAllString(htmlBody, " ")
	text := htmlUnescapeLite(reHTMLTagsPlain.ReplaceAllString(stripped, " "))
	lower := strings.ToLower(text)
	hasNotice := false
	for _, hint := range []string{"new address", "new domain", "address has changed", "moved to", "we have moved", "relocated", "migrated", "domain has changed", "change of address"} {
		if strings.Contains(lower, hint) {
			hasNotice = true
			break
		}
	}
	if !hasNotice {
		return ""
	}
	for _, m := range reVisibleDomain.FindAllStringSubmatch(text, 30) {
		host := strings.ToLower(strings.TrimPrefix(m[1], "www."))
		if host == "" || host == curHost || strings.HasSuffix(host, "."+curHost) {
			continue
		}
		i := strings.Index(host, ".")
		if i <= 0 || host[:i] != curLabel || i == len(host)-1 {
			continue
		}
		scheme := base.Scheme
		if scheme != "http" && scheme != "https" {
			scheme = "https"
		}
		return scheme + "://" + host
	}
	return ""
}

var (
	reEpisodePathTail      = regexp.MustCompile(`(?i)^(?:episode|ep)[-_.]?\d+(?:\.html?)?$`)
	reEpisodeNumericTail   = regexp.MustCompile(`^\d{1,4}$`)
	reEpisodeSegmentNumber = regexp.MustCompile(`^\d{1,4}$`)
	reSeasonSegment        = regexp.MustCompile(`(?i)^(?:season|s)[-_.]?\d{1,2}$`)
)

// episodeNumberFromURL parses an episode number from a page URL in all the
// common shapes: /ep-3, /episode-3.html, /ep3, /ep7, numeric season/episode
// tails (/show/foo/1/3), and query parameters such as ?episode=7.
func episodeNumberFromURL(rawURL string) int {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return 0
	}
	for key, vals := range u.Query() {
		low := strings.ToLower(strings.TrimSpace(key))
		switch low {
		case "episode", "episodenumber", "episode_number", "ep", "epnum", "ep_no", "e":
			if len(vals) == 0 {
				continue
			}
			if n, err := strconv.Atoi(strings.TrimSpace(vals[0])); err == nil && n > 0 && n <= 5000 {
				return n
			}
		}
	}
	if n := episodeNumberFromPath(rawURL); n > 0 {
		return n
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := len(segments) - 1; i >= 0; i-- {
		seg := strings.TrimSpace(segments[i])
		if seg == "" {
			continue
		}
		if m := reEpisodePathTail.FindStringSubmatch(seg); len(m) > 0 {
			// The regex intentionally only validates; extract digits.
			digits := reDigitRun.FindString(seg)
			if n, err := strconv.Atoi(digits); err == nil && n > 0 && n <= 5000 {
				return n
			}
		}
		// Numeric tail after an explicit episode segment: /show/ep/7.
		if reEpisodeNumericTail.MatchString(seg) && i > 0 {
			prev := strings.ToLower(segments[i-1])
			if prev == "ep" || prev == "episode" {
				if n, err := strconv.Atoi(seg); err == nil && n > 0 && n <= 5000 {
					return n
				}
			}
		}
	}
	if m := reEpInURL.FindStringSubmatch(u.Path); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 5000 {
			return n
		}
	}
	return 0
}

func stripEpisodeQueryParams(u *url.URL) {
	if u == nil || u.RawQuery == "" {
		return
	}
	q := u.Query()
	for key := range q {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "episode", "episodenumber", "episode_number", "ep", "epnum", "ep_no", "e":
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
}

// isEpisodePageURL reports whether the URL itself addresses a single episode
// watch page rather than a show/series page.
func isEpisodePageURL(rawURL string) bool {
	return episodeNumberFromURL(rawURL) > 0
}

// parentShowURL derives the canonical show page from an episode watch URL by
// dropping the trailing episode segment and any season segment. Query-only
// episode URLs (?episode=7) simply drop the query. Returns "" when no safe
// parent can be derived.
func parentShowURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	trimmed := strings.Trim(u.Path, "/")
	if trimmed == "" {
		return ""
	}
	segments := strings.Split(trimmed, "/")
	last := segments[len(segments)-1]
	drop := 0
	switch {
	case reEpisodePathTail.MatchString(last):
		drop = 1
	case reEpisodeNumericTail.MatchString(last):
		if len(segments) < 2 {
			break
		}
		prev := strings.ToLower(segments[len(segments)-2])
		if prev == "ep" || prev == "episode" {
			drop = 2
		} else if len(segments) >= 3 && reEpisodeSegmentNumber.MatchString(segments[len(segments)-2]) {
			drop = 2
		} else if len(segments) >= 2 && reSeasonSegment.MatchString(segments[len(segments)-2]) {
			drop = 2
		}
	}
	if drop == 0 {
		// Query-addressed episode URL: the path itself is the show page.
		if episodeNumberFromURL(rawURL) > 0 && u.RawQuery != "" {
			stripEpisodeQueryParams(u)
			u.Fragment = ""
			return u.String()
		}
		return ""
	}
	if len(segments) <= drop {
		return ""
	}
	segments = segments[:len(segments)-drop]
	if len(segments) > 0 && reSeasonSegment.MatchString(segments[len(segments)-1]) {
		segments = segments[:len(segments)-1]
	}
	if len(segments) == 0 {
		return ""
	}
	u.Path = "/" + strings.Join(segments, "/")
	u.RawPath = ""
	stripEpisodeQueryParams(u)
	u.Fragment = ""
	return u.String()
}

// fetchParentShowPage follows an episode URL back to its parent show page.
// It is used when a catalog/search card linked the latest episode rather than
// the series root: episode lists and playback lookups need the show page.
func fetchParentShowPage(ctx context.Context, client *http.Client, episodeURL string) (finalURL, body string, ok bool) {
	parent := parentShowURL(episodeURL)
	if parent == "" {
		return "", "", false
	}
	parentFinal, parentBody, reason := fetchWebHTML(ctx, client, parent)
	if reason != "" || strings.TrimSpace(parentBody) == "" {
		return "", "", false
	}
	if isEpisodePageURL(parentFinal) {
		return "", "", false
	}
	return parentFinal, parentBody, true
}

func extractAnimeCandidates(baseURL, htmlBody string) []webAnimeLink {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var cards []webAnimeLink // anchors carrying artwork — real content cards
	var plain []webAnimeLink // text-only anchors — nav/category/footer links
	cardIndex := make(map[string]int)
	plainIndex := make(map[string]int)
	ranges := chromeRanges(htmlBody)

	// Some sites render the poster as a sibling <img alt="Title"> instead of
	// inside the anchor; index those by alt text so cards still get artwork.
	imgByAlt := make(map[string]string, 128)
	for _, m := range catalogImage.FindAllStringSubmatch(htmlBody, 400) {
		alt := strings.ToLower(strings.TrimSpace(firstAttrMatch(reAttrAlt, m[1])))
		if alt == "" {
			continue
		}
		if _, ok := imgByAlt[alt]; ok {
			continue
		}
		cover := catalogCoverURL(base, firstAttrMatch(catalogLazySrc, m[1]))
		if cover == "" {
			cover = catalogCoverURL(base, firstAttrMatch(reAttrSrc, m[1]))
		}
		if cover != "" {
			imgByAlt[alt] = cover
		}
	}

	for _, mi := range reAnchorTag.FindAllStringSubmatchIndex(htmlBody, 400) {
		if insideChromeRegion(ranges, mi[0]) {
			continue
		}
		attrs, inner := htmlBody[mi[2]:mi[3]], htmlBody[mi[4]:mi[5]]
		href := firstAttrMatch(reAttrHref, attrs)
		absStr, sameHost := resolveSameHostURL(base, href)
		if !sameHost {
			// Mirror/canonical domains: accept cross-host targets only when
			// the anchor or its card carries artwork — nav/social links do not.
			alt, anyOK := resolveAnyURL(base, href)
			if !anyOK {
				continue
			}
			absStr = alt
		}
		if strings.Contains(strings.ToLower(absStr), "utm_") {
			continue
		}
		u, err := url.Parse(absStr)
		if err != nil {
			continue
		}
		if isCategoryListingURL(u) {
			continue
		}
		p := u.Path
		if !sameHost && (reAdURL.MatchString(absStr) || reOpaqueIDPath.MatchString(p)) {
			// Cross-host artwork is normally a mirror/canonical card. Ad
			// creatives also carry artwork; their creative/click query or
			// opaque UUID landing betrays them.
			continue
		}
		if p == "" || p == "/" || reExcludedPath.MatchString(p) || reCatalogNavPrefix.MatchString(p) || hasBrokenCatalogPath(p) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(p), "/page/") {
			continue
		}
		// Title priority: card heading > poster alt > anchor text > title
		// attribute. Card-grid layouts put the title in an <h3> plus a view
		// count span; raw inner text would concatenate both into noise.
		title := ""
		if hm := reHeadingTag.FindStringSubmatch(inner); len(hm) > 1 {
			title = strings.TrimSpace(cleanHTMLText(hm[1]))
		}
		if len([]rune(title)) < 2 {
			if im := catalogImage.FindStringSubmatch(inner); len(im) > 1 {
				title = strings.TrimSpace(firstAttrMatch(reAttrAlt, im[1]))
			}
		}
		if len([]rune(title)) < 2 {
			title = cleanHTMLText(inner)
		}
		if len([]rune(title)) < 2 || len([]rune(title)) > 140 {
			title = firstAttrMatch(reAttrTitle, attrs)
		}
		cover := anchorCoverImage(inner, base)
		if seen[absStr] && cover != "" {
			// Upgrade artwork even when the duplicate anchor carries no usable
			// title (image-only poster anchors are common).
			if idx, ok := plainIndex[absStr]; ok && plain[idx].Cover == "" {
				plain[idx].Cover = cover
			} else if idx, ok := cardIndex[absStr]; ok && cards[idx].Cover == "" {
				cards[idx].Cover = cover
			}
		}
		// Play buttons and empty icon-only anchors sit beside the real card
		// title/artwork (in a sibling heading, backdrop/logo image alt, etc.).
		if len([]rune(title)) < 2 || isGenericActionTitle(title) {
			if nearTitle, nearCover := nearbyCardMeta(htmlBody, mi[0]); nearTitle != "" {
				title = nearTitle
				if cover == "" && nearCover != "" {
					cover = catalogImageURL(base, nearCover)
				}
			}
		}
		// Quality badges ("1080p", "720p CC") are card chrome, not titles.
		// The same card's title anchor points at the identical URL; recover
		// the real title from it instead of showing the resolution.
		if isBadgeOnlyTitle(title) {
			if sibling := siblingCardTitle(base, htmlBody, mi[0], absStr); sibling != "" {
				title = sibling
			}
		}
		if isRootCategorySlug(u, title) {
			continue
		}
		if len([]rune(title)) < 2 || len([]rune(title)) > 140 || isBadgeOnlyTitle(title) || isNonContentTitle(title) || isCodeArtifactTitle(title) {
			continue
		}
		// Skip bare single-episode links at catalog level when identifying anime entries,
		// unless there are no series links.
		isEpLink := reEpInURL.MatchString(p+"?"+u.RawQuery) && !reAnimePathHint.MatchString(p)
		if isEpLink {
			continue
		}

		if cover == "" {
			cover = imgByAlt[strings.ToLower(title)]
		}
		if navTitleWords[strings.ToLower(title)] {
			continue
		}
		// Card grids often link only a "Get"/"Watch now" button; recover the
		// real title/poster from the sibling heading and image.
		if isGenericActionTitle(title) {
			nearTitle, nearCover := nearbyCardMeta(htmlBody, mi[0])
			if nearTitle == "" {
				continue
			}
			title = nearTitle
			if cover == "" && nearCover != "" {
				cover = catalogImageURL(base, nearCover)
			}
		}
		// JS template artifacts like "getTitle(anime)" leak from SPA shells.
		if isCodeArtifactTitle(title) {
			continue
		}
		// "Some Site Logo" alt labels are branding, not titles.
		if strings.HasSuffix(strings.ToLower(title), " logo") {
			continue
		}
		// Cross-host links with no artwork are social/nav/footer chrome.
		if !sameHost && cover == "" {
			continue
		}
		// Bare year labels ("2026") are catalog filters, not titles — unless
		// the card carries artwork (a film literally named "2012").
		if cover == "" && isYearOnlyTitle(title) {
			continue
		}
		episodes := cardEpisodeTotal(inner)
		if seen[absStr] {
			// Card grids often split one card across two anchors for the same
			// URL: a title-only anchor followed by the poster anchor. Upgrade
			// the existing entry in place instead of dropping its artwork.
			upgrade := func(list []webAnimeLink, idx int) {
				if idx < 0 || idx >= len(list) {
					return
				}
				if list[idx].Cover == "" && cover != "" {
					list[idx].Cover = cover
				}
				if list[idx].Episodes <= 0 && episodes > 0 {
					list[idx].Episodes = episodes
				}
				if catalogTitleNeedsUpgrade(list[idx].Title) && !catalogTitleNeedsUpgrade(title) {
					list[idx].Title = title
				}
			}
			if idx, ok := cardIndex[absStr]; ok {
				upgrade(cards, idx)
			} else if idx, ok := plainIndex[absStr]; ok {
				upgrade(plain, idx)
			}
			continue
		}
		seen[absStr] = true
		item := webAnimeLink{Title: title, URL: absStr, Cover: cover, Episodes: episodes}
		if cover != "" {
			cardIndex[absStr] = len(cards)
			cards = append(cards, item)
		} else if !strings.HasPrefix(p, "/css") && !strings.HasPrefix(p, "/js") && !reNavListPath.MatchString(p) && !reCatalogNavPrefix.MatchString(p) {
			plainIndex[absStr] = len(plain)
			plain = append(plain, item)
		}
	}

	merged := append(append([]webAnimeLink{}, cards...), plain...)
	index := make(map[string]int, len(merged))
	for i, item := range merged {
		index[item.URL] = i
	}
	for _, item := range extractJSONCatalogCandidates(baseURL, htmlBody) {
		if i, ok := index[item.URL]; ok {
			// Embedded JSON frequently carries the poster/real title that the
			// server-rendered anchor omitted; upgrade in place.
			if merged[i].Cover == "" && item.Cover != "" {
				merged[i].Cover = item.Cover
			}
			if merged[i].Episodes <= 0 && item.Episodes > 0 {
				merged[i].Episodes = item.Episodes
			}
			if isGenericActionTitle(merged[i].Title) || merged[i].Title == "" {
				if item.Title != "" {
					merged[i].Title = item.Title
				}
			}
			continue
		}
		index[item.URL] = len(merged)
		merged = append(merged, item)
	}
	return merged
}

// hasBrokenCatalogPath rejects links whose decoded path collapses into an
// empty segment (e.g. "/movie/%2F" → "/movie//"). Some search templates emit
// such placeholder cards; clicking them never reaches a title.
func hasBrokenCatalogPath(p string) bool {
	decoded, err := url.PathUnescape(p)
	if err != nil {
		return true
	}
	return strings.Contains(decoded, "//")
}

// isSiteBrandTitle reports a card whose label is the site's own brand (a
// placeholder card or header logo picked up as a title), not a catalog entry.
func isSiteBrandTitle(title, baseURL string) bool {
	norm := normalizeCatalogTitleKey(title)
	if norm == "" {
		return false
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "" {
		return false
	}
	if norm == normalizeCatalogTitleKey(host) {
		return true
	}
	return norm == normalizeCatalogTitleKey(strings.Split(host, ".")[0])
}

func extractEpisodeLinks(baseURL, pageURL, htmlBody string) []webEpisodeLink {
	base, err := url.Parse(pageURL)
	if err != nil {
		base, err = url.Parse(baseURL)
		if err != nil {
			return nil
		}
	}
	// Keep the first link per episode number, but allow a separate entry per
	// explicit translation when the site tags sub/dub variants of the same
	// episode (common on multi-language streaming sites).
	type entryKey struct {
		num  int
		mode string
	}
	byKey := make(map[entryKey]bool)

	var links []webEpisodeLink
	ranges := chromeRanges(htmlBody)
	for _, mi := range reAnchorTag.FindAllStringSubmatchIndex(htmlBody, 600) {
		if insideChromeRegion(ranges, mi[0]) {
			continue
		}
		attrs, inner := htmlBody[mi[2]:mi[3]], htmlBody[mi[4]:mi[5]]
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
			epNo = episodeNumberFromURL(absStr)
		}
		if epNo <= 0 {
			if tm := reEpInText.FindStringSubmatch(text); len(tm) > 1 {
				epNo, _ = strconv.Atoi(tm[1])
			}
		}
		if epNo <= 0 {
			// "S1 E2" / "S01E02" style labels (many western sites).
			if sm := reSeasonEpText.FindStringSubmatch(text); len(sm) > 1 {
				epNo, _ = strconv.Atoi(sm[1])
			}
		}
		if epNo <= 0 || epNo > 5000 {
			continue
		}
		mode := detectEpisodeMode(text, attrs, absStr)
		key := entryKey{num: epNo, mode: mode}
		if byKey[key] {
			continue
		}
		byKey[key] = true
		links = append(links, webEpisodeLink{
			Number: epNo,
			Label:  strconv.Itoa(epNo),
			URL:    absStr,
			Mode:   mode,
		})
	}

	// SPA sites often keep the episode list in embedded JSON or a
	// <select> picker instead of anchors; merge those in.
	links = mergeEpisodeLinks(links, append(
		extractJSONEpisodeLinks(baseURL, pageURL, htmlBody),
		extractOptionEpisodes(pageURL, htmlBody)...,
	))
	return links
}

// episodeNumberFromPath recognizes season/episode path tails such as
// /show/<slug>/1/4 or /watch/show/<slug>/1/4. Both trailing segments must be
// small numbers; that keeps numeric show/movie ids from being mistaken for an
// episode. Returns 0 when the path does not match.
func episodeNumberFromPath(rawURL string) int {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) < 2 {
		return 0
	}
	ep, epErr := strconv.Atoi(segments[len(segments)-1])
	season, seasonErr := strconv.Atoi(segments[len(segments)-2])
	if epErr != nil || seasonErr != nil || ep <= 0 || ep > 2000 || season <= 0 || season > 100 {
		return 0
	}
	return ep
}

var (
	reEpisodeDubMarker  = regexp.MustCompile(`(?i)(?:\bdub\b|\bdubbed\b|(?:^|[^a-z])dub(?:$|[^a-z])|[?&]dub=1|[-/]dub(?:[-/_.?&]|$))`)
	reEpisodeSubMarker  = regexp.MustCompile(`(?i)(?:\bsub\b|\bsubbed\b|(?:^|[^a-z])sub(?:$|[^a-z])|[?&]sub=1|[-/]sub(?:[-/_.?&]|$))`)
	reEpisodeTitleAttr  = regexp.MustCompile(`(?is)\btitle\s*=\s*"([^"]*)"`)
	reEpisodeTitleAttr2 = regexp.MustCompile(`(?is)\btitle\s*=\s*'([^']*)'`)
)

// detectEpisodeMode inspects the anchor text, title attribute, and href for an
// explicit translation tag so generic web sources can expose sub and dub lists
// independently ("auto adapt to sub n dub"). Returns "" when untagged.
func detectEpisodeMode(text, attrs, href string) string {
	probe := text + " " + href
	if m := reEpisodeTitleAttr.FindStringSubmatch(attrs); len(m) > 1 {
		probe += " " + m[1]
	} else if m := reEpisodeTitleAttr2.FindStringSubmatch(attrs); len(m) > 1 {
		probe += " " + m[1]
	}
	if reEpisodeDubMarker.MatchString(probe) {
		return "dub"
	}
	if reEpisodeSubMarker.MatchString(probe) {
		return "sub"
	}
	return ""
}

// episodeLinksForMode filters episode links for the requested translation.
// Sites without any tags serve every link in both modes; sites that tag some
// entries keep tagged matches plus untagged fallbacks so playback never dead-ends.
func episodeLinksForMode(links []webEpisodeLink, mode string) []webEpisodeLink {
	tagged := false
	for _, l := range links {
		if l.Mode != "" {
			tagged = true
			break
		}
	}
	if !tagged || mode == "" {
		return links
	}
	out := make([]webEpisodeLink, 0, len(links))
	for _, l := range links {
		if l.Mode == "" || l.Mode == mode {
			out = append(out, l)
		}
	}
	return out
}

// extractDirectStreams pulls playable media URLs out of a page, including the
// escaped/encoded forms players use in their config blobs.
func extractDirectStreams(pageURL, htmlBody string) []string {
	return extractScriptStreams(pageURL, htmlBody)
}

// extractFirstIframeURL returns the first embed URL on a page. Prefer
// extractIframeURLs when multiple players/embeds may exist.
func extractFirstIframeURL(pageURL, htmlBody string) string {
	if urls := extractIframeURLs(pageURL, htmlBody); len(urls) > 0 {
		return urls[0]
	}
	return ""
}

func buildSearchURL(baseURL, searchPath, searchParam, query string) string {
	if strings.TrimSpace(searchPath) == "" {
		searchPath = "/search"
	}
	if strings.TrimSpace(searchParam) == "" {
		searchParam = "q"
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return ""
	}
	rawTarget := strings.TrimSpace(searchPath)
	hasTemplate := strings.Contains(rawTarget, "{")
	// Path/query-templated search URLs ("/search/{keyword}.html" or
	// "/search?type=anime&q={query}") discovered from JSON-LD or forms
	// substitute the query before URL parsing: net/url percent-encodes braces.
	if hasTemplate {
		// Path placeholders escape as path segments; query placeholders must
		// use query escaping or "&", "+", "=" and ";" inside the user's query
		// would split/alter query parameters.
		pathPart, queryPart := rawTarget, ""
		hasQuery := false
		if idx := strings.Index(rawTarget, "?"); idx >= 0 {
			pathPart, queryPart, hasQuery = rawTarget[:idx], rawTarget[idx+1:], true
		}
		pathPart = reURLPlaceholder.ReplaceAllStringFunc(pathPart, func(string) string {
			return url.PathEscape(query)
		})
		queryPart = reURLPlaceholder.ReplaceAllStringFunc(queryPart, func(string) string {
			return url.QueryEscape(query)
		})
		rawTarget = pathPart
		if hasQuery {
			rawTarget += "?" + queryPart
		}
	}
	ref, err := url.Parse(rawTarget)
	if err != nil {
		return ""
	}
	target := base.ResolveReference(ref)
	if target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") || target.User != nil {
		return ""
	}
	if !sameWebOrigin(base, target) {
		return ""
	}
	q := target.Query()
	if !hasTemplate {
		q.Set(searchParam, query)
	}
	target.RawQuery = q.Encode()
	target.Fragment = ""
	return target.String()
}

// ProbeWebSource checks website access and optionally verifies five anime episode lists.
// ProbeWebSource checks whether rawURL is a scrapable anime website (compat wrapper).
func ProbeWebSource(ctx context.Context, rawURL string, client *http.Client) WebProbeResult {
	return probeWebSourceWithVerify(ctx, rawURL, client, true)
}

func probeWebSourceWithVerify(ctx context.Context, rawURL string, client *http.Client, verifyEpisodes bool) WebProbeResult {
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
			res.BaseURL = webOriginPreservingBasePath(res.BaseURL, finalHome)
			res.Name = DeriveSourceNameFromURL(res.BaseURL)
		}
	}
	homeBase := webResolvePageBase(finalHome, res.BaseURL)

	searchPath, searchParam := discoverSearchForm(homeBase, homeHTML)
	searchPath = sanitizeSearchPathForBase(res.BaseURL, searchPath)
	res.SearchPath = searchPath
	res.SearchParam = searchParam
	if !verifyEpisodes {
		res.OK = true
		return res
	}

	candidates := extractAnimeCandidates(homeBase, homeHTML)
	if len(candidates) < webProbeRequiredAnime {
		for _, probeQuery := range []string{"a", "naruto"} {
			if ctx.Err() != nil {
				break
			}
			su := buildSearchURL(res.BaseURL, searchPath, searchParam, probeQuery)
			if su == "" {
				continue
			}
			if sFinal, sHTML, sReason := fetchWebHTML(ctx, client, su); sReason == "" {
				if sFinal != "" {
					res.BaseURL = webOriginPreservingBasePath(res.BaseURL, sFinal)
				}
				more := extractAnimeCandidates(webResolvePageBase(sFinal, res.BaseURL), sHTML)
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
		epCount := len(eps)
		if epCount == 0 && singleVideoPage(pFinal, pHTML) {
			// Same rule as episodesWeb: a page that carries a stream or embed
			// directly is itself the player (movies, clip sites) — it verifies
			// as one episode so the add gate matches playback behavior.
			epCount = 1
		}
		if epCount > 0 {
			samples = append(samples, WebProbeSample{
				Title:    cand.Title,
				URL:      cand.URL,
				Episodes: epCount,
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
		return safeClientFor(sharedHTTPClient)
	}
	return httpClientWithTimeout(webProbeReqTimeout)
}

// usesProductionHTTPClient reports whether this provider will perform real
// network requests, as opposed to an offline test fixture with an injected
// client. Production stream resolution applies the public-network host check
// to URLs extracted from remote pages before handing them to mpv.
func (p *customProvider) usesProductionHTTPClient() bool {
	if p.httpClient != nil {
		return isProductionSharedClient(p.httpClient) || (safeWebHTTPClient != nil && p.httpClient == safeWebHTTPClient)
	}
	return sharedHTTPClient == nil || isProductionSharedClient(sharedHTTPClient)
}

// filterPublicWebStreamLinks drops extracted stream URLs whose host is
// private/local or resolves into private/local address space. Non-production
// fixture clients bypass this in streamWebWithRefs so offline tests can use
// reserved .example hosts and loopback servers.
func filterPublicWebStreamLinks(links []string, refs map[string]string) ([]string, map[string]string) {
	if len(links) == 0 {
		return links, refs
	}
	kept := make([]string, 0, len(links))
	var keptRefs map[string]string
	for _, link := range links {
		if err := validatePublicStreamTarget(link); err != nil {
			continue
		}
		kept = append(kept, link)
		if refs != nil {
			if ref, ok := refs[link]; ok {
				if keptRefs == nil {
					keptRefs = make(map[string]string, len(links))
				}
				keptRefs[link] = ref
			}
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	return kept, keptRefs
}

func (p *customProvider) searchWeb(query string) ([]providers.SelectionOption, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("web source %q has empty base_url", p.cfg.Name)
	}
	ctx := context.Background()
	client := p.webHTTPClient()

	sp := sanitizeSearchPathForBase(baseURL, p.cfg.SearchPath)
	sq := strings.TrimSpace(p.cfg.SearchParam)
	var homeFinal, homeBody, lastReason string
	homeLoaded := false
	var candidates []webAnimeLink
	seen := make(map[string]bool)
	seenTitles := make(map[string]bool)
	addAll := func(list []webAnimeLink) {
		for _, it := range list {
			parsed, pErr := url.Parse(it.URL)
			if pErr != nil || parsed.Host == "" || hasBrokenCatalogPath(parsed.Path) {
				continue
			}
			if reTaxonomyPath.MatchString(strings.TrimSuffix(parsed.Path, "/")) || isCategoryListingURL(parsed) || isRootCategorySlug(parsed, it.Title) || isNonContentTitle(it.Title) || isCodeArtifactTitle(it.Title) {
				continue
			}
			if isSiteBrandTitle(it.Title, baseURL) {
				continue
			}
			titleKey := strings.Join(normalizedSearchFields(it.Title), " ")
			if titleKey != "" && seenTitles[titleKey] {
				continue
			}
			if !seen[it.URL] {
				seen[it.URL] = true
				seenTitles[titleKey] = true
				candidates = append(candidates, it)
			}
		}
	}
	fetchHome := func() bool {
		final, body, reason := p.fetchHomeWithLanding(ctx, client, baseURL)
		if reason != "" {
			lastReason = reason
			return false
		}
		homeFinal, homeBody = final, body
		homeLoaded = true
		if final != "" {
			baseURL = webOriginPreservingBasePath(baseURL, final)
		}
		return true
	}
	homePageBase := func() string {
		return webResolvePageBase(homeFinal, baseURL)
	}
	if sp == "" && sq == "" {
		// Older/manual source entries may not carry a discovered search form;
		// learn it from the homepage (following a landing catalog link if
		// the root is just navigation chrome).
		if fetchHome() {
			sp, sq = discoverSearchForm(homePageBase(), homeBody)
			sp = sanitizeSearchPathForBase(baseURL, sp)
		}
	}
	if strings.TrimRight(sp, "/") == "/search" && sq == "keyword" {
		// Legacy probes guessed "keyword" when no form was found. Re-discover
		// from the homepage instead of blindly rewriting configured sources:
		// a real form that declares name=keyword keeps working, while old
		// probes migrate to whatever the site actually exposes (usually ?q=).
		if !homeLoaded {
			fetchHome()
		}
		if homeLoaded {
			if dsp, dsq := discoverSearchForm(homePageBase(), homeBody); dsp != "" && dsq != "" {
				sp, sq = sanitizeSearchPathForBase(baseURL, dsp), dsq
			}
		}
	}
	if sp == "" {
		sp = "/search"
	}
	if sq == "" {
		sq = "q"
	}

	if su := buildSearchURL(baseURL, sp, sq, query); su != "" {
		if finalSearch, body, reason := fetchWebHTML(ctx, client, su); reason == "" {
			// Sites that hop domains (mirrors, TLD moves) emit absolute links
			// on the domain that answered; resolve against that page, not the
			// stale configured base, or same-host filtering drops them all.
			if finalSearch != "" {
				baseURL = webOriginPreservingBasePath(baseURL, finalSearch)
			}
			searchBase := webResolvePageBase(finalSearch, baseURL)
			addAll(extractAnimeCandidates(searchBase, body))
		} else {
			lastReason = reason
		}
	}
	var renderedHTML, renderedBase string
	if len(candidates) == 0 && webReasonWorthRender(lastReason) {
		// JS-rendered catalogs/search pages (and anti-bot challenge pages)
		// only expose results after scripts run; render once in a real
		// headless browser and extract from the settled DOM.
		target := buildSearchURL(baseURL, sp, sq, query)
		if target == "" {
			target = baseURL + "/"
		}
		if res := renderWebFallback(ctx, target, webRenderOptions{
			CaptureHTML: true,
			CaptureJSON: true,
			DialogCards: true,
			Budget:      13 * time.Second,
			Settle:      5 * time.Second,
		}); res.HTML != "" || len(res.JSON) > 0 {
			if res.URL != "" && strings.HasPrefix(res.URL, "http") {
				baseURL = webOriginPreservingBasePath(baseURL, res.URL)
			}
			rBase := webResolvePageBase(res.URL, baseURL)
			addAll(extractRenderedJSONCandidates(rBase, homeBody+"\n"+res.HTML, res.JSON))
			addAll(extractAnimeCandidates(rBase, res.HTML))
			renderedHTML, renderedBase = res.HTML, rBase
			lastReason = "" // render succeeded; empty result is not a fetch error
		} else if lastReason == "" {
			lastReason = "headless render returned no content"
		}
	}
	if len(candidates) == 0 && renderedHTML != "" {
		if relocated := detectRelocatedSite(renderedBase, renderedHTML); relocated != "" {
			// The site announced a new domain (often a different TLD) in the
			// rendered notice; try the announced origin once while preserving
			// any configured base path.
			relocatedBase := webOriginPreservingBasePath(baseURL, relocated)
			relocatedHome := relocatedBase + "/"
			var rBase = relocatedHome
			var rHTML string
			if rf, rb, rr := fetchWebHTML(ctx, client, relocatedHome); rr == "" {
				if rf != "" {
					relocatedBase = webOriginPreservingBasePath(relocatedBase, rf)
				}
				rBase = webResolvePageBase(rf, relocatedBase)
				rHTML = rb
				addAll(extractAnimeCandidates(rBase, rHTML))
			}
			if len(candidates) == 0 {
				if res := renderWebFallback(ctx, relocatedHome, webRenderOptions{CaptureHTML: true}); res.HTML != "" {
					if res.URL != "" && strings.HasPrefix(res.URL, "http") {
						relocatedBase = webOriginPreservingBasePath(relocatedBase, res.URL)
					}
					rBase = webResolvePageBase(res.URL, relocatedBase)
					rHTML = res.HTML
					addAll(extractAnimeCandidates(rBase, rHTML))
				}
			}
			if len(candidates) > 0 {
				baseURL = relocatedBase
				lastReason = ""
			}
		}
	}

	if len(candidates) == 0 {
		// Last-resort fallback for sites whose search route is unusable:
		// reuse the homepage fetched for search-form discovery (or fetch it
		// once) and keep only titles matching the query.
		if homeBody == "" {
			fetchHome()
		}
		if homeBody != "" {
			if homeFinal != "" && strings.HasPrefix(homeFinal, "http") {
				baseURL = webOriginPreservingBasePath(baseURL, homeFinal)
			}
			homeBase := webResolvePageBase(homeFinal, baseURL)
			qLower := strings.ToLower(strings.TrimSpace(query))
			for _, it := range extractAnimeCandidates(homeBase, homeBody) {
				if qLower == "" || strings.Contains(strings.ToLower(it.Title), qLower) {
					addAll([]webAnimeLink{it})
				}
			}
		}
	}

	// Search pages often append related/recommended sliders below the real
	// results; keep query matches when there are any. This applies to static
	// and rendered pages alike, while leaving localized/translated result sets
	// untouched when none of their titles match the query tokens.
	candidates = preferSearchMatches(candidates, query)

	// JS-only sites render no artwork in HTML; their catalog JSON may still
	// carry posters. Match by title so picker results keep thumbnails.
	if len(candidates) > 0 && !anyCandidateCover(candidates) {
		enrichCoversFromSpaJSON(ctx, client, baseURL, len(candidates),
			func(i int) string { return candidates[i].Title },
			func(i int, cover string) { candidates[i].Cover = cover })
	}

	opts := make([]providers.SelectionOption, 0, len(candidates))
	for _, c := range candidates {
		opts = append(opts, providers.SelectionOption{
			Key:       c.URL,
			Title:     c.Title,
			Label:     c.Title,
			Thumbnail: c.Cover,
		})
	}
	if len(opts) == 0 && lastReason != "" {
		return nil, fmt.Errorf("%s search failed: %s", p.cfg.Name, lastReason)
	}
	return opts, nil
}

func anyCandidateCover(list []webAnimeLink) bool {
	for _, c := range list {
		if c.Cover != "" {
			return true
		}
	}
	return false
}

// searchStopWords are romanization/English connectors that add no signal when
// matching a query against a result title.
var searchStopWords = map[string]bool{
	"the": true, "a": true, "an": true, "of": true, "and": true, "or": true,
	"to": true, "in": true, "on": true, "for": true, "with": true,
	"no": true, "wa": true, "ga": true, "ni": true, "de": true,
	"e": true, "o": true, "wo": true,
}

func normalizedSearchFields(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func searchQueryTokens(query string) []string {
	fields := normalizedSearchFields(query)
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		if len([]rune(field)) < 2 || searchStopWords[field] {
			continue
		}
		tokens = append(tokens, field)
	}
	if len(tokens) == 0 {
		for _, field := range fields {
			if field != "" {
				tokens = append(tokens, field)
			}
		}
	}
	return tokens
}

func candidateMatchesSearch(title, rawURL, query string) bool {
	tokens := searchQueryTokens(query)
	if len(tokens) == 0 {
		return true
	}
	fields := normalizedSearchFields(title)
	if u, err := url.Parse(rawURL); err == nil {
		if decoded, err := url.PathUnescape(u.Path); err == nil {
			fields = append(fields, normalizedSearchFields(decoded)...)
		} else {
			fields = append(fields, normalizedSearchFields(u.Path)...)
		}
	}
	for _, token := range tokens {
		found := false
		for _, field := range fields {
			if field == token || strings.Contains(field, token) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// preferSearchMatches drops related/recommended cards when the page also
// produced at least one real query match. If nothing matches, the candidates
// are left alone so localized/translated result sets still surface.
func preferSearchMatches(list []webAnimeLink, query string) []webAnimeLink {
	if len(list) < 2 || strings.TrimSpace(query) == "" {
		return list
	}
	matched := make([]webAnimeLink, 0, len(list))
	for _, item := range list {
		if candidateMatchesSearch(item.Title, item.URL, query) {
			matched = append(matched, item)
		}
	}
	if len(matched) == 0 {
		return list
	}
	return matched
}

func (p *customProvider) resolveWebAnimeURL(showID string) string {
	showID = strings.TrimSpace(showID)
	if showID == "" {
		return ""
	}
	baseURL := strings.TrimRight(strings.TrimSpace(p.cfg.BaseURL), "/")
	var candidate string
	if strings.HasPrefix(showID, "http://") || strings.HasPrefix(showID, "https://") {
		candidate = showID
	} else if strings.HasPrefix(showID, "/") {
		candidate = baseURL + showID
	} else {
		candidate = baseURL + "/" + showID
	}
	resolved, ok := p.ShowIDFromURL(candidate)
	if !ok {
		return ""
	}
	return resolved
}

func (p *customProvider) episodesWeb(showID, mode string) ([]string, error) {
	mode = providers.NormalizeTranslationType(mode)
	if strings.TrimSpace(showID) == "" {
		return nil, fmt.Errorf("%s requires a show ID to list %s episodes", p.cfg.Name, mode)
	}
	target := p.resolveWebAnimeURL(showID)
	if target == "" {
		return nil, fmt.Errorf("%s could not resolve show %q on %s", p.cfg.Name, showID, p.cfg.BaseURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), webEpisodesBudget)
	defer cancel()
	client := p.webHTTPClient()
	labels := func(links []webEpisodeLink) []string {
		out := make([]string, 0, len(links))
		for _, ep := range links {
			out = append(out, ep.Label)
		}
		return out
	}
	finalURL, body, reason := fetchWebHTML(ctx, client, target)
	resolvedParent := false
	if reason == "" && isEpisodePageURL(finalURL) {
		// Home/search cards often link the latest episode of a series. Resolve
		// that URL back to the show page so the full episode list and the
		// correct parent show ID are used; a genuinely standalone episode page
		// (no fetchable parent) still falls back to a single episode below.
		if parentFinal, parentBody, ok := fetchParentShowPage(ctx, client, finalURL); ok {
			finalURL, body = parentFinal, parentBody
			target = parentFinal
			resolvedParent = true
		}
	}
	var static []webEpisodeLink
	var allStatic []webEpisodeLink
	if reason == "" {
		if isEpisodePageURL(finalURL) && !resolvedParent {
			// Standalone episode watch page with no canonical parent: expose
			// that page under its real parsed episode number instead of
			// scraping unrelated "related episodes" links or always claiming
			// it is episode 1.
			if epNo := episodeNumberFromURL(finalURL); epNo > 0 {
				return []string{strconv.Itoa(epNo)}, nil
			}
			return nil, fmt.Errorf("%s could not determine the episode number for %s", p.cfg.Name, finalURL)
		}
		allStatic = extractEpisodeLinks(p.cfg.BaseURL, finalURL, body)
		static = episodeLinksForMode(allStatic, mode)
		if len(static) > 0 && !webEpisodeListIncomplete(finalURL, body, static) {
			return labels(static), nil
		}
		if len(static) == 0 && len(allStatic) == 0 && singleVideoPage(finalURL, body) {
			// Movies and adult clip sites serve one player page per title with
			// no episode list; expose it as a single episode so playback works.
			return []string{"1"}, nil
		}
	}
	needRender := webReasonWorthRender(reason) || (reason == "" && webEpisodeListIncomplete(finalURL, body, static))
	if needRender {
		renderTarget := target
		if finalURL != "" && strings.HasPrefix(finalURL, "http") {
			renderTarget = finalURL
		}
		if res := renderWebFallback(ctx, renderTarget, webRenderOptions{
			CaptureHTML: true,
			CaptureJSON: true,
			Budget:      15 * time.Second,
			Settle:      4 * time.Second,
		}); res.HTML != "" || len(res.JSON) > 0 {
			pageURL := renderTarget
			if res.URL != "" && strings.HasPrefix(res.URL, "http") {
				pageURL = res.URL
			}
			if isEpisodePageURL(pageURL) && !resolvedParent {
				if epNo := episodeNumberFromURL(pageURL); epNo > 0 {
					return []string{strconv.Itoa(epNo)}, nil
				}
				return nil, fmt.Errorf("%s could not determine the episode number for %s", p.cfg.Name, pageURL)
			}
			renderedRaw := extractEpisodeLinks(p.cfg.BaseURL, pageURL, res.HTML)
			template := buildEpisodeURLTemplate(pageURL, res.HTML)
			if template == nil {
				template = buildEpisodeURLTemplate(finalURL, body)
			}
			for _, payload := range res.JSON {
				renderedRaw = append(renderedRaw, extractJSONEpisodeLinksWithTemplate(p.cfg.BaseURL, pageURL, payload.Body, template)...)
			}
			renderedRaw = append(renderedRaw, extractJSONEpisodeLinks(p.cfg.BaseURL, pageURL, res.HTML)...)
			mergedAll := mergeEpisodeLinks(append([]webEpisodeLink(nil), allStatic...), renderedRaw)
			merged := episodeLinksForMode(mergedAll, mode)
			if len(merged) > 0 {
				return labels(merged), nil
			}
			if len(mergedAll) > 0 {
				return nil, fmt.Errorf("%s has no %s episodes for %s", p.cfg.Name, mode, pageURL)
			}
			if singleVideoPage(pageURL, res.HTML) {
				return []string{"1"}, nil
			}
			if reason == "" && len(static) > 0 {
				return labels(static), nil
			}
			return nil, fmt.Errorf("%s found no %s episodes for %s", p.cfg.Name, mode, pageURL)
		}
	}
	if len(static) > 0 {
		return labels(static), nil
	}
	if reason != "" {
		return nil, fmt.Errorf("%s %s episodes lookup failed: %s", p.cfg.Name, mode, reason)
	}
	if len(allStatic) > 0 {
		// The page has episode links, just none for the requested mode. Never
		// synthesize episode 1 from an incidental player iframe.
		return nil, fmt.Errorf("%s has no %s episodes for %s", p.cfg.Name, mode, finalURL)
	}
	return nil, fmt.Errorf("%s found no %s episodes for %s", p.cfg.Name, mode, finalURL)
}

// webEpisodeListIncomplete flags static episode lists that are almost
// certainly a partial view: a single episode on a season-based route, or a
// numbered list with gaps (many show pages render only "first/latest" links
// and load the rest through JSON). Those pages get one rendered pass so the
// full season API can be captured.
func webEpisodeListIncomplete(pageURL, htmlBody string, links []webEpisodeLink) bool {
	if len(links) == 0 {
		return true
	}
	max, count := 0, 0
	seen := make(map[int]bool, len(links))
	for _, l := range links {
		if l.Number > max {
			max = l.Number
		}
		if !seen[l.Number] {
			seen[l.Number] = true
			count++
		}
	}
	if max > 0 && max <= 50 && count < max {
		return true
	}
	if len(links) == 1 {
		if seasonFromPageURL(pageURL) > 0 {
			return true
		}
		if rePositiveEpisodeCount.MatchString(htmlBody) {
			return true
		}
	}
	return false
}

// customSourceShowInfo resolves artwork and the advertised episode total for a
// custom web source entry whose catalog card carried neither: it scrapes
// og:image / poster tags and episode metadata from the show page itself.
// Built-in providers and non-web sources return zero values.
func customSourceShowInfo(ctx context.Context, item tui.AnimeItem) (cover string, episodes int) {
	pageURL := strings.TrimSpace(item.ProviderID)
	if !strings.HasPrefix(pageURL, "http://") && !strings.HasPrefix(pageURL, "https://") {
		return "", 0
	}
	cfg, ok := CustomSourceConfigForProvider(item.ProviderName)
	if !ok {
		return "", 0
	}
	prov := &customProvider{cfg: cfg, httpClient: sharedHTTPClient}
	resolvedURL, ok := prov.ShowIDFromURL(pageURL)
	if !ok {
		return "", 0
	}
	finalURL, body, reason := fetchWebHTML(ctx, prov.webHTTPClient(), resolvedURL)
	if reason != "" {
		return "", 0
	}
	detail := parseCatalogDetails(finalURL, body, item.DisplayTitle())
	return detail.CoverURL, detail.TotalEpisodes
}

// singleVideoPage reports whether a page carries a playable stream or embed
// directly (no episode navigation), i.e. it is itself the player page.
func singleVideoPage(pageURL, htmlBody string) bool {
	if len(extractDirectStreams(pageURL, htmlBody)) > 0 {
		return true
	}
	return extractFirstIframeURL(pageURL, htmlBody) != ""
}

func (p *customProvider) streamWeb(showID string, epNo int, mode string) ([]string, error) {
	links, _, err := p.streamWebWithRefs(showID, epNo, mode)
	return links, err
}

// webStreamOrigin returns the scheme://host/ origin of a page URL: the
// referrer a browser sends when that page's player fetches cross-origin media
// under the default strict-origin-when-cross-origin policy. Embed CDNs check
// this — handing mpv the catalog-site origin (or a generic fallback) 403s.
func webStreamOrigin(pageURL string) string {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return ""
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host = host + ":" + port
	}
	return scheme + "://" + host + "/"
}

func webLinkRefs(links []string, referrer string) map[string]string {
	if len(links) == 0 || referrer == "" {
		return nil
	}
	refs := make(map[string]string, len(links))
	for _, link := range links {
		refs[link] = referrer
	}
	return refs
}

// webPlaybackHeaders mirrors the Origin header a browser sends when an embed
// frame fetches media cross-origin. Several CDNs reject player-origin MP4/HLS
// requests that carry only Referer, so playback needs both. Same-origin
// requests send no Origin in a browser, so none is added.
func webPlaybackHeaders(streamURL, referrer string) map[string]string {
	streamOrigin := webStreamOrigin(streamURL)
	refOrigin := webStreamOrigin(referrer)
	if streamOrigin == "" || refOrigin == "" {
		return nil
	}
	if streamOrigin == refOrigin {
		return nil
	}
	return map[string]string{"Origin": strings.TrimRight(refOrigin, "/")}
}

// promoStemTokens mark path tokens that identify previews, trailers, samples,
// sprite sheets and thumbnails. Tokens are split on separators so names like
// "3239399_preview.mp4" and "preview_720p.mp4.jpg" are caught, not just bare
// "preview" path segments.
var promoStemTokens = map[string]bool{
	"preview": true, "previews": true, "trailer": true, "trailers": true,
	"sample": true, "samples": true, "teaser": true, "teasers": true,
	"promo": true, "promos": true, "sprite": true, "sprites": true,
	"thumb": true, "thumbs": true, "thumbnail": true, "thumbnails": true,
}

func tokenHasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func mediaLinkPriority(link string) int {
	lower := strings.ToLower(link)
	penalty := 0
	hlsPath := false
	if u, err := url.Parse(lower); err == nil {
		lowerPath := strings.ToLower(u.Path)
		// Extensionless HLS/DASH manifests are common (/hls/<id>/<token>,
		// /dash/…/manifest). They must outrank preview MP4s, or the picker
		// hands mpv a 20-second sample while the full episode sits behind the
		// manifest URL.
		if ext := path.Ext(lowerPath); ext == "" || ext == ".m3u8" || ext == ".mpd" {
			if strings.Contains(lowerPath, "/hls/") || strings.Contains(lowerPath, "/dash/") ||
				strings.HasSuffix(lowerPath, "/playlist") || strings.HasSuffix(lowerPath, "/master") ||
				strings.HasSuffix(lowerPath, "/manifest") {
				hlsPath = true
			}
		}
		for _, seg := range strings.Split(u.Path, "/") {
			stem := strings.TrimSuffix(seg, path.Ext(seg))
			tokens := strings.FieldsFunc(stem, func(r rune) bool {
				return r == '_' || r == '-' || r == '.' || r == ' ' || r == '+'
			})
			for i, token := range tokens {
				if !promoStemTokens[token] {
					continue
				}
				// A leading "preview"/"sample" token marks a promo when the
				// next token is a quality/id marker (preview_720p) or repeats
				// the promo word (preview_preview). Titles such as
				// "trailer-park-boys" keep their real episode.
				if i == len(tokens)-1 || len(tokens) == 1 ||
					(i == 0 && (promoStemTokens[tokens[1]] || tokenHasDigit(tokens[1]))) {
					penalty = 100
					break
				}
			}
		}
		if strings.Contains(u.Path, "/pics/gifs/") {
			penalty = 100
		}
		// Image-CDN transforms of a video frame (e.g. an mp4 path followed by
		// "/plain/…/rs:fit:320:180") are poster thumbnails, never full media.
		if strings.Contains(u.Path, "rs:fit:") || strings.Contains(u.Path, "rs:fill:") {
			penalty = 100
		}
		if strings.HasPrefix(path.Base(u.Path), "original_") && u.RawQuery == "" {
			penalty = 50
		}
	}
	if hlsPath || strings.Contains(lower, ".m3u8") || strings.Contains(lower, ".mpd") {
		return penalty
	}
	if strings.Contains(lower, ".mp4") || strings.Contains(lower, ".webm") {
		return penalty + 1
	}
	return penalty + 2
}

// isPromoMediaLink reports previews, trailers, samples, sprites and
// poster-transform thumbnails: images that look like media URLs but are not
// the requested episode. Returning them hands mpv a silent clip.
func isPromoMediaLink(link string) bool {
	return mediaLinkPriority(link) >= 100
}

// preferSignedDuplicates drops a query-less duplicate when the same media path
// was also captured with a query/token. Token-less media endpoints commonly
// reject playback (403) while the signed variant is what the player actually
// loads; keeping both lets link ranking pick the dead one on quality ties.
// Distinct query values are preserved because they may select different
// streams from one endpoint.
func preferSignedDuplicates(links []string) []string {
	signedPaths := make(map[string]bool, len(links))
	for _, link := range links {
		if u, err := url.Parse(link); err == nil && u.RawQuery != "" {
			signedPaths[mediaPathKey(u)] = true
		}
	}
	out := make([]string, 0, len(links))
	for _, link := range links {
		if u, err := url.Parse(link); err == nil && u.RawQuery == "" && signedPaths[mediaPathKey(u)] {
			continue
		}
		out = append(out, link)
	}
	return out
}

func mediaPathKey(u *url.URL) string {
	return strings.ToLower(u.Scheme + "://" + u.Host + u.EscapedPath())
}

// likelyAdFrame reports whether an iframe URL belongs to an ad/tracker
// network or carries an ad-serving shape (ad-unit query keys, standard ad
// dimensions, ad path segments) so the media renderer spends its budget on
// the actual player frame first. Signals are generic, never site-specific.
func likelyAdFrame(raw string) bool {
	l := strings.ToLower(strings.TrimSpace(raw))
	if l == "" {
		return false
	}
	for _, kw := range []string{
		"doubleclick", "googlesyndication", "googletagmanager", "google-analytics",
		"amazon-adsystem", "adservice", "adsystem", "adserver", "adnxs",
		"taboola", "outbrain", "mgid", "popads", "popcash", "propellerads",
		"onclickads", "exoclick", "juicyads", "trafficjunky", "tsyndicate",
		"histats", "yandex", "criteo", "revcontent", "adform", "adroll",
		"imasdk.googleapis.com", "securepubads", "googletagservices",
	} {
		if strings.Contains(l, kw) {
			return true
		}
	}
	u, err := url.Parse(l)
	if err != nil {
		return false
	}
	for _, seg := range strings.Split(strings.ToLower(u.Path), "/") {
		switch seg {
		case "ad", "ads", "adserver", "advert", "adverts", "banner", "banners", "popunder", "vast", "vpaid":
			return true
		}
	}
	isAdSize := func(v string) bool {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "300x250", "728x90", "320x50", "300x600", "160x600", "970x250",
			"970x90", "468x60", "234x60", "120x600", "336x280", "250x250", "120x240":
			return true
		}
		return false
	}
	// An ad-serving query key only marks the frame when it carries a real
	// value; players that merely expose an "?ad=0" toggle are not ad frames.
	isAdValue := func(v string) bool {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "", "0", "false", "no", "off", "none":
			return false
		}
		return true
	}
	for key, values := range u.Query() {
		switch strings.ToLower(key) {
		case "ad", "ads", "adunit", "adunitid", "adzone", "adzoneid", "adslot",
			"adtype", "ad_type", "banner", "banners", "vast", "vpaid", "popunder",
			"zoneid", "zone_id":
			for _, v := range values {
				if isAdValue(v) {
					return true
				}
			}
		case "sizes", "size", "adsize":
			for _, v := range values {
				if isAdSize(v) {
					return true
				}
			}
		}
	}
	return false
}

// adFrameOrigins collects origins that advertise themselves as ad frames in
// the rendered HTML. Media requested from any of them is an ad creative, not
// the episode player. Same-origin frames are ignored: they share the page's
// origin, so treating it as ad-only would also discard the real player stream.
func adFrameOrigins(pageURL, htmlBody string) map[string]bool {
	origins := make(map[string]bool)
	pageOrigin := webStreamOrigin(pageURL)
	for _, frame := range extractIframeURLs(pageURL, htmlBody) {
		if !likelyAdFrame(frame) {
			continue
		}
		origin := webStreamOrigin(frame)
		if origin == "" || origin == pageOrigin {
			continue
		}
		origins[origin] = true
	}
	return origins
}

// renderedStreamRefs turns a headless-render result into playable links plus
// the per-link referrer (the requesting frame origin) mpv must send.
func renderedStreamRefs(res webRenderResult, fallbackPageURL string) ([]string, map[string]string) {
	refs := make(map[string]string)
	var ordered []string
	pageURL := res.URL
	if pageURL == "" {
		pageURL = fallbackPageURL
	}
	adOrigins := adFrameOrigins(pageURL, res.HTML)
	add := func(raw, referrer, frameURL string) {
		raw = strings.TrimSpace(raw)
		if !looksPlayable(raw) || isPromoMediaLink(raw) {
			return
		}
		// Media/JSON must be attributable to a normal web frame. Unknown,
		// about:blank/srcdoc, blob and worker frames cannot be tied to the
		// page's player and would let an ad creative pose as a stream.
		if isUntrustedFrameURL(frameURL) {
			return
		}
		origin := webStreamOrigin(frameURL)
		if origin == "" || likelyAdFrame(frameURL) || (adOrigins[origin] && origin != webStreamOrigin(pageURL)) {
			return
		}
		if _, exists := refs[raw]; exists {
			return
		}
		refs[raw] = referrer
		ordered = append(ordered, raw)
	}
	for _, m := range res.Media {
		add(m.URL, m.Referrer, m.FrameURL)
	}
	for _, link := range extractDirectStreams(pageURL, res.HTML) {
		add(link, webStreamOrigin(pageURL), pageURL)
	}
	// SPA players often receive their stream URL as an XHR/fetch JSON body
	// instead of requesting the media directly. Scan captured bodies with the
	// same extractor used for page scripts; it resolves relative media URLs
	// against the response that carried them.
	for _, payload := range res.JSON {
		addFrameURL := payload.FrameURL
		for _, link := range extractScriptStreams(payload.URL, payload.Body) {
			add(link, renderFrameReferrer(addFrameURL, pageURL), addFrameURL)
		}
	}
	pageIDs := streamPageIDs(res.HTML)
	sort.SliceStable(ordered, func(i, j int) bool {
		matchI := streamMatchesPageID(ordered[i], pageIDs)
		matchJ := streamMatchesPageID(ordered[j], pageIDs)
		if matchI != matchJ {
			return matchI
		}
		return mediaLinkPriority(ordered[i]) < mediaLinkPriority(ordered[j])
	})
	ordered = preferSignedDuplicates(ordered)
	if len(ordered) > 12 {
		for _, dead := range ordered[12:] {
			delete(refs, dead)
		}
		ordered = ordered[:12]
	}
	return ordered, refs
}

// streamWebWithReferrer resolves episode streams and reports the origin of
// the page that serves them (watch page for direct streams, embed origin for
// iframe/SPA-resolved ones) so playback can use the same referer the browser
// would send.
func (p *customProvider) streamWebWithReferrer(showID string, epNo int, mode string) ([]string, string, error) {
	links, refs, err := p.streamWebWithRefs(showID, epNo, mode)
	if err != nil {
		return nil, "", err
	}
	ref := ""
	for _, link := range links {
		if refs[link] != "" {
			ref = refs[link]
			break
		}
	}
	if ref == "" {
		for _, v := range refs {
			if v != "" {
				ref = v
				break
			}
		}
	}
	return links, ref, nil
}

// streamWebWithRefs resolves episode streams and reports the referrer origin
// for each individual link.
func (p *customProvider) streamWebWithRefs(showID string, epNo int, mode string) ([]string, map[string]string, error) {
	mode = providers.NormalizeTranslationType(mode)
	noStream := func() error {
		return fmt.Errorf("%s has no %s stream for episode %d", p.cfg.Name, mode, epNo)
	}
	ctx, cancel := context.WithTimeout(context.Background(), webResolveBudget)
	defer cancel()
	client := p.webHTTPClient()
	// Extracted URLs come from an untrusted remote page. In production, drop
	// any target whose host is private/local or resolves into private space
	// before it can reach mpv. Fixture clients skip this so offline tests can
	// keep using reserved .example hosts and loopback servers.
	finish := func(links []string, refs map[string]string) ([]string, map[string]string) {
		if !p.usesProductionHTTPClient() {
			return links, refs
		}
		return filterPublicWebStreamLinks(links, refs)
	}
	animeURL := p.resolveWebAnimeURL(showID)
	if animeURL == "" {
		return nil, nil, noStream()
	}
	finalAnime, animeHTML, reason := fetchWebHTML(ctx, client, animeURL)
	unresolvedEpisode := false
	if reason == "" && isEpisodePageURL(finalAnime) {
		// Playback may receive an episode URL from an older catalog mapping;
		// resolve its parent show page so a different requested episode still
		// resolves to the right link. A standalone episode page only serves
		// its own parsed episode number.
		if parentFinal, parentBody, ok := fetchParentShowPage(ctx, client, finalAnime); ok {
			animeURL = parentFinal
			finalAnime, animeHTML = parentFinal, parentBody
		} else {
			unresolvedEpisode = true
		}
	}
	renderedShow := false
	var showRender webRenderResult
	renderShow := func() bool {
		res := renderWebFallback(ctx, animeURL, webRenderOptions{
			Media:       true,
			CaptureHTML: true,
			CaptureJSON: true,
			Budget:      15 * time.Second,
			Settle:      4500 * time.Millisecond,
		})
		if res.HTML == "" && len(res.Media) == 0 && len(res.JSON) == 0 {
			return false
		}
		if res.URL != "" && strings.HasPrefix(res.URL, "http") {
			finalAnime = res.URL
		}
		animeHTML = res.HTML
		showRender = res
		reason = ""
		renderedShow = true
		return true
	}
	if reason != "" {
		if !webReasonWorthRender(reason) || !renderShow() {
			return nil, nil, errors.New(reason)
		}
	}
	var watchURL string
	watchFinal, watchHTML := finalAnime, animeHTML
	singleVideo := false
	alreadyLoaded := false
	if unresolvedEpisode {
		parsedEp := episodeNumberFromURL(finalAnime)
		if parsedEp <= 0 || parsedEp != epNo {
			return nil, nil, noStream()
		}
		watchURL = finalAnime
		alreadyLoaded = true
	} else if !isEpisodePageURL(finalAnime) {
		eps := extractEpisodeLinks(p.cfg.BaseURL, finalAnime, animeHTML)
		if len(eps) == 0 && !renderedShow && !singleVideoPage(finalAnime, animeHTML) {
			// JS-rendered show pages may only expose their episode list after
			// scripts run; render once and re-extract.
			if renderShow() {
				eps = extractEpisodeLinks(p.cfg.BaseURL, finalAnime, animeHTML)
			}
		}
		// Prefer the requested translation when the site tags variants; never
		// fall back to a differently-tagged episode for the same number.
		for _, ep := range episodeLinksForMode(eps, mode) {
			if ep.Number == epNo {
				watchURL = ep.URL
				break
			}
		}
		if watchURL == "" {
			if len(eps) > 0 {
				return nil, nil, noStream()
			}
			// No episode list: the show page is only a single-video title when
			// the page itself verifies a player or the rendered pass captured
			// real media for it.
			renderedMedia := renderedShow && (len(showRender.Media) > 0 || (showRender.HTML != "" && singleVideoPage(finalAnime, showRender.HTML)))
			if (singleVideoPage(finalAnime, animeHTML) || renderedMedia) && epNo == 1 {
				singleVideo = true
				watchURL = finalAnime
				watchFinal, watchHTML = finalAnime, animeHTML
				if renderedShow && showRender.HTML != "" {
					watchHTML = showRender.HTML
				}
			} else {
				return nil, nil, noStream()
			}
		}
	} else {
		// The parent fetch resolved to another episode page; treat it as the
		// requested episode only if the number matches.
		if episodeNumberFromURL(finalAnime) != epNo {
			return nil, nil, noStream()
		}
		watchURL = finalAnime
		alreadyLoaded = true
	}

	if !singleVideo && !alreadyLoaded {
		var wReason string
		watchFinal, watchHTML, wReason = fetchWebHTML(ctx, client, watchURL)
		if wReason != "" {
			// A JS-only show page may still render an episode list in a
			// browser; retry the episode resolution there before falling
			// through to the player render below.
			if webReasonWorthRender(wReason) {
				if res := renderWebFallback(ctx, watchURL, webRenderOptions{CaptureHTML: true}); res.HTML != "" {
					pageURL := watchURL
					if res.URL != "" {
						pageURL = res.URL
					}
					if reps := episodeLinksForMode(extractEpisodeLinks(p.cfg.BaseURL, pageURL, res.HTML), mode); len(reps) > 0 {
						for _, ep := range reps {
							if ep.Number == epNo {
								watchURL = ep.URL
								break
							}
						}
						if watchURL != "" {
							watchFinal, watchHTML, wReason = fetchWebHTML(ctx, client, watchURL)
						}
					}
				}
			}
			if wReason != "" {
				if !webReasonWorthRender(wReason) {
					return nil, nil, errors.New(wReason)
				}
				// Slow or anti-bot watch pages still get the media-capturing
				// render below; nothing to statically inspect here.
				watchFinal, watchHTML = watchURL, ""
			}
		}
	}
	if streams := extractDirectStreams(watchFinal, watchHTML); len(streams) > 0 {
		if links, refs := finish(streams, webLinkRefs(streams, webStreamOrigin(watchFinal))); len(links) > 0 {
			return links, refs, nil
		}
	}
	// The watch page itself may be a JS app shell that fetches its sources
	// from an API on its own origin.
	if looksLikeSpaShell(watchFinal, watchHTML) {
		if streams := resolveSpaEmbedStreams(ctx, client, watchFinal, watchHTML); len(streams) > 0 {
			if links, refs := finish(streams, webLinkRefs(streams, webStreamOrigin(watchFinal))); len(links) > 0 {
				return links, refs, nil
			}
		}
	}
	// Try every embed on the page: ad iframes often precede the real player.
	// Static fetch first (fast path); if that yields nothing the embed is
	// likely a JS/click-driven player, which is rendered separately below.
	tryIframe := func(iframeURL string, allowRender bool) ([]string, map[string]string, bool) {
		iFinal, iHTML, iReason := fetchWebHTML(ctx, client, iframeURL)
		if iReason == "" {
			if streams := extractDirectStreams(iFinal, iHTML); len(streams) > 0 {
				if links, refs := finish(streams, webLinkRefs(streams, webStreamOrigin(iFinal))); len(links) > 0 {
					return links, refs, true
				}
			}
			// The embed itself may be a JS SPA whose player fetches real source
			// URLs from an API on its own origin.
			if streams := resolveSpaEmbedStreams(ctx, client, iFinal, iHTML); len(streams) > 0 {
				if links, refs := finish(streams, webLinkRefs(streams, webStreamOrigin(iFinal))); len(links) > 0 {
					return links, refs, true
				}
			}
		}
		if allowRender && webReasonWorthRender(iReason) {
			if res := renderWebFallback(ctx, iframeURL, webRenderOptions{
				Media:       true,
				CaptureHTML: true,
				CaptureJSON: true,
				Budget:      12 * time.Second,
				Settle:      4 * time.Second,
			}); res.HTML != "" || len(res.Media) > 0 || len(res.JSON) > 0 {
				if links, refs := renderedStreamRefs(res, iframeURL); len(links) > 0 {
					if links, refs = finish(links, refs); len(links) > 0 {
						return links, refs, true
					}
				}
			}
		}
		return nil, nil, false
	}
	var needsRenderFrames []string
	var seenIframes = map[string]bool{}
	triedFrames := 0
	for _, iframeURL := range extractIframeURLs(watchFinal, watchHTML) {
		if likelyAdFrame(iframeURL) {
			continue
		}
		if triedFrames >= 4 {
			break
		}
		triedFrames++
		seenIframes[iframeURL] = true
		if links, refs, ok := tryIframe(iframeURL, false); ok {
			return links, refs, nil
		}
		needsRenderFrames = append(needsRenderFrames, iframeURL)
	}
	for i, iframeURL := range needsRenderFrames {
		if i >= 2 {
			break
		}
		if links, refs, ok := tryIframe(iframeURL, true); ok {
			return links, refs, nil
		}
	}

	// Final fallback: render the watch page in a headless browser, click
	// play overlays, and capture the media URLs it requests (plus the frame
	// origin that requested each one).
	renderTarget := watchFinal
	if renderTarget == "" {
		renderTarget = watchURL
	}
	// A show page rendered earlier already observed the player's network
	// traffic; reuse it instead of paying for a second browser launch. This
	// matters for single-video show pages (movies/series players).
	var rendered webRenderResult
	if singleVideo && renderedShow && (showRender.HTML != "" || len(showRender.Media) > 0 || len(showRender.JSON) > 0) {
		rendered = showRender
	} else {
		rendered = renderWebFallback(ctx, renderTarget, webRenderOptions{
			Media:       true,
			CaptureHTML: true,
			CaptureJSON: true,
			Budget:      14 * time.Second,
			Settle:      4 * time.Second,
		})
	}
	if links, refs := renderedStreamRefs(rendered, watchFinal); len(links) > 0 {
		if links, refs = finish(links, refs); len(links) > 0 {
			return links, refs, nil
		}
	}
	// Rendered HTML may reveal embeds that were absent from the static source
	// (lazy iframes, client-built players); try them statically, then render
	// the promising ones directly.
	var renderedFrames []string
	for _, iframeURL := range extractIframeURLs(renderTarget, rendered.HTML) {
		if seenIframes[iframeURL] || likelyAdFrame(iframeURL) {
			continue
		}
		seenIframes[iframeURL] = true
		if links, refs, ok := tryIframe(iframeURL, false); ok {
			return links, refs, nil
		}
		renderedFrames = append(renderedFrames, iframeURL)
	}
	for i, iframeURL := range renderedFrames {
		if i >= 2 {
			break
		}
		if links, refs, ok := tryIframe(iframeURL, true); ok {
			return links, refs, nil
		}
	}
	// Clicking a play control may have navigated to a dedicated player page;
	// give that page one fresh render with media capture.
	if rendered.URL != "" && rendered.URL != renderTarget && strings.HasPrefix(rendered.URL, "http") && len(rendered.HTML) > 0 {
		if second := renderWebFallback(ctx, rendered.URL, webRenderOptions{Media: true, CaptureHTML: true, CaptureJSON: true}); second.HTML != "" || len(second.Media) > 0 || len(second.JSON) > 0 {
			if links, refs := renderedStreamRefs(second, rendered.URL); len(links) > 0 {
				if links, refs = finish(links, refs); len(links) > 0 {
					return links, refs, nil
				}
			}
		}
	}
	return nil, nil, noStream()
}

// GetEpisodeURLForModeWithHints attaches the serving page's origin as the
// playback referrer for every resolved web-source link, so mpv sends the same
// referer the browser would and embed CDNs accept it.
func (p *customProvider) GetEpisodeURLForModeWithHints(config providers.PlaybackConfig, id string, epNo int, mode string) ([]string, map[string]providers.StreamPlaybackHint, error) {
	if p.cfg.Type != "web" {
		links, err := p.GetEpisodeURLForMode(config, id, epNo, mode)
		return links, nil, err
	}
	links, refs, err := p.streamWebWithRefs(id, epNo, mode)
	if err != nil {
		return nil, nil, err
	}
	hints := make(map[string]providers.StreamPlaybackHint, len(links))
	for _, link := range links {
		ref := refs[link]
		if ref == "" {
			for _, v := range refs {
				if v != "" {
					ref = v
					break
				}
			}
		}
		hint := providers.StreamPlaybackHint{Referrer: ref}
		if ref != "" {
			hints[link] = hint
		}
	}
	if len(hints) == 0 {
		return links, nil, nil
	}
	return links, hints, nil
}

var (
	reSpaRootDiv     = regexp.MustCompile(`id="(root|app|__next)"`)
	reModuleScript   = regexp.MustCompile(`(?is)<script\b[^>]*\bsrc="([^"]+\.js(?:\?[^"]*)?)"[^>]*>`)
	rePlayerKeyUse   = regexp.MustCompile(`"x-player-key"\s*:\s*([A-Za-z_$][A-Za-z0-9_$]*)`)
	reApiPrefix      = regexp.MustCompile("`(/api/[A-Za-z0-9_/-]{2,40})\\$\\{")
	reHexLiteralBack = regexp.MustCompile("`([0-9a-fA-F]{32,128})`")
	reHexLiteralDq   = regexp.MustCompile(`"([0-9a-fA-F]{32,128})"`)
)

// looksLikeSpaShell reports whether a page is an empty JS app shell: a root
// div plus external scripts and no server-rendered media.
func looksLikeSpaShell(pageURL, htmlBody string) bool {
	if len(htmlBody) == 0 || len(htmlBody) > 24576 {
		return false
	}
	if !reSpaRootDiv.MatchString(htmlBody) || !reModuleScript.MatchString(htmlBody) {
		return false
	}
	return len(extractDirectStreams(pageURL, htmlBody)) == 0 && extractFirstIframeURL(pageURL, htmlBody) == ""
}

// resolveSpaEmbedStreams resolves playable streams from an embed player that
// is itself a JS SPA. The chain is derived entirely from the embed's own
// bundle — no site names are hardcoded:
//
//  1. fetch the shell's main JS module,
//  2. recover the x-player-key variable and its hex value,
//  3. recover the API path prefix (`/api/...` before a template literal),
//  4. rebuild the media path from the embed URL (tv/1421-1-1 → /v1/tv/1421/1/1),
//  5. call the API with player-key + origin headers,
//  6. decrypt AES-GCM "link" sources when present (WebCrypto layout:
//     iv || ciphertext || tag), exactly like the player does.
func resolveSpaEmbedStreams(ctx context.Context, client *http.Client, embedURL, embedHTML string) []string {
	if !looksLikeSpaShell(embedURL, embedHTML) {
		return nil
	}
	base, err := url.Parse(embedURL)
	if err != nil {
		return nil
	}
	bundleURL := ""
	for _, m := range reModuleScript.FindAllStringSubmatch(embedHTML, 4) {
		candidate, pErr := base.Parse(m[1])
		if pErr != nil || (candidate.Scheme != "http" && candidate.Scheme != "https") {
			continue
		}
		bundleURL = candidate.String()
		break
	}
	if bundleURL == "" {
		return nil
	}
	bCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	_, bundle, reason := fetchWebHTML(bCtx, client, bundleURL)
	cancel()
	if reason != "" || bundle == "" {
		return nil
	}

	// Player API key: find the variable used as x-player-key, then its hex
	// value assignment. Several variables may appear; keep resolvable ones.
	playerKeys := []string{}
	for _, m := range rePlayerKeyUse.FindAllStringSubmatch(bundle, 6) {
		varName := regexp.QuoteMeta(m[1])
		assign := regexp.MustCompile("(?:^|[^A-Za-z0-9_$])" + varName + "\\s*=\\s*[\"\\x60]([0-9a-fA-F]{32,128})[\"\\x60]")
		if km := assign.FindStringSubmatch(bundle); len(km) > 1 {
			playerKeys = append(playerKeys, km[1])
		}
	}

	// API prefixes: every `/api/...` template literal in the bundle. The
	// stream endpoint is usually the shortest one; longer matches are
	// subtitle/vote endpoints. Try the shortest few, stop at first success.
	prefixes := []string{}
	seenPrefix := map[string]bool{}
	for _, m := range reApiPrefix.FindAllStringSubmatch(bundle, 24) {
		p := strings.TrimRight(m[1], "/")
		if p == "" || seenPrefix[p] {
			continue
		}
		seenPrefix[p] = true
		prefixes = append(prefixes, p)
	}
	sort.Slice(prefixes, func(i, j int) bool { return len(prefixes[i]) < len(prefixes[j]) })
	if len(prefixes) > 3 {
		prefixes = prefixes[:3]
	}
	if len(prefixes) == 0 {
		prefixes = []string{"/api"}
	}

	// AES key candidates: every 32–64 byte hex literal in the bundle (the
	// player keeps its WebCrypto key as a hex string).
	aesKeys := []string{}
	seenKey := map[string]bool{}
	for _, re := range []*regexp.Regexp{reHexLiteralBack, reHexLiteralDq} {
		for _, m := range re.FindAllStringSubmatch(bundle, 40) {
			h := strings.ToLower(m[1])
			if (len(h) == 64 || len(h) == 32) && !seenKey[h] {
				seenKey[h] = true
				aesKeys = append(aesKeys, h)
			}
		}
	}

	// Rebuild media path candidates from the embed URL path.
	path := strings.Trim(base.Path, "/")
	if path == "" {
		return nil
	}
	tokens := []string{}
	for _, seg := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '-' }) {
		if seg != "" {
			tokens = append(tokens, seg)
		}
	}
	if len(tokens) == 0 {
		return nil
	}
	slashJoin := strings.Join(tokens, "/")
	dashTail := tokens[0] + "-" + strings.Join(tokens[1:], "-")
	pathCandidates := []string{
		"/v1/" + slashJoin,
		"/v1/" + tokens[0] + "/" + dashTail,
		"/v1/" + path,
		"/" + slashJoin,
	}

	attempts := 0
	for _, prefix := range prefixes {
		for _, candidate := range pathCandidates {
			if attempts >= 8 {
				return nil
			}
			attempts++
			streams := fetchSpaStreamAPI(ctx, client, base, prefix+candidate, playerKeys, aesKeys)
			if len(streams) > 0 {
				return streams
			}
		}
	}
	return nil
}

// fetchSpaStreamAPI calls one candidate API path and extracts playable
// streams from the JSON response (plain "url" fields or AES-GCM "link"s).
func fetchSpaStreamAPI(ctx context.Context, client *http.Client, base *url.URL, apiURL string, playerKeys, aesKeys []string) []string {
	reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	absURL, err := base.Parse(apiURL)
	if err != nil || (absURL.Scheme != "http" && absURL.Scheme != "https") {
		return nil
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, absURL.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", webBrowserUserAgent)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Origin", base.Scheme+"://"+base.Host)
	req.Header.Set("Referer", base.Scheme+"://"+base.Host+base.Path)
	for _, key := range playerKeys {
		req.Header.Set("x-player-key", key)
		break // one key header; candidates are tried per call site anyway
	}
	if client == nil {
		client = sharedHTTPClient
	}
	// The player API is derived from an untrusted embed page. Apply the same
	// hardened public-network transport/redirect policy as fetchWebHTML before
	// following its responses (a redirect to loopback must not be fetched).
	client = safeClientFor(client)
	// Player APIs can cold-start for tens of seconds; lift the shared
	// client's short cap for this call (same transport, longer budget).
	spaClient := *client
	spaClient.Timeout = 70 * time.Second
	resp, err := spaClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return nil
	}
	var payload any
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}

	var streams []string
	seen := make(map[string]bool)
	addStream := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		// Player APIs sometimes return player-relative or protocol-relative
		// stream paths. Resolve them against the API response URL just like
		// the browser player does before validating the media URL.
		resolved, resolveErr := absURL.Parse(raw)
		if resolveErr != nil {
			return
		}
		raw = resolved.String()
		if seen[raw] || !looksPlayable(raw) || isPromoMediaLink(raw) {
			return
		}
		seen[raw] = true
		streams = append(streams, raw)
	}
	var walk func(node any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			if s, ok := v["url"].(string); ok {
				addStream(s)
			}
			if link, ok := v["link"].(string); ok {
				for _, key := range aesKeys {
					if plain, ok := decryptWebCryptoAESGCM(link, key); ok {
						addStream(plain)
						break
					}
				}
			}
			if file, ok := v["file"].(string); ok {
				addStream(file)
			}
			for _, child := range v {
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(payload)
	return preferSignedDuplicates(streams)
}

func looksPlayable(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	// Poster/thumbnail paths often embed a media-looking token before a real
	// image extension (e.g. "…/preview_720p.mp4.jpg"). The final extension is
	// what the server actually serves, so reject non-media assets outright.
	if u, err := url.Parse(lower); err == nil {
		if nonMediaURLSuffixes[path.Ext(u.Path)] {
			return false
		}
	}
	return true
}

// nonMediaURLSuffixes are asset extensions that mark capture noise (posters,
// scripts, docs) rather than playable media. Full streams may still be
// extensionless, so only the final suffix is checked.
var nonMediaURLSuffixes = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".avif": true,
	".gif": true, ".bmp": true, ".svg": true, ".ico": true, ".tif": true,
	".tiff": true, ".heic": true, ".jxl": true,
	".css": true, ".js": true, ".mjs": true, ".map": true,
	".json": true, ".xml": true, ".txt": true, ".vtt": true, ".srt": true, ".ass": true,
}

// decryptWebCryptoAESGCM mirrors the browser WebCrypto call: base64url
// payload = 12-byte IV || AES-GCM ciphertext || auth tag, key given as hex.
func decryptWebCryptoAESGCM(payload, keyHex string) (string, bool) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || (len(key) != 16 && len(key) != 32) {
		return "", false
	}
	data, err := decodeBase64Flexible(payload)
	if err != nil || len(data) < 13 {
		return "", false
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", false
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", false
	}
	plain, err := gcm.Open(nil, data[:12], data[12:], nil)
	if err != nil {
		return "", false
	}
	return string(plain), true
}

func decodeBase64Flexible(raw string) ([]byte, error) {
	trimmed := strings.TrimRight(raw, "=")
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		if data, err := enc.DecodeString(trimmed); err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("not base64")
}
