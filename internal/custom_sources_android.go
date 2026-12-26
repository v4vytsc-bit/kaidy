//go:build android

package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/v4vytsc-bit/kaidy/internal/providers"
	"github.com/v4vytsc-bit/kaidy/internal/providers/anikoto"
)

// CustomSourceConfig defines a user-supplied Consumet, generic web scraper, or shell command provider.
type CustomSourceConfig struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "consumet", "web", or "command"
	BaseURL     string `json:"base_url,omitempty"`
	Command     string `json:"command,omitempty"`
	Referrer    string `json:"referrer,omitempty"`
	TokenEnv    string `json:"token_env,omitempty"`
	SearchPath  string `json:"search_path,omitempty"`
	SearchParam string `json:"search_param,omitempty"`
	Enabled     bool   `json:"enabled"`
}

func normalizeCustomSourceType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "command":
		return "command"
	case "web":
		return "web"
	default:
		return "consumet"
	}
}

var (
	customSourcesMu         sync.Mutex
	registeredCustomSources []string
	activeCustomSources     []CustomSourceConfig
	activeCustomPath        string
	activeCustomLoaded      bool
)

// NormalizeCustomSourceName converts a user-entered name into a valid provider
// identifier. Only lowercase ASCII letters and digits survive so names can
// never inject quotes/brackets/qualifier separators into the provider registry
// or panic registration.
func NormalizeCustomSourceName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// reservedCustomSourceNames contains every built-in provider canonical name
// and normalized alias/domain form, derived from the provider registry at
// startup. Custom sources must never overwrite or unregister them.
var reservedCustomSourceNames = func() map[string]bool {
	out := make(map[string]bool)
	for _, form := range providers.RegisteredNameForms() {
		if normalized := NormalizeCustomSourceName(form); normalized != "" {
			out[normalized] = true
		}
	}
	return out
}()

func isReservedCustomSourceName(name string) bool {
	name = NormalizeCustomSourceName(name)
	if name == "" {
		return false
	}
	return reservedCustomSourceNames[name]
}

// ValidateCustomSourceName validates and canonicalizes a user-entered source
// name. It rejects empty names, embedded qualifier separators/control
// characters, oversized names, and built-in provider collisions.
func ValidateCustomSourceName(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("source name is required")
	}
	if len([]rune(trimmed)) > 64 {
		return "", fmt.Errorf("source name is too long (max 64 characters)")
	}
	for _, r := range trimmed {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		if r == ' ' || r == '-' || r == '_' {
			continue
		}
		return "", fmt.Errorf("source name may contain only letters, digits, spaces, hyphens and underscores")
	}
	name := NormalizeCustomSourceName(trimmed)
	if name == "" {
		return "", fmt.Errorf("source name is required")
	}
	if isReservedCustomSourceName(name) {
		return "", fmt.Errorf("source name %q is reserved for a built-in provider", name)
	}
	return name, nil
}

// CustomSourcesFilePath returns the path to custom_sources.json under configDir.
func CustomSourcesFilePath(configDir string) string {
	configDir = strings.TrimSpace(ExpandConfigPath(configDir))
	if configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".config", "kaidy-beta")
	}
	return filepath.Join(configDir, "custom_sources.json")
}

// LoadCustomSources reads custom_sources.json from configDir (returns empty slice when missing).
func LoadCustomSources(configDir string) ([]CustomSourceConfig, error) {
	path := CustomSourcesFilePath(configDir)
	data, err := readFileLimited(path, 1<<20)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []CustomSourceConfig
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if len(out) > 256 {
		out = out[:256]
	}
	for i := range out {
		out[i].Name = NormalizeCustomSourceName(out[i].Name)
		out[i].Type = normalizeCustomSourceType(out[i].Type)
		out[i].BaseURL = strings.TrimRight(strings.TrimSpace(out[i].BaseURL), "/")
		out[i].Command = strings.TrimSpace(out[i].Command)
		out[i].Referrer = strings.TrimSpace(out[i].Referrer)
		out[i].TokenEnv = strings.TrimSpace(out[i].TokenEnv)
		out[i].SearchPath = sanitizeSearchPathForBase(out[i].BaseURL, out[i].SearchPath)
		out[i].SearchParam = strings.TrimSpace(out[i].SearchParam)
	}
	return out, nil
}

