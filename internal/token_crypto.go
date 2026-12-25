package internal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	tokenKeyFileName  = ".token.key"
	tokenCipherAlg    = "aes-256-gcm"
	tokenEnvelopeVer  = 1
	tokenKeyByteCount = 32
)

type encryptedTokenEnvelope struct {
	Version    int    `json:"version"`
	Alg        string `json:"alg"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

var tokenKeyMu sync.Mutex

func tokenKeyPathFor(tokenPath string) string {
	return filepath.Join(filepath.Dir(tokenPath), tokenKeyFileName)
}

func loadOrCreateTokenKey(keyPath string, create bool) ([]byte, error) {
	tokenKeyMu.Lock()
	defer tokenKeyMu.Unlock()

	if raw, err := os.ReadFile(keyPath); err == nil {
		if len(raw) != tokenKeyByteCount {
			return nil, fmt.Errorf("invalid token key length in %s: got %d bytes", keyPath, len(raw))
		}
		return raw, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to read token key: %w", err)
	}

	if !create {
		return nil, fmt.Errorf("missing token encryption key %s", keyPath)
	}

	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create token key directory: %w", err)
	}

	key := make([]byte, tokenKeyByteCount)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("failed to generate token key: %w", err)
	}

	if err := writeFileAtomic(keyPath, key, 0o600); err != nil {
		return nil, fmt.Errorf("failed to write token key: %w", err)
	}
	return key, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func isEncryptedTokenEnvelope(data []byte) (*encryptedTokenEnvelope, bool) {
	var env encryptedTokenEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, false
	}
	if env.Alg != tokenCipherAlg || env.Version != tokenEnvelopeVer || env.Nonce == "" || env.Ciphertext == "" {
		return nil, false
	}
	return &env, true
}

func encryptTokenBytes(tokenPath string, plaintext []byte) ([]byte, error) {
	key, err := loadOrCreateTokenKey(tokenKeyPathFor(tokenPath), true)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, nil)
	env := encryptedTokenEnvelope{
		Version:    tokenEnvelopeVer,
		Alg:        tokenCipherAlg,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}
	return json.Marshal(env)
}

// decryptTokenBytes decrypts an encrypted token envelope. If raw is not an
// encrypted envelope (legacy plaintext JSON or raw string), it returns raw
// unchanged with encrypted=false so callers can migrate transparently.
func decryptTokenBytes(tokenPath string, raw []byte) (plaintext []byte, encrypted bool, err error) {
	env, ok := isEncryptedTokenEnvelope(raw)
	if !ok {
		return raw, false, nil
	}
	key, err := loadOrCreateTokenKey(tokenKeyPathFor(tokenPath), false)
	if err != nil {
		return nil, true, err
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, true, fmt.Errorf("invalid token nonce: %w", err)
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, true, fmt.Errorf("invalid token ciphertext: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, true, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, true, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, true, errors.New("invalid token nonce size")
	}
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, true, fmt.Errorf("failed to decrypt token: %w", err)
	}
	return pt, true, nil
}
