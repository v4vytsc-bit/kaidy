package desktop

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed kaidy.png
var embeddedIconPNG []byte

//go:embed kaidy.ico
var embeddedIconICO []byte

// InstallOptions configures where the Start Menu / App Launcher shortcut points.
type InstallOptions struct {
	// HomeDir overrides the user home directory (defaults to os.UserHomeDir).
	HomeDir string
	// ExecPath is the path to the kaidy binary (defaults to os.Executable / "kaidy").
	ExecPath string
	// CustomIconDir is checked for user-supplied kaidy.png / kaidy.ico before
	// falling back to the embedded icon.
	CustomIconDir string
	// OS overrides runtime.GOOS for testing.
	OS string
}

func resolveHome(home string) (string, error) {
	if strings.TrimSpace(home) != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

func resolveExec(execPath string) string {
	if strings.TrimSpace(execPath) != "" {
		return execPath
	}
	if p, err := os.Executable(); err == nil && p != "" {
		return p
	}
	return "kaidy"
}

func resolveOS(osName string) string {
	if strings.TrimSpace(osName) != "" {
		return osName
	}
	return runtime.GOOS
}

// ShortcutPath returns the platform-native path of Kaidy's Start Menu / App Launcher shortcut.
func ShortcutPath(homeDir, osName string) (string, error) {
	home, err := resolveHome(homeDir)
	if err != nil {
		return "", err
	}
	switch resolveOS(osName) {
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Kaidy.lnk"), nil
	case "darwin":
		return filepath.Join(home, "Applications", "Kaidy.app"), nil
	default:
		return filepath.Join(home, ".local", "share", "applications", "kaidy.desktop"), nil
	}
}

// IsInstalled reports whether Kaidy's Start Menu / App Launcher icon currently exists.
func IsInstalled(homeDir string) bool {
	return isInstalledForOS(homeDir, runtime.GOOS)
}

func isInstalledForOS(homeDir, osName string) bool {
	p, err := ShortcutPath(homeDir, osName)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

// Install creates Kaidy's Start Menu / App Launcher entry and installs its icon.
func Install(opts InstallOptions) (string, error) {
	home, err := resolveHome(opts.HomeDir)
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	execPath := resolveExec(opts.ExecPath)
	osName := resolveOS(opts.OS)

	switch osName {
	case "windows":
		return installWindows(home, execPath, opts.CustomIconDir)
	case "darwin":
		return installDarwin(home, execPath, opts.CustomIconDir)
	default:
		return installLinux(home, execPath, opts.CustomIconDir)
	}
}

// Remove deletes Kaidy's Start Menu / App Launcher entry and installed icon copy.
func Remove(homeDir string) error {
	return removeForOS(homeDir, runtime.GOOS)
}

func removeForOS(homeDir, osName string) error {
	home, err := resolveHome(homeDir)
	if err != nil {
		return err
	}
	p, err := ShortcutPath(home, osName)
	if err != nil {
		return err
	}
	switch resolveOS(osName) {
	case "darwin":
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case "windows":
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	default:
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		iconPath := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "kaidy.png")
		_ = os.Remove(iconPath)
		return nil
	}
}

func loadIconBytes(customDir, fileName string, fallback []byte) []byte {
	if strings.TrimSpace(customDir) != "" {
		if data, err := os.ReadFile(filepath.Join(customDir, fileName)); err == nil && len(data) > 0 {
			return data
		}
	}
	return fallback
}

func installLinux(home, execPath, customIconDir string) (string, error) {
	iconDir := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		return "", fmt.Errorf("create icon dir: %w", err)
	}
	iconPath := filepath.Join(iconDir, "kaidy.png")
	iconBytes := loadIconBytes(customIconDir, "kaidy.png", embeddedIconPNG)
	if err := os.WriteFile(iconPath, iconBytes, 0o644); err != nil {
		return "", fmt.Errorf("write icon: %w", err)
	}

	appDir := filepath.Join(home, ".local", "share", "applications")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return "", fmt.Errorf("create applications dir: %w", err)
	}
	desktopPath := filepath.Join(appDir, "kaidy.desktop")
	escapedExec := execPath
	if strings.ContainsAny(escapedExec, " \t") {
		escapedExec = `"` + strings.ReplaceAll(escapedExec, `"`, `\"`) + `"`
	}
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Kaidy
GenericName=Anime Client
Comment=Watch anime, download episodes, and sync trackers from the terminal
Exec=%s
Icon=%s
Terminal=true
Categories=AudioVideo;Video;Player;
Keywords=anime;mpv;anilist;myanimelist;streaming;
StartupNotify=false
`, escapedExec, iconPath)

	if err := os.WriteFile(desktopPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write desktop entry: %w", err)
	}

	// Best-effort refresh of icon & desktop entry caches (skip during temp-dir unit tests).
	if !strings.HasPrefix(filepath.Clean(home), filepath.Clean(os.TempDir())) {
		if gtkCache, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
			_ = exec.Command(gtkCache, "-f", "-t", filepath.Join(home, ".local", "share", "icons", "hicolor")).Run()
		}
		if updater, err := exec.LookPath("update-desktop-database"); err == nil {
			_ = exec.Command(updater, appDir).Run()
		}
		for _, bin := range []string{"kbuildsycoca6", "kbuildsycoca5"} {
			if sycoca, err := exec.LookPath(bin); err == nil {
				if err := exec.Command(sycoca).Run(); err == nil {
					break
				}
			}
		}
	}
	return desktopPath, nil
}

func installDarwin(home, execPath, customIconDir string) (string, error) {
	appPath := filepath.Join(home, "Applications", "Kaidy.app")
	macOSDir := filepath.Join(appPath, "Contents", "MacOS")
	resDir := filepath.Join(appPath, "Contents", "Resources")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(resDir, 0o755); err != nil {
		return "", err
	}

	iconBytes := loadIconBytes(customIconDir, "kaidy.png", embeddedIconPNG)
	if err := os.WriteFile(filepath.Join(resDir, "kaidy.png"), iconBytes, 0o644); err != nil {
		return "", err
	}

	escaped := strings.ReplaceAll(execPath, `"`, `\"`)
	launcher := fmt.Sprintf(`#!/usr/bin/env bash
osascript -e 'tell application "Terminal" to do script "\"%s\""' -e 'tell application "Terminal" to activate'
`, escaped)
	if err := os.WriteFile(filepath.Join(macOSDir, "Kaidy"), []byte(launcher), 0o755); err != nil {
		return "", err
	}

	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Kaidy</string>
  <key>CFBundleDisplayName</key><string>Kaidy</string>
  <key>CFBundleIdentifier</key><string>io.github.v4vytscbit.kaidy</string>
  <key>CFBundleVersion</key><string>1.1.17</string>
  <key>CFBundleExecutable</key><string>Kaidy</string>
  <key>CFBundleIconFile</key><string>kaidy.png</string>
  <key>CFBundlePackageType</key><string>APPL</string>
</dict>
</plist>
`
	if err := os.WriteFile(filepath.Join(appPath, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		return "", err
	}
	return appPath, nil
}

func installWindows(home, execPath, customIconDir string) (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		localAppData = filepath.Join(home, "AppData", "Local")
	}
	iconDir := filepath.Join(localAppData, "kaidy")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		return "", err
	}
	iconPath := filepath.Join(iconDir, "kaidy.ico")
	iconBytes := loadIconBytes(customIconDir, "kaidy.ico", embeddedIconICO)
	if err := os.WriteFile(iconPath, iconBytes, 0o644); err != nil {
		return "", err
	}

	lnkPath, err := ShortcutPath(home, "windows")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(lnkPath), 0o755); err != nil {
		return "", err
	}

	psQuote := func(s string) string {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	script := fmt.Sprintf(
		`$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut(%s); $s.TargetPath = %s; $s.IconLocation = %s; $s.Description = 'Kaidy Anime CLI & TUI'; $s.Save()`,
		psQuote(lnkPath), psQuote(execPath), psQuote(iconPath+",0"),
	)
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("create Windows Start Menu shortcut: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return lnkPath, nil
}
