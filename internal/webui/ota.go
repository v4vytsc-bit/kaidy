package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	otaRepoOwner   = "v4vytsc-bit"
	otaRepoName    = "kaidy"
	otaAssetsSub   = "internal/webui/assets"
	otaMetaFile    = "meta.json"
	otaMaxFileSize = 4 * 1024 * 1024
)

var (
	// BuiltinBuildTime can be injected via -ldflags "-X github.com/v4vytsc-bit/kaidy/internal/webui.BuiltinBuildTime=..."
	// so fresh builds only advertise updates pushed after this binary/APK was compiled.
	BuiltinBuildTime = ""

	otaAllowlistedFiles = []string{
		"index.html",
		"styles.css",
		"app.js",
		"fonts/bricolage-grotesque-800.woff2",
	}
)

type otaMeta struct {
	Commit    string `json:"commit"`
	Message   string `json:"message,omitempty"`
	Date      string `json:"date,omitempty"`
	AppliedAt string `json:"appliedAt"`
}

type otaStatus struct {
	AppVersion      string `json:"appVersion"`
	Active          bool   `json:"active"`
	CurrentCommit   string `json:"currentCommit,omitempty"`
	CurrentShort    string `json:"currentShort,omitempty"`
	CurrentMessage  string `json:"currentMessage,omitempty"`
	AppliedAt       string `json:"appliedAt,omitempty"`
	LatestCommit    string `json:"latestCommit,omitempty"`
	LatestShort     string `json:"latestShort,omitempty"`
	LatestMessage   string `json:"latestMessage,omitempty"`
	LatestDate      string `json:"latestDate,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	Checked         bool   `json:"checked"`
}

func otaAssetsDir() string {
	if override := strings.TrimSpace(os.Getenv("KAIDY_OTA_DIR")); override != "" {
		return override
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "kaidy", "ota-web")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); appData != "" {
			return filepath.Join(appData, "kaidy", "ota-web")
		}
	}
	return filepath.Join(home, ".local", "share", "kaidy", "ota-web")
}

func isOTAAllowedPath(rel string) bool {
	for _, allowed := range otaAllowlistedFiles {
		if rel == allowed {
			return true
		}
	}
	return false
}

func loadOTAMeta(dir string) (*otaMeta, error) {
	if dir == "" {
		return nil, os.ErrNotExist
	}
	raw, err := os.ReadFile(filepath.Join(dir, otaMetaFile))
	if err != nil {
		return nil, err
	}
	var m otaMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func isOTAUpdateNewer(currentCommit, latestCommit, latestDate string) bool {
	if strings.TrimSpace(latestCommit) == "" {
		return false
	}
	if strings.TrimSpace(currentCommit) != "" {
		return latestCommit != currentCommit
	}
	if bt := strings.TrimSpace(BuiltinBuildTime); bt != "" {
		if buildT, err := time.Parse(time.RFC3339, bt); err == nil {
			if latestT, err2 := time.Parse(time.RFC3339, strings.TrimSpace(latestDate)); err2 == nil {
				return latestT.After(buildT.Add(2 * time.Minute))
			}
		}
	}
	return true
}

func shortSHA(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func isOTAMetaStaleForBuild(m *otaMeta) bool {
	if m == nil {
		return false
	}
	bt := strings.TrimSpace(BuiltinBuildTime)
	if bt == "" {
		return false
	}
	buildT, err := time.Parse(time.RFC3339, bt)
	if err != nil {
		return false
	}
	ref := strings.TrimSpace(m.Date)
	if ref == "" {
		ref = strings.TrimSpace(m.AppliedAt)
	}
	metaT, err := time.Parse(time.RFC3339, ref)
	if err != nil {
		return false
	}
	return buildT.After(metaT.Add(2 * time.Minute))
}

func pruneStaleOTAOverlay(dir string) {
	if dir == "" {
		return
	}
	m, err := loadOTAMeta(dir)
	if err != nil {
		return
	}
	if isOTAMetaStaleForBuild(m) {
		_ = os.RemoveAll(dir)
	}
}

func (s *Server) serveOTAOverlay(w http.ResponseWriter, r *http.Request, fallback http.Handler) {
	dir := otaAssetsDir()
	if dir != "" {
		pruneStaleOTAOverlay(dir)
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if isOTAAllowedPath(clean) {
			diskPath := filepath.Join(dir, filepath.FromSlash(clean))
			if info, err := os.Stat(diskPath); err == nil && !info.IsDir() && info.Size() > 0 {
				w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
				w.Header().Set("Pragma", "no-cache")
				w.Header().Set("Expires", "0")
				http.ServeFile(w, r, diskPath)
				return
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	fallback.ServeHTTP(w, r)
}

func (s *Server) buildOTAStatus() otaStatus {
	st := otaStatus{
		AppVersion: s.backend.Version(),
	}
	dir := otaAssetsDir()
	pruneStaleOTAOverlay(dir)
	if m, err := loadOTAMeta(dir); err == nil && strings.TrimSpace(m.Commit) != "" {
		if _, statErr := os.Stat(filepath.Join(dir, "index.html")); statErr == nil {
			st.Active = true
			st.CurrentCommit = m.Commit
			st.CurrentShort = shortSHA(m.Commit)
			st.CurrentMessage = m.Message
			st.AppliedAt = m.AppliedAt
		}
	}
	return st
}

func (s *Server) fetchLatestOTACommit(ctx context.Context) (sha, message, date string, err error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/commits?path=%s&per_page=1", otaRepoOwner, otaRepoName, otaAssetsSub)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Kaidy-OTA-Updater")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")

	client := s.proxy.client
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("could not reach GitHub updates: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("update check returned HTTP %d", resp.StatusCode)
	}

	var commits []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message   string `json:"message"`
			Committer struct {
				Date string `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&commits); err != nil {
		return "", "", "", fmt.Errorf("invalid update metadata: %w", err)
	}
	if len(commits) == 0 || strings.TrimSpace(commits[0].SHA) == "" {
		return "", "", "", fmt.Errorf("no UI updates found")
	}
	msg := strings.TrimSpace(strings.Split(commits[0].Commit.Message, "\n")[0])
	return strings.TrimSpace(commits[0].SHA), msg, commits[0].Commit.Committer.Date, nil
}

