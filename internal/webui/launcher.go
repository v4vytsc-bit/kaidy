package webui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pkg/browser"
)

func findAppModeBrowser() string {
	switch runtime.GOOS {
	case "darwin":
		homeDir, _ := os.UserHomeDir()
		relApps := []string{
			"Helium.app/Contents/MacOS/Helium",
			"Google Chrome.app/Contents/MacOS/Google Chrome",
			"Brave Browser.app/Contents/MacOS/Brave Browser",
			"Chromium.app/Contents/MacOS/Chromium",
			"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"Vivaldi.app/Contents/MacOS/Vivaldi",
			"Arc.app/Contents/MacOS/Arc",
			"Opera.app/Contents/MacOS/Opera",
			"Thorium.app/Contents/MacOS/Thorium",
		}
		roots := []string{"/Applications"}
		if strings.TrimSpace(homeDir) != "" {
			roots = append(roots, filepath.Join(homeDir, "Applications"))
		}
		for _, root := range roots {
			for _, rel := range relApps {
				p := filepath.Join(root, rel)
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
		return ""
	case "windows":
		// Check standard Windows install paths first (Edge is built into Windows 10/11
		// and is usually NOT on PATH, so checking ProgramFiles guarantees standalone app
		// windows on portable Windows builds instead of opening an external browser tab).
		pf86 := os.Getenv("ProgramFiles(x86)")
		pf := os.Getenv("ProgramFiles")
		localApp := os.Getenv("LocalAppData")
		paths := []string{
			filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(localApp, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			filepath.Join(localApp, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			filepath.Join(localApp, "Chromium", "Application", "chrome.exe"),
		}
		for _, p := range paths {
			if strings.TrimSpace(p) != "" {
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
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

func appWindowProfileDir(privateMode bool) (string, func()) {
	if privateMode {
		if tmp, err := os.MkdirTemp("", "kaidy-web-private-*"); err == nil {
			return tmp, func() { _ = os.RemoveAll(tmp) }
		}
		return "", func() {}
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(cacheRoot) == "" {
		return "", func() {}
	}
	dir := filepath.Join(cacheRoot, "kaidy", "web-app-profile")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", func() {}
	}
	return dir, func() {}
}

// OpenWindow launches the Web UI URL in the chosen window mode ("app", "browser", or "none").
// In "app" mode it opens a dedicated standalone frameless app window using an isolated profile
// (never opening a tab inside the user's regular browser, including Windows portable builds).
func OpenWindow(targetURL, mode string, privateMode bool) (*exec.Cmd, string, func(), error) {
	noop := func() {}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "app"
	}
	if mode == "none" {
		return nil, "none", noop, nil
	}
	if mode == "app" {
		if bin := findAppModeBrowser(); bin != "" {
			profileDir, cleanup := appWindowProfileDir(privateMode)
			args := []string{
				"--app=" + targetURL,
				"--new-window",
				"--window-size=1360,860",
				"--no-first-run",
				"--no-default-browser-check",
			}
			if profileDir != "" {
				args = append(args, "--user-data-dir="+profileDir)
			}
			if runtime.GOOS == "linux" {
				args = append(args, "--class=kaidy-web")
			}
			cmd := exec.Command(bin, args...)
			if err := cmd.Start(); err == nil {
				return cmd, "app (" + filepath.Base(bin) + ")", cleanup, nil
			}
			cleanup()
		}
		// On Windows, never silently dump the user into an external browser tab when app mode was requested.
		if runtime.GOOS == "windows" {
			return nil, "manual", noop, fmt.Errorf("no standalone WebView/Edge/Chrome app runtime found; open %s manually or pass -web-window browser", targetURL)
		}
	}
	if err := browser.OpenURL(targetURL); err != nil {
		return nil, "manual", noop, fmt.Errorf("open browser: %w", err)
	}
	return nil, "browser", noop, nil
}