// CustomSourceNames returns the set of currently registered custom provider names.
func CustomSourceNames() map[string]bool {
	customSourcesMu.Lock()
	defer customSourcesMu.Unlock()
	out := make(map[string]bool, len(registeredCustomSources))
	for _, n := range registeredCustomSources {
		out[n] = true
	}
	return out
}

// LoadAndRegisterCustomSources loads custom_sources.json from configDir and syncs the provider registry.
func LoadAndRegisterCustomSources(configDir string) error {
	list, err := LoadCustomSources(configDir)
	if err != nil {
		return err
	}
	RegisterCustomSourcesForDir(configDir, list)
	return nil
}

// CustomSourceConfigForProvider returns the active custom source configuration
// registered under a provider name.
func CustomSourceConfigForProvider(name string) (CustomSourceConfig, bool) {
	name = NormalizeCustomSourceName(name)
	customSourcesMu.Lock()
	defer customSourcesMu.Unlock()
	for _, src := range activeCustomSources {
		if src.Name == name {
			return src, true
		}
	}
	return CustomSourceConfig{}, false
}

// CleanCustomSources normalizes and deduplicates a slice of CustomSourceConfig.
func CleanCustomSources(list []CustomSourceConfig) []CustomSourceConfig {
	clean := make([]CustomSourceConfig, 0, len(list))
	seen := make(map[string]bool)
	for _, src := range list {
		src.Name = NormalizeCustomSourceName(src.Name)
		if src.Name == "" || seen[src.Name] || isReservedCustomSourceName(src.Name) {
			continue
		}
		seen[src.Name] = true
		src.Type = normalizeCustomSourceType(src.Type)
		src.BaseURL = strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
		src.Command = strings.TrimSpace(src.Command)
		src.Referrer = strings.TrimSpace(src.Referrer)
		src.TokenEnv = strings.TrimSpace(src.TokenEnv)
		src.SearchPath = sanitizeSearchPathForBase(src.BaseURL, src.SearchPath)
		src.SearchParam = strings.TrimSpace(src.SearchParam)
		clean = append(clean, src)
	}
	return clean
}

// ActiveCustomSources returns active in-memory custom sources for configDir when loaded
// (preserving session-only sources added during `-nh` mode), or loads from disk otherwise.
func ActiveCustomSources(configDir string) ([]CustomSourceConfig, error) {
	path := CustomSourcesFilePath(configDir)
	customSourcesMu.Lock()
	if activeCustomLoaded && (activeCustomPath == "" || activeCustomPath == path) {
		out := append([]CustomSourceConfig(nil), activeCustomSources...)
		customSourcesMu.Unlock()
		return out, nil
	}
	customSourcesMu.Unlock()
	return LoadCustomSources(configDir)
}

var customSourcesSaveMu sync.Mutex

// SaveCustomSources writes custom sources to custom_sources.json and live-updates the provider registry.
func SaveCustomSources(configDir string, list []CustomSourceConfig) error {
	customSourcesSaveMu.Lock()
	defer customSourcesSaveMu.Unlock()

	clean := CleanCustomSources(list)
	raw, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(CustomSourcesFilePath(configDir), raw, 0o600); err != nil {
		return err
	}
	RegisterCustomSourcesForDir(configDir, clean)
	return nil
}

// RegisterCustomSources reconciles dynamic custom providers in the global provider registry.
func RegisterCustomSources(list []CustomSourceConfig) {
	RegisterCustomSourcesForDir("", list)
}

