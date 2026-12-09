package internal

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/pkg/browser"
	"github.com/v4vytsc-bit/kaidy/internal/manga"
)

var (
	privateSession   atomic.Bool
	privateDirMu     sync.Mutex
	privateDirPath   string
)

// SetPrivateSession toggles private/no-history mode (-nh) globally across anime
// playback, manga reading, local history writes, and AniList/MAL/Discord syncs.
func SetPrivateSession(enabled bool) {
	privateSession.Store(enabled)
}

// IsPrivateSession reports whether Kaidy is running in -nh private mode.
func IsPrivateSession() bool {
	return privateSession.Load()
}

// PrivateSessionDir returns an ephemeral temporary directory for private
// session artifacts (cover thumbnails, temporary manga pages) deleted on exit.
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

// RunMangaLoginCLI guides the user through saving an optional browser session
// cookie or API token for MangaDot, Comix (via mycomix.info), WeebCentral, or MangaDex.
func RunMangaLoginCLI(storagePath, siteArg string) error {
	site := manga.NormalizeSiteName(siteArg)
	reader := bufio.NewReader(os.Stdin)

	if site == "" {
		fmt.Println("Select a manga site to configure login session:")
		fmt.Println("  1. MangaDot    (https://mangadot.net)")
		fmt.Println("  2. Comix       (https://mycomix.info)")
		fmt.Println("  3. WeebCentral (https://weebcentral.com)")
		fmt.Println("  4. MangaDex    (https://mangadex.org)")
		fmt.Print("Choice [1-4 or name]: ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "1", "mangadot", "mdot":
			site = "mangadot"
		case "2", "comix", "cx", "mycomix":
			site = "comix"
		case "3", "weebcentral", "wc":
			site = "weebcentral"
		case "4", "mangadex", "md":
			site = "mangadex"
		default:
			site = manga.NormalizeSiteName(line)
		}
	}

	loginURL := manga.SiteLoginURL(site)
	if loginURL == "" {
		return fmt.Errorf("unknown manga site %q (supported: mangadot, comix, weebcentral, mangadex)", siteArg)
	}

	_ = manga.LoadSiteSessions(storagePath)
	fmt.Printf("\nOpening %s in your browser...\n", loginURL)
	if err := browser.OpenURL(loginURL); err != nil {
		fmt.Printf("(Could not launch browser automatically — visit: %s)\n", loginURL)
	}

	if existing, ok := manga.GetSiteSession(site); ok {
		fmt.Printf("An existing session is saved for %s.\n", site)
		if existing.BaseURL != "" {
			fmt.Printf("  Saved custom URL: %s\n", existing.BaseURL)
		}
	}

	fmt.Println("\nSign in in your browser, then paste your session Cookie header and/or Bearer token.")
	fmt.Println("Leave both blank to cancel, or type 'clear' to remove any saved session.")

	fmt.Print("Cookie header (optional, or 'clear'): ")
	cookieLine, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	cookie := strings.TrimSpace(cookieLine)
	if strings.EqualFold(cookie, "clear") {
		if err := manga.ClearSiteSession(storagePath, site); err != nil {
			return err
		}
		fmt.Printf("Cleared saved session for %s.\n", site)
		return nil
	}

	fmt.Print("Bearer / API Token (optional): ")
	tokenLine, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	token := strings.TrimSpace(tokenLine)

	var baseURL string
	if site == "comix" || site == "mangadot" {
		fmt.Print("Custom mirror URL override (optional, Enter for auto): ")
		baseLine, _ := reader.ReadString('\n')
		baseURL = strings.TrimSpace(baseLine)
	}

	if cookie == "" && token == "" && baseURL == "" {
		fmt.Println("No session values entered; existing configuration unchanged.")
		return nil
	}

	if err := manga.SaveSiteSession(storagePath, site, manga.SiteSession{
		Cookie:  cookie,
		Token:   token,
		BaseURL: baseURL,
	}); err != nil {
		return err
	}
	fmt.Printf("Saved %s session to %s (mode 0600).\n", site, manga.SessionsFilePath(storagePath))
	return nil
}
