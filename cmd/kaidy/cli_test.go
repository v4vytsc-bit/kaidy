package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/v4vytsc-bit/kaidy/internal"
)

func TestParseAndValidateCLIRejectsInvalidAndConflictingArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"lone dash", []string{"-"}},
		{"double lone dash", []string{"-", "-"}},
		{"lone dash before title", []string{"-", "Frieren"}},
		{"lone dash before flag", []string{"-", "-rofi"}},
		{"flag after title", []string{"Frieren", "-rofi"}},
		{"triple dash", []string{"---"}},
		{"plus prefix", []string{"+rofi"}},
		{"slash prefix", []string{"/rofi"}},
		{"punctuation only", []string{"???"}},
		{"path traversal query", []string{"../test"}},
		{"semicolon query", []string{";invalid;"}},
		{"empty arg", []string{""}},
		{"whitespace arg", []string{"   "}},
		{"leading space dash", []string{" -"}},
		{"leading space flag", []string{" -rofi"}},
		{"undashed tui", []string{"tui"}},
		{"undashed mui", []string{"mui"}},
		{"undashed web", []string{"web"}},
		{"undashed rofi", []string{"rofi"}},
		{"undashed classic", []string{"classic"}},
		{"undashed setup", []string{"setup"}},
		{"undashed help", []string{"help"}},
		{"undashed version", []string{"version"}},
		{"undashed update", []string{"update"}},
		{"theme swallows rofi", []string{"-theme", "-rofi"}},
		{"quality swallows sub", []string{"-quality", "-sub"}},
		{"invalid theme", []string{"-theme", "nonexistent_theme_xyz"}},
		{"blank theme", []string{"-theme", ""}},
		{"blank theme eq", []string{"-theme="}},
		{"invalid quality 999p", []string{"-quality", "999p"}},
		{"invalid quality 4k", []string{"-quality", "4k"}},
		{"invalid quality potato", []string{"-quality", "potato"}},
		{"invalid quality negative", []string{"-quality", "-720p"}},
		{"invalid quality 0p", []string{"-quality", "0p"}},
		{"blank quality", []string{"-quality", ""}},
		{"blank quality eq", []string{"-quality="}},
		{"n negative", []string{"-n", "-1", "Frieren"}},
		{"n zero", []string{"-n", "0", "Frieren"}},
		{"n huge", []string{"-n", "999999", "Frieren"}},
		{"n without title", []string{"-n", "5"}},
		{"n with blank title", []string{"-n", "5", ""}},
		{"conflict tui mui", []string{"-tui", "-mui"}},
		{"conflict web tui", []string{"-web", "-tui"}},
		{"conflict web mui", []string{"-web", "-mui"}},
		{"conflict web rofi", []string{"-web", "-rofi"}},
		{"bad web-window", []string{"-web", "-web-window", "invalid"}},
		{"conflict mui rofi", []string{"-mui", "-rofi"}},
		{"conflict mui classic", []string{"-mui", "-classic"}},
		{"conflict tui rofi", []string{"-tui", "-rofi"}},
		{"conflict tui classic", []string{"-tui", "-classic"}},
		{"conflict rofi classic", []string{"-rofi", "-classic"}},
		{"conflict classic rofi", []string{"-classic", "-rofi"}},
		{"conflict sub dub", []string{"-sub", "-dub"}},
		{"conflict dub sub", []string{"-dub", "-sub"}},
		{"help with invalid flag", []string{"-h", "-invalidflag"}},
		{"continue with title", []string{"-c", "extraarg"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := internal.PopulateConfig(map[string]string{})
			var buf bytes.Buffer
			_, code, err := parseAndValidateCLI("kaidy", tc.args, &cfg, &buf)
			if err == nil || code != 2 {
				t.Fatalf("args %v: got code=%d err=%v, want code=2 and non-nil err (out=%q)", tc.args, code, err, buf.String())
			}
		})
	}
}

func TestParseAndValidateCLIAcceptsValidFlagsAndHelpClean(t *testing.T) {
	// Help exits 0, documents -version, and does NOT leak -rod.
	cfg := internal.PopulateConfig(map[string]string{})
	var helpBuf bytes.Buffer
	opts, code, err := parseAndValidateCLI("kaidy", []string{"-h"}, &cfg, &helpBuf)
	if err != nil || code != 0 || !opts.Help {
		t.Fatalf("-h: got opts.Help=%v code=%d err=%v", opts.Help, code, err)
	}
	helpOut := helpBuf.String()
	if strings.Contains(helpOut, "-rod") {
		t.Fatalf("-h leaked go-rod flag:\n%s", helpOut)
	}
	if !strings.Contains(helpOut, "-version") {
		t.Fatalf("-h should document -version:\n%s", helpOut)
	}

	// Valid combinations succeed cleanly.
	validCases := [][]string{
		{},
		{"-v"},
		{"-version"},
		{"--version"},
		{"-tui"},
		{"-mui"},
		{"-web"},
		{"-web", "-web-window", "browser"},
		{"-rofi"},
		{"--rofi"},
		{"-classic"},
		{"-theme", "nord"},
		{"-quality", "720p"},
		{"-n", "5", "Frieren"},
		{"-nh", "-c", "-no-discord", "-vlc", "-quality", "720p", "-sub"},
		{"--", "rofi"}, // explicit literal search after --
	}
	for _, args := range validCases {
		c := internal.PopulateConfig(map[string]string{})
		var out bytes.Buffer
		_, rc, perr := parseAndValidateCLI("kaidy", args, &c, &out)
		if perr != nil || rc != 0 {
			t.Fatalf("valid args %v failed: rc=%d err=%v out=%q", args, rc, perr, out.String())
		}
	}
}

