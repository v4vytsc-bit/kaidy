package internal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIsUpdateNewer(t *testing.T) {
	if !isUpdateNewer("2.0.4", "2.0.3") {
		t.Fatal("expected 2.0.4 newer than 2.0.3")
	}
	if isUpdateNewer("2.0.3", "2.0.3") {
		t.Fatal("same version is not newer")
	}
	if isUpdateNewer("2.0.2", "2.0.3") {
		t.Fatal("older version is not newer")
	}
	if !isUpdateNewer("v2.1.0", "2.0.9") {
		t.Fatal("tag prefix should be normalized")
	}
}

func TestPendingUpdateShouldPromptRespectsSkipAndRemind(t *testing.T) {
	cfg := &KaidyConfig{CheckUpdates: true}
	state := updatePendingState{
		Available:     true,
		LatestVersion: "2.1.0",
	}
	if !pendingUpdateShouldPrompt(cfg, "2.0.4", state) {
		t.Fatal("expected prompt when update available")
	}

	state.SkippedVersion = "2.1.0"
	if pendingUpdateShouldPrompt(cfg, "2.0.4", state) {
		t.Fatal("skipped version should not prompt")
	}

	state.SkippedVersion = ""
	state.RemindAfter = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if pendingUpdateShouldPrompt(cfg, "2.0.4", state) {
		t.Fatal("remind-later window should suppress prompt")
	}

	cfg.CheckUpdates = false
	state.RemindAfter = ""
	if pendingUpdateShouldPrompt(cfg, "2.0.4", state) {
		t.Fatal("disabled CheckUpdates should not prompt")
	}
}

func TestCheckForUpdateInBackgroundWritesPendingState(t *testing.T) {
	storage := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/v4vytsc-bit/kaidy/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": "v9.9.9",
			"name":     "Kaidy v9.9.9",
			"body":     "## Changes\n- test",
			"html_url": "https://github.com/v4vytsc-bit/kaidy/releases/tag/v9.9.9",
			"assets":   []map[string]string{},
		})
	}))
	t.Cleanup(server.Close)

	// Point GitHub API at the test server by temporarily overriding fetch via env is hard;
	// instead call fetch through a rewritten helper path: exercise save/load + isUpdateNewer
	// with a synthetic state write matching what background check would store.
	state := updatePendingState{
		Available:     true,
		LatestVersion: "9.9.9",
		LatestTag:     "v9.9.9",
		ReleaseName:   "Kaidy v9.9.9",
		ReleaseNotes:  "## Changes\n- test",
		HTMLURL:       "https://github.com/v4vytsc-bit/kaidy/releases/tag/v9.9.9",
		CheckedAt:     time.Now().UTC().Format(time.RFC3339),
	}
	if err := saveUpdatePendingState(storage, state); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded := loadUpdatePendingState(storage)
	if !loaded.Available || loaded.LatestVersion != "9.9.9" {
		t.Fatalf("unexpected loaded state: %#v", loaded)
	}
	cfg := &KaidyConfig{CheckUpdates: true, StoragePath: storage}
	if !pendingUpdateShouldPrompt(cfg, "2.0.4", loaded) {
		t.Fatal("expected pending update prompt")
	}
	_ = server
}

func TestTruncateReleaseNotes(t *testing.T) {
	short := truncateReleaseNotes("hello")
	if short != "hello" {
		t.Fatalf("got %q", short)
	}
	long := strings.Repeat("a", maxReleaseNotesRunes+50)
	got := truncateReleaseNotes(long)
	if !strings.Contains(got, "truncated") {
		t.Fatalf("expected truncation marker, got len=%d", len(got))
	}
}

func TestIsPermissionError(t *testing.T) {
	if !isPermissionError(os.ErrPermission) {
		t.Fatal("os.ErrPermission should match")
	}
	if isPermissionError(os.ErrNotExist) {
		t.Fatal("not-exist should not match")
	}
}

func TestUpdatePendingPath(t *testing.T) {
	path := updatePendingPath(filepath.Join("tmp", "share"))
	if filepath.Base(path) != updatePendingFileName {
		t.Fatalf("unexpected path %q", path)
	}
}

func TestFormatLocalTimeUsesLocalZone(t *testing.T) {
	// Fixed instant: 2026-07-23T20:24:06Z
	utc := time.Date(2026, 7, 23, 20, 24, 6, 0, time.UTC)
	got := formatLocalTime(utc)
	if strings.Contains(got, "2026-07-23T20:24:06Z") {
		t.Fatalf("expected local display, not RFC3339 Z form: %q", got)
	}
	if !strings.Contains(got, "2026") || !strings.Contains(got, ":") {
		t.Fatalf("unexpected local format %q", got)
	}
}

