//go:build android

package internal

// Generic extraction helpers for user-added web sources. Everything here is
// derived from page structure (attributes, embedded JSON, JSON-LD) — no site
// names are special-cased, so any site with the same patterns benefits.

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var (
	// Lazy-loading players put the real URL in data-* attributes and keep
	// src empty until an intersection observer fires.
	reIframeSrcAttrs = regexp.MustCompile(`(?i)(?:^|\s)(?:src|data-src|data-lazy-src|data-original|data-embed|data-embed-src|data-iframe|data-iframe-src|data-player|data-player-src|data-video|data-url)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reMediaSrcAttrs  = regexp.MustCompile(`(?i)(?:^|\s)(?:src|data-src|data-lazy-src|data-original|data-file|data-video|data-mp4|data-hls|data-stream|data-url)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

	// Player/embed URLs stored inside scripts or JSON payloads.
	reEmbedField = regexp.MustCompile(`(?i)["'](?:iframe_url|iframeUrl|iframe_src|iframeSrc|embed_url|embedUrl|embed_src|embedSrc|player_url|playerUrl|video_url|videoUrl|watch_url|watchUrl)["']\s*:\s*["']([^"']{4,400})["']`)
	// HTML-escaped or JS-escaped <iframe> markup inside script strings.
	reEscapedIframe = regexp.MustCompile(`(?is)<iframe[^>]{0,500}?(?:src|data-src)\s*=\s*(?:\\?"|\\?'|&quot;)([^"'&\\\s]{4,400})`)

	// Protocol-relative and percent-encoded media URLs.
	reProtocolRelativeMedia = regexp.MustCompile(`(?i)(?:^|["'\s(=])(//[a-z0-9][^"'\s<>\\()]*\.(?:m3u8|mp4)(?:\?[^"'\s<>\\()]*)?)`)
	reEncodedMedia          = regexp.MustCompile(`(?i)https?%3A%2F%2F[^"'\s<>\\]+?\.(?:m3u8|mp4)(?:%3F[^"'\s<>\\]*)?`)
	reJSMediaField          = regexp.MustCompile("(?i)(?:file|src|url|source|stream|hls|video|video_url|videoUrl|stream_url|streamUrl|playlist|manifest|m3u8)\\s*[:=]\\s*[\"'\x60]([^\"'\x60]+\\.(?:m3u8|mp4)[^\"'\x60]*)[\"'\x60]")

	reLDJSONBlock     = regexp.MustCompile(`(?is)<script[^>]*type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script>`)
	reAppJSONBlock    = regexp.MustCompile(`(?is)<script[^>]*type\s*=\s*["']application/json["'][^>]*>(.*?)</script>`)
	reFlightPush      = regexp.MustCompile(`self\.__next_f\.push\(\[\s*[12]\s*,\s*"((?:[^"\\]|\\.)*)"\s*\]\)`)
	reWindowStateVar  = regexp.MustCompile(`(?i)window\.(__[A-Z][A-Z0-9_]*|_[A-Z][A-Z0-9_]*__|NUXT|NUXT_DATA|INITIAL_STATE|APP_STATE|SSR_DATA)\s*=`)
	reURLPlaceholder  = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	reSelectBlock     = regexp.MustCompile(`(?is)<select\b[^>]*>(.*?)</select>`)
	reOptionTag       = regexp.MustCompile(`(?is)<option\b([^>]*)>(.*?)</option>`)
	reChromeContainer = regexp.MustCompile(`(?is)<(nav|header|footer|aside|div|ul|section|form)\b[^>]*>`)
	reClassOrID       = regexp.MustCompile(`(?i)(?:^|\s)(?:class|id)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reAttrValue       = regexp.MustCompile(`(?i)(?:^|\s)value\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	rePlayerAttr      = regexp.MustCompile(`(?i)(?:^|\s)(?:data-embed|data-embed-src|data-iframe|data-iframe-src|data-player|data-player-src|data-video|data-url)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reOpenTagName     = regexp.MustCompile(`^<([a-zA-Z0-9]+)`)

	reSemanticContainer       = regexp.MustCompile(`(?is)<(nav|header|footer|aside)\b[^>]*>`)
	reMetadataChromeContainer = regexp.MustCompile(`(?is)<(div|section|ul|ol|form)\b[^>]*>`)
	rePlayerHostTag           = regexp.MustCompile(`(?is)<(?:div|section|button|a)\b([^>]*)>`)
	reTagAttrs                = regexp.MustCompile(`(?is)<(?:[a-z]+)\b([^>]*)>`)
	reAnyHTMLTag              = regexp.MustCompile(`(?is)<\s*(/?)\s*([a-z0-9]+)\b[^>]*>`)
	reDigitRun                = regexp.MustCompile(`\d+`)
	reTwoPlusDigits           = regexp.MustCompile(`\d{2,}`)
	reAllDigits               = regexp.MustCompile(`^\d+$`)
)

// chromeContainerTokens mark navigation/footer/sidebar regions whose anchors
// are site chrome, not catalog entries.
var chromeContainerTokens = []string{
	"mobile-menu", "main-menu", "nav-menu", "navbar", "navigation", "site-nav",
	"top-menu", "menu-item", "menu-list", "dropdown-menu", "breadcrumb",
	"pagination", "pager", "sidebar", "social", "footer", "site-header",
}

// insideChromeRegion reports whether an anchor position sits inside a nav/
// header/footer/sidebar region. ranges must be computed per document.
func insideChromeRegion(ranges [][2]int, pos int) bool {
	for _, r := range ranges {
		if pos >= r[0] && pos < r[1] {
			return true
		}
	}
	return false
}

// chromeRanges finds navigation-like regions in a document. It is heuristic:
// semantic container tags (nav/header/footer/aside) plus div/ul/section/form
// blocks whose class or id carries a known chrome token.
func chromeRanges(html string) [][2]int {
	var ranges [][2]int
	// Semantic tags: match each opening tag to its balanced closing tag.
	for _, loc := range reSemanticContainer.FindAllStringIndex(html, 160) {
		if insideChromeRegion(ranges, loc[0]) {
			continue
		}
		tagMatch := reOpenTagName.FindStringSubmatch(html[loc[0]:loc[1]])
		if tagMatch == nil {
			continue
		}
		if end, ok := matchingContainerEnd(html, strings.ToLower(tagMatch[1]), loc[1]); ok {
			ranges = append(ranges, [2]int{loc[0], end})
		}
	}
	// Chrome-classed blocks: match the tag name to its closing tag with a
	// nesting count so cards inside them are still covered correctly.
	for _, m := range reChromeContainer.FindAllStringSubmatchIndex(html, 200) {
		tagText := strings.TrimSpace(html[m[0]:m[1]])
		tagMatch := reOpenTagName.FindStringSubmatch(tagText)
		if tagMatch == nil {
			continue
		}
		classOrID := strings.ToLower(firstAttrMatch(reClassOrID, tagText))
		if classOrID == "" || !containsAnyToken(classOrID, chromeContainerTokens) {
			continue
		}
		tag := strings.ToLower(tagMatch[1])
		if tag == "nav" || tag == "header" || tag == "footer" || tag == "aside" {
			continue // already covered by the semantic pass
		}
		if end, ok := matchingContainerEnd(html, tag, m[1]); ok {
			ranges = append(ranges, [2]int{m[0], end})
		}
	}
	return ranges
}

func identifierTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// containsAnyToken matches whole identifier tokens (on separators like '-',
// '_', spaces) so "unrelated-content" does not match "related" and
// "sidebar-content" is not mistaken for an unrelated content class.
func containsAnyToken(haystack string, tokens []string) bool {
	have := identifierTokens(haystack)
	if len(have) == 0 {
		return false
	}
	for _, t := range tokens {
		want := identifierTokens(t)
		if len(want) == 0 {
			continue
		}
		for start := 0; start+len(want) <= len(have); start++ {
			match := true
			for i := range want {
				if have[start+i] != want[i] {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}
	return false
}

// matchingContainerEnd walks forward from an opening tag, counting nested
// same-name tags, and returns the end offset of its closing tag. It uses one
// static tag matcher so attacker-controlled tag names never compile regexes.
func matchingContainerEnd(html, tag string, from int) (int, bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" || from < 0 || from > len(html) {
		return 0, false
	}
	depth := 1
	pos := from
	for pos < len(html) && depth > 0 {
		loc := reAnyHTMLTag.FindStringSubmatchIndex(html[pos:])
		if loc == nil {
			return 0, false
		}
		closing := loc[3] > loc[2]
		name := strings.ToLower(html[pos+loc[4] : pos+loc[5]])
		if name == tag {
			if closing {
				depth--
				if depth == 0 {
					return pos + loc[1], true
				}
			} else if !strings.HasSuffix(strings.TrimSpace(html[pos+loc[0]:pos+loc[1]]), "/>") {
				depth++
			}
		}
		pos += loc[1]
	}
	return 0, false
}

// findClosingTagStart returns the offset of the first closing tag matching
// tag in fragment, or -1 when absent.
func findClosingTagStart(fragment, tag string) int {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return -1
	}
	pos := 0
	for pos < len(fragment) {
		loc := reAnyHTMLTag.FindStringSubmatchIndex(fragment[pos:])
		if loc == nil {
			return -1
		}
		if loc[3] > loc[2] && strings.EqualFold(fragment[pos+loc[4]:pos+loc[5]], tag) {
			return pos + loc[0]
		}
		pos += loc[1]
	}
	return -1
}

// extractIframeURLs returns every plausible player/embed URL on a page:
// literal iframes (including lazy data-* sources), iframe/embed URLs stored in
// scripts or JSON, and player-ish data-* attributes pointing at pages.
func extractIframeURLs(pageURL, htmlBody string) []string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	add := func(raw string) {
		raw = strings.NewReplacer(`\/`, "/", `\u002F`, "/", `\u002f`, "/").Replace(raw)
		raw = strings.TrimSpace(htmlUnescapeLite(strings.Trim(raw, `"'\ `)))
		if raw == "" || strings.HasPrefix(strings.ToLower(raw), "javascript:") ||
			strings.HasPrefix(strings.ToLower(raw), "data:") {
			return
		}
		ref, pErr := url.Parse(raw)
		if pErr != nil {
			return
		}
		abs := base.ResolveReference(ref)
		if abs.Scheme != "http" && abs.Scheme != "https" {
			return
		}
		abs.Fragment = ""
		str := abs.String()
		if !seen[str] {
			seen[str] = true
			out = append(out, str)
		}
	}

	for _, m := range reIframeTag.FindAllStringSubmatch(htmlBody, 12) {
		if src := firstAttrMatch(reIframeSrcAttrs, m[1]); src != "" {
			add(src)
		}
	}
	for _, m := range reEmbedField.FindAllStringSubmatch(htmlBody, 12) {
		add(m[1])
	}
	for _, m := range reEscapedIframe.FindAllStringSubmatch(htmlBody, 12) {
		add(m[1])
	}
	// Player attributes on non-iframe elements (some themes build the iframe
	// from a data attribute instead of embedding it).
	for _, m := range rePlayerHostTag.FindAllStringSubmatch(htmlBody, 40) {
		val := firstAttrMatch(rePlayerAttr, m[1])
		if val == "" || looksLikeMediaFile(val) {
			continue
		}
		add(val)
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// looksLikeMediaFile reports whether a URL points at a media file rather than
// a page. Used to separate playable sources from embed/player links.
func looksLikeMediaFile(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		if strings.Contains(lower[i:], "m3u8") || strings.Contains(lower[i:], "format=mp4") {
			return true
		}
		lower = lower[:i]
	}
	for _, ext := range []string{".m3u8", ".mp4", ".webm", ".mkv", ".m4v", ".mpd"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// genericActionLabels are card-button texts that sit inside a catalog card but
// are not the title. Their real title lives in a sibling heading/poster.
var genericActionLabels = map[string]bool{
	"get": true, "watch": true, "watch now": true, "watch free": true,
	"play": true, "play now": true, "view": true, "view now": true,
	"view details": true, "details": true, "more": true, "more info": true,
	"more information": true, "see all": true, "see more": true, "read more": true,
	"explore": true, "explore now": true, "download": true, "download now": true,
	"continue watching": true, "trailer": true, "add to list": true, "buy": true,
	"rent": true, "subscribe": true, "home page": true, "back to home": true,
}

func isGenericActionTitle(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	if genericActionLabels[t] {
		return true
	}
	// Compact card buttons often carry episode context: "Play S1 E1",
	// "Watch Episode 4", "Play Now". These are controls, not titles.
	return rePlayActionTitle.MatchString(t)
}

var rePlayActionTitle = regexp.MustCompile(`^(?:play|watch|stream)\s+(?:s\d+\s*e\d+|ep?\.?\s*\d+|episode\s*\d+|now\b|video\b|free\b|movie\b|trailer\b)`)

// reBadgeOnlyTitle matches cards whose visible text is only a quality badge,
// codec/CC marker, or duration ("1080p", "720p CC", "11 min"). Catalog grids
// often put this in the first anchor and the real title in a sibling anchor.
var reBadgeOnlyTitle = regexp.MustCompile(`(?i)^(?:\s*(?:[0-9]{3,4}p|[248]k|uhd|fhd|hd|hdr10?|hdr|60fps|50fps|cc|sd|\d{1,3}:\d{2}(?::\d{2})?|\d+\s*(?:min|mins|minutes|sec|secs|seconds))\s*)+$`)

func isBadgeOnlyTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t != "" && reBadgeOnlyTitle.MatchString(t)
}

// reNonContentTitle matches artwork/hero labels that appear in card grids but
// do not name a playable title ("Trending category hero background").
var reNonContentTitle = regexp.MustCompile(`(?i)\b(?:category\s+hero(?:\s+background)?|hero\s+(?:background|banner|image)|background\s+(?:image|art)|site\s+logo|placeholder\s+(?:image|poster))\s*$`)

func isNonContentTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t != "" && reNonContentTitle.MatchString(t)
}

var reTrailingCardBadge = regexp.MustCompile(`(?i)\s+(?:[0-9]{3,4}p|[248]k|uhd|fhd|hd|hdr10?|hdr|60fps|50fps|cc|sd|\d{1,3}:\d{2}(?::\d{2})?|\d+\s*(?:min|mins|minutes|sec|secs|seconds))\s*$`)

// trimTrailingCardBadges removes quality/duration labels appended to a card
// title's inner text ("Title 11 min", "Title 1080p").
func trimTrailingCardBadges(title string) string {
	for {
		trimmed := strings.TrimSpace(reTrailingCardBadge.ReplaceAllString(title, ""))
		if trimmed == title {
			return title
		}
		title = trimmed
	}
}

// siblingCardTitle recovers the title from another anchor that points at the
// same target inside a card. Image anchors frequently carry only the quality
// badge ("1080p CC"); the title lives in the adjacent title anchor.
func siblingCardTitle(base *url.URL, htmlBody string, pos int, target string) string {
	if base == nil || target == "" || pos < 0 || pos >= len(htmlBody) {
		return ""
	}
	start := pos - 800
	if start < 0 {
		start = 0
	}
	end := pos + 4200
	if end > len(htmlBody) {
		end = len(htmlBody)
	}
	window := htmlBody[start:end]
	for _, m := range reAnchorTag.FindAllStringSubmatchIndex(window, 30) {
		if start+m[0] == pos {
			continue
		}
		attrs, inner := window[m[2]:m[3]], window[m[4]:m[5]]
		resolved, ok := resolveAnyURL(base, firstAttrMatch(reAttrHref, attrs))
		if !ok || resolved != target {
			continue
		}
		cand := trimTrailingCardBadges(catalogTitle(attrs, inner))
		if cand == "" || isBadgeOnlyTitle(cand) || !plausibleCatalogTitle(cand) {
			continue
		}
		return cand
	}
	return ""
}

// plausibleCatalogTitle applies the same filters used for anchor text so
// recovered sibling headings do not reintroduce chrome/template noise.
func plausibleCatalogTitle(title string) bool {
	title = strings.TrimSpace(title)
	if len([]rune(title)) < 2 || len([]rune(title)) > 140 {
		return false
	}
	if navTitleWords[strings.ToLower(title)] || isGenericActionTitle(title) || isBadgeOnlyTitle(title) || isNonContentTitle(title) {
		return false
	}
	if isCodeArtifactTitle(title) || isYearOnlyTitle(title) {
		return false
	}
	return true
}

// nearbyCardMeta recovers the title (and poster) for compact card layouts where
// the only anchor text is a button label ("Get", "Watch now"): the card title
// sits in a sibling <h3> and the artwork in a sibling <img>. It only looks
// backwards a bounded distance so cards on a long grid stay independent.
func nearbyCardMeta(html string, pos int) (title, coverURL string) {
	start := pos - 3200
	if start < 0 {
		start = 0
	}
	window := html[start:pos]
	for _, m := range reHeadingTag.FindAllStringSubmatchIndex(window, 60) {
		if cand := cleanHTMLText(window[m[2]:m[3]]); plausibleCatalogTitle(cand) {
			title = cand
		}
	}
	// Image alt labels are another common title source: hero/backdrop cards
	// label art as "Title backdrop"/"Title logo" and grid cards as "Title".
	// Artwork alts beat plain alts; tiny rating/service badge icons (20x14
	// logos) are metadata, not titles.
	if title == "" {
		artTitle, plainTitle := "", ""
		for _, m := range catalogImage.FindAllStringSubmatchIndex(window, 80) {
			attrs := window[m[2]:m[3]]
			if imageAttrsTiny(attrs) {
				continue
			}
			rawAlt := firstAttrMatch(reAttrAlt, attrs)
			cand := titleFromImageAlt(rawAlt)
			if !plausibleCatalogTitle(cand) {
				continue
			}
			if imageAltHasArtworkSuffix(rawAlt) {
				artTitle = cand
			} else {
				plainTitle = cand
			}
		}
		if artTitle != "" {
			title = artTitle
		} else {
			title = plainTitle
		}
	}
	if title == "" {
		end := pos + 1400
		if end > len(html) {
			end = len(html)
		}
		forward := html[pos:end]
		if m := reHeadingTag.FindStringSubmatch(forward); len(m) > 1 {
			if cand := cleanHTMLText(m[1]); plausibleCatalogTitle(cand) {
				title = cand
			}
		}
		if title == "" {
			for _, m := range catalogImage.FindAllStringSubmatchIndex(forward, 20) {
				attrs := forward[m[2]:m[3]]
				if imageAttrsTiny(attrs) {
					continue
				}
				alt := firstAttrMatch(reAttrAlt, attrs)
				if cand := titleFromImageAlt(alt); plausibleCatalogTitle(cand) {
					title = cand
					break
				}
			}
		}
	}
	for _, m := range catalogImage.FindAllStringSubmatchIndex(window, 80) {
		attrs := window[m[2]:m[3]]
		raw := firstAttrMatch(catalogLazySrc, attrs)
		if raw == "" {
			raw = firstAttrMatch(reAttrSrc, attrs)
		}
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.HasPrefix(raw, "data:") || imageAttrsTiny(attrs) {
			continue
		}
		lowRaw := strings.ToLower(raw)
		lowAlt := strings.ToLower(firstAttrMatch(reAttrAlt, attrs))
		if strings.Contains(lowRaw, "logo") || strings.Contains(lowRaw, "icon") ||
			strings.Contains(lowAlt, "logo") || strings.Contains(lowAlt, "icon") {
			continue
		}
		coverURL = raw
	}
	return title, coverURL
}

// titleFromImageAlt turns artwork labels ("Title backdrop", "Title logo")
// into the bare title. Plain alt text passes through unchanged.
func titleFromImageAlt(alt string) string {
	t := strings.TrimSpace(htmlUnescapeLite(alt))
	if t == "" {
		return ""
	}
	lower := strings.ToLower(t)
	for _, suf := range []string{" backdrop", " logo", " poster", " banner", " cover", " image", " artwork", " thumbnail", " key art"} {
		if strings.HasSuffix(lower, suf) {
			cut := t[:len(t)-len(suf)]
			cut = strings.TrimSpace(strings.TrimRight(cut, "-–—:|"))
			if len([]rune(cut)) >= 2 {
				return cut
			}
		}
	}
	return t
}

// imageAttrsTiny reports whether an <img> is a small icon/badge (rating
// service logos, flags, buttons) rather than poster/backdrop artwork.
func imageAttrsTiny(attrs string) bool {
	w, _ := strconv.Atoi(firstAttrMatch(reAttrWidth, attrs))
	h, _ := strconv.Atoi(firstAttrMatch(reAttrHeight, attrs))
	if w <= 0 || h <= 0 {
		return false
	}
	return w < 64 && h < 64
}

// imageAltHasArtworkSuffix identifies alts like "Title backdrop" / "Title
// logo" that carry the card title, as opposed to plain labels or badges.
func imageAltHasArtworkSuffix(alt string) bool {
	lower := strings.ToLower(strings.TrimSpace(alt))
	for _, suf := range []string{" backdrop", " logo", " poster", " banner", " cover", " artwork", " key art", " thumbnail"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

// htmlUnescapeLite decodes the entity forms that commonly wrap URLs in
// markup-derived strings.
func htmlUnescapeLite(s string) string {
	r := strings.NewReplacer("&amp;", "&", "&#38;", "&", "&quot;", `"`, "&#34;", `"`, "&#x27;", "'", "&#39;", "'", "&lt;", "<", "&gt;", ">")
	return r.Replace(s)
}

// ---- Rendered API JSON (SPA catalogs) ----

var (
	reNumericDetailPath = regexp.MustCompile(`(?i)((?:/[a-z0-9_-]+)+)/(\d{2,})(?:\?([a-z0-9_=&%.-]{1,120}))?`)
	reJSONImageURL      = regexp.MustCompile(`(?i)https?://[^"'\s<>]+\.(?:jpe?g|png|webp|avif)(?:\?[^"'\s<>]*)?`)
)

// extractRenderedJSONCandidates derives catalog cards from JSON responses the
// page itself fetched (search/catalog APIs). It is route-agnostic: the detail
// path shape and image CDN base are learned from the page's own markup, so any
// SPA that renders numeric detail URLs from a JSON payload benefits.
func extractRenderedJSONCandidates(pageURL, routeHTML string, payloads []webRenderJSON) []webAnimeLink {
	if len(payloads) == 0 {
		return nil
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	routePrefix, routeQuery := jsonDetailRoute(routeHTML)
	if routePrefix == "" {
		// Streaming SPAs overwhelmingly route numeric detail pages under
		// /watch/<id>; use it when no route could be learned from markup.
		routePrefix = "/watch"
	}
	if !strings.HasPrefix(routePrefix, "/") {
		routePrefix = "/" + routePrefix
	}
	imageBase := jsonImageBase(routeHTML)
	if imageBase == "" {
		imageBase = jsonImageBase(pageURL)
	}
	seen := map[string]bool{}
	var out []webAnimeLink
	for _, payload := range payloads {
		var doc any
		if json.Unmarshal([]byte(payload.Body), &doc) != nil {
			continue
		}
		walkJSONCatalog(doc, 0, func(item map[string]any) {
			link, ok := jsonCatalogLink(base, routePrefix, routeQuery, imageBase, item)
			if !ok || seen[link.URL] {
				return
			}
			seen[link.URL] = true
			out = append(out, link)
		})
		if len(out) >= 40 {
			break
		}
	}
	return out
}

// jsonDetailRoute picks the dominant numeric detail route from markup, e.g.
// "/watch/<id>" or "/movie/<id>?s=1&e=1".
func jsonDetailRoute(htmlBody string) (string, string) {
	counts := map[string]int{}
	queries := map[string]string{}
	for _, m := range reNumericDetailPath.FindAllStringSubmatch(htmlBody, 4000) {
		prefix := strings.TrimRight(m[1], "/")
		trimmed := strings.Trim(prefix, "/")
		if trimmed == "" {
			continue
		}
		parts := strings.Split(trimmed, "/")
		last := strings.ToLower(parts[len(parts)-1])
		if jsonRouteNoise[last] {
			continue
		}
		counts[prefix]++
		if q := strings.TrimSpace(m[3]); q != "" && queries[prefix] == "" {
			queries[prefix] = q
		}
	}
	best, bestCount := "", 0
	for prefix, count := range counts {
		if count > bestCount || (count == bestCount && jsonRoutePreferred(strings.ToLower(prefix))) {
			best, bestCount = prefix, count
		}
	}
	if best == "" {
		return "", ""
	}
	return best, queries[best]
}

var jsonRouteNoise = map[string]bool{
	"image": true, "images": true, "img": true, "cdn": true, "static": true,
	"assets": true, "poster": true, "posters": true, "backdrop": true,
	"user": true, "users": true, "person": true, "people": true,
	"genre": true, "genres": true, "page": true, "api": true, "v": true,
	"t": true, "w": true, "wp-content": true, "uploads": true,
	"season": true, "seasons": true, "collection": true, "profile": true,
	"chunks": true, "chunk": true, "_next": true, "next": true, "build": true,
	"dist": true, "files": true, "file": true, "download": true, "releases": true,
	"search": true, "sort": true, "tag": true, "tags": true, "category": true,
	"categories": true, "top": true, "popular": true,
	"latest": true, "trending": true, "random": true, "year": true, "month": true,
}

func jsonRoutePreferred(prefix string) bool {
	for _, part := range []string{"watch", "play", "movie", "tv", "show", "series", "video", "detail", "anime", "film", "media", "title"} {
		if strings.Contains(prefix, part) {
			return true
		}
	}
	return false
}

// jsonImageBase learns the poster CDN prefix from artwork URLs in the page.
func jsonImageBase(htmlBody string) string {
	counts := map[string]int{}
	for _, raw := range reJSONImageURL.FindAllString(htmlBody, 400) {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			continue
		}
		path := u.Path
		cut := strings.LastIndex(path, "/")
		if cut <= 0 {
			continue
		}
		prefix := u.Scheme + "://" + u.Host + path[:cut+1]
		if strings.Contains(strings.ToLower(prefix), "tmdb") || strings.Contains(strings.ToLower(path), "/t/p/") {
			counts[prefix] += 3
		} else {
			counts[prefix]++
		}
	}
	best, bestCount := "", 0
	for prefix, count := range counts {
		if count > bestCount {
			best, bestCount = prefix, count
		}
	}
	return best
}

func walkJSONCatalog(v any, depth int, emit func(map[string]any)) {
	nodes := 0
	var walk func(any, int)
	walk = func(node any, level int) {
		if level > 8 || nodes > 6000 {
			return
		}
		switch value := node.(type) {
		case map[string]any:
			nodes++
			if _, ok := value["id"]; ok {
				emit(value)
			}
			for _, child := range value {
				walk(child, level+1)
			}
		case []any:
			nodes++
			for _, child := range value {
				walk(child, level+1)
			}
		}
	}
	walk(v, depth)
}

func jsonCatalogLink(base *url.URL, routePrefix, routeQuery, imageBase string, item map[string]any) (webAnimeLink, bool) {
	typeName := strings.ToLower(jsonStringField(item, "media_type", "mediaType", "type", "kind", "content_type", "contentType"))
	if typeName == "person" || typeName == "episode" || typeName == "season" || typeName == "collection" {
		return webAnimeLink{}, false
	}
	if _, knownFor := item["known_for_department"]; knownFor {
		return webAnimeLink{}, false
	}
	if _, profile := item["profile_path"]; profile {
		if _, poster := item["poster_path"]; !poster {
			return webAnimeLink{}, false
		}
	}
	title := strings.TrimSpace(jsonStringField(item, "title", "original_title", "name", "original_name", "romaji", "english_title", "japanese_title"))
	if !plausibleCatalogTitle(title) {
		return webAnimeLink{}, false
	}
	rawURL := strings.TrimSpace(jsonStringField(item, "url", "link", "href", "watch_url", "watchUrl", "permalink", "detail_url", "detailUrl"))
	linkURL := ""
	if rawURL != "" {
		if strings.HasPrefix(rawURL, "//") {
			rawURL = "https:" + rawURL
		}
		if ref, rerr := url.Parse(rawURL); rerr == nil && ref.User == nil {
			linkURL = base.ResolveReference(ref).String()
		}
	}
	if linkURL == "" || !isHTTPURLString(linkURL) {
		id := strings.TrimSpace(jsonIDField(item, "id", "tmdb_id", "tmdbId", "media_id", "mediaId", "show_id", "showId"))
		if id == "" || routePrefix == "" {
			return webAnimeLink{}, false
		}
		linkURL = strings.TrimRight(base.Scheme+"://"+base.Host, "/") + routePrefix + "/" + url.PathEscape(id)
		if routeQuery != "" && jsonSeriesType(typeName) {
			linkURL += "?" + routeQuery
		}
	}
	cover := strings.TrimSpace(jsonArtworkField(item, "poster_path", "posterPath", "poster", "cover", "cover_path", "coverPath", "image", "image_url", "imageUrl", "thumbnail", "thumb", "backdrop_path", "backdropPath", "backdrop"))
	episodes := episodeCountFromJSONNode(item)
	if cover == "" {
		return webAnimeLink{Title: title, URL: linkURL, Episodes: episodes}, true
	}
	if strings.HasPrefix(cover, "//") {
		cover = "https:" + cover
	} else if strings.HasPrefix(cover, "/") {
		if imageBase != "" {
			cover = imageBase + strings.TrimPrefix(cover, "/")
		} else {
			cover = strings.TrimRight(base.Scheme+"://"+base.Host, "/") + cover
		}
	} else if !strings.HasPrefix(cover, "http://") && !strings.HasPrefix(cover, "https://") {
		if ref, rerr := url.Parse(cover); rerr == nil {
			cover = base.ResolveReference(ref).String()
		}
	}
	if !isHTTPURLString(cover) || hasURLUserinfo(cover) {
		cover = ""
	}
	return webAnimeLink{Title: title, URL: linkURL, Cover: cover, Episodes: episodes}, true
}

func isHTTPURLString(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func hasURLUserinfo(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err != nil || u.User != nil
}

func jsonSeriesType(t string) bool {
	return strings.Contains(t, "tv") || strings.Contains(t, "series") || strings.Contains(t, "show") || strings.Contains(t, "anime")
}

func jsonStringField(item map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := item[key]; ok {
			if s := jsonScalarString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func jsonScalarString(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		return strconv.FormatInt(int64(val), 10)
	case json.Number:
		return val.String()
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	}
	return ""
}

func jsonIDField(item map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := item[key]; ok {
			if s := jsonScalarString(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func jsonArtworkField(item map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := item[key]
		if !ok {
			continue
		}
		if s := jsonScalarString(v); s != "" {
			return s
		}
		if obj, ok := v.(map[string]any); ok {
			for _, sub := range []string{"original", "large", "full", "url", "src", "medium", "small"} {
				if s := jsonScalarString(obj[sub]); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// rePageMediaID captures the page's own media/video identifier from player
// config JSON. Media grids also embed unrelated sidebar clips; matching this
// id keeps the requested title's stream first.
var rePageMediaID = regexp.MustCompile(`(?i)["']?(?:video_id|videoId|videoID|media_id|mediaId|movie_id|movieId|content_id|contentId|stream_id|streamId|file_id|fileId)["']?\s*[:=]\s*["']?([A-Za-z0-9_-]{3,48})`)

func streamPageIDs(htmlBody string) []string {
	matches := rePageMediaID.FindAllStringSubmatch(htmlBody, 24)
	if len(matches) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, m := range matches {
		id := strings.TrimSpace(m[1])
		lower := strings.ToLower(id)
		if id == "" || lower == "null" || lower == "undefined" || lower == "false" || lower == "true" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func streamMatchesPageID(link string, ids []string) bool {
	for _, id := range ids {
		if strings.Contains(link, id) {
			return true
		}
	}
	return false
}

// extractScriptStreams pulls media URLs out of the odd encodings sites use:
// JSON-escaped slashes, percent-encoded URLs, protocol-relative refs, and
// player config fields.
func extractScriptStreams(pageURL, htmlBody string) []string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	normalized := strings.NewReplacer(`\/`, "/", `\u002F`, "/", `\u002f`, "/", `\u003A`, ":", `\u002f`, "/").Replace(htmlBody)
	normalized = htmlUnescapeLite(normalized)
	pageIDs := streamPageIDs(htmlBody)

	seen := make(map[string]bool)
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(strings.Trim(raw, `"'\ `))
		if raw == "" {
			return
		}
		if strings.HasPrefix(raw, "//") {
			scheme := "https"
			if base.Scheme != "" {
				scheme = base.Scheme
			}
			raw = scheme + ":" + raw
		}
		ref, pErr := url.Parse(raw)
		if pErr != nil {
			return
		}
		abs := base.ResolveReference(ref)
		if abs.Scheme != "http" && abs.Scheme != "https" {
			return
		}
		abs.Fragment = ""
		str := abs.String()
		if !looksPlayable(str) || isPromoMediaLink(str) {
			return
		}
		if seen[str] {
			return
		}
		seen[str] = true
		out = append(out, str)
	}

	for _, m := range reDirectMedia.FindAllString(normalized, 20) {
		add(m)
	}
	for _, m := range reProtocolRelativeMedia.FindAllStringSubmatch(normalized, 20) {
		add(m[1])
	}
	for _, m := range reEncodedMedia.FindAllString(normalized, 20) {
		if decoded, dErr := url.QueryUnescape(m); dErr == nil {
			add(decoded)
		}
	}
	for _, m := range reJSMediaField.FindAllStringSubmatch(normalized, 20) {
		add(m[1])
	}
	for _, m := range reTagAttrs.FindAllStringSubmatch(normalized, 80) {
		val := firstAttrMatch(reMediaSrcAttrs, m[1])
		if val != "" && looksLikeMediaFile(val) {
			add(val)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		matchI := streamMatchesPageID(out[i], pageIDs)
		matchJ := streamMatchesPageID(out[j], pageIDs)
		if matchI != matchJ {
			return matchI
		}
		return mediaLinkPriority(out[i]) < mediaLinkPriority(out[j])
	})
	out = preferSignedDuplicates(out)
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

// ---- Embedded JSON (catalog, episodes) ----

// jsonPayloads returns every JSON document embedded in the page: JSON-LD,
// application/json scripts, window.__STATE__ style assignments, and Next.js
// App Router flight payloads (self.__next_f.push strings, which carry the
// server-rendered RSC tree as escaped JSON fragments).
func jsonPayloads(htmlBody string) []any {
	var out []any
	parse := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) == nil {
			out = append(out, v)
		}
	}
	for _, m := range reLDJSONBlock.FindAllStringSubmatch(htmlBody, 8) {
		parse(m[1])
	}
	for _, m := range reAppJSONBlock.FindAllStringSubmatch(htmlBody, 8) {
		parse(m[1])
	}
	for _, loc := range reWindowStateVar.FindAllStringSubmatchIndex(htmlBody, 8) {
		start := loc[1]
		for start < len(htmlBody) && (htmlBody[start] == ' ' || htmlBody[start] == '=') {
			start++
		}
		if raw, ok := balancedJSONFrom(htmlBody, start); ok {
			parse(raw)
		}
	}
	if strings.Contains(htmlBody, "self.__next_f") {
		const maxFlightBytes = 4 << 20
		var flight strings.Builder
		found := 0
		for _, m := range reFlightPush.FindAllStringSubmatch(htmlBody, 300) {
			if flight.Len() >= maxFlightBytes {
				break
			}
			if decoded, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
				if flight.Len()+len(decoded)+1 > maxFlightBytes {
					decoded = decoded[:maxFlightBytes-flight.Len()]
				}
				flight.WriteString(decoded)
				flight.WriteByte('\n')
				found++
			}
		}
		if found > 0 {
			out = append(out, harvestJSONObjects(flight.String(), 300)...)
		}
	}
	return out
}

// harvestJSONObjects extracts balanced JSON objects from a loose text blob
// (flight payloads are newline-delimited references plus inline JSON, not one
// valid document). Only objects whose first key is quoted are considered.
const (
	maxHarvestedJSONObjectBytes = 30000
	maxHarvestedJSONScanPerObj  = 64 << 10
)

func harvestJSONObjects(text string, limit int) []any {
	var out []any
	// Bound total scanning work so a hostile page containing thousands of
	// malformed "{\"" prefixes cannot drive quadratic CPU use.
	scanBudget := len(text) * 2
	if scanBudget < 1<<20 {
		scanBudget = 1 << 20
	}
	if scanBudget > 64<<20 {
		scanBudget = 64 << 20
	}
	for i := 0; i+1 < len(text) && len(out) < limit && scanBudget > 0; i++ {
		if text[i] != '{' || text[i+1] != '"' {
			continue
		}
		raw, scanned, ok := balancedJSONFromBounded(text, i, maxHarvestedJSONScanPerObj)
		scanBudget -= scanned
		if scanBudget <= 0 {
			break
		}
		if !ok || len(raw) < 12 || len(raw) > maxHarvestedJSONObjectBytes {
			continue
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) == nil {
			out = append(out, v)
			i += len(raw) - 1
		}
	}
	return out
}

// balancedJSONFromBounded is balancedJSONFrom with an explicit scan cap and
// reports how many bytes were examined.
func balancedJSONFromBounded(s string, start, maxScan int) (string, int, bool) {
	if start >= len(s) || (s[start] != '{' && s[start] != '[') {
		return "", 0, false
	}
	open := s[start]
	closing := byte('}')
	if open == '[' {
		closing = ']'
	}
	depth := 0
	inStr := false
	escape := false
	end := len(s)
	if maxScan > 0 && start+maxScan < end {
		end = start + maxScan
	}
	for i := start; i < end; i++ {
		c := s[i]
		if inStr {
			if escape {
				escape = false
				continue
			}
			if c == '\\' {
				escape = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return s[start : i+1], i - start + 1, true
			}
		}
	}
	return "", end - start, false
}

// balancedJSONFrom scans a balanced {...} or [...] literal starting at start.
func balancedJSONFrom(s string, start int) (string, bool) {
	if start >= len(s) || (s[start] != '{' && s[start] != '[') {
		return "", false
	}
	open := s[start]
	closing := byte('}')
	if open == '[' {
		closing = ']'
	}
	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escape {
				escape = false
				continue
			}
			if c == '\\' {
				escape = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return s[start : i+1], true
			}
		}
	}
	return "", false
}

var (
	jsonTitleKeys = []string{"title", "name", "title_en", "englishTitle", "english_title", "romajiTitle", "romaji_title", "post_title", "originalTitle", "original_title", "displayTitle", "display_title"}
	jsonURLKeys   = []string{"url", "link", "href", "permalink", "page_url", "pageUrl", "slug", "path", "item",
		"detailUrl", "detailURL", "detail_url", "watchUrl", "watchURL", "watch_url",
		"showUrl", "show_url", "seriesUrl", "series_url", "movieUrl", "movie_url",
		"animeUrl", "anime_url", "contentUrl", "content_url", "pathname", "route"}
	jsonCoverKeys = []string{"image", "poster", "cover", "thumbnail", "poster_url", "posterUrl", "posterURL",
		"cover_url", "coverUrl", "coverURL", "image_url", "imageUrl", "imageURL",
		"thumb", "img", "thumbnail_url", "thumbnailUrl", "thumbnailURL",
		"coverImage", "cover_image", "backdrop", "backdropUrl", "backdrop_path", "poster_path"}
	jsonEpKeys           = []string{"episode", "episode_number", "episodeNumber", "number", "ep", "ep_no", "epNum", "num", "episode_no", "episodeNo"}
	jsonSeasonKeys       = []string{"season", "season_number", "seasonNumber", "season_no", "seasonNo"}
	jsonEpisodeCountKeys = []string{"episode_count", "episodeCount", "episodes_count", "episodesCount",
		"number_of_episodes", "numberOfEpisodes", "total_episodes", "totalEpisodes", "ep_count", "epCount"}
	jsonMediaTypeKeys = []string{"media_type", "mediaType", "type", "content_type", "contentType", "kind", "title_type", "titleType"}
)

var (
	reEpisodeCountLabel = regexp.MustCompile(`(?i)\b(\d{1,4})\s*(?:episodes?|eps)\b`)
	reEpisodeCountField = regexp.MustCompile(`(?i)\bepisodes?\s*[:\-]\s*(\d{1,4})\b`)
	reEpisodeCountRange = regexp.MustCompile(`(?i)\bepisode\s+\d{1,4}\s+of\s+(\d{1,4})\b`)
	reTagWithClass      = regexp.MustCompile(`(?is)<([a-z0-9]+)\b[^>]*\bclass\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>`)
	reFirstNumber       = regexp.MustCompile(`\b(\d{1,4})\b`)
)

func validEpisodeTotal(n int) bool {
	// Four-digit year values (2026) are metadata labels, not episode totals.
	return n > 0 && n <= 5000 && !(n >= 1900 && n <= 2099)
}

// episodeCountFromText reads card/metadata text such as "12 episodes",
// "Episodes: 12", "12 Episodes: Sub/Dub", or "Episode 3 of 12". Bare
// "Episode 3" is deliberately not treated as a total. Explicit metadata
// fields and range labels win over the looser "N episodes"/"N Eps" card
// label; year-shaped numbers are rejected in every pass.
func episodeCountFromText(text string) int {
	for _, re := range []*regexp.Regexp{reEpisodeCountField, reEpisodeCountRange} {
		for _, m := range re.FindAllStringSubmatch(text, 8) {
			if len(m) < 2 {
				continue
			}
			n, err := strconv.Atoi(m[1])
			if err == nil && validEpisodeTotal(n) {
				return n
			}
		}
	}
	for _, loc := range reEpisodeCountLabel.FindAllStringSubmatchIndex(text, 16) {
		if len(loc) < 4 {
			continue
		}
		n, err := strconv.Atoi(text[loc[2]:loc[3]])
		if err == nil && validEpisodeTotal(n) {
			return n
		}
	}
	return 0
}

// cardEpisodeTotal reads a card's advertised episode total. Sites commonly
// render a dedicated total badge ("ep-status total") beside sub/dub counters,
// whose inner text has no "episodes" label; parse that badge first, then fall
// back to labeled text.
func cardEpisodeTotal(rawHTML string) int {
	for _, loc := range reTagWithClass.FindAllStringSubmatchIndex(rawHTML, 200) {
		if len(loc) < 8 {
			continue
		}
		tag := strings.ToLower(rawHTML[loc[2]:loc[3]])
		class := rawHTML[loc[4]:loc[5]]
		if class == "" {
			class = rawHTML[loc[6]:loc[7]]
		}
		lowerClass := strings.ToLower(class)
		if !strings.Contains(lowerClass, "total") || !badgeClassHasEpisodeToken(lowerClass) {
			continue
		}
		rest := rawHTML[loc[1]:]
		if len(rest) > 240 {
			rest = rest[:240]
		}
		closeStart := findClosingTagStart(rest, tag)
		if closeStart < 0 {
			continue
		}
		inner := cleanHTMLText(rest[:closeStart])
		if m := reFirstNumber.FindStringSubmatch(inner); len(m) > 1 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 5000 {
				return n
			}
		}
	}
	return episodeCountFromText(catalogText(rawHTML))
}

func badgeClassHasEpisodeToken(lowerClass string) bool {
	fields := strings.FieldsFunc(lowerClass, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	for _, f := range fields {
		switch f {
		case "ep", "eps", "episode", "episodes":
			return true
		}
	}
	return false
}

// metadataChromeRanges locates navigation/footer/sidebar regions that should
// not contribute the page's own show metadata (related-title rails often
// advertise other shows' episode counts). Unlike chromeRanges, an <aside>
// whose class names it as the main content column is preserved.
var metadataSidebarTokens = []string{"sidebar", "side-bar", "side-section", "side-items", "widget", "related", "recommendation", "recommendations", "trending", "popular", "top-anime"}

func metadataChromeRanges(html string) [][2]int {
	var ranges [][2]int
	keepAside := func(openTag string) bool {
		classID := strings.ToLower(classIDText(openTag))
		// Sidebar/related tokens take precedence over generic "content":
		// class="sidebar-content" is still a sidebar, not the main column.
		if containsAnyToken(classID, chromeContainerTokens) || containsAnyToken(classID, metadataSidebarTokens) {
			return false
		}
		for _, token := range []string{"main", "content", "article", "primary", "entry"} {
			if containsAnyToken(classID, []string{token}) {
				return true
			}
		}
		return false
	}
	for _, loc := range reSemanticContainer.FindAllStringIndex(html, 320) {
		if insideChromeRegion(ranges, loc[0]) {
			continue
		}
		openTag := html[loc[0]:loc[1]]
		tagMatch := reOpenTagName.FindStringSubmatch(openTag)
		if tagMatch == nil {
			continue
		}
		tag := strings.ToLower(tagMatch[1])
		if tag == "aside" && keepAside(openTag) {
			continue
		}
		if end, ok := matchingContainerEnd(html, tag, loc[1]); ok {
			ranges = append(ranges, [2]int{loc[0], end})
		}
	}

	for _, loc := range reMetadataChromeContainer.FindAllStringIndex(html, 400) {
		if insideChromeRegion(ranges, loc[0]) {
			continue
		}
		openTag := html[loc[0]:loc[1]]
		classID := strings.ToLower(classIDText(openTag))
		if classID == "" || !containsAnyToken(classID, metadataSidebarTokens) {
			continue
		}
		m := reOpenTagName.FindStringSubmatch(openTag)
		if m == nil {
			continue
		}
		if end, ok := matchingContainerEnd(html, strings.ToLower(m[1]), loc[1]); ok {
			ranges = append(ranges, [2]int{loc[0], end})
		}
	}
	return ranges
}

func classIDText(openTag string) string {
	var parts []string
	for _, m := range reClassOrID.FindAllStringSubmatch(openTag, -1) {
		for _, g := range m[1:] {
			if strings.TrimSpace(g) != "" {
				parts = append(parts, strings.TrimSpace(g))
			}
		}
	}
	return strings.Join(parts, " ")
}

// mainContentHTML removes navigation/footer/sidebar regions before metadata
// extraction so unrelated recommendation cards cannot supply the show's
// episode total.
func mainContentHTML(html string) string {
	ranges := metadataChromeRanges(html)
	if len(ranges) == 0 {
		return html
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })
	var out strings.Builder
	pos := 0
	for _, r := range ranges {
		if r[0] < pos {
			if r[1] > pos {
				pos = r[1]
			}
			continue
		}
		if r[0] > len(html) {
			break
		}
		out.WriteString(html[pos:r[0]])
		if r[1] >= len(html) {
			pos = len(html)
		} else {
			pos = r[1]
		}
	}
	if pos < len(html) {
		out.WriteString(html[pos:])
	}
	return out.String()
}

// episodeCountFromJSONNode reads episode totals from catalog/API nodes,
// including season arrays that only carry per-season episode counts.
func episodeCountFromJSONNode(node map[string]any) int {
	return episodeCountFromJSONNodeValue(node, true)
}

// episodeCountFromJSONNodeValue reads an episode total from one catalog/API
// node. movieCounts enables the media_type=movie → 1 shortcut for card rows;
// whole-page scans disable it so a sidebar movie cannot turn a series page
// into a one-episode title.
func episodeCountFromJSONNodeValue(node map[string]any, movieCounts bool) int {
	if n := firstJSONNumber(node, jsonEpisodeCountKeys); n > 0 && n <= 5000 {
		return n
	}
	if movieCounts && jsonNodeIsMovie(node) {
		// TMDB-style catalog rows declare media_type; a film has exactly one
		// playable entry, so the row does not need a detail fetch to show Eps.
		return 1
	}
	if n := firstJSONNumber(node, []string{"episodes"}); n > 0 && n <= 5000 {
		return n
	}
	if episodes, ok := node["episodes"].([]any); ok && len(episodes) > 0 && len(episodes) <= 5000 {
		return len(episodes)
	}
	if seasons, ok := node["seasons"].([]any); ok {
		total := 0
		for _, raw := range seasons {
			season, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			num := firstJSONNumber(season, jsonSeasonKeys)
			count := firstJSONNumber(season, jsonEpisodeCountKeys)
			if num <= 0 || count <= 0 || count > 2000 {
				continue
			}
			total += count
		}
		if total > 0 && total <= 5000 {
			return total
		}
	}
	return 0
}

// jsonNodeIsMovie reports whether a catalog node declares itself a film.
// Only unambiguous values count: "tv"/"series" must fall through to real
// episode metadata, and trailers inside movie nodes are still one title.
func jsonNodeIsMovie(node map[string]any) bool {
	for _, key := range jsonMediaTypeKeys {
		raw, ok := node[key]
		if !ok {
			continue
		}
		s, ok := raw.(string)
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "movie", "film", "feature", "feature film", "feature-film":
			return true
		}
	}
	// TMDB-shaped movie cards omit media_type but always carry a release date
	// and artwork; TV entries use name/first_air_date instead. This is how
	// SPA search payloads distinguish films from shows without a detail call.
	return jsonNodeLooksLikeMovie(node)
}

// jsonNodeLooksLikeMovie detects the common movie-card shape used by TMDB and
// its clones. The field combination is deliberately narrow so a show row that
// merely has a release_date cannot be mistaken for a film.
func jsonNodeLooksLikeMovie(node map[string]any) bool {
	if _, hasTitle := node["title"]; !hasTitle {
		return false
	}
	if _, hasName := node["name"]; hasName {
		return false
	}
	if _, hasFirstAir := node["first_air_date"]; hasFirstAir {
		return false
	}
	if _, hasRelease := node["release_date"]; !hasRelease {
		return false
	}
	_, poster := node["poster_path"]
	_, backdrop := node["backdrop_path"]
	return poster || backdrop
}

var jsonRailTokens = map[string]bool{
	"related": true, "recommend": true, "recommended": true, "recommendation": true,
	"recommendations": true, "similar": true, "suggested": true, "suggestions": true,
	"trending": true, "popular": true, "latest": true, "recent": true,
	"upcoming": true, "featured": true, "other": true, "others": true,
	"unrelated": true, "sidebar": true, "rail": true, "carousel": true,
	"more": true, "top": true,
}

func isJSONRailKey(key string) bool {
	for _, tok := range identifierTokens(key) {
		if jsonRailTokens[tok] {
			return true
		}
	}
	return false
}

// episodeCountFromEmbeddedJSON scans markup-embedded JSON and raw API bodies
// for a usable episode total. Recommendation/sidebar branches are pruned and
// the first authoritative show payload wins so an unrelated show in a rail
// cannot inflate the page's total.
func episodeCountFromEmbeddedJSON(body string) int {
	var find func(v any, depth int) int
	find = func(v any, depth int) int {
		if depth > 12 {
			return 0
		}
		switch node := v.(type) {
		case map[string]any:
			if n := episodeCountFromJSONNodeValue(node, false); n > 0 {
				return n
			}
			keys := make([]string, 0, len(node))
			for key := range node {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				if isJSONRailKey(key) {
					continue
				}
				if n := find(node[key], depth+1); n > 0 {
					return n
				}
			}
		case []any:
			for _, child := range node {
				if n := find(child, depth+1); n > 0 {
					return n
				}
			}
		}
		return 0
	}
	for _, payload := range jsonPayloads(body) {
		if n := find(payload, 0); n > 0 {
			return n
		}
	}
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var direct any
		if json.Unmarshal([]byte(trimmed), &direct) == nil {
			if n := find(direct, 0); n > 0 {
				return n
			}
		}
	}
	return 0
}

// extractJSONCatalogCandidates walks embedded JSON for catalog entries that
// carry both a title and a link. This is how SPA sites expose their grid
// before the client renders it.
func extractJSONCatalogCandidates(baseURL, htmlBody string) []webAnimeLink {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []webAnimeLink
	index := make(map[string]int)
	nodes := 0
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if depth > 12 || nodes > 6000 {
			return
		}
		switch node := v.(type) {
		case map[string]any:
			nodes++
			title := firstJSONString(node, jsonTitleKeys)
			rawURL := firstJSONURL(node, jsonURLKeys)
			cover := firstJSONCover(node, jsonCoverKeys)
			if cover != "" {
				if ref, cErr := url.Parse(cover); cErr == nil && ref.User == nil {
					if absCover := base.ResolveReference(ref); (absCover.Scheme == "http" || absCover.Scheme == "https") && absCover.Host != "" {
						cover = absCover.String()
					} else {
						cover = ""
					}
				} else {
					cover = ""
				}
			}
			if title != "" && rawURL != "" {
				if strings.HasPrefix(rawURL, "http") || strings.HasPrefix(rawURL, "/") {
					if abs, ok := resolveSameHostURL(base, rawURL); ok {
						absPath := ""
						var absURL *url.URL
						if au, aErr := url.Parse(abs); aErr == nil {
							absPath = au.Path
							absURL = au
						}
						// Site-root entries are chrome/self links, not titles;
						// apply the same taxonomy/nav filters as anchors.
						if absPath != "" && absPath != "/" &&
							!isCategoryListingURL(absURL) &&
							!isRootCategorySlug(absURL, title) &&
							!reExcludedPath.MatchString(absPath) &&
							!reCatalogNavPrefix.MatchString(absPath) &&
							!hasBrokenCatalogPath(absPath) &&
							!strings.HasPrefix(strings.ToLower(absPath), "/page/") &&
							!navTitleWords[strings.ToLower(strings.TrimSpace(title))] &&
							!isNonContentTitle(title) &&
							!isBadgeOnlyTitle(title) &&
							!isGenericActionTitle(title) &&
							!strings.HasSuffix(strings.ToLower(strings.TrimSpace(title)), " logo") &&
							!isCodeArtifactTitle(title) && !isYearOnlyTitle(title) &&
							len([]rune(title)) >= 2 && len([]rune(title)) <= 160 {
							// Pages often repeat the same entry across payloads
							// (schedule + top10); keep the richest copy so the
							// first poster-less node cannot mask the artwork.
							duplicate := false
							episodes := episodeCountFromJSONNode(node)
							if i, ok := index[abs]; ok {
								duplicate = true
								if out[i].Cover == "" && cover != "" {
									out[i].Cover = cover
								}
								if out[i].Episodes <= 0 && episodes > 0 {
									out[i].Episodes = episodes
								}
								if isGenericActionTitle(out[i].Title) {
									out[i].Title = strings.TrimSpace(title)
								}
							}
							if !duplicate {
								index[abs] = len(out)
								seen[abs] = true
								out = append(out, webAnimeLink{Title: strings.TrimSpace(title), URL: abs, Cover: cover, Episodes: episodes})
							}
						}
					}
				}
			}
			for _, child := range node {
				walk(child, depth+1)
			}
		case []any:
			for _, child := range node {
				walk(child, depth+1)
			}
		}
	}
	for _, payload := range jsonPayloads(htmlBody) {
		walk(payload, 0)
	}
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

func firstJSONString(m map[string]any, keys []string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// firstJSONURL prefers values that are already absolute or rooted paths over
// bare slugs: pages often expose both ("detailUrl":"/series/x","slug":"x"),
// and resolving the slug against the site root would fabricate a dead URL.
func firstJSONURL(m map[string]any, keys []string) string {
	fallback := ""
	for _, k := range keys {
		s, ok := m[k].(string)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "http") || strings.HasPrefix(s, "/") {
			return s
		}
		if fallback == "" {
			fallback = s
		}
	}
	return fallback
}

func firstJSONCover(m map[string]any, keys []string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			continue
		}
		switch cover := v.(type) {
		case string:
			if u, ok := normalizeCoverString(cover); ok {
				return u
			}
		case map[string]any:
			for _, ck := range []string{"url", "large", "source", "src", "original", "preview", "small"} {
				if s, ok := cover[ck].(string); ok {
					if u, ok := normalizeCoverString(s); ok {
						return u
					}
				}
			}
		}
	}
	return ""
}

func normalizeCoverString(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "data:") {
		return "", false
	}
	if strings.HasPrefix(s, "http") || strings.HasPrefix(s, "/") {
		return s, true
	}
	return "", false
}

// extractJSONEpisodeLinks walks embedded JSON for episode entries: a numeric
// episode identifier plus a link, or season metadata with an episode count.
func extractJSONEpisodeLinks(baseURL, pageURL, htmlBody string) []webEpisodeLink {
	return extractJSONEpisodeLinksWithTemplate(baseURL, pageURL, htmlBody, buildEpisodeURLTemplate(pageURL, htmlBody))
}

// buildEpisodeURLTemplate recovers an episode-route template from the page:
// either s/e style query parameters (shuttle-style players) or a numeric
// /season/episode path tail (catalog-style show pages). Episode JSON often
// carries only season/episode numbers, so this lets the extractor synthesize
// links the client would have generated itself.
func buildEpisodeURLTemplate(pageURL, htmlBody string) func(season, ep int) string {
	base, err := url.Parse(pageURL)
	if err != nil || base.Host == "" {
		return nil
	}
	query := base.Query()
	seasonKey, epKey := "", ""
	for key := range query {
		low := strings.ToLower(key)
		if seasonKey == "" && (low == "s" || low == "season" || low == "season_number" || low == "seasonnumber") {
			seasonKey = key
		}
		if epKey == "" && (low == "e" || low == "ep" || low == "episode" || low == "episode_number" || low == "episodenumber") {
			epKey = key
		}
	}
	if seasonKey != "" && epKey != "" {
		return func(season, ep int) string {
			if ep <= 0 {
				return ""
			}
			u := *base
			q := u.Query()
			if season > 0 {
				q.Set(seasonKey, strconv.Itoa(season))
			}
			q.Set(epKey, strconv.Itoa(ep))
			u.RawQuery = q.Encode()
			u.Fragment = ""
			return u.String()
		}
	}
	// Prefer a route actually present in the markup, then the page URL itself
	// (an episode page can be used to derive siblings).
	for _, m := range reAnchorTag.FindAllStringSubmatch(htmlBody, 300) {
		href := firstAttrMatch(reAttrHref, m[1])
		if href == "" {
			continue
		}
		candidate, ok := resolveSameHostURL(base, href)
		if !ok {
			continue
		}
		if template := numericEpisodePathTemplate(candidate); template != nil {
			return template
		}
	}
	return numericEpisodePathTemplate(pageURL)
}

// numericEpisodePathTemplate converts /show/<slug>/<season>/<episode> into a
// template. Both trailing segments must be small positive numbers.
func numericEpisodePathTemplate(rawURL string) func(season, ep int) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) < 2 {
		return nil
	}
	ep, epErr := strconv.Atoi(segments[len(segments)-1])
	season, seasonErr := strconv.Atoi(segments[len(segments)-2])
	if epErr != nil || seasonErr != nil || ep <= 0 || ep > 5000 || season <= 0 || season > 100 {
		return nil
	}
	prefix := segments[:len(segments)-2]
	return func(wantSeason, wantEp int) string {
		if wantEp <= 0 {
			return ""
		}
		if wantSeason <= 0 {
			wantSeason = season
		}
		u2 := *u
		u2.RawQuery = ""
		u2.Fragment = ""
		parts := append(append([]string{}, prefix...), strconv.Itoa(wantSeason), strconv.Itoa(wantEp))
		u2.Path = "/" + strings.Join(parts, "/")
		return u2.String()
	}
}

// seasonFromPageURL reads the season currently selected by the page.
func seasonFromPageURL(rawURL string) int {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	for key, values := range u.Query() {
		low := strings.ToLower(key)
		if low != "s" && low != "season" && low != "season_number" && low != "seasonnumber" {
			continue
		}
		if len(values) > 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(values[0])); err == nil && n > 0 && n <= 100 {
				return n
			}
		}
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segments) >= 2 {
		ep, epErr := strconv.Atoi(segments[len(segments)-1])
		season, seasonErr := strconv.Atoi(segments[len(segments)-2])
		if epErr == nil && seasonErr == nil && ep > 0 && ep <= 5000 && season > 0 && season <= 100 {
			return season
		}
	}
	return 0
}

