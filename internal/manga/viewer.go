package manga

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// OpenChapter opens downloaded chapter images in an image viewer or OS default handler.
func OpenChapter(dir string, pages []string, configuredViewer string) error {
	if len(pages) == 0 {
		return fmt.Errorf("no pages downloaded in %s", dir)
	}

	viewer := strings.TrimSpace(configuredViewer)
	if viewer != "" && !strings.EqualFold(viewer, "auto") {
		bin, err := exec.LookPath(viewer)
		if err != nil {
			return fmt.Errorf("configured manga viewer %q not found: %w", viewer, err)
		}
		return launchViewer(bin, viewer, pages)
	}

	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", pages[0]).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", pages[0]).Start()
	default:
		for _, candidate := range []string{"imv", "feh", "nsxiv", "sxiv", "loupe", "eog", "gwenview"} {
			if bin, err := exec.LookPath(candidate); err == nil {
				return launchViewer(bin, candidate, pages)
			}
		}
		if bin, err := exec.LookPath("xdg-open"); err == nil {
			return exec.Command(bin, pages[0]).Start()
		}
		return fmt.Errorf("chapters saved to %s (no image viewer found: install feh, imv, or nsxiv)", dir)
	}
}

func launchViewer(bin, name string, pages []string) error {
	var args []string
	switch strings.ToLower(name) {
	case "feh":
		args = append(args, "--scale-down", "--auto-zoom", "--title", "Kaidy Manga Reader")
		args = append(args, pages...)
	case "imv", "nsxiv", "sxiv":
		args = append(args, pages...)
	case "xdg-open":
		args = []string{pages[0]}
	default:
		args = append(args, pages...)
	}
	return exec.Command(bin, args...).Start()
}