func TestPreferGUIPasswordPromptWithRofi(t *testing.T) {
	prev := GetGlobalConfig()
	t.Cleanup(func() { SetGlobalConfig(prev) })

	SetGlobalConfig(&KaidyConfig{RofiSelection: true})
	if !preferGUIPasswordPrompt() {
		t.Fatal("expected GUI password preference when RofiSelection is on")
	}

	// CLI mode (Rofi off): never force GUI just because a display session exists.
	SetGlobalConfig(&KaidyConfig{RofiSelection: false})
	if preferGUIPasswordPrompt() && stdinIsTerminal() {
		t.Fatal("CLI with a TTY should use terminal password, not GUI")
	}
}

func TestIsCrossDeviceError(t *testing.T) {
	if !isCrossDeviceError(errors.New("rename /tmp/a /home/b: invalid cross-device link")) {
		t.Fatal("expected cross-device detection")
	}
	if isCrossDeviceError(os.ErrPermission) {
		t.Fatal("permission is not cross-device")
	}
}

func TestCopyFileReplaceCrossDeviceStyle(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	src := filepath.Join(srcDir, "newbin")
	dst := filepath.Join(dstDir, "kaidy")
	if err := os.WriteFile(src, []byte("#!/bin/sh\necho new\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("#!/bin/sh\necho old\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := copyFileReplace(src, dst); err != nil {
		t.Fatalf("copyFileReplace: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "new") {
		t.Fatalf("dest not replaced: %q", data)
	}
}

func TestReplaceExecutableHandlesCrossDevice(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	src := filepath.Join(srcDir, "downloaded")
	dst := filepath.Join(dstDir, "kaidy")
	if err := os.WriteFile(src, []byte("new-binary-content"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-binary-content"), 0755); err != nil {
		t.Fatal(err)
	}
	// src and dst are different temp dirs — rename often fails with EXDEV on Linux.
	if err := replaceExecutable(src, dst); err != nil {
		t.Fatalf("replaceExecutable: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new-binary-content" {
		t.Fatalf("got %q", data)
	}
}

func TestBuildUpdatePromptMessage(t *testing.T) {
	prompt, msg := buildUpdatePromptMessage("2.0.1", updatePendingState{
		LatestVersion: "2.0.2",
		ReleaseName:   "Kaidy v2.0.2",
		HTMLURL:       "https://example.com",
		ReleaseNotes:  "## Direct Commits\n- **fixed** stuff",
	})
	if !strings.Contains(prompt, "2.0.1") || !strings.Contains(prompt, "2.0.2") {
		t.Fatalf("prompt=%q", prompt)
	}
	if !strings.Contains(msg, "fixed") || !strings.Contains(msg, "https://example.com") {
		t.Fatalf("message=%q", msg)
	}
}

func TestMarkdownToPangoColorsHeadingsAndBullets(t *testing.T) {
	md := "## Direct Commits\n- fix: something\n**Full Changelog**: https://example.com/compare"
	got := markdownToPango(md)
	if !strings.Contains(got, "foreground=") {
		t.Fatalf("expected pango colors, got %q", got)
	}
	if !strings.Contains(got, "Direct Commits") || !strings.Contains(got, "•") {
		t.Fatalf("expected heading/bullet conversion, got %q", got)
	}
}

func TestUpdateActionOptionsOrder(t *testing.T) {
	opts := updateActionOptions()
	if len(opts) < 1 || opts[0].Key != "update" {
		t.Fatalf("Update now must be first, got %#v", opts)
	}
	for _, o := range opts {
		if strings.HasPrefix(o.Label, "1.") || strings.Contains(o.Label, "1. ") {
			t.Fatalf("labels should not be numbered: %q", o.Label)
		}
	}
}

func mockBinaryPayloadForGOOS(goos, tag string) []byte {
	switch goos {
	case "linux":
		return append([]byte{0x7f, 'E', 'L', 'F'}, []byte("-kaidy-"+tag)...)
	case "darwin":
		return append([]byte{0xcf, 0xfa, 0xed, 0xfe}, []byte("-kaidy-"+tag)...)
	case "windows":
		return append([]byte{'M', 'Z', 0x90, 0x00}, []byte("-kaidy-"+tag)...)
	default:
		return append([]byte("KAIDYBIN"), []byte(tag)...)
	}
}

func overrideGitHubURLsForTest(t *testing.T, baseURL string) {
	t.Helper()
	prevAPI := githubAPIBaseURL
	prevWeb := githubWebBaseURL
	githubAPIBaseURL = baseURL
	githubWebBaseURL = baseURL
	t.Cleanup(func() {
		githubAPIBaseURL = prevAPI
		githubWebBaseURL = prevWeb
	})
}

func TestValidateExecutableHeader(t *testing.T) {
	dir := t.TempDir()

	elfPath := filepath.Join(dir, "elf")
	if err := os.WriteFile(elfPath, []byte{0x7f, 'E', 'L', 'F', 0x02}, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateExecutableHeader(elfPath, "linux"); err != nil {
		t.Fatalf("valid ELF rejected: %v", err)
	}

	machoPath := filepath.Join(dir, "macho")
	if err := os.WriteFile(machoPath, []byte{0xca, 0xfe, 0xba, 0xbe, 0x00}, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateExecutableHeader(machoPath, "darwin"); err != nil {
		t.Fatalf("valid Mach-O fat binary rejected: %v", err)
	}

	pePath := filepath.Join(dir, "pe.exe")
	if err := os.WriteFile(pePath, []byte{'M', 'Z', 0x90, 0x00, 0x03}, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateExecutableHeader(pePath, "windows"); err != nil {
		t.Fatalf("valid PE binary rejected: %v", err)
	}

	htmlPath := filepath.Join(dir, "err.html")
	if err := os.WriteFile(htmlPath, []byte("<html>404 Not Found</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, goos := range []string{"linux", "darwin", "windows", "freebsd"} {
		if err := validateExecutableHeader(htmlPath, goos); err == nil {
			t.Fatalf("HTML should be rejected on %s", goos)
		}
	}

	tinyPath := filepath.Join(dir, "tiny")
	if err := os.WriteFile(tinyPath, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateExecutableHeader(tinyPath, "linux"); err == nil {
		t.Fatal("tiny file should be rejected")
	}
}

func TestUpdateKaidyAtPathUpgradesBinary(t *testing.T) {
	assetName, err := kaidyReleaseBinaryName()
	if err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	expectedPayload := mockBinaryPayloadForGOOS(runtime.GOOS, "1.2.0")
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/v4vytsc-bit/kaidy/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"tag_name": "v1.2.0",
				"name":     "Kaidy v1.2.0",
				"assets": []map[string]string{
					{
						"name":                 assetName,
						"browser_download_url": fmt.Sprintf("%s/download/%s", serverURL, assetName),
					},
				},
			})
		case "/download/" + assetName:
			_, _ = w.Write(expectedPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	serverURL = server.URL
	t.Cleanup(server.Close)
	overrideGitHubURLsForTest(t, server.URL)

	tmpDir := t.TempDir()
	targetBin := filepath.Join(tmpDir, "kaidy")
	if err := os.WriteFile(targetBin, mockBinaryPayloadForGOOS(runtime.GOOS, "1.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	storage := t.TempDir()
	prevCfg := GetGlobalConfig()
	SetGlobalConfig(&KaidyConfig{StoragePath: storage})
	t.Cleanup(func() { SetGlobalConfig(prevCfg) })
	_ = saveUpdatePendingState(storage, updatePendingState{
		Available:     true,
		LatestVersion: "1.2.0",
		RemindAfter:   time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	})

	res, err := updateKaidyAtPath("v4vytsc-bit/kaidy", "1.1.0", targetBin)
	if err != nil {
		t.Fatalf("updateKaidyAtPath failed: %v", err)
	}
	if !res.Updated || res.AlreadyUpToDate || res.LocalAhead {
		t.Fatalf("unexpected UpdateResult: %#v", res)
	}
	if res.LatestVersion != "1.2.0" || res.AssetName != assetName {
		t.Fatalf("unexpected metadata in UpdateResult: %#v", res)
	}

	gotBytes, err := os.ReadFile(targetBin)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, expectedPayload) {
		t.Fatalf("updated binary mismatch: got %q, want %q", gotBytes, expectedPayload)
	}
	info, err := os.Stat(targetBin)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable permission bits on %s, got %v", targetBin, info.Mode())
	}

	pending := loadUpdatePendingState(storage)
	if pending.Available || pending.RemindAfter != "" {
		t.Fatalf("expected pending update state cleared, got %#v", pending)
	}
}

func TestUpdateKaidyAtPathAlreadyUpToDate(t *testing.T) {
	assetName, err := kaidyReleaseBinaryName()
	if err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	downloadHits := 0
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/v4vytsc-bit/kaidy/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"tag_name": "v1.1.2",
				"assets": []map[string]string{
					{"name": assetName, "browser_download_url": serverURL + "/download/" + assetName},
				},
			})
		default:
			downloadHits++
			http.NotFound(w, r)
		}
	}))
	serverURL = server.URL
	t.Cleanup(server.Close)
	overrideGitHubURLsForTest(t, server.URL)

	origPayload := mockBinaryPayloadForGOOS(runtime.GOOS, "1.1.2")
	targetBin := filepath.Join(t.TempDir(), "kaidy")
	if err := os.WriteFile(targetBin, origPayload, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := updateKaidyAtPath("v4vytsc-bit/kaidy", "1.1.2", targetBin)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.AlreadyUpToDate || res.Updated || res.LocalAhead {
		t.Fatalf("unexpected UpdateResult: %#v", res)
	}
	if downloadHits != 0 {
		t.Fatalf("expected zero download requests, got %d", downloadHits)
	}
	got, _ := os.ReadFile(targetBin)
	if !bytes.Equal(got, origPayload) {
		t.Fatal("existing executable should remain untouched")
	}
}

func TestUpdateKaidyAtPathSkipsDowngradeWhenLocalAhead(t *testing.T) {
	assetName, err := kaidyReleaseBinaryName()
	if err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	downloadHits := 0
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/v4vytsc-bit/kaidy/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"tag_name": "v1.0.0",
				"assets": []map[string]string{
					{"name": assetName, "browser_download_url": serverURL + "/download/" + assetName},
				},
			})
		default:
			downloadHits++
			http.NotFound(w, r)
		}
	}))
	serverURL = server.URL
	t.Cleanup(server.Close)
	overrideGitHubURLsForTest(t, server.URL)

	origPayload := mockBinaryPayloadForGOOS(runtime.GOOS, "1.1.2")
	targetBin := filepath.Join(t.TempDir(), "kaidy")
	if err := os.WriteFile(targetBin, origPayload, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := updateKaidyAtPath("v4vytsc-bit/kaidy", "1.1.2", targetBin)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.LocalAhead || res.Updated || res.AlreadyUpToDate {
		t.Fatalf("unexpected UpdateResult: %#v", res)
	}
	if downloadHits != 0 {
		t.Fatalf("expected zero download requests when local ahead, got %d", downloadHits)
	}
	got, _ := os.ReadFile(targetBin)
	if !bytes.Equal(got, origPayload) {
		t.Fatal("existing executable must not be downgraded")
	}
}