func extractJSONEpisodeLinksWithTemplate(baseURL, pageURL, htmlBody string, template func(season, ep int) string) []webEpisodeLink {
	base, err := url.Parse(pageURL)
	if err != nil {
		if base, err = url.Parse(baseURL); err != nil {
			return nil
		}
	}
	targetSeason := seasonFromPageURL(pageURL)
	if targetSeason <= 0 {
		targetSeason = 1
	}
	pageIDs := map[string]bool{}
	if pu, pErr := url.Parse(pageURL); pErr == nil {
		for _, id := range reTwoPlusDigits.FindAllString(pu.Path, -1) {
			pageIDs[id] = true
		}
	}
	jsonNumericID := func(raw any) string {
		switch v := raw.(type) {
		case string:
			v = strings.TrimSpace(v)
			if reAllDigits.MatchString(v) {
				return v
			}
		case float64:
			if v >= 1 && v == float64(int64(v)) {
				return strconv.FormatInt(int64(v), 10)
			}
		case int:
			if v >= 1 {
				return strconv.Itoa(v)
			}
		}
		return ""
	}
	showIDKeys := []string{"show_id", "showId", "showID", "media_id", "mediaId",
		"anime_id", "animeId", "series_id", "seriesId", "mal_id", "malId"}
	// A node describing one episode/season is allowed to carry its own local
	// numeric id (e.g. {"id":1,"episode":1}) even when the page URL contains a
	// different show id. Containers (nodes holding episode/season collections)
	// are still show-scoped and get pruned on an id mismatch.
	jsonNodeIsEpisodeLeaf := func(node map[string]any) bool {
		for k, v := range node {
			lk := strings.ToLower(k)
			if !strings.Contains(lk, "episode") && !strings.Contains(lk, "season") {
				continue
			}
			switch v.(type) {
			case []any, map[string]any:
				return false
			}
		}
		return firstJSONNumber(node, jsonEpKeys) > 0 || firstJSONNumber(node, jsonSeasonKeys) > 0
	}
	seen := make(map[string]bool)
	var out []webEpisodeLink
	add := func(season, num int, rawURL, mode string) {
		if num <= 0 || num > 5000 {
			return
		}
		abs := ""
		if rawURL != "" {
			if resolved, ok := resolveSameHostURL(base, rawURL); ok {
				abs = resolved
			}
		}
		if abs == "" && template != nil && season > 0 {
			abs = template(season, num)
		}
		if abs == "" {
			return
		}
		key := abs + "|" + mode
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, webEpisodeLink{Number: num, Label: strconv.Itoa(num), URL: abs, Mode: mode})
	}
	nodes := 0
	var walk func(v any, depth int, parentKey string)
	walk = func(v any, depth int, parentKey string) {
		if depth > 12 || nodes > 8000 {
			return
		}
		switch node := v.(type) {
		case map[string]any:
			nodes++
			if len(pageIDs) > 0 {
				hasExplicitShowID := false
				idMatches := false
				for _, key := range showIDKeys {
					if raw, ok := node[key]; ok {
						if id := jsonNumericID(raw); id != "" {
							hasExplicitShowID = true
							if pageIDs[id] {
								idMatches = true
							}
						}
					}
				}
				if raw, ok := node["id"]; ok {
					if id := jsonNumericID(raw); id != "" && pageIDs[id] {
						idMatches = true
					}
				}
				if !idMatches {
					if hasExplicitShowID {
						return
					}
					if raw, ok := node["id"]; ok {
						if jsonNumericID(raw) != "" && !jsonNodeIsEpisodeLeaf(node) {
							return
						}
					}
				}
			}
			num := firstJSONNumber(node, jsonEpKeys)
			rawURL := firstJSONURL(node, jsonURLKeys)
			mode := ""
			if jsonNodeMentionsDub(node) {
				mode = "dub"
			}
			addedByURL := false
			if num > 0 && num <= 5000 && rawURL != "" {
				add(firstJSONNumber(node, jsonSeasonKeys), num, rawURL, mode)
				addedByURL = true
			}
			// Season summaries (TMDB and similar): season number + episode
			// count, with no per-episode objects in the payload.
			if template != nil {
				season := firstJSONNumber(node, jsonSeasonKeys)
				count := firstJSONNumber(node, jsonEpisodeCountKeys)
				if season > 0 && season == targetSeason && count > 0 && count <= 2000 {
					for ep := 1; ep <= count; ep++ {
						add(season, ep, "", "")
					}
				}
			}
			// `episodes` arrays often carry only season/episode numbers when
			// the API is consumed by a JS router that builds the URL itself.
			// Nodes that already supplied a URL were added above; don't add a
			// second untagged copy of the same episode.
			if template != nil && parentKey == "episodes" && !addedByURL && rawURL == "" {
				ep := firstJSONNumber(node, jsonEpKeys)
				season := firstJSONNumber(node, jsonSeasonKeys)
				if season <= 0 {
					season = targetSeason
				}
				if ep > 0 && season == targetSeason {
					add(season, ep, "", mode)
				}
			}
			for key, child := range node {
				if isJSONRailKey(key) {
					continue
				}
				walk(child, depth+1, strings.ToLower(key))
			}
		case []any:
			for _, child := range node {
				walk(child, depth+1, parentKey)
			}
		}
	}
	for _, payload := range jsonPayloads(htmlBody) {
		walk(payload, 0, "")
	}
	// Rendered API bodies are passed in directly (already JSON), so parse the
	// document itself too instead of only looking for markup-embedded payloads.
	trimmed := strings.TrimSpace(htmlBody)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var direct any
		if json.Unmarshal([]byte(trimmed), &direct) == nil {
			walk(direct, 0, "")
		}
	}
	return out
}

