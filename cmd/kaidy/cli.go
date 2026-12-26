package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/v4vytsc-bit/kaidy/internal"
	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type cliOptions struct {
	DirectQuery     string
	ContinueLast    bool
	AddNewAnime     bool
	EpisodeNum      int
	VLC             bool
	Private         bool
	TUI             bool
	Web             bool
	WebWindow       string
	WebPort         int
	Classic         bool
	Rofi            bool
	NoRofi          bool
	ImagePreview    bool
	NoImagePreview  bool
	ChangeToken     bool
	CurrentCategory bool
	UpdateScript    bool
	EditConfig      bool
	Setup           bool
	Sub             bool
	Dub             bool
	SoftSub         bool
	HardSub         bool
	Version         bool
	NoDiscord       bool
	ShowMature      bool
	InstallIcon     bool
	RemoveIcon      bool
	Help            bool
}

var valueTakingFlags = map[string]bool{
	"player":                      true,
	"storage-path":                true,
	"subs-lang":                   true,
	"percentage-to-mark-complete": true,
	"discord-client-id":           true,
	"theme":                       true,
	"image-protocol":              true,
	"metadata-source":             true,
	"download-dir":                true,
	"quality":                     true,
	"n":                           true,
	"web-window":                  true,
	"web-port":                    true,
}

var validQualities = map[string]bool{
	"best":  true,
	"1080p": true,
	"720p":  true,
	"480p":  true,
	"360p":  true,
	"worst": true,
}

var reservedSubcommandHints = map[string]string{
	"tui":     "-tui",
	"web":     "-web",
	"rofi":    "-rofi",
	"classic": "-classic",
	"setup":   "-setup",
	"help":    "-h",
	"version": "-v",
	"update":  "-u",
}