// RegisterCustomSourcesForDir reconciles dynamic custom providers in memory for configDir without touching disk.
func RegisterCustomSourcesForDir(configDir string, list []CustomSourceConfig) {
	clean := CleanCustomSources(list)
	path := ""
	if strings.TrimSpace(configDir) != "" {
		path = CustomSourcesFilePath(configDir)
	}

	customSourcesMu.Lock()
	defer customSourcesMu.Unlock()

	for _, prev := range registeredCustomSources {
		providers.Unregister(prev)
	}
	registeredCustomSources = nil
	activeCustomSources = append([]CustomSourceConfig(nil), clean...)
	activeCustomPath = path
	activeCustomLoaded = true

	for _, src := range clean {
		cfg := src
		meta := providers.Meta{
			Name:            cfg.Name,
			Referrer:        cfg.Referrer,
			DefaultDisabled: !cfg.Enabled,
			DisableReason:   "disabled in Sources settings",
			// Custom source links may be short-lived or session-bound and
			// the host cannot know their TTL. Resolve fresh at playback time
			// instead of handing mpv a prefetched URL much later.
			NoPrefetch: true,
		}
		if cfg.Type == "web" && isAnikotoWebsite(cfg.BaseURL) {
			builtIn, _ := providers.MetaFor("anikoto")
			meta.Referrer = builtIn.Referrer
			meta.NoPrefetch = builtIn.NoPrefetch
			providers.Register(meta, func() providers.Provider {
				return &customAnikotoProvider{name: cfg.Name}
			})
		} else {
			providers.Register(meta, func() providers.Provider {
				return &customProvider{cfg: cfg, httpClient: sharedHTTPClient}
			})
		}
		registeredCustomSources = append(registeredCustomSources, cfg.Name)
	}
}

func effectiveURLPort(u *url.URL) string {
	if u == nil {
		return ""
	}
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

func sameURLOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return effectiveURLPort(a) == effectiveURLPort(b)
}

func isAnikotoWebsite(rawURL string) bool {
	fullURL, _, err := NormalizeWebSourceURL(rawURL)
	if err != nil {
		return false
	}
	u, err := url.Parse(fullURL)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if port := u.Port(); port != "" {
		want := "80"
		if strings.EqualFold(u.Scheme, "https") {
			want = "443"
		}
		if port != want {
			return false
		}
	}
	meta, ok := providers.MetaForWebDomain(u.Hostname())
	return ok && meta.Name == "anikoto"
}

// anikotoWatchSlug extracts the show slug from a /watch/<slug>[...] path,
// matching the segment case-insensitively like the built-in resolver.
func anikotoWatchSlug(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(segments); i++ {
		if strings.EqualFold(strings.TrimSpace(segments[i]), "watch") {
			slug := strings.TrimSpace(segments[i+1])
			if slug != "" && !strings.ContainsAny(slug, "/?#") {
				return slug, true
			}
		}
	}
	return "", false
}

// Keep the custom source name while using the existing Anikoto integration and playback hints.
type customAnikotoProvider struct {
	anikoto.Provider
	name string
}

func (p *customAnikotoProvider) Name() string { return p.name }

func (p *customAnikotoProvider) EpisodesList(id, mode string) ([]string, error) {
	return p.Provider.EpisodesList(anikotoCustomShowID(id), mode)
}

func (p *customAnikotoProvider) GetEpisodeURL(config providers.PlaybackConfig, id string, epNo int) ([]string, error) {
	return p.GetEpisodeURLForMode(config, id, epNo, config.SubOrDub)
}

func (p *customAnikotoProvider) GetEpisodeURLForMode(config providers.PlaybackConfig, id string, epNo int, mode string) ([]string, error) {
	links, _, err := p.GetEpisodeURLForModeWithHints(config, id, epNo, mode)
	return links, err
}

func (p *customAnikotoProvider) GetEpisodeURLForModeWithHints(config providers.PlaybackConfig, id string, epNo int, mode string) ([]string, map[string]providers.StreamPlaybackHint, error) {
	return p.Provider.GetEpisodeURLForModeWithHints(config, anikotoCustomShowID(id), epNo, mode)
}

func (p *customAnikotoProvider) ShowIDFromURL(rawURL string) (string, bool) {
	if !isAnikotoWebsite(rawURL) {
		return "", false
	}
	raw := strings.TrimSpace(rawURL)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	if _, ok := anikotoWatchSlug(u); !ok {
		return "", false
	}
	u.Fragment = ""
	return u.String(), true
}