func firstJSONNumber(m map[string]any, keys []string) int {
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			continue
		}
		switch n := v.(type) {
		case float64:
			if n > 0 {
				return int(n)
			}
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && parsed > 0 {
				return parsed
			}
		case json.Number:
			if parsed, err := n.Int64(); err == nil && parsed > 0 {
				return int(parsed)
			}
		}
	}
	return 0
}

func jsonNodeMentionsDub(m map[string]any) bool {
	for _, v := range m {
		if s, ok := v.(string); ok {
			low := strings.ToLower(s)
			if low == "dub" || low == "dubbed" || strings.Contains(low, "dub ") || strings.HasSuffix(low, " dub") {
				return true
			}
		}
	}
	return false
}

// extractOptionEpisodes reads <select> episode pickers (common on
// series sites): <option value="/episode/x-2.html">Episode 2</option>.
func extractOptionEpisodes(pageURL, htmlBody string) []webEpisodeLink {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	var out []webEpisodeLink
	for _, sel := range reSelectBlock.FindAllStringSubmatch(htmlBody, 6) {
		for _, opt := range reOptionTag.FindAllStringSubmatch(sel[1], 600) {
			attrs, inner := opt[1], opt[2]
			value := firstAttrMatch(reAttrValue, attrs)
			if value == "" {
				continue
			}
			abs, ok := resolveSameHostURL(base, value)
			if !ok {
				continue
			}
			text := cleanHTMLText(inner)
			num := 0
			if m := reEpInText.FindStringSubmatch(text); len(m) > 1 {
				num, _ = strconv.Atoi(m[1])
			}
			if num <= 0 {
				if m := reSeasonEpText.FindStringSubmatch(text); len(m) > 1 {
					num, _ = strconv.Atoi(m[1])
				}
			}
			if num <= 0 {
				num = episodeNumberFromURL(abs)
			}
			if num <= 0 || num > 5000 {
				continue
			}
			out = append(out, webEpisodeLink{Number: num, Label: strconv.Itoa(num), URL: abs, Mode: detectEpisodeMode(text, attrs, abs)})
		}
	}
	return out
}

