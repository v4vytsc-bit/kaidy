package manga

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// SiteSession holds optional user-supplied credentials (cookie header, bearer/API token,
// or custom mirror BaseURL) for a manga source.
type SiteSession struct {
	Cookie  string `json:"cookie,omitempty"`
	Token   string `json:"token,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
}

var (
	siteSessionsMu sync.RWMutex
	siteSessions   = make(map[string]SiteSession)
)

// NormalizeSiteName canonicalizes a manga site identifier.
func NormalizeSiteName(site string) string {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "mangadex", "md", "mangadex.org":
		return "mangadex"
	case "weebcentral", "weeb-central", "wc", "weebcentral.com":
		return "weebcentral"
	case "mangadot", "mangadot.net", "mangadot.to", "mdot":
		return "mangadot"
	case "comix", "comix.li", "comix.st", "comix.ws", "comix.to", "mycomix.info", "cx":
		return "comix"
	default:
		return strings.ToLower(strings.TrimSpace(site))
	}
}

// SiteLoginURL returns the official sign-in / mirror directory page for site.
func SiteLoginURL(site string) string {
	switch NormalizeSiteName(site) {
	case "mangadot":
		return "https://mangadot.net/login"
	case "comix":
		return "https://mycomix.info"
	case "weebcentral":
		return "https://weebcentral.com/login"
	case "mangadex":
		return "https://mangadex.org"
	default:
		return ""
	}
}

// SessionsFilePath returns <storagePath>/manga_sessions.json.
func SessionsFilePath(storagePath string) string {
	if strings.TrimSpace(storagePath) == "" {
		return ""
	}
	return filepath.Join(os.ExpandEnv(storagePath), "manga_sessions.json")
}

// LoadSiteSessions reads manga_sessions.json into memory if present.
func LoadSiteSessions(storagePath string) error {
	path := SessionsFilePath(storagePath)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var parsed map[string]SiteSession
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	cleaned := make(map[string]SiteSession, len(parsed))
	for k, v := range parsed {
		name := NormalizeSiteName(k)
		if name == "" {
			continue
		}
		v.Cookie = strings.TrimSpace(v.Cookie)
		v.Token = strings.TrimSpace(v.Token)
		v.BaseURL = strings.TrimRight(strings.TrimSpace(v.BaseURL), "/")
		if v.Cookie != "" || v.Token != "" || v.BaseURL != "" {
			cleaned[name] = v
		}
	}
	siteSessionsMu.Lock()
	siteSessions = cleaned
	siteSessionsMu.Unlock()
	return nil
}

// SaveSiteSession saves/updates a single site session to disk with 0600 permissions.
func SaveSiteSession(storagePath, site string, sess SiteSession) error {
	name := NormalizeSiteName(site)
	if name == "" {
		return nil
	}
	sess.Cookie = strings.TrimSpace(sess.Cookie)
	sess.Token = strings.TrimSpace(sess.Token)
	sess.BaseURL = strings.TrimRight(strings.TrimSpace(sess.BaseURL), "/")

	siteSessionsMu.Lock()
	defer siteSessionsMu.Unlock()
	if sess.Cookie == "" && sess.Token == "" && sess.BaseURL == "" {
		delete(siteSessions, name)
	} else {
		siteSessions[name] = sess
	}
	return writeSiteSessionsLocked(storagePath)
}

// ClearSiteSession removes any stored session for site.
func ClearSiteSession(storagePath, site string) error {
	return SaveSiteSession(storagePath, site, SiteSession{})
}

func writeSiteSessionsLocked(storagePath string) error {
	path := SessionsFilePath(storagePath)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(siteSessions, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// GetSiteSession returns the configured session for site if present.
func GetSiteSession(site string) (SiteSession, bool) {
	name := NormalizeSiteName(site)
	siteSessionsMu.RLock()
	defer siteSessionsMu.RUnlock()
	sess, ok := siteSessions[name]
	return sess, ok
}

// SetSiteSessionsForTest replaces in-memory sessions in unit tests.
func SetSiteSessionsForTest(m map[string]SiteSession) {
	siteSessionsMu.Lock()
	defer siteSessionsMu.Unlock()
	siteSessions = make(map[string]SiteSession, len(m))
	for k, v := range m {
		siteSessions[NormalizeSiteName(k)] = v
	}
}

// ApplySiteAuth attaches user-configured Cookie and Bearer token headers for site.
func ApplySiteAuth(req *http.Request, site string) {
	if req == nil || site == "" {
		return
	}
	sess, ok := GetSiteSession(site)
	if !ok {
		return
	}
	if sess.Cookie != "" && req.Header.Get("Cookie") == "" {
		req.Header.Set("Cookie", sess.Cookie)
	}
	if sess.Token != "" && req.Header.Get("Authorization") == "" {
		tok := sess.Token
		if !strings.HasPrefix(strings.ToLower(tok), "bearer ") {
			tok = "Bearer " + tok
		}
		req.Header.Set("Authorization", tok)
	}
}