// The generic scraper stored full watch URLs in existing mappings.
func anikotoCustomShowID(id string) string {
	u, err := url.Parse(id)
	if err != nil || !u.IsAbs() || !isAnikotoWebsite(id) {
		return id
	}
	if slug, ok := anikotoWatchSlug(u); ok {
		return slug
	}
	return id
}

type customProvider struct {
	cfg        CustomSourceConfig
	httpClient *http.Client
}

func (p *customProvider) Name() string { return p.cfg.Name }

// ShowIDFromURL lets catalog rows for generic web sources map their page URL
// directly to the provider ID, skipping title search ambiguity.
func (p *customProvider) ShowIDFromURL(rawURL string) (string, bool) {
	if p.cfg.Type != "web" {
		return "", false
	}
	base, err := url.Parse(strings.TrimSpace(p.cfg.BaseURL))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.User != nil {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", false
	}
	if !sameURLOrigin(base, u) {
		return "", false
	}
	basePath := strings.TrimRight(base.Path, "/")
	if basePath != "" && basePath != "/" {
		rawPath := strings.TrimRight(u.Path, "/")
		if rawPath != basePath && !strings.HasPrefix(rawPath, basePath+"/") {
			return "", false
		}
	}
	u.Fragment = ""
	return u.String(), true
}

func (p *customProvider) SearchAnime(query, mode string) ([]providers.SelectionOption, error) {
	switch p.cfg.Type {
	case "command":
		return p.searchCommand(query, mode)
	case "web":
		return p.searchWeb(query)
	default:
		return p.searchConsumet(query)
	}
}

func (p *customProvider) EpisodesList(showID, mode string) ([]string, error) {
	showID = strings.TrimSpace(showID)
	mode = providers.NormalizeTranslationType(mode)
	if showID == "" {
		return nil, fmt.Errorf("%s requires a show ID to list %s episodes", p.Name(), mode)
	}
	switch p.cfg.Type {
	case "command":
		return p.episodesCommand(showID, mode)
	case "web":
		return p.episodesWeb(showID, mode)
	default:
		return p.episodesConsumet(showID)
	}
}

func (p *customProvider) GetEpisodeURL(config providers.PlaybackConfig, id string, epNo int) ([]string, error) {
	return p.GetEpisodeURLForMode(config, id, epNo, config.SubOrDub)
}

func (p *customProvider) GetEpisodeURLForMode(_ providers.PlaybackConfig, id string, epNo int, mode string) ([]string, error) {
	id = strings.TrimSpace(id)
	mode = providers.NormalizeTranslationType(mode)
	if id == "" {
		return nil, fmt.Errorf("%s requires a show ID for episode %d (%s)", p.Name(), epNo, mode)
	}
	if epNo <= 0 {
		return nil, fmt.Errorf("%s episode number must be positive, got %d (%s)", p.Name(), epNo, mode)
	}
	switch p.cfg.Type {
	case "command":
		return p.streamCommand(id, epNo, mode)
	case "web":
		return p.streamWeb(id, epNo, mode)
	default:
		return p.streamConsumet(id, epNo)
	}
}

