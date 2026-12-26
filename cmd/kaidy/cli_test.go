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
