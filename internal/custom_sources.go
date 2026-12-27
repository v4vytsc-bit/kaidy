package internal

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/v4vytsc-bit/kaidy/internal/providers"
)

// CustomSourceConfig defines a user-supplied Consumet, generic web scraper, or shell command provider.
type CustomSourceConfig struct {
	Name        string `json:"name"`
	Type        string `json:"type"` // "consumet", "web", or "command"
	BaseURL     string `json:"base_url,omitempty"`
	Command     string `json:"command,omitempty"`
	Referrer    string `json:"referrer,omitempty"`
	SearchPath  string `json:"search_path,omitempty"`
	SearchParam string `json:"search_param,omitempty"`
	TokenEnv    string `json:"token_env,omitempty"` // name of env var holding bearer token (never raw token)
	Enabled     bool   `json:"enabled"`
	Temporary   bool   `json:"temporary,omitempty"` // session-only custom source (never persisted to disk)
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

func lookupCustomStreamHeaders(_ string) (string, string) { return "", "" }

func fetchCustomWebHomepageCards(ctx context.Context, client *http.Client, baseURL string) []webAnimeLink {
	finalURL, body, reason := fetchWebHTML(ctx, client, baseURL+"/")
	if reason != "" || body == "" {
		return nil
	}
	effectiveBase := baseURL
	if finalURL != "" {
		if u, err := url.Parse(finalURL); err == nil && u.Host != "" {
			effectiveBase = u.Scheme + "://" + u.Host
		}
	}
	return extractAnimeCandidates(effectiveBase, body)
}

// NormalizeCustomSourceName converts a user-entered name into a valid provider identifier.
func NormalizeCustomSourceName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// CustomSourcesFilePath returns the path to custom_sources.json under configDir.
func CustomSourcesFilePath(configDir string) string {
	configDir = strings.TrimSpace(os.ExpandEnv(configDir))
	if configDir == "" {
		home, _ := os.UserHomeDir()
		configDir = filepath.Join(home, ".config", "kaidy")
	}
	return filepath.Join(configDir, "custom_sources.json")
}

// LoadCustomSources reads custom_sources.json from configDir (supports AES-256-GCM encrypted envelopes and legacy plaintext JSON).
func LoadCustomSources(configDir string) ([]CustomSourceConfig, error) {
	path := CustomSourcesFilePath(configDir)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data, wasEncrypted, err := decryptTokenBytes(path, raw)
	if err != nil {
		return nil, err
	}
	var out []CustomSourceConfig
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if !wasEncrypted && len(out) > 0 {
		if enc, encErr := encryptTokenBytes(path, data); encErr == nil {
			_ = writeFileAtomic(path, enc, 0o600)
		}
	}
	for i := range out {
		out[i].Name = NormalizeCustomSourceName(out[i].Name)
		out[i].Type = normalizeCustomSourceType(out[i].Type)
		out[i].BaseURL = strings.TrimRight(strings.TrimSpace(out[i].BaseURL), "/")
		out[i].Command = strings.TrimSpace(out[i].Command)
		out[i].Referrer = strings.TrimSpace(out[i].Referrer)
		out[i].SearchPath = strings.TrimSpace(out[i].SearchPath)
		out[i].SearchParam = strings.TrimSpace(out[i].SearchParam)
		out[i].TokenEnv = strings.TrimSpace(out[i].TokenEnv)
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

// CleanCustomSources normalizes and deduplicates a slice of CustomSourceConfig.
func CleanCustomSources(list []CustomSourceConfig) []CustomSourceConfig {
	clean := make([]CustomSourceConfig, 0, len(list))
	seen := make(map[string]bool)
	for _, src := range list {
		src.Name = NormalizeCustomSourceName(src.Name)
		if src.Name == "" || seen[src.Name] {
			continue
		}
		seen[src.Name] = true
		src.Type = normalizeCustomSourceType(src.Type)
		src.BaseURL = strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
		src.Command = strings.TrimSpace(src.Command)
		src.Referrer = strings.TrimSpace(src.Referrer)
		src.SearchPath = strings.TrimSpace(src.SearchPath)
		src.SearchParam = strings.TrimSpace(src.SearchParam)
		src.TokenEnv = strings.TrimSpace(src.TokenEnv)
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

// SaveCustomSources writes permanent custom sources (encrypted with AES-256-GCM) to custom_sources.json
// and live-updates the provider registry with both permanent and session-only temporary sources.
func SaveCustomSources(configDir string, list []CustomSourceConfig) error {
	clean := CleanCustomSources(list)
	persisted := make([]CustomSourceConfig, 0, len(clean))
	for _, src := range clean {
		if !src.Temporary {
			persisted = append(persisted, src)
		}
	}

	path := CustomSourcesFilePath(configDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(persisted, "", "  ")
	if err != nil {
		return err
	}
	encrypted, err := encryptTokenBytes(path, raw)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, encrypted, 0o600); err != nil {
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
		providers.Register(providers.Meta{
			Name:            cfg.Name,
			Referrer:        cfg.Referrer,
			DefaultDisabled: !cfg.Enabled,
			DisableReason:   "disabled in Sources settings",
		}, func() providers.Provider {
			return &customProvider{cfg: cfg, httpClient: sharedHTTPClient}
		})
		registeredCustomSources = append(registeredCustomSources, cfg.Name)
	}
}

type customProvider struct {
	cfg        CustomSourceConfig
	httpClient *http.Client
}

func (p *customProvider) Name() string { return p.cfg.Name }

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
	switch p.cfg.Type {
	case "command":
		return p.episodesCommand(showID, mode)
	case "web":
		return p.episodesWeb(showID)
	default:
		return p.episodesConsumet(showID)
	}
}

func (p *customProvider) GetEpisodeURL(config providers.PlaybackConfig, id string, epNo int) ([]string, error) {
	return p.GetEpisodeURLForMode(config, id, epNo, config.SubOrDub)
}

func (p *customProvider) GetEpisodeURLForMode(_ providers.PlaybackConfig, id string, epNo int, mode string) ([]string, error) {
	switch p.cfg.Type {
	case "command":
		return p.streamCommand(id, epNo, mode)
	case "web":
		return p.streamWeb(id, epNo)
	default:
		return p.streamConsumet(id, epNo)
	}
}

func sameURLOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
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
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Kaidy/1.1")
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
		return fmt.Errorf("custom source %q JSON response exceeded %d bytes", p.cfg.Name, maxCustomJSONBytes)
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

func (p *customProvider) streamConsumet(showID string, epNo int) ([]string, error) {
	epID := ""
	if eps, err := p.fetchConsumetInfo(showID); err == nil {
		for _, ep := range eps {
			if int(ep.Number+0.001) == epNo {
				epID = ep.ID
				break
			}
		}
	}
	if epID == "" {
		epID = fmt.Sprintf("%s-episode-%d", showID, epNo)
	}
	var parsed struct {
		Sources []struct {
			URL string `json:"url"`
		} `json:"sources"`
	}
	u := fmt.Sprintf("%s/watch/%s", p.cfg.BaseURL, url.PathEscape(epID))
	if err := p.fetchJSON(u, &parsed); err != nil {
		return nil, err
	}
	links := make([]string, 0, len(parsed.Sources))
	for _, s := range parsed.Sources {
		if strings.TrimSpace(s.URL) != "" {
			links = append(links, strings.TrimSpace(s.URL))
		}
	}
	return links, nil
}

func (p *customProvider) runCommand(args ...string) ([]byte, error) {
	if strings.TrimSpace(p.cfg.Command) == "" {
		return nil, fmt.Errorf("custom command source %q has empty command", p.cfg.Name)
	}
	parts := strings.Fields(p.cfg.Command)
	cmdArgs := append(parts[1:], args...)
	cmd := exec.Command(parts[0], cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s failed: %v (%s)", p.cfg.Name, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func (p *customProvider) searchCommand(query, mode string) ([]providers.SelectionOption, error) {
	raw, err := p.runCommand("search", query, mode)
	if err != nil {
		return nil, err
	}
	var items []struct {
		ID    string `json:"id"`
		Key   string `json:"key"`
		Title string `json:"title"`
		Label string `json:"label"`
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
		opts = append(opts, providers.SelectionOption{Key: k, Title: t, Label: t})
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
	return eps, nil
}

func (p *customProvider) streamCommand(showID string, epNo int, mode string) ([]string, error) {
	raw, err := p.runCommand("stream", showID, fmt.Sprintf("%d", epNo), mode)
	if err != nil {
		return nil, err
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		return arr, nil
	}
	var obj struct {
		URLs []string `json:"urls"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	return obj.URLs, nil
}