func (p *customProvider) fetchJSON(rawURL string, out any) error {
	baseRaw := strings.TrimSpace(p.cfg.BaseURL)
	if baseRaw == "" {
		return fmt.Errorf("custom source %q has empty base_url", p.cfg.Name)
	}
	baseURL, err := url.Parse(baseRaw)
	if err != nil || baseURL.Host == "" || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return fmt.Errorf("custom source %q has an invalid base_url", p.cfg.Name)
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		return fmt.Errorf("custom source %q has an invalid API URL", p.cfg.Name)
	}
	if !sameURLOrigin(baseURL, parsed) {
		return fmt.Errorf("custom source %q refused cross-origin API URL %s", p.cfg.Name, parsed.Host)
	}
	client := p.httpClient
	if client == nil && sharedHTTPClient != nil && !isProductionSharedClient(sharedHTTPClient) {
		// Explicitly injected clients (tests/fixtures) are trusted.
		client = sharedHTTPClient
	}
	if client == nil || isProductionSharedClient(client) {
		// A user-configured remote API must not redirect/probe local services.
		client = getSafeWebHTTPClient()
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", webBrowserUserAgent)
	if p.cfg.TokenEnv != "" {
		if req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
			return fmt.Errorf("custom source %q requires an HTTPS endpoint for bearer authentication", p.cfg.Name)
		}
		token := strings.TrimSpace(os.Getenv(p.cfg.TokenEnv))
		if token == "" || strings.ContainsAny(token, " \t\r\n") {
			return fmt.Errorf("custom source %q needs a valid API bearer token in %s", p.cfg.Name, p.cfg.TokenEnv)
		}
		checkRedirect := client.CheckRedirect
		authClient := *client
		authClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
			if next.URL.Scheme != "https" || !strings.EqualFold(next.URL.Host, req.URL.Host) || next.URL.User != nil {
				return http.ErrUseLastResponse
			}
			if checkRedirect != nil {
				return checkRedirect(next, via)
			}
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		}
		client = &authClient
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	const maxCustomJSONBytes = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCustomJSONBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxCustomJSONBytes {
		return fmt.Errorf("custom source %q API response exceeds %d bytes", p.cfg.Name, maxCustomJSONBytes)
	}
	return json.Unmarshal(body, out)
}

func (p *customProvider) searchConsumet(query string) ([]providers.SelectionOption, error) {
	var parsed struct {
		Results []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Image string `json:"image"`
		} `json:"results"`
	}
	u := fmt.Sprintf("%s/%s", p.cfg.BaseURL, url.PathEscape(query))
	if err := p.fetchJSON(u, &parsed); err != nil {
		return nil, err
	}
	opts := make([]providers.SelectionOption, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		if strings.TrimSpace(r.ID) == "" {
			continue
		}
		t := strings.TrimSpace(r.Title)
		if t == "" {
			t = r.ID
		}
		opts = append(opts, providers.SelectionOption{
			Key:       r.ID,
			Title:     t,
			Label:     t,
			Thumbnail: r.Image,
		})
	}
	return opts, nil
}

type consumetEpisode struct {
	ID     string  `json:"id"`
	Number float64 `json:"number"`
}

func (p *customProvider) fetchConsumetInfo(showID string) ([]consumetEpisode, error) {
	var parsed struct {
		Episodes []consumetEpisode `json:"episodes"`
	}
	u := fmt.Sprintf("%s/info/%s", p.cfg.BaseURL, url.PathEscape(showID))
	if err := p.fetchJSON(u, &parsed); err != nil {
		return nil, err
	}
	return parsed.Episodes, nil
}

func (p *customProvider) episodesConsumet(showID string) ([]string, error) {
	eps, err := p.fetchConsumetInfo(showID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(eps))
	for _, ep := range eps {
		out = append(out, fmt.Sprintf("%g", ep.Number))
	}
	return out, nil
}

func resolveCustomSourceStreamURL(baseURL, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty stream URL")
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid stream URL %q: %w", raw, err)
	}
	if !ref.IsAbs() {
		baseRaw := strings.TrimSpace(baseURL)
		if baseRaw == "" {
			return "", fmt.Errorf("relative stream URL %q requires a base URL", raw)
		}
		base, err := url.Parse(baseRaw)
		if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.User != nil {
			return "", fmt.Errorf("invalid stream base URL %q", baseRaw)
		}
		ref = base.ResolveReference(ref)
	}
	if ref.Host == "" || (ref.Scheme != "http" && ref.Scheme != "https") || ref.User != nil {
		return "", fmt.Errorf("unsupported stream URL %q (only http/https is allowed)", raw)
	}
	return ref.String(), nil
}