// mergeEpisodeLinks appends extras in number order, keeping the first link per
// (number, mode) pair so anchor-derived links stay authoritative.
func mergeEpisodeLinks(primary, extras []webEpisodeLink) []webEpisodeLink {
	type key struct {
		num  int
		mode string
	}
	seen := make(map[key]bool, len(primary)+len(extras))
	out := make([]webEpisodeLink, 0, len(primary)+len(extras))
	for _, l := range append(append([]webEpisodeLink{}, primary...), extras...) {
		k := key{l.Number, l.Mode}
		if seen[k] || l.Number <= 0 {
			continue
		}
		seen[k] = true
		out = append(out, l)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Number != out[j].Number {
			return out[i].Number < out[j].Number
		}
		return out[i].Mode < out[j].Mode
	})
	return out
}

// discoverSearchFromJSONLD reads schema.org SearchAction templates. Many sites
// publish their search URL there even when the visible <form> is JS-rendered.
func discoverSearchFromJSONLD(base *url.URL, htmlBody string) (searchPath, searchParam string) {
	for _, block := range reLDJSONBlock.FindAllStringSubmatch(htmlBody, 8) {
		var v any
		if json.Unmarshal([]byte(strings.TrimSpace(block[1])), &v) != nil {
			continue
		}
		if p, q, ok := searchActionTarget(base, v); ok {
			return p, q
		}
	}
	return "", ""
}

