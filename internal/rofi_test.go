package internal

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

func TestRofiBaseArgs(t *testing.T) {
	prevCfg := GetGlobalConfig()
	SetGlobalConfig(&KaidyConfig{Theme: "kaidy"})
	t.Cleanup(func() { SetGlobalConfig(prevCfg) })

	got := rofiBaseArgs("/tmp/selectanime.rasi", "-i", "-p", "Kaidy")
	want := []string{
		"-dmenu",
		"-normal-window",
		"-no-click-to-exit",
		"-theme",
		"/tmp/selectanime.rasi",
		"-theme-str",
		rofiThemeColorOverride(theme.Preset("kaidy")),
		"-i",
		"-p",
		"Kaidy",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rofiBaseArgs() = %v, want %v", got, want)
	}
}

func TestRofiThemeColorOverrideAllPresets(t *testing.T) {
	for _, name := range theme.PresetNames() {
		p := theme.Preset(name)
		got := rofiThemeColorOverride(p)
		if !strings.Contains(got, "bg: "+p.Background+";") {
			t.Errorf("preset %q missing bg token in %q", name, got)
		}
		if !strings.Contains(got, "on-accent: "+p.TableSelectedFg+";") {
			t.Errorf("preset %q missing on-accent token in %q", name, got)
		}
		if !strings.Contains(got, "selected-bg: "+p.TableSelectedBg+";") {
			t.Errorf("preset %q missing selected-bg token in %q", name, got)
		}
		if !strings.Contains(got, "fg: "+p.Foreground+";") {
			t.Errorf("preset %q missing fg token in %q", name, got)
		}
	}
}

func TestRofiPangoEscapingRoundTrip(t *testing.T) {
	options := []SelectionOption{
		{Key: "1", Label: "Spice & Wolf: Merchant Meets the Wise Wolf", HasNewEpisodes: true},
		{Key: "2", Label: "Kaguya-sama <Love Is War>"},
	}

	built := buildRofiOptionsString(options, false)
	if !strings.Contains(built, "Spice &amp; Wolf: Merchant Meets the Wise Wolf") {
		t.Fatalf("expected & to be Pango-escaped in rofi options, got:\n%s", built)
	}
	if !strings.Contains(built, "Kaguya-sama &lt;Love Is War&gt;") {
		t.Fatalf("expected < and > to be Pango-escaped in rofi options, got:\n%s", built)
	}

	selected, err := parseRofiSelection(nil, `<span foreground="#ff79c6">[NEW]</span> Spice &amp; Wolf: Merchant Meets the Wise Wolf`, options, false)
	if err != nil {
		t.Fatalf("parseRofiSelection failed: %v", err)
	}
	if selected.Key != "1" {
		t.Fatalf("parseRofiSelection key = %q, want %q", selected.Key, "1")
	}

	previewSel, err := parsePreviewSelection(`<span foreground="#ff79c6">[NEW]</span> Spice &amp; Wolf: Merchant Meets the Wise Wolf`, options)
	if err != nil {
		t.Fatalf("parsePreviewSelection failed: %v", err)
	}
	if previewSel.Key != "1" {
		t.Fatalf("parsePreviewSelection key = %q, want %q", previewSel.Key, "1")
	}
}

func TestParseAnimeRowSwappedTitleAndProvider(t *testing.T) {
	swapped := parseAnimeRow([]string{"151807", "solo-leveling-6224-fnldmq", "7", "0", "0", "Solo Leveling", "anipm"})
	if swapped == nil {
		t.Fatalf("expected swapped row to parse")
	}
	if swapped.ProviderName != "anipm" {
		t.Fatalf("ProviderName = %q, want %q", swapped.ProviderName, "anipm")
	}
	if swapped.Title.English != "Solo Leveling" || swapped.Title.Romaji != "Solo Leveling" {
		t.Fatalf("Title = %+v, want Solo Leveling", swapped.Title)
	}

	normal := parseAnimeRow([]string{"137908", "healing-magic", "2", "5", "23", "anipm", "The Wrong Way to Use Healing Magic"})
	if normal == nil {
		t.Fatalf("expected normal row to parse")
	}
	if normal.ProviderName != "anipm" || normal.Title.English != "The Wrong Way to Use Healing Magic" {
		t.Fatalf("unexpected normal row parse: %+v", normal)
	}
}