func (p *customProvider) normalizeStreamLinks(raw []string) ([]string, error) {
	links := make([]string, 0, len(raw))
	baseRaw := strings.TrimSpace(p.cfg.BaseURL)
	baseURL, _ := url.Parse(baseRaw)
	for _, item := range raw {
		if strings.TrimSpace(item) == "" {
			continue
		}
		resolved, err := resolveCustomSourceStreamURL(p.cfg.BaseURL, item)
		if err != nil {
			return nil, fmt.Errorf("custom source %q: %w", p.cfg.Name, err)
		}
		parsed, err := url.Parse(resolved)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
			return nil, fmt.Errorf("custom source %q: unsupported stream URL %q", p.cfg.Name, resolved)
		}
		// Relative links resolve to the configured API origin (which may be a
		// user-run local server). Absolute links to other private hosts are
		// never handed to mpv/downloaders. When a remote API base is configured,
		// also resolve DNS so a hostname that points at loopback/RFC1918 space
		// cannot slip through (the local command type is user-authored code and
		// may legitimately return arbitrary hosts).
		if baseURL == nil || !sameURLOrigin(baseURL, parsed) {
			validator := validatePublicHTTPURL
			if baseRaw != "" && p.usesProductionHTTPClient() {
				validator = validatePublicStreamTarget
			}
			if err := validator(resolved); err != nil {
				return nil, fmt.Errorf("custom source %q: %w", p.cfg.Name, err)
			}
		}
		links = append(links, resolved)
	}
	return links, nil
}

func (p *customProvider) streamConsumet(showID string, epNo int) ([]string, error) {
	eps, err := p.fetchConsumetInfo(showID)
	if err != nil {
		return nil, fmt.Errorf("custom source %q episode %d: %w", p.cfg.Name, epNo, err)
	}
	epID := ""
	for _, ep := range eps {
		if int(ep.Number+0.001) == epNo && strings.TrimSpace(ep.ID) != "" {
			epID = strings.TrimSpace(ep.ID)
			break
		}
	}
	if epID == "" {
		return nil, fmt.Errorf("custom source %q has no episode %d for show %s", p.cfg.Name, epNo, showID)
	}
	var parsed struct {
		Sources []struct {
			URL string `json:"url"`
		} `json:"sources"`
	}
	u := fmt.Sprintf("%s/watch/%s", p.cfg.BaseURL, url.PathEscape(epID))
	if err := p.fetchJSON(u, &parsed); err != nil {
		return nil, fmt.Errorf("custom source %q episode %d: %w", p.cfg.Name, epNo, err)
	}
	raw := make([]string, 0, len(parsed.Sources))
	for _, s := range parsed.Sources {
		raw = append(raw, s.URL)
	}
	return p.normalizeStreamLinks(raw)
}

// splitCommandLine parses a command line with single/double quotes and
// backslash escapes, so custom source commands can pass arguments containing
// spaces instead of being split on every whitespace run.
func splitCommandLine(line string) ([]string, error) {
	var (
		parts   []string
		cur     strings.Builder
		inToken bool
		quote   rune
		escaped bool
	)
	flush := func() {
		if inToken {
			parts = append(parts, cur.String())
			cur.Reset()
			inToken = false
		}
	}
	for _, r := range line {
		if escaped {
			cur.WriteRune(r)
			inToken = true
			escaped = false
			continue
		}
		if quote != 0 {
			if r == '\\' && quote == '"' {
				escaped = true
				continue
			}
			if r == quote {
				quote = 0
				continue
			}
			cur.WriteRune(r)
			inToken = true
			continue
		}
		switch r {
		case '\\':
			escaped = true
			inToken = true
		case '\'', '"':
			quote = r
			inToken = true
		default:
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
				flush()
				continue
			}
			cur.WriteRune(r)
			inToken = true
		}
	}
	if escaped {
		return nil, fmt.Errorf("unfinished escape in command")
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in command")
	}
	flush()
	return parts, nil
}

// customCommandTimeout is a var so tests can exercise the timeout path quickly.
var customCommandTimeout = 15 * time.Second

// boundedCommandBuffer caps output retained from external commands while
// draining (and discarding) the rest so a chatty child cannot block or exhaust
// memory. The full output is never embedded in an error message.
type boundedCommandBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedCommandBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.limit = 4 << 20
	}
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			_, _ = b.buf.Write(p[:remaining])
			b.truncated = true
		} else {
			_, _ = b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *boundedCommandBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *boundedCommandBuffer) String() string { return b.buf.String() }

