package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOTAOverlayServeAndReset(t *testing.T) {
	otaDir := filepath.Join(t.TempDir(), "ota-web")
	t.Setenv("KAIDY_OTA_DIR", otaDir)

	srv, err := NewServer(&mockWebBackend{}, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	h := srv.Handler()

	// 1. Before OTA, status is inactive and built-in index.html is served.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ota/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"active":false`) {
		t.Fatalf("expected inactive OTA status, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Write a simulated hot-updated index.html + meta.json into otaDir.
	if err := os.MkdirAll(otaDir, 0o755); err != nil {
		t.Fatalf("mkdir otaDir: %v", err)
	}
	const marker = "<!DOCTYPE html><!-- OTA_HOT_TEST_MARKER --><script src=\"./app.js\"></script>"
	if err := os.WriteFile(filepath.Join(otaDir, "index.html"), []byte(marker), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	metaBytes, _ := json.Marshal(otaMeta{Commit: "abcdef1234567890", Message: "test hot update", AppliedAt: "2026-12-27T00:00:00Z"})
	if err := os.WriteFile(filepath.Join(otaDir, otaMetaFile), metaBytes, 0o644); err != nil {
		t.Fatalf("write meta: %v", err)
	}

	// 3. Root `/` now serves the hot-updated index.html and status reports active=true.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "OTA_HOT_TEST_MARKER") {
		t.Fatalf("expected hot-updated index.html, got %d len=%d", rec.Code, rec.Body.Len())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ota/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"active":true`) || !strings.Contains(rec.Body.String(), `"currentShort":"abcdef1"`) {
		t.Fatalf("expected active OTA status, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. POST /api/ota/reset reverts cleanly to built-in embedded index.html.
	req := httptest.NewRequest(http.MethodPost, "/api/ota/reset", nil)
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"active":false`) {
		t.Fatalf("reset failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "OTA_HOT_TEST_MARKER") {
		t.Fatalf("expected built-in index.html after reset, got %d", rec.Code)
	}
}