func newKaidyFlagSet(progName string, cfg *internal.KaidyConfig, opts *cliOptions, out io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(progName, flag.ContinueOnError)
	fs.SetOutput(out)

	fs.StringVar(&cfg.Player, "player", cfg.Player, "Video player binary for playback (mpv, vlc, iina)")
	fs.StringVar(&cfg.StoragePath, "storage-path", cfg.StoragePath, "Path to the storage directory")
	fs.StringVar(&cfg.SubsLanguage, "subs-lang", cfg.SubsLanguage, "Subtitles language")
	fs.IntVar(&cfg.PercentageToMarkComplete, "percentage-to-mark-complete", cfg.PercentageToMarkComplete, "Percentage to mark episode as complete")

	fs.BoolVar(&cfg.NextEpisodePrompt, "next-episode-prompt", cfg.NextEpisodePrompt, "Prompt for the next episode (true/false)")
	fs.BoolVar(&cfg.SkipOp, "skip-op", cfg.SkipOp, "Skip opening (true/false)")
	fs.BoolVar(&cfg.SkipEd, "skip-ed", cfg.SkipEd, "Skip ending (true/false)")
	fs.BoolVar(&cfg.SkipFiller, "skip-filler", cfg.SkipFiller, "Skip filler episodes (true/false)")
	fs.BoolVar(&cfg.SkipRecap, "skip-recap", cfg.SkipRecap, "Skip recap (true/false)")
	fs.BoolVar(&cfg.ScoreOnCompletion, "score-on-completion", cfg.ScoreOnCompletion, "Score on episode completion (true/false)")
	fs.BoolVar(&cfg.SaveMpvSpeed, "save-mpv-speed", cfg.SaveMpvSpeed, "Save MPV speed setting (true/false)")
	fs.BoolVar(&cfg.DiscordPresence, "discord-presence", cfg.DiscordPresence, "Enable Discord presence (true/false)")
	fs.BoolVar(&cfg.DiscordDisableAdult, "discord-disable-adult", cfg.DiscordDisableAdult, "Disable Discord Rich Presence when watching 18+ / mature anime (true/false)")
	fs.BoolVar(&opts.NoDiscord, "no-discord", false, "Disable Discord Rich Presence for this session")
	fs.BoolVar(&cfg.HideMatureContent, "hide-mature", cfg.HideMatureContent, "Hide mature / 18+ content from front pages and searches (true/false)")
	fs.BoolVar(&opts.ShowMature, "show-mature", false, "Show mature / 18+ content on front pages and searches")
	fs.StringVar(&cfg.DiscordClientId, "discord-client-id", cfg.DiscordClientId, "Discord client ID for Rich Presence")
	fs.BoolVar(&cfg.VimKeys, "vim-keys", cfg.VimKeys, "Enable vim motions in selection menus (j/k/h/l, / search) (true/false)")
	fs.BoolVar(&cfg.CheckUpdates, "check-updates", cfg.CheckUpdates, "Check for kaidy updates in the background when idle (true/false)")
	fs.BoolVar(&cfg.ShowNewEpisodes, "show-new-episodes", cfg.ShowNewEpisodes, "Show new episode indicators in currently watching list (true/false)")
	fs.BoolVar(&opts.TUI, "tui", false, "Use full multi-pane TUI dashboard (overrides DefaultMode)")
	fs.BoolVar(&opts.Web, "web", false, "Launch local Web Streaming UI in your browser / app window (overrides DefaultMode)")
	fs.StringVar(&opts.WebWindow, "web-window", "app", "Window style for -web (app, browser, none)")
	fs.IntVar(&opts.WebPort, "web-port", 0, "Fixed localhost TCP port for -web (1-65535; 0 picks a free port automatically)")
	fs.BoolVar(&opts.Classic, "classic", false, "Use classic compact fuzzy-list TUI instead of the multi-pane dashboard (overrides DefaultMode)")
	fs.StringVar(&cfg.Theme, "theme", cfg.Theme, "Dashboard color theme preset ("+strings.Join(theme.PresetNames(), ", ")+")")
	fs.StringVar(&cfg.ImageProtocol, "image-protocol", cfg.ImageProtocol, "Inline cover image protocol (auto, kitty, sixel, ueberzug, halfblock, ascii, off)")
	fs.StringVar(&cfg.MetadataSource, "metadata-source", cfg.MetadataSource, "Metadata & synopsis source (auto, anilist, myanimelist)")
	fs.StringVar(&cfg.DownloadDir, "download-dir", cfg.DownloadDir, "Directory for downloaded anime episodes")
	fs.StringVar(&cfg.StreamQuality, "quality", cfg.StreamQuality, "Preferred stream/download quality (best, 1080p, 720p, 480p, 360p, worst)")
	fs.BoolVar(&opts.ContinueLast, "c", false, "Continue last episode")
	fs.BoolVar(&opts.AddNewAnime, "new", false, "Add new anime")
	fs.IntVar(&opts.EpisodeNum, "n", 0, "Episode number to play directly when passing a search query (e.g. kaidy -n 5 \"solo leveling\")")
	fs.BoolVar(&opts.VLC, "vlc", false, "Use VLC as the video player")
	fs.BoolVar(&opts.Private, "nh", false, "Private / no-history mode: skip AniList/MAL updates, local history, and Discord RPC")
	fs.BoolVar(&opts.Private, "no-history", false, "Alias for -nh (private / no-history mode)")
	fs.BoolVar(&opts.Private, "private", false, "Alias for -nh (private / no-history mode)")
	fs.BoolVar(&opts.Rofi, "rofi", false, "Open selection in rofi")
	fs.BoolVar(&opts.NoRofi, "no-rofi", false, "No rofi")
	fs.BoolVar(&opts.ImagePreview, "image-preview", false, "Show image preview")
	fs.BoolVar(&opts.NoImagePreview, "no-image-preview", false, "No image preview")
	fs.BoolVar(&opts.ChangeToken, "change-token", false, "Change token")
	fs.BoolVar(&opts.CurrentCategory, "current", false, "Current category")
	fs.BoolVar(&opts.UpdateScript, "u", false, "Update the script")
	fs.BoolVar(&opts.EditConfig, "e", false, "Edit config")
	fs.BoolVar(&opts.Setup, "setup", false, "Run the interactive first-time setup wizard")
	fs.BoolVar(&opts.Sub, "sub", false, "Watch sub version")
	fs.BoolVar(&opts.Dub, "dub", false, "Watch dub version")
	fs.BoolVar(&opts.SoftSub, "softsub", false, "Prefer soft subtitles when available")
	fs.BoolVar(&opts.HardSub, "hardsub", false, "Prefer hard subtitles when available")
	fs.BoolVar(&opts.Version, "v", false, "Print version information")
	fs.BoolVar(&opts.Version, "version", false, "Print version information (alias for -v)")
	fs.BoolVar(&opts.InstallIcon, "install-icon", false, "Create a Start Menu / App Launcher icon for Kaidy and exit")
	fs.BoolVar(&opts.RemoveIcon, "remove-icon", false, "Remove Kaidy's Start Menu / App Launcher icon and exit")

	fs.Usage = func() {
		internal.RestoreScreen()
		fmt.Fprintf(out, "Kaidy is a terminal anime client with AniList/MAL tracking, downloads, skip features, Discord RPC, and private mode (-nh).\n")
		fmt.Fprintf(out, "Usage of %s:\n", progName)
		fs.PrintDefaults()
	}

	return fs
}