func searchActionTarget(base *url.URL, v any) (string, string, bool) {
	switch node := v.(type) {
	case map[string]any:
		typ, _ := node["@type"].(string)
		if strings.Contains(strings.ToLower(typ), "searchaction") {
			if tmpl := searchActionTemplate(node["target"]); tmpl != "" {
				return parseSearchTemplate(base, tmpl)
			}
		}
		for _, child := range node {
			if p, q, ok := searchActionTarget(base, child); ok {
				return p, q, true
			}
		}
	case []any:
		for _, child := range node {
			if p, q, ok := searchActionTarget(base, child); ok {
				return p, q, true
			}
		}
	}
	return "", "", false
}

func searchActionTemplate(target any) string {
	switch t := target.(type) {
	case string:
		return t
	case map[string]any:
		for _, k := range []string{"urlTemplate", "url", "@id", "target"} {
			if s, ok := t[k].(string); ok && s != "" {
				return s
			}
		}
	case []any:
		for _, child := range t {
			if s := searchActionTemplate(child); s != "" {
				return s
			}
		}
	}
	return ""
}

func parseSearchTemplate(base *url.URL, tmpl string) (string, string, bool) {
	tmpl = strings.TrimSpace(tmpl)
	m := reURLPlaceholder.FindStringSubmatch(tmpl)
	if m == nil {
		return "", "", false
	}
	u, err := url.Parse(tmpl)
	if err != nil {
		return "", "", false
	}
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return "", "", false
	}
	if u.Scheme != "" && u.Host == "" {
		return "", "", false
	}
	if u.User != nil {
		return "", "", false
	}
	// Absolute/protocol-relative templates must stay on the base origin;
	// cross-origin SearchAction URLs cannot be adopted as this source's search
	// route (they'd otherwise be reduced to a misleading local path).
	if u.IsAbs() || u.Host != "" {
		if base == nil {
			return "", "", false
		}
		scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
		if scheme == "" {
			scheme = strings.ToLower(strings.TrimSpace(base.Scheme))
		}
		if scheme != "http" && scheme != "https" {
			return "", "", false
		}
		if !sameWebOrigin(base, &url.URL{Scheme: scheme, Host: u.Host}) {
			return "", "", false
		}
	}
	// Query placeholder ("?s={search_term_string}"): the query key is the
	// usable parameter; keep static query parameters (e.g. ?type=anime) so
	// buildSearchURL merges them with the substituted query.
	for key, vals := range u.Query() {
		for _, v := range vals {
			if strings.Contains(v, "{") {
				path := u.Path
				if path == "" {
					path = "/"
				}
				q := u.Query()
				q.Del(key)
				if encoded := q.Encode(); encoded != "" {
					path += "?" + encoded
				}
				return path, key, true
			}
		}
	}
	// Placeholder lives in the path (e.g. "/search/{keyword}.html"); keep the
	// template (and any static query) so buildSearchURL can substitute it.
	path := u.Path
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return path, m[1], true
}