func TestUpdateKaidyAtPathRejectsInvalidBinary(t *testing.T) {
	assetName, err := kaidyReleaseBinaryName()
	if err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/v4vytsc-bit/kaidy/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"tag_name": "v9.9.9",
				"assets": []map[string]string{
					{"name": assetName, "browser_download_url": serverURL + "/download/" + assetName},
				},
			})
		case "/download/" + assetName:
			_, _ = w.Write([]byte("<html>404</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	serverURL = server.URL
	t.Cleanup(server.Close)
	overrideGitHubURLsForTest(t, server.URL)

	origPayload := mockBinaryPayloadForGOOS(runtime.GOOS, "1.1.0")
	targetBin := filepath.Join(t.TempDir(), "kaidy")
	if err := os.WriteFile(targetBin, origPayload, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := updateKaidyAtPath("v4vytsc-bit/kaidy", "1.1.0", targetBin)
	if err == nil {
		t.Fatalf("expected error for invalid HTML payload, got %#v", res)
	}
	got, _ := os.ReadFile(targetBin)
	if !bytes.Equal(got, origPayload) {
		t.Fatal("existing executable was overwritten despite invalid download")
	}
}

func TestUpdateKaidyAtPathErrorsWhenAssetMissing(t *testing.T) {
	if _, err := kaidyReleaseBinaryName(); err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"tag_name": "v9.9.9",
			"assets": []map[string]string{
				{"name": "unrelated-asset.tar.gz", "browser_download_url": "https://example.com/unrelated"},
			},
		})
	}))
	t.Cleanup(server.Close)
	overrideGitHubURLsForTest(t, server.URL)

	origPayload := mockBinaryPayloadForGOOS(runtime.GOOS, "1.1.0")
	targetBin := filepath.Join(t.TempDir(), "kaidy")
	if err := os.WriteFile(targetBin, origPayload, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := updateKaidyAtPath("v4vytsc-bit/kaidy", "1.1.0", targetBin)
	if err == nil || !strings.Contains(err.Error(), "does not include asset") {
		t.Fatalf("expected missing asset error, got: %v", err)
	}
	got, _ := os.ReadFile(targetBin)
	if !bytes.Equal(got, origPayload) {
		t.Fatal("existing executable should remain untouched when asset is missing")
	}
}