// preValidateRawArgs catches flag-value swallowing, lone dashes, and invalid flags
// alongside -h before Go's flag.FlagSet parses or short-circuits on help.
func preValidateRawArgs(fs *flag.FlagSet, args []string) (sawDoubleDash bool, err error) {
	sawHelp := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			sawDoubleDash = true
			break
		}
		if arg == "-" {
			return false, fmt.Errorf("invalid argument %q: expected a flag or anime title (use \"-- -\" to search literally)", arg)
		}
		if strings.HasPrefix(arg, "---") {
			return false, fmt.Errorf("bad flag syntax: %s", arg)
		}
		if strings.HasPrefix(arg, "-") {
			rawName := strings.TrimPrefix(arg, "--")
			if rawName == arg {
				rawName = strings.TrimPrefix(arg, "-")
			}
			name := rawName
			hasEq := false
			if eq := strings.IndexByte(rawName, '='); eq >= 0 {
				name = rawName[:eq]
				hasEq = true
			}
			if name == "h" || name == "help" {
				sawHelp = true
				continue
			}
			if fs.Lookup(name) == nil {
				return false, fmt.Errorf("flag provided but not defined: -%s", name)
			}
			if valueTakingFlags[name] && !hasEq {
				if i+1 >= len(args) {
					return false, fmt.Errorf("flag needs an argument: -%s", name)
				}
				next := args[i+1]
				if strings.HasPrefix(next, "-") {
					// Allow negative numbers to reach the numeric validator for -n / -percentage / -web-port,
					// but reject flag-like values (e.g. -theme -rofi, -quality -sub, -quality -720p).
					if name == "n" || name == "percentage-to-mark-complete" || name == "web-port" {
						if _, numErr := strconv.Atoi(next); numErr != nil {
							return false, fmt.Errorf("invalid value %q for flag -%s: looks like a flag", next, name)
						}
					} else {
						return false, fmt.Errorf("missing or invalid value for flag -%s: %q looks like a flag", name, next)
					}
				}
				i++ // skip consumed value
			}
			continue
		}
		// Once a non-flag positional token is reached, Go's flag.Parse stops parsing flags.
		// If help wasn't requested, check if a later token looks like a misplaced flag.
		if !sawHelp {
			break
		}
	}
	return sawDoubleDash, nil
}

func isValidThemePreset(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return false
	}
	for _, p := range theme.PresetNames() {
		if p == target {
			return true
		}
	}
	return false
}

