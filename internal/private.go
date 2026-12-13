package internal

import (
	"os"
	"sync"
	"sync/atomic"
)

var (
	privateSession atomic.Bool
	privateDirMu   sync.Mutex
	privateDirPath string
)

// SetPrivateSession toggles private/no-history mode (-nh) globally across anime
// playback, local history writes, and AniList/MAL/Discord syncs.
func SetPrivateSession(enabled bool) {
	privateSession.Store(enabled)
}

// IsPrivateSession reports whether Kaidy is running in -nh private mode.
func IsPrivateSession() bool {
	return privateSession.Load()
}

// PrivateSessionDir returns an ephemeral temporary directory for private
// session artifacts (such as cover thumbnails) deleted on exit.
func PrivateSessionDir() string {
	privateDirMu.Lock()
	defer privateDirMu.Unlock()
	if privateDirPath != "" {
		return privateDirPath
	}
	dir, err := os.MkdirTemp("", "kaidy-private-*")
	if err != nil {
		return os.TempDir()
	}
	privateDirPath = dir
	return dir
}

// CleanupPrivateSession deletes any temporary files created during a private session.
func CleanupPrivateSession() {
	privateDirMu.Lock()
	dir := privateDirPath
	privateDirPath = ""
	privateDirMu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
