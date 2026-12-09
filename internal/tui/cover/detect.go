package cover

import (
	"os"
	"strings"
)

// Protocol identifies how anime cover art is rendered inside the terminal.
type Protocol string

const (
	ProtocolAuto      Protocol = "auto"
	ProtocolKitty     Protocol = "kitty"
	ProtocolSixel     Protocol = "sixel"
	ProtocolHalfBlock Protocol = "halfblock"
	ProtocolASCII     Protocol = "ascii"
	ProtocolOff       Protocol = "off"
)

// NormalizeProtocol normalizes a user-configured image protocol string.
func NormalizeProtocol(raw string) Protocol {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return ProtocolAuto
	case "kitty":
		return ProtocolKitty
	case "sixel":
		return ProtocolSixel
	case "halfblock", "half-block", "blocks", "truecolor", "ansi":
		return ProtocolHalfBlock
	case "ascii", "braille":
		return ProtocolASCII
	case "off", "none", "disabled":
		return ProtocolOff
	default:
		return ProtocolAuto
	}
}

// DetectProtocol resolves ProtocolAuto against environment variables.
// When getenv is nil, os.Getenv is used.
func DetectProtocol(configured string, getenv func(string) string) Protocol {
	if getenv == nil {
		getenv = os.Getenv
	}
	norm := NormalizeProtocol(configured)
	if norm != ProtocolAuto {
		return norm
	}

	term := strings.ToLower(strings.TrimSpace(getenv("TERM")))
	termProgram := strings.ToLower(strings.TrimSpace(getenv("TERM_PROGRAM")))
	colorTerm := strings.ToLower(strings.TrimSpace(getenv("COLORTERM")))
	kittyWin := strings.TrimSpace(getenv("KITTY_WINDOW_ID"))
	ghosttyDir := strings.TrimSpace(getenv("GHOSTTY_RESOURCES_DIR"))
	wezExec := strings.TrimSpace(getenv("WEZTERM_EXECUTABLE"))
	wezPane := strings.TrimSpace(getenv("WEZTERM_PANE"))
	konsoleVer := strings.TrimSpace(getenv("KONSOLE_VERSION"))
	itermID := strings.TrimSpace(getenv("ITERM_SESSION_ID"))
	wtSession := strings.TrimSpace(getenv("WT_SESSION"))
	inMultiplexer := strings.TrimSpace(getenv("TMUX")) != "" || strings.TrimSpace(getenv("STY")) != ""

	// Kitty graphics protocol (skip inside tmux/screen where raw APC often fails without passthrough).
	if !inMultiplexer {
		if kittyWin != "" || ghosttyDir != "" || wezExec != "" || wezPane != "" || konsoleVer != "" ||
			strings.Contains(term, "kitty") || strings.Contains(term, "ghostty") ||
			termProgram == "kitty" || termProgram == "ghostty" || termProgram == "wezterm" ||
			termProgram == "warpterminal" || termProgram == "tabby" {
			return ProtocolKitty
		}
		// Sixel-capable terminals (modern Windows Terminal 1.22+, iTerm2, Foot, Contour, Mintty, etc.).
		if itermID != "" || wtSession != "" ||
			strings.Contains(term, "sixel") || strings.HasPrefix(term, "foot") ||
			strings.HasPrefix(term, "mlterm") || strings.HasPrefix(term, "yaft") ||
			termProgram == "iterm.app" || termProgram == "contour" || termProgram == "mintty" ||
			termProgram == "blackbox" || termProgram == "rio" {
			return ProtocolSixel
		}
	}

	// Universal 24-bit TrueColor half-block fallback (works cleanly in tmux, Alacritty, GNOME Terminal, etc.).
	if colorTerm == "truecolor" || colorTerm == "24bit" ||
		strings.Contains(term, "256color") || strings.Contains(term, "direct") ||
		termProgram != "" {
		return ProtocolHalfBlock
	}

	return ProtocolASCII
}
