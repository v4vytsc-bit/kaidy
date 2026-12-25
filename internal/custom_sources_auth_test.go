package internal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustomConsumetRejectsCrossOriginAndInsecureTokenEnv(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer srv.Close()

	p := &customProvider{
		cfg: CustomSourceConfig{
			Name:     "testconsumet",
			Type:     "consumet",
			BaseURL:  srv.URL,
			TokenEnv: "TEST_CONSUMET_TOKEN",
			Enabled:  true,
		},
		httpClient: srv.Client(),
	}
	t.Setenv("TEST_CONSUMET_TOKEN", "secret-token")

	var out any
	if err := p.fetchJSON("https://other-origin.example/search", &out); err == nil || !strings.Contains(err.Error(), "cross-origin") {
		t.Fatalf("expected cross-origin refusal, got %v", err)
	}
	if err := p.fetchJSON(srv.URL+"/search", &out); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS requirement for TokenEnv, got %v", err)
	}
}

func TestCustomConsumetTLSBearerTokenSentAndRedirectBlocked(t *testing.T) {
	var gotAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer srv.Close()

	t.Setenv("TEST_CONSUMET_TLS_TOKEN", "my-bearer-123")
	p := &customProvider{
		cfg: CustomSourceConfig{
			Name:     "tlsconsumet",
			Type:     "consumet",
			BaseURL:  srv.URL,
			TokenEnv: "TEST_CONSUMET_TLS_TOKEN",
			Enabled:  true,
		},
		httpClient: srv.Client(),
	}

	var out map[string]any
	if err := p.fetchJSON(srv.URL+"/search", &out); err != nil {
		t.Fatalf("expected HTTPS TokenEnv fetch to succeed, got %v", err)
	}
	if gotAuth != "Bearer my-bearer-123" {
		t.Fatalf("expected Bearer header, got %q", gotAuth)
	}
	if err := p.fetchJSON(srv.URL+"/redirect", &out); err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("expected cross-origin redirect to stop with HTTP 302, got %v", err)
	}
}