func boundedSnippet(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}

func (p *customProvider) runCommand(args ...string) ([]byte, error) {
	if strings.TrimSpace(p.cfg.Command) == "" {
		return nil, fmt.Errorf("custom command source %q has empty command", p.cfg.Name)
	}
	parts, err := splitCommandLine(p.cfg.Command)
	if err != nil || len(parts) == 0 {
		if err == nil {
			err = fmt.Errorf("empty command")
		}
		return nil, fmt.Errorf("custom command source %q: %v", p.cfg.Name, err)
	}
	cmdArgs := append(parts[1:], args...)
	ctx, cancel := context.WithTimeout(context.Background(), customCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, parts[0], cmdArgs...)
	configureCommandProcessGroup(cmd)
	cmd.Cancel = func() error {
		killCommandProcessGroup(cmd)
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	const maxCommandOutputBytes = 4 << 20
	stdout := &boundedCommandBuffer{limit: maxCommandOutputBytes}
	stderr := &boundedCommandBuffer{limit: 8 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s timed out after %s", p.cfg.Name, customCommandTimeout)
		}
		snippet := boundedSnippet(stderr.String(), 400)
		if snippet != "" {
			return nil, fmt.Errorf("%s failed: %v (%s)", p.cfg.Name, err, snippet)
		}
		return nil, fmt.Errorf("%s failed: %v", p.cfg.Name, err)
	}
	if stdout.truncated {
		return nil, fmt.Errorf("%s produced more than %d bytes of output", p.cfg.Name, maxCommandOutputBytes)
	}
	return stdout.Bytes(), nil
}

func (p *customProvider) searchCommand(query, mode string) ([]providers.SelectionOption, error) {
	raw, err := p.runCommand("search", query, mode)
	if err != nil {
		return nil, err
	}
	var items []struct {
		ID        string `json:"id"`
		Key       string `json:"key"`
		Title     string `json:"title"`
		Label     string `json:"label"`
		Image     string `json:"image"`
		Thumbnail string `json:"thumbnail"`
		Episodes  int    `json:"episodes"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	opts := make([]providers.SelectionOption, 0, len(items))
	for _, it := range items {
		k := strings.TrimSpace(it.ID)
		if k == "" {
			k = strings.TrimSpace(it.Key)
		}
		if k == "" {
			continue
		}
		t := strings.TrimSpace(it.Title)
		if t == "" {
			t = strings.TrimSpace(it.Label)
		}
		if t == "" {
			t = k
		}
		thumb := strings.TrimSpace(it.Image)
		if thumb == "" {
			thumb = strings.TrimSpace(it.Thumbnail)
		}
		opts = append(opts, providers.SelectionOption{
			Key:       k,
			Title:     t,
			Label:     t,
			Thumbnail: thumb,
		})
	}
	return opts, nil
}

func (p *customProvider) episodesCommand(showID, mode string) ([]string, error) {
	raw, err := p.runCommand("episodes", showID, mode)
	if err != nil {
		return nil, err
	}
	var eps []string
	if err := json.Unmarshal(raw, &eps); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(eps))
	for _, ep := range eps {
		if ep = strings.TrimSpace(ep); ep != "" {
			out = append(out, ep)
		}
	}
	return out, nil
}

func (p *customProvider) streamCommand(showID string, epNo int, mode string) ([]string, error) {
	raw, err := p.runCommand("stream", showID, fmt.Sprintf("%d", epNo), mode)
	if err != nil {
		return nil, err
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		links, err := p.normalizeStreamLinks(arr)
		if err != nil {
			return nil, fmt.Errorf("custom command source %q episode %d: %w", p.cfg.Name, epNo, err)
		}
		return links, nil
	}
	var obj struct {
		URLs []string `json:"urls"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("custom command source %q episode %d: %w", p.cfg.Name, epNo, err)
	}
	links, err := p.normalizeStreamLinks(obj.URLs)
	if err != nil {
		return nil, fmt.Errorf("custom command source %q episode %d: %w", p.cfg.Name, epNo, err)
	}
	return links, nil
}