func TestLocalAnimeListDeduplicatesByAnilistID(t *testing.T) {
	history := []Anime{
		{AnilistId: 21444, ProviderName: "anipm", Ep: Episode{Number: 2, Player: playingVideo{PlaybackTime: 160}}, Title: AnimeTitle{English: "Girls Beyond the Wasteland", Romaji: "Girls Beyond the Wasteland"}},
		{AnilistId: 21444, ProviderName: "anilight", Ep: Episode{Number: 3, Player: playingVideo{PlaybackTime: 13}}, Title: AnimeTitle{English: "Girls Beyond the Wasteland", Romaji: "Girls Beyond the Wasteland"}},
		{AnilistId: 151807, ProviderName: "anipm", Ep: Episode{Number: 7}, Title: AnimeTitle{English: "Solo Leveling", Romaji: "Solo Leveling"}},
	}

	list := localAnimeListFromHistory(history)
	if len(list.Watching) != 2 {
		t.Fatalf("expected 2 deduplicated entries, got %d: %+v", len(list.Watching), list.Watching)
	}
	if list.Watching[0].Media.ID != 21444 || list.Watching[0].Progress != 2 {
		t.Fatalf("expected highest progress (2 for ep 3) to win, got %+v", list.Watching[0])
	}
}

func TestHydrateLocalAnimeListCoversCachesAndApplies(t *testing.T) {
	dir := t.TempDir()
	prevFetcher := localCoversFetcher
	calls := 0
	localCoversFetcher = func(ids []int, _ time.Duration) (map[int]localCoverMeta, error) {
		calls++
		return map[int]localCoverMeta{
			151807: {
				CoverImage: "https://s4.anilist.co/file/anilistcdn/media/anime/cover/medium/bx151807.jpg",
				Episodes:   12,
				MalID:      52299,
			},
		}, nil
	}
	t.Cleanup(func() {
		localCoversFetcher = prevFetcher
	})

	list := AnimeList{
		Watching: []Entry{
			{Media: Media{ID: 151807, Title: AnimeTitle{English: "Solo Leveling"}}},
		},
	}

	hydrateLocalAnimeListCovers(dir, &list, true, time.Second)
	if calls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", calls)
	}
	if list.Watching[0].CoverImage == "" || list.Watching[0].Media.Episodes != 12 {
		t.Fatalf("expected cover and episodes to be hydrated, got %+v", list.Watching[0])
	}

	list2 := AnimeList{
		Watching: []Entry{
			{Media: Media{ID: 151807, Title: AnimeTitle{English: "Solo Leveling"}}},
		},
	}
	hydrateLocalAnimeListCovers(dir, &list2, true, time.Second)
	if calls != 1 {
		t.Fatalf("expected cached lookup with 0 extra fetch calls, got %d", calls)
	}
	if list2.Watching[0].CoverImage != list.Watching[0].CoverImage {
		t.Fatalf("expected cover from cache, got %q", list2.Watching[0].CoverImage)
	}
}

func TestCheckAndDownloadFilesUsesEmbeddedAndUpgradesLegacyThemes(t *testing.T) {
	dir := t.TempDir()
	files := []string{"selectanimepreview.rasi", "selectanime.rasi", "userinput.rasi"}
	if err := CheckAndDownloadFiles(dir, files); err != nil {
		t.Fatalf("CheckAndDownloadFiles failed: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if !strings.Contains(string(data), "Kaidy Rofi Theme v2") {
			t.Fatalf("expected embedded %s to contain Kaidy Rofi Theme v2 marker", f)
		}
	}

	// Simulate legacy selectanime.rasi and ensure it upgrades automatically.
	listPath := filepath.Join(dir, "selectanime.rasi")
	legacyList := "window { background-color: rgba(0, 0, 0, 0.8); /* Solid black transparent background */ border-radius: 50px; }\n"
	if err := os.WriteFile(listPath, []byte(legacyList), 0644); err != nil {
		t.Fatalf("write legacy selectanime.rasi: %v", err)
	}
	if err := CheckAndDownloadFiles(dir, []string{"selectanime.rasi"}); err != nil {
		t.Fatalf("CheckAndDownloadFiles upgrade failed: %v", err)
	}
	upgraded, _ := os.ReadFile(listPath)
	if !strings.Contains(string(upgraded), "Kaidy Rofi Theme v2") {
		t.Fatalf("expected legacy selectanime.rasi to upgrade to v2")
	}

	// Custom user-edited themes must be preserved.
	customTheme := "window {\n    width: 500px;\n}\n"
	if err := os.WriteFile(listPath, []byte(customTheme), 0644); err != nil {
		t.Fatalf("write custom theme: %v", err)
	}
	if err := CheckAndDownloadFiles(dir, []string{"selectanime.rasi"}); err != nil {
		t.Fatalf("CheckAndDownloadFiles custom check failed: %v", err)
	}
	preserved, _ := os.ReadFile(listPath)
	if string(preserved) != customTheme {
		t.Fatalf("expected custom user theme to be preserved")
	}
}