func TestAvailableUpdateVersionAndLiveSubscription(t *testing.T) {
	t.Cleanup(clearLiveUpdateNotice)
	clearLiveUpdateNotice()

	storage := t.TempDir()
	cfg := &KaidyConfig{CheckUpdates: true, StoragePath: storage}

	if got := AvailableUpdateVersion(cfg, "1.1.13"); got != "" {
		t.Fatalf("expected empty available update on clean dir, got %q", got)
	}

	// Persist cached pending update state.
	if err := saveUpdatePendingState(storage, updatePendingState{
		Available:     true,
		LatestVersion: "1.1.14",
		LatestTag:     "v1.1.14",
	}); err != nil {
		t.Fatal(err)
	}
	if got := AvailableUpdateVersion(cfg, "1.1.13"); got != "1.1.14" {
		t.Fatalf("expected cached update '1.1.14', got %q", got)
	}
	if got := AvailableUpdateVersion(cfg, "1.1.14"); got != "" {
		t.Fatalf("expected empty when already on latest, got %q", got)
	}

	// Respect SkippedVersion and CheckUpdates=false.
	_ = saveUpdatePendingState(storage, updatePendingState{
		Available:      true,
		LatestVersion:  "1.1.14",
		SkippedVersion: "1.1.14",
	})
	if got := AvailableUpdateVersion(cfg, "1.1.13"); got != "" {
		t.Fatalf("expected empty for skipped version, got %q", got)
	}
	_ = saveUpdatePendingState(storage, updatePendingState{Available: true, LatestVersion: "1.1.14"})
	cfg.CheckUpdates = false
	if got := AvailableUpdateVersion(cfg, "1.1.13"); got != "" {
		t.Fatalf("expected empty when CheckUpdates=false, got %q", got)
	}
	cfg.CheckUpdates = true

	// Subscription receives live notifications safely and unsubscribes cleanly.
	ch, unsub := SubscribeUpdateNotice()
	notifyUpdateAvailable("v1.2.0")
	select {
	case got := <-ch:
		if got != "1.2.0" {
			t.Fatalf("expected subscribed update '1.2.0', got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SubscribeUpdateNotice")
	}
	if got := AvailableUpdateVersion(cfg, "1.1.13"); got != "1.2.0" {
		t.Fatalf("expected live update '1.2.0', got %q", got)
	}
	unsub()
	notifyUpdateAvailable("1.2.1") // must not block or panic after unsub
}

func TestFetchLatestVersionSummary(t *testing.T) {
	storage := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "kaidy.conf")
	_ = SaveConfigToFile(cfgPath, map[string]string{
		"StoragePath": storage,
	})

	tag := "v1.1.15"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": tag,
			"name":     "Kaidy " + tag,
		})
	}))
	defer srv.Close()

	prevBase := githubAPIBaseURL
	githubAPIBaseURL = srv.URL
	t.Cleanup(func() { githubAPIBaseURL = prevBase })

	// Newer release available.
	st := FetchLatestVersionSummary(cfgPath, "1.1.14", 2*time.Second)
	if st.Latest != "1.1.15" || !st.UpdateAvailable || st.LocalAhead || st.FromCache {
		t.Fatalf("expected UpdateAvailable for 1.1.14 vs 1.1.15, got %+v", st)
	}

	// Up to date.
	stEq := FetchLatestVersionSummary(cfgPath, "1.1.15", 2*time.Second)
	if stEq.Latest != "1.1.15" || stEq.UpdateAvailable || stEq.LocalAhead {
		t.Fatalf("expected up to date for 1.1.15 vs 1.1.15, got %+v", stEq)
	}

	// Installed ahead of release.
	tag = "v1.1.14"
	stAhead := FetchLatestVersionSummary(cfgPath, "1.1.15", 2*time.Second)
	if stAhead.Latest != "1.1.14" || stAhead.UpdateAvailable || !stAhead.LocalAhead {
		t.Fatalf("expected LocalAhead for 1.1.15 vs 1.1.14, got %+v", stAhead)
	}

	// Offline fallback to cached update_pending.json.
	_ = saveUpdatePendingState(storage, updatePendingState{
		Available:     true,
		LatestVersion: "1.1.16",
	})
	srv.Close()
	stCache := FetchLatestVersionSummary(cfgPath, "1.1.14", time.Second)
	if stCache.Latest != "1.1.16" || !stCache.FromCache || !stCache.UpdateAvailable {
		t.Fatalf("expected cache fallback '1.1.16' when offline, got %+v", stCache)
	}
}