func TestDefaultModeConfigAndCLIOverrides(t *testing.T) {
	cases := []struct {
		name        string
		cfgMap      map[string]string
		args        []string
		goos        string
		wantMUI     bool
		wantWeb     bool
		wantRofi    bool
		wantClassic bool
		wantDefault string
	}{
		{"default tui", map[string]string{}, nil, "linux", false, false, false, false, "tui"},
		{"config mui", map[string]string{"DefaultMode": "mui"}, nil, "linux", true, false, false, false, "mui"},
		{"config web", map[string]string{"DefaultMode": "web"}, nil, "linux", false, true, false, false, "web"},
		{"config rofi", map[string]string{"DefaultMode": "rofi"}, nil, "linux", false, false, true, false, "rofi"},
		{"config classic", map[string]string{"DefaultMode": "classic"}, nil, "linux", false, false, false, true, "classic"},
		{"config tui", map[string]string{"DefaultMode": "tui"}, nil, "linux", false, false, false, false, "tui"},
		{"legacy rofi fallback", map[string]string{"RofiSelection": "true"}, nil, "linux", false, false, true, false, "rofi"},
		{"legacy classic fallback", map[string]string{"ClassicTUI": "true"}, nil, "linux", false, false, false, true, "classic"},
		{"mui overrides config tui", map[string]string{"DefaultMode": "tui"}, []string{"-mui"}, "linux", true, false, false, false, "tui"},
		{"web overrides config tui", map[string]string{"DefaultMode": "tui"}, []string{"-web"}, "linux", false, true, false, false, "tui"},
		{"tui overrides config web", map[string]string{"DefaultMode": "web"}, []string{"-tui"}, "linux", false, false, false, false, "web"},
		{"tui overrides config mui", map[string]string{"DefaultMode": "mui"}, []string{"-tui"}, "linux", false, false, false, false, "mui"},
		{"tui overrides config rofi", map[string]string{"DefaultMode": "rofi"}, []string{"-tui"}, "linux", false, false, false, false, "rofi"},
		{"tui overrides config classic", map[string]string{"DefaultMode": "classic"}, []string{"-tui"}, "linux", false, false, false, false, "classic"},
		{"classic overrides config rofi", map[string]string{"DefaultMode": "rofi"}, []string{"-classic"}, "linux", false, false, false, true, "rofi"},
		{"rofi overrides config classic", map[string]string{"DefaultMode": "classic"}, []string{"-rofi"}, "linux", false, false, true, false, "classic"},
		{"no-rofi overrides config rofi", map[string]string{"DefaultMode": "rofi"}, []string{"-no-rofi"}, "linux", false, false, false, false, "rofi"},
		{"windows disables rofi default", map[string]string{"DefaultMode": "rofi"}, nil, "windows", false, false, false, false, "rofi"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := internal.PopulateConfig(tc.cfgMap)
			var out bytes.Buffer
			opts, rc, err := parseAndValidateCLI("kaidy", tc.args, &cfg, &out)
			if err != nil || rc != 0 {
				t.Fatalf("parse failed: rc=%d err=%v out=%q", rc, err, out.String())
			}
			applyLaunchMode(&cfg, opts, tc.goos)
			if cfg.ModernUI != tc.wantMUI || cfg.WebUI != tc.wantWeb || cfg.RofiSelection != tc.wantRofi || cfg.ClassicTUI != tc.wantClassic || cfg.DefaultMode != tc.wantDefault {
				t.Fatalf("got MUI=%v Web=%v Rofi=%v Classic=%v DefaultMode=%q; want MUI=%v Web=%v Rofi=%v Classic=%v DefaultMode=%q",
					cfg.ModernUI, cfg.WebUI, cfg.RofiSelection, cfg.ClassicTUI, cfg.DefaultMode,
					tc.wantMUI, tc.wantWeb, tc.wantRofi, tc.wantClassic, tc.wantDefault)
			}
		})
	}
}
