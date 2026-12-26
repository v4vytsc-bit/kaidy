package webui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/pkg/browser"
)

func findAppModeBrowser() string {
	switch runtime.GOOS {
	case "darwin":
		candidates := []string{
			"/Applications/Helium.app/Contents/MacOS/Helium",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
		for _, p := range candidates {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		return ""
	case "windows":
		for _, name := range []string{"msedge.exe", "chrome.exe", "brave.exe", "chromium.exe"} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
		return ""
	default:
		for _, name := range []string{
			"helium-browser",
			"helium",
			"chromium",
			"chromium-browser",
			"google-chrome",
			"google-chrome-stable",
			"brave-browser",
			"brave",
			"vivaldi",
			"microsoft-edge",
		} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
		return ""
	}
}

// OpenWindow launches the Web UI URL in the chosen window mode ("app", "browser", or "none").
func OpenWindow(targetURL, mode string) (*exec.Cmd, string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "app"
	}
	if mode == "none" {
		return nil, "none", nil
	}
	if mode == "app" {
		if bin := findAppModeBrowser(); bin != "" {
			args := []string{
				"--app=" + targetURL,
				"--new-window",
				"--window-size=1360,860",
			}
			if runtime.GOOS == "linux" {
				args = append(args, "--class=kaidy-web")
			}
			cmd := exec.Command(bin, args...)
			if err := cmd.Start(); err == nil {
				return cmd, "app (" + bin + ")", nil
			}
		}
	}
	if err := browser.OpenURL(targetURL); err != nil {
		return nil, "manual", fmt.Errorf("open browser: %w", err)
	}
	return nil, "browser", nil
}
