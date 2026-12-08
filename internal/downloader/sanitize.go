package downloader

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	invalidFilenameRE = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
	multiSpaceRE      = regexp.MustCompile(`\s+`)
)

// SanitizeFilename produces a safe cross-platform path component.
func SanitizeFilename(raw string) string {
	s := strings.TrimSpace(raw)
	s = invalidFilenameRE.ReplaceAllString(s, "_")
	s = multiSpaceRE.ReplaceAllString(s, " ")
	s = strings.Trim(s, " ._")
	if len(s) > 100 {
		s = strings.TrimSpace(s[:100])
	}
	if s == "" {
		return "anime"
	}
	return s
}

// OutputPath computes the destination path for a downloaded episode and ensures
// its parent directory exists.
func OutputPath(baseDir string, toCWD bool, animeTitle, epLabel, mode, ext string) (string, error) {
	safeTitle := SanitizeFilename(animeTitle)
	safeEp := SanitizeFilename(epLabel)
	if safeEp == "" {
		safeEp = "1"
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "dub" {
		mode = "sub"
	}
	if ext == "" {
		ext = ".mp4"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

	var dir string
	if toCWD {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
		dir = cwd
	} else {
		expanded := os.ExpandEnv(strings.TrimSpace(baseDir))
		if expanded == "" {
			home, _ := os.UserHomeDir()
			expanded = filepath.Join(home, "Videos", "kaidy")
		}
		dir = filepath.Join(expanded, safeTitle)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create download directory %s: %w", dir, err)
	}

	fileName := fmt.Sprintf("%s_ep%s_%s%s", safeTitle, safeEp, mode, ext)
	return filepath.Join(dir, fileName), nil
}
