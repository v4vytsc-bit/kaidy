//go:build android

package internal

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	catalogHeading     = regexp.MustCompile(`(?is)<h[1-6]\b[^>]*>(.*?)</h[1-6]\s*>`)
	catalogImage       = regexp.MustCompile(`(?is)<img\b([^>]*)>`)
	catalogAlt         = regexp.MustCompile(`(?i)(?:^|\s)alt\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	catalogLazySrc     = regexp.MustCompile(`(?i)(?:^|\s)data-(?:src|original)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	catalogActionLabel = regexp.MustCompile(`(?i)^(?:view|watch)\s+(.+)$`)
)

func catalogCoverURL(base *url.URL, attrs string) string {
	if lazy := catalogImageURL(base, firstAttrMatch(catalogLazySrc, attrs)); lazy != "" {
		return lazy
	}
	return catalogImageURL(base, firstAttrMatch(reAttrSrc, attrs))
}

func catalogImageURL(base *url.URL, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	u, err := base.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}

func catalogTitle(attrs, content string) string {
	title := firstAttrMatch(reAttrTitle, attrs)
	heading := ""
	if match := catalogHeading.FindStringSubmatch(content); len(match) > 1 {
		heading = strings.TrimSpace(cleanHTMLText(match[1]))
	}
	alt := ""
	if img := catalogImage.FindStringSubmatch(content); len(img) > 1 {
		alt = strings.TrimSpace(firstAttrMatch(catalogAlt, img[1]))
		alt = strings.TrimSuffix(alt, " Cover")
		alt = strings.TrimSuffix(alt, " Poster")
	}
	if match := catalogActionLabel.FindStringSubmatch(strings.TrimSpace(title)); len(match) > 1 {
		subject := strings.TrimSpace(match[1])
		subjectLower := strings.ToLower(subject)
		switch {
		case heading != "" && strings.EqualFold(heading, subject):
			title = heading
		case alt != "" && strings.EqualFold(alt, subject):
			title = alt
		case heading != "" && len([]rune(heading)) >= 2 && strings.HasPrefix(subjectLower, strings.ToLower(heading)+" "):
			title = heading
		case alt != "" && len([]rune(alt)) >= 2 && strings.HasPrefix(subjectLower, strings.ToLower(alt)+" "):
			title = alt
		}
	}
	if title == "" {
		title = heading
	}
	if title == "" {
		title = alt
	}
	if title == "" {
		title = content
	}
	title = strings.TrimRight(catalogText(title), " ,")
	if size := utf8.RuneCountInString(title); size < 2 || size > 120 {
		return ""
	}
	switch strings.ToLower(title) {
	case "watch", "watch now", "details", "view details", "read more", "view all", "play", "anime", "poster", "cover", "home", "visit home", "community", "watch2gether":
		return ""
	}
	return title
}

func catalogText(raw string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, cleanHTMLText(raw))
}

func ExpandConfigPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return os.Expand(path, func(name string) string {
		if value, ok := os.LookupEnv(name); ok {
			return value
		}
		return "$" + name
	})
}

func readFileLimited(path string, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = 4 << 20
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file %s exceeds %d byte limit", path, limit)
	}
	return data, nil
}

func configureCommandProcessGroup(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

func killCommandProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}

type webRenderOptions struct {
	KeepHost    string
	Budget      time.Duration
	Settle      time.Duration
	Media       bool
	CaptureHTML bool
	CaptureJSON bool
	DialogCards bool
}

type webRenderMedia struct {
	URL      string
	Referrer string
	FrameURL string
}

type webRenderJSON struct {
	URL      string
	Body     string
	FrameURL string
}

type webRenderResult struct {
	URL   string
	HTML  string
	Media []webRenderMedia
	JSON  []webRenderJSON
}

// renderWebFallback is a no-op on Android (no headless desktop Chromium available);
// static HTML, JSON API, embed/AES, and Anikoto-mirror extractors still run in full.
func renderWebFallback(_ context.Context, _ string, _ webRenderOptions) webRenderResult {
	return webRenderResult{}
}

func webReasonWorthRender(_ string) bool          { return false }
func isUntrustedFrameURL(_ string) bool           { return false }
func renderFrameReferrer(frameURL, _ string) string { return frameURL }

type androidCatalogDetail struct {
	CoverURL      string
	TotalEpisodes int
}

func parseCatalogDetails(pageURL, body, _ string) androidCatalogDetail {
	var out androidCatalogDetail
	if base, err := url.Parse(pageURL); err == nil {
		if m := catalogImage.FindStringSubmatch(body); len(m) > 1 {
			out.CoverURL = catalogCoverURL(base, m[1])
		}
	}
	return out
}