func hasAlphaNumeric(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func validatePositionalArgs(posArgs []string, sawDoubleDash bool) (string, error) {
	if len(posArgs) == 0 {
		return "", nil
	}
	if sawDoubleDash {
		joined := strings.TrimSpace(strings.Join(posArgs, " "))
		if joined == "" {
			return "", fmt.Errorf("invalid empty search query")
		}
		return joined, nil
	}

	for _, a := range posArgs {
		trimmed := strings.TrimSpace(a)
		if trimmed == "" {
			return "", fmt.Errorf("invalid empty argument %q", a)
		}
		if strings.HasPrefix(trimmed, "-") {
			return "", fmt.Errorf("unexpected flag or dash argument %q (put flags before the title, or use \"--\" before literal titles)", a)
		}
		if strings.HasPrefix(trimmed, "+") || strings.HasPrefix(trimmed, "/") {
			return "", fmt.Errorf("invalid argument %q (use \"-\" for flags, or \"--\" before literal titles)", a)
		}
		if strings.Contains(trimmed, "../") || strings.HasPrefix(trimmed, "..") {
			return "", fmt.Errorf("invalid search query %q (use \"--\" before literal queries)", a)
		}
		if strings.HasPrefix(trimmed, ";") || strings.HasSuffix(trimmed, ";") {
			return "", fmt.Errorf("invalid search query %q (use \"--\" before literal queries)", a)
		}
	}

	joined := strings.TrimSpace(strings.Join(posArgs, " "))
	if !hasAlphaNumeric(joined) {
		return "", fmt.Errorf("invalid search query %q (use \"--\" before literal queries)", joined)
	}

	if len(posArgs) == 1 {
		lower := strings.ToLower(strings.TrimSpace(posArgs[0]))
		if hint, reserved := reservedSubcommandHints[lower]; reserved {
			return "", fmt.Errorf("unknown command %q (did you mean \"kaidy %s\"? Use \"kaidy -- %s\" to search for that title)", posArgs[0], hint, posArgs[0])
		}
	}

	return joined, nil
}

// parseAndValidateCLI parses args against a private FlagSet and validates conflicts,
// explicit values, and positional search queries. Returns exitCode 0 (ok or help) or 2 (usage error).
func parseAndValidateCLI(progName string, args []string, cfg *internal.KaidyConfig, out io.Writer) (cliOptions, int, error) {
	var opts cliOptions
	fs := newKaidyFlagSet(progName, cfg, &opts, out)

	sawDoubleDash, preErr := preValidateRawArgs(fs, args)
	if preErr != nil {
		fmt.Fprintln(out, preErr)
		fs.Usage()
		return opts, 2, preErr
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			opts.Help = true
			return opts, 0, nil
		}
		return opts, 2, err
	}

	explicit := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		explicit[f.Name] = true
	})

	// Check mutually exclusive flags.
	modeFlags := []string{}
	for _, mf := range []string{"tui", "web", "rofi", "classic"} {
		if explicit[mf] {
			modeFlags = append(modeFlags, "-"+mf)
		}
	}
	if len(modeFlags) > 1 {
		err := fmt.Errorf("conflicting flags: %s cannot be used together", strings.Join(modeFlags, " and "))
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["web-window"] {
		w := strings.ToLower(strings.TrimSpace(opts.WebWindow))
		if w != "app" && w != "browser" && w != "none" {
			err := fmt.Errorf("invalid value %q for flag -web-window (valid: app, browser, none)", opts.WebWindow)
			fmt.Fprintln(out, err)
			fs.Usage()
			return opts, 2, err
		}
		opts.WebWindow = w
	}
	if explicit["web-port"] && (opts.WebPort < 0 || opts.WebPort > 65535) {
		err := fmt.Errorf("invalid value %d for flag -web-port (valid: 0 for auto, or 1-65535)", opts.WebPort)
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["rofi"] && explicit["no-rofi"] {
		err := fmt.Errorf("conflicting flags: -rofi and -no-rofi cannot be used together")
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["sub"] && explicit["dub"] {
		err := fmt.Errorf("conflicting flags: -sub and -dub cannot be used together")
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["softsub"] && explicit["hardsub"] {
		err := fmt.Errorf("conflicting flags: -softsub and -hardsub cannot be used together")
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}

	// Validate explicitly passed flag values strictly.
	if explicit["theme"] && !isValidThemePreset(cfg.Theme) {
		err := fmt.Errorf("invalid value %q for flag -theme (valid presets: %s)", cfg.Theme, strings.Join(theme.PresetNames(), ", "))
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["quality"] && !validQualities[strings.ToLower(strings.TrimSpace(cfg.StreamQuality))] {
		err := fmt.Errorf("invalid value %q for flag -quality (valid: best, 1080p, 720p, 480p, 360p, worst)", cfg.StreamQuality)
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if explicit["n"] && (opts.EpisodeNum < 1 || opts.EpisodeNum > 10000) {
		err := fmt.Errorf("invalid value %d for flag -n: must be between 1 and 10000", opts.EpisodeNum)
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}

	// Reject -v / -version when combined with other flags or positional args.
	if opts.Version {
		if len(modeFlags) > 0 {
			err := fmt.Errorf("conflicting flags: -v cannot be used together with %s", strings.Join(modeFlags, " and "))
			fmt.Fprintln(out, err)
			fs.Usage()
			return opts, 2, err
		}
		if len(fs.Args()) > 0 {
			err := fmt.Errorf("unexpected argument %q with -v", fs.Args()[0])
			fmt.Fprintln(out, err)
			fs.Usage()
			return opts, 2, err
		}
		return opts, 0, nil
	}

	// Reject bare "--" with no positional search title following it.
	if sawDoubleDash && len(fs.Args()) == 0 {
		err := fmt.Errorf("invalid argument \"--\": expected a search title after \"--\"")
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}

	// Validate positional arguments.
	directQuery, posErr := validatePositionalArgs(fs.Args(), sawDoubleDash)
	if posErr != nil {
		fmt.Fprintln(out, posErr)
		fs.Usage()
		return opts, 2, posErr
	}
	opts.DirectQuery = directQuery

	if len(modeFlags) > 0 && opts.DirectQuery != "" {
		hint := ""
		if explicit["web"] {
			hint = " (use -web-window app|browser|none to configure the window)"
		}
		err := fmt.Errorf("conflicting arguments: %s cannot be combined with positional argument %q%s", modeFlags[0], opts.DirectQuery, hint)
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}

	if explicit["n"] && opts.DirectQuery == "" {
		err := fmt.Errorf("flag -n requires an anime search title (e.g. kaidy -n 5 \"Frieren\")")
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}
	if opts.ContinueLast && opts.DirectQuery != "" {
		err := fmt.Errorf("conflicting arguments: -c cannot be combined with a search title %q", opts.DirectQuery)
		fmt.Fprintln(out, err)
		fs.Usage()
		return opts, 2, err
	}

	return opts, 0, nil
}

// applyLaunchMode resolves the effective session mode (WebUI / RofiSelection / ClassicTUI)
// from cfg.DefaultMode and explicit CLI overrides (-tui, -web, -rofi, -classic, -no-rofi).
func applyLaunchMode(cfg *internal.KaidyConfig, cli cliOptions, goos string) {
	if cfg == nil {
		return
	}
	cfg.DefaultMode = internal.NormalizeDefaultMode(cfg.DefaultMode)
	switch cfg.DefaultMode {
	case "web":
		cfg.WebUI = true
		cfg.RofiSelection = false
		cfg.ClassicTUI = false
	case "rofi":
		cfg.WebUI = false
		cfg.RofiSelection = true
		cfg.ClassicTUI = false
	case "classic":
		cfg.WebUI = false
		cfg.RofiSelection = false
		cfg.ClassicTUI = true
	default:
		cfg.WebUI = false
		cfg.RofiSelection = false
		cfg.ClassicTUI = false
	}

	if cli.TUI {
		cfg.WebUI = false
		cfg.RofiSelection = false
		cfg.ClassicTUI = false
	} else if cli.Web {
		cfg.WebUI = true
		cfg.RofiSelection = false
		cfg.ClassicTUI = false
	} else if cli.Classic {
		cfg.WebUI = false
		cfg.RofiSelection = false
		cfg.ClassicTUI = true
	} else if cli.Rofi {
		cfg.WebUI = false
		cfg.RofiSelection = true
		cfg.ClassicTUI = false
		// Show cover-art grid by default when launching -rofi unless explicitly disabled.
		if !cli.NoImagePreview && goos != "windows" {
			cfg.ImagePreview = true
		}
	}

	if cli.NoRofi || goos == "windows" {
		cfg.RofiSelection = false
	}
}
