package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTokenEncryptionRoundTripAndMigration(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "anilist_token.json")
	tok := &AnilistToken{
		AccessToken: "secret-access-token-123",
		ExpiresAt:   time.Now().Add(time.Hour),
	}

	if err := saveToken(tokenPath, tok); err != nil {
		t.Fatalf("saveToken: %v", err)
	}

	raw, err := os.ReadFile(tokenPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), tok.AccessToken) {
		t.Fatalf("saved token file must not contain plaintext token")
	}
	if _, ok := isEncryptedTokenEnvelope(raw); !ok {
		t.Fatalf("saved token file is not a valid encrypted envelope: %s", string(raw))
	}

	info, err := os.Stat(tokenKeyPathFor(tokenPath))
	if err != nil {
		t.Fatalf("Stat key file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected key perm 0600, got %o", info.Mode().Perm())
	}

	loaded, err := loadToken(tokenPath)
	if err != nil {
		t.Fatalf("loadToken: %v", err)
	}
	if loaded.AccessToken != tok.AccessToken {
		t.Fatalf("got %q, want %q", loaded.AccessToken, tok.AccessToken)
	}

	got, err := GetTokenFromFile(tokenPath)
	if err != nil {
		t.Fatalf("GetTokenFromFile: %v", err)
	}
	if got != tok.AccessToken {
		t.Fatalf("got %q, want %q", got, tok.AccessToken)
	}

	// Plaintext JSON migration check (e.g., myanimelist_token.json from older version)
	malPath := filepath.Join(dir, "myanimelist_token.json")
	plain, _ := json.Marshal(&AnilistToken{
		AccessToken: "mal-secret-xyz",
		ExpiresAt:   time.Now().Add(time.Hour),
	})
	if err := os.WriteFile(malPath, plain, 0o600); err != nil {
		t.Fatalf("WriteFile plaintext: %v", err)
	}
	gotMAL, err := GetTokenFromFile(malPath)
	if err != nil {
		t.Fatalf("GetTokenFromFile migrate: %v", err)
	}
	if gotMAL != "mal-secret-xyz" {
		t.Fatalf("got %q, want mal-secret-xyz", gotMAL)
	}
	migratedRaw, err := os.ReadFile(malPath)
	if err != nil {
		t.Fatalf("ReadFile migrated: %v", err)
	}
	if strings.Contains(string(migratedRaw), "mal-secret-xyz") {
		t.Fatalf("expected migrated token file to be encrypted")
	}
}