func (s *Server) handleOTAStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	st := s.buildOTAStatus()
	if r.URL.Query().Get("check") == "1" {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		sha, msg, date, err := s.fetchLatestOTACommit(ctx)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		st.Checked = true
		st.LatestCommit = sha
		st.LatestShort = shortSHA(sha)
		st.LatestMessage = msg
		st.LatestDate = date
		st.UpdateAvailable = isOTAUpdateNewer(st.CurrentCommit, sha, date)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ota": st})
}

func (s *Server) handleOTAApply(w http.ResponseWriter, r *http.Request) {
	dir := otaAssetsDir()
	if dir == "" {
		writeJSONError(w, http.StatusInternalServerError, "could not resolve local OTA storage directory")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()

	sha, msg, date, err := s.fetchLatestOTACommit(ctx)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	parentDir := filepath.Dir(dir)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to prepare OTA directory: "+err.Error())
		return
	}

	tmpDir, err := os.MkdirTemp(parentDir, "ota-web-stage-*")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to create staging directory: "+err.Error())
		return
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	client := s.proxy.client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	for _, rel := range otaAllowlistedFiles {
		rawURL := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s/%s", otaRepoOwner, otaRepoName, sha, otaAssetsSub, rel)
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if reqErr != nil {
			writeJSONError(w, http.StatusInternalServerError, reqErr.Error())
			return
		}
		req.Header.Set("User-Agent", "Kaidy-OTA-Updater")
		resp, doErr := client.Do(req)
		if doErr != nil {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed downloading %s: %v", rel, doErr))
			return
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, otaMaxFileSize+1))
		resp.Body.Close()
		if doErr == nil && resp.StatusCode != http.StatusOK {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed downloading %s (HTTP %d)", rel, resp.StatusCode))
			return
		}
		if readErr != nil || len(data) == 0 || len(data) > otaMaxFileSize {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("invalid payload for %s", rel))
			return
		}

		// Basic integrity checks so a broken download can never corrupt the UI.
		switch rel {
		case "index.html":
			txt := string(data)
			if !strings.Contains(txt, "<!DOCTYPE html>") || !strings.Contains(txt, "app.js") {
				writeJSONError(w, http.StatusBadGateway, "downloaded index.html failed validation")
				return
			}
			// Stamp cache-busting commit tag onto styles.css and app.js so WebViews
			// always load the newly hot-updated assets on the very first reload.
			tag := shortSHA(sha)
			if tag != "" {
				txt = strings.ReplaceAll(txt, `href="./styles.css"`, `href="./styles.css?ota=`+tag+`"`)
				txt = strings.ReplaceAll(txt, `src="./app.js"`, `src="./app.js?ota=`+tag+`"`)
				data = []byte(txt)
			}
		case "styles.css":
			if len(data) < 4000 {
				writeJSONError(w, http.StatusBadGateway, "downloaded styles.css failed validation")
				return
			}
		case "app.js":
			if len(data) < 10000 {
				writeJSONError(w, http.StatusBadGateway, "downloaded app.js failed validation")
				return
			}
		}

		dstPath := filepath.Join(tmpDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := os.WriteFile(dstPath, data, 0o644); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	meta := otaMeta{
		Commit:    sha,
		Message:   msg,
		Date:      date,
		AppliedAt: time.Now().UTC().Format(time.RFC3339),
	}
	metaBytes, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(tmpDir, otaMetaFile), metaBytes, 0o644); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	backupDir := dir + ".prev"
	_ = os.RemoveAll(backupDir)
	hadPrev := false
	if _, err := os.Stat(dir); err == nil {
		if err := os.Rename(dir, backupDir); err == nil {
			hadPrev = true
		} else {
			_ = os.RemoveAll(dir)
		}
	}
	if err := os.Rename(tmpDir, dir); err != nil {
		if hadPrev {
			_ = os.Rename(backupDir, dir)
		}
		writeJSONError(w, http.StatusInternalServerError, "failed activating hot update: "+err.Error())
		return
	}
	cleanupTmp = false
	_ = os.RemoveAll(backupDir)

	st := s.buildOTAStatus()
	st.Checked = true
	st.LatestCommit = sha
	st.LatestShort = shortSHA(sha)
	st.LatestMessage = msg
	st.LatestDate = date
	st.UpdateAvailable = false

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"ota":    st,
		"notice": fmt.Sprintf("Hot update applied (%s) — reloading…", st.CurrentShort),
	})
}

func (s *Server) handleOTAReset(w http.ResponseWriter, r *http.Request) {
	dir := otaAssetsDir()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	st := s.buildOTAStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"ota":    st,
		"notice": "Reverted to built-in UI — reloading…",
	})
}
