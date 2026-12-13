package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxInstallAndRemoveWithEmbeddedAndCustomIcon(t *testing.T) {
	home := t.TempDir()
	if isInstalledForOS(home, "linux") {
		t.Fatalf("expected shortcut not installed initially")
	}

	path, err := Install(InstallOptions{
		HomeDir:  home,
		ExecPath: "/usr/local/bin/kaidy",
		OS:       "linux",
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if !isInstalledForOS(home, "linux") {
		t.Fatalf("expected shortcut to be installed at %s", path)
	}

	desktopData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(desktopData)
	if !strings.Contains(s, "Name=Kaidy") || !strings.Contains(s, "GenericName=Anime Client") || strings.Contains(s, "Anime Streamer") || !strings.Contains(s, "Terminal=true") || !strings.Contains(s, "Exec=/usr/local/bin/kaidy") {
		t.Fatalf("unexpected .desktop contents:\n%s", s)
	}

	iconPath := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "kaidy.png")
	iconData, err := os.ReadFile(iconPath)
	if err != nil || !bytes.HasPrefix(iconData, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("expected valid embedded PNG icon at %s", iconPath)
	}

	// Verify user custom icon override works.
	customDir := t.TempDir()
	customPNG := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'C', 'U', 'S', 'T', 'O', 'M'}
	if err := os.WriteFile(filepath.Join(customDir, "kaidy.png"), customPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(InstallOptions{
		HomeDir:       home,
		ExecPath:      "/usr/local/bin/kaidy",
		CustomIconDir: customDir,
		OS:            "linux",
	}); err != nil {
		t.Fatalf("Install with custom icon failed: %v", err)
	}
	gotCustom, _ := os.ReadFile(iconPath)
	if !bytes.Equal(gotCustom, customPNG) {
		t.Fatalf("expected custom user icon to override embedded icon")
	}

	if err := removeForOS(home, "linux"); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if isInstalledForOS(home, "linux") {
		t.Fatalf("expected shortcut to be removed")
	}
}

func TestDarwinInstallAndRemove(t *testing.T) {
	home := t.TempDir()
	appPath, err := Install(InstallOptions{
		HomeDir:  home,
		ExecPath: "/usr/local/bin/kaidy",
		OS:       "darwin",
	})
	if err != nil {
		t.Fatalf("macOS Install failed: %v", err)
	}
	if !isInstalledForOS(home, "darwin") {
		t.Fatalf("expected Kaiday.app bundle at %s", appPath)
	}
	if _, err := os.Stat(filepath.Join(appPath, "Contents", "Info.plist")); err != nil {
		t.Fatalf("missing Info.plist: %v", err)
	}
	if err := removeForOS(home, "darwin"); err != nil {
		t.Fatalf("macOS Remove failed: %v", err)
	}
	if isInstalledForOS(home, "darwin") {
		t.Fatalf("expected Kaidy.app removed")
	}
}
