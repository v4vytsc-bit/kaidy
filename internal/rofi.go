package internal

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

// ErrRofiCancelled is returned when the user dismisses a Rofi prompt (e.g. Esc).
var ErrRofiCancelled = errors.New("rofi input cancelled")

var rofiPangoEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

func escapeRofiPango(s string) string {
	return rofiPangoEscaper.Replace(s)
}

func unescapeRofiPango(s string) string {
	return html.UnescapeString(s)
}

func activeRofiPalette() theme.Palette {
	return loadActiveThemeStyles().Palette
}

func rofiNewEpisodeColorForTheme() string {
	if c := strings.TrimSpace(activeRofiPalette().BadgeNew); isValidHexColor(c) {
		return c
	}
	return rofiNewEpisodeColor
}

func isValidHexColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for i := 1; i < len(c); i++ {
		ch := c[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func isLegacyDefaultRofiTheme(fileName, content string) bool {
	if strings.Contains(content, "Kaidy Rofi Theme v2.1") {
		return false
	}
	switch fileName {
	case "selectanime.rasi":
		if strings.Contains(content, "Kaidy Rofi Theme v2") {
			return false
		}
		return strings.Contains(content, "Solid black transparent background") ||
			strings.Contains(content, "border-radius: 50px;")
	case "selectanimepreview.rasi":
		return strings.Contains(content, "Blusish primary color") ||
			strings.Contains(content, "Normal window instead of fullscreen grab") ||
			(strings.Contains(content, "Kaidy Rofi Theme v2 - Poster Grid Preview") && !strings.Contains(content, "flow:"))
	case "userinput.rasi":
		if strings.Contains(content, "Kaidy Rofi Theme v2") {
			return false
		}
		return strings.Contains(content, "background-alt: #1a1a1a;") &&
			strings.Contains(content, "selected:       #3584E4;")
	default:
		return false
	}
}

func rofiThemeColorOverride(p theme.Palette) string {
	pick := func(v, fallback string) string {
		v = strings.TrimSpace(v)
		if isValidHexColor(v) {
			return v
		}
		return fallback
	}
	bg := pick(p.Background, pick(p.TableSelectedFg, "#2e3440"))
	surface := pick(p.Surface2, pick(p.StatusBarBg, "#3b4252"))
	fg := pick(p.Foreground, "#eceff4")
	muted := pick(p.Muted, "#81a1c1")
	border := pick(p.BorderInactive, "#4c566a")
	borderActive := pick(p.BorderActive, "#88c0d0")
	accent := pick(p.Accent, "#8fbcbb")
	selectedBg := pick(p.TableSelectedBg, "#88c0d0")
	selectedFg := pick(p.TableSelectedFg, "#2e3440")
	urgent := pick(p.Error, "#bf616a")

	return fmt.Sprintf(
		"* { bg: %s; bg-translucent: %sf0; surface: %s; fg: %s; muted: %s; border: %s; border-active: %s; accent: %s; on-accent: %s; selected-bg: %s; selected-fg: %s; urgent: %s; }",
		bg, bg, surface, fg, muted, border, borderActive, accent, selectedFg, selectedBg, selectedFg, urgent,
	)
}

func GetTokenFromRofi() (string, error) {
	// The URL to open - using authorization code flow for consistency
	url := "https://anilist.co/api/v2/oauth/authorize?client_id=" + anilistClientID + "&response_type=code&redirect_uri=http://localhost:8000/oauth/callback"

	// Use rofi to display a prompt with the URL
	message := "Press enter to open the anilist token page in your browser"
	_, err := GetUserInputFromRofi(message)
	if err != nil {
		return "", err
	}

	// Open the URL in the default browser
	err = exec.Command("xdg-open", url).Start()
	if err != nil {
		return "", err
	}

	// Use rofi again to get the token input from the user
	token, err := GetUserInputFromRofi("Enter the token (from the redirect URL after 'access_token=')")
	if err != nil {
		return "", err
	}

	return token, nil
}

// rofiBaseArgs builds common Rofi flags so menus open as a normal switchable
// window (never pinning above all other apps) and live-sync with Kaidy's active theme.
func rofiBaseArgs(themePath string, extra ...string) []string {
	args := make([]string, 0, 7+len(extra))
	args = append(args,
		"-dmenu",
		"-normal-window",
		"-no-click-to-exit",
		"-theme", themePath,
		"-theme-str", rofiThemeColorOverride(activeRofiPalette()),
	)
	args = append(args, extra...)
	return args
}

// GetUserInputFromRofi prompts the user for input using Rofi with a custom message
func GetUserInputFromRofi(message string) (string, error) {
	// Create the Rofi command
	args := rofiBaseArgs(filepath.Join(GetStoragePath(), "userinput.rasi"), "-p", "Kaidy", "-mesg", escapeRofiPango(message))
	cmd := exec.Command("rofi", args...)

	// Set up pipes for output
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr

	// Run the command
	err := cmd.Run()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "", ErrRofiCancelled
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			Log(fmt.Sprintf("Rofi input stderr: %s", msg))
		}
		return "", fmt.Errorf("failed to run Rofi: %w", err)
	}

	// Get the entered input
	userInput := strings.TrimSpace(out.String())

	return userInput, nil
}
