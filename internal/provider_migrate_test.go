package internal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/v4vytsc-bit/kaidy/internal/loadproviders"
)

func TestProviderSelectionOptionsUsesDefaultAndSingleProviders(t *testing.T) {
	withAllProvidersEnabledForTest(t)
	options := providerSelectionOptions()
	if len(options) == 0 {
		t.Fatal("expected provider options")
	}
	if options[0].Key != "stacked" {
		t.Fatalf("first option key = %q, want stacked", options[0].Key)
	}
	if !strings.Contains(options[0].Label, "Default with fallback") {
		t.Fatalf("first option label = %q", options[0].Label)
	}
	for _, option := range options {
		if strings.Contains(option.Label, ", then ") {
			t.Fatalf("unexpected combo label %q", option.Label)
		}
	}
}

func TestMigrateProviderConfig(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		changed bool
	}{
		{name: "legacy senshi default", raw: `["senshi"]`, want: "stacked", changed: true},
		{name: "legacy allanime default", raw: `["allanime"]`, want: "stacked", changed: true},
		{name: "stack alias", raw: "stack", want: "stacked", changed: true},
		{name: "already stacked", raw: "stacked", want: "stacked", changed: false},
		{name: "single anineko", raw: `["anineko"]`, want: `["anineko"]`, changed: false},
		{name: "legacy pair", raw: `["senshi","anineko"]`, want: "stacked", changed: true},
	}

	for _, tc := range cases {
		got, changed := migrateProviderConfig(tc.raw)
		if changed != tc.changed || got != tc.want {
			t.Fatalf("%s: got (%q, %v), want (%q, %v)", tc.name, got, changed, tc.want, tc.changed)
		}
	}
}

func TestCanonicalProviderConfigValuePrefersStackedToken(t *testing.T) {
	withAllProvidersEnabledForTest(t)
	if got := canonicalProviderConfigValue("stacked"); got != "stacked" {
		t.Fatalf("got %q, want stacked", got)
	}
	if got := canonicalProviderConfigValue(""); got != "stacked" {
		t.Fatalf("empty got %q, want stacked", got)
	}
}

func TestMigrateOnVersionUpgradeWritesVersionAndUpdatesProvider(t *testing.T) {
	withAllProvidersEnabledForTest(t)
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	if err := os.WriteFile(configPath, []byte("Provider=[\"senshi\"]\nStoragePath="+storagePath+"\n"), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	config, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if config.Provider != `["senshi"]` {
		t.Fatalf("pre-migration provider = %q", config.Provider)
	}

	updated, err := MigrateOnVersionUpgrade(configPath, &config, "2.1.0")
	if err != nil {
		t.Fatalf("MigrateOnVersionUpgrade: %v", err)
	}
	if !updated {
		t.Fatal("expected provider config update")
	}
	if config.Provider != "stacked" {
		t.Fatalf("provider = %q, want stacked", config.Provider)
	}

	versionBytes, err := os.ReadFile(filepath.Join(storagePath, "kaidy_version"))
	if err != nil {
		t.Fatalf("read version file: %v", err)
	}
	if strings.TrimSpace(string(versionBytes)) != "2.1.0" {
		t.Fatalf("version file = %q", string(versionBytes))
	}

	contents, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(contents), "Provider=stacked") {
		t.Fatalf("config not persisted: %s", string(contents))
	}

	updated, err = MigrateOnVersionUpgrade(configPath, &config, "2.1.0")
	if err != nil {
		t.Fatalf("second migration: %v", err)
	}
	if updated {
		t.Fatal("expected no update on same version")
	}
}

func TestLoadConfigDoesNotDumpAllDefaultsIntoSparseFile(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	initial := "StoragePath=" + storagePath + "\n" +
		"AddMissingOptions=true\n" +
		"Provider=stacked\n" +
		"Player=mpv\n"
	if err := os.WriteFile(configPath, []byte(initial), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	config, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	// In-memory defaults still apply.
	if config.VimKeys {
		t.Fatal("VimKeys default should be false in memory")
	}

	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(after)
	// Sparse file must not gain every historical default on a normal load.
	if strings.Contains(text, "VimKeys=") {
		t.Fatalf("LoadConfig must not append versioned options without an upgrade:\n%s", text)
	}
	if strings.Contains(text, "SkipOp=") {
		t.Fatalf("LoadConfig must not dump baseline defaults into sparse configs:\n%s", text)
	}
}

func TestMigrateOnVersionUpgradeInjectsOnlyOptionsForCrossedVersions(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	initial := "StoragePath=" + storagePath + "\n" +
		"AddMissingOptions=true\n" +
		"Provider=stacked\n" +
		"Player=mpv\n"
	if err := os.WriteFile(configPath, []byte(initial), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := os.MkdirAll(storagePath, 0755); err != nil {
		t.Fatalf("mkdir storage: %v", err)
	}
	if err := os.WriteFile(filepath.Join(storagePath, "kaidy_version"), []byte("2.0.2\n"), 0644); err != nil {
		t.Fatalf("write version: %v", err)
	}

	config := PopulateConfig(map[string]string{
		"StoragePath":       storagePath,
		"AddMissingOptions": "true",
		"Provider":          "stacked",
		"Player":            "mpv",
	})

	updated, err := MigrateOnVersionUpgrade(configPath, &config, "2.0.3")
	if err != nil {
		t.Fatalf("MigrateOnVersionUpgrade: %v", err)
	}
	if !updated {
		t.Fatal("expected config file to gain 2.0.3 options on upgrade")
	}

	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config after migrate: %v", err)
	}
	text := string(after)
	if !strings.Contains(text, "VimKeys=false") {
		t.Fatalf("expected VimKeys=false for 2.0.3 upgrade:\n%s", text)
	}
	if !strings.Contains(text, "MpvPlaybackStartTimeout=20") {
		t.Fatalf("expected MpvPlaybackStartTimeout for 2.0.3 upgrade:\n%s", text)
	}
	// Must NOT dump unrelated baseline keys.
	if strings.Contains(text, "SkipOp=") || strings.Contains(text, "DiscordPresence=") {
		t.Fatalf("upgrade must not inject unregistered baseline options:\n%s", text)
	}

	updated, err = MigrateOnVersionUpgrade(configPath, &config, "2.0.3")
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if updated {
		t.Fatal("same version must not re-inject options")
	}
}

func TestInjectConfigOptionsSinceOnlyCrossedVersions(t *testing.T) {
	m := map[string]string{"Player": "mpv"}
	// Already on 2.0.3 — nothing new.
	if added := injectConfigOptionsSince(m, "2.0.3", "2.0.3"); len(added) != 0 {
		t.Fatalf("same version should inject nothing, got %v", added)
	}
	// 2.0.2 → 2.0.3 gets VimKeys + timeout only.
	added := injectConfigOptionsSince(m, "2.0.2", "2.0.3")
	if len(added) != 2 {
		t.Fatalf("expected 2 options for 2.0.2→2.0.3, got %v", added)
	}
	want := map[string]bool{"VimKeys": true, "MpvPlaybackStartTimeout": true}
	for _, key := range added {
		if !want[key] {
			t.Fatalf("unexpected injected key %q in %v", key, added)
		}
	}
	// Already present keys are skipped.
	if second := injectConfigOptionsSince(m, "2.0.2", "2.0.3"); len(second) != 0 {
		t.Fatalf("second inject should be empty, got %v", second)
	}
}

func TestCompareVersionsOrdering(t *testing.T) {
	if !versionLess("2.0.2", "2.0.3") {
		t.Fatal("2.0.2 should be < 2.0.3")
	}
	if !versionLess("", "2.0.3") {
		t.Fatal("empty stored version should be older than a release")
	}
	if versionLess("2.0.3", "2.0.3") {
		t.Fatal("equal versions should not be less")
	}
	if !versionLessOrEqual("2.0.3", "2.0.3") {
		t.Fatal("equal versions should be <= ")
	}
}

func TestConfiguredProviderNamesUsesStackedByDefault(t *testing.T) {
	withAllProvidersEnabledForTest(t)
	got := ConfiguredProviderNames(&KaidyConfig{})
	want := []string{"anipm", "anikoto", "anilight", "animex", "aniwaves", "anipub", "senshi", "anineko", "allanime", "animepahe"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestVersionUpgradePreservesAllUserSettings(t *testing.T) {
	origGlobal := GlobalConfigPath
	t.Cleanup(func() { GlobalConfigPath = origGlobal })

	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	if err := os.MkdirAll(storagePath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storagePath, "kaidy_version"), []byte("1.1.12\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	custom := map[string]string{
		"StoragePath":                storagePath,
		"Provider":                   `["anikoto","anipm","myweb"]`,
		"ProviderOrderMode":          "manual",
		"DisabledProviders":          `["senshi"]`,
		"Theme":                      "dracula",
		"UIScale":                    "large",
		"ImageProtocol":              "kitty",
		"Player":                     "vlc",
		"SubOrDub":                   "dub",
		"SubStyle":                   "hard",
		"StreamQuality":              "720p",
		"PercentageToMarkComplete":   "70",
		"MpvPlaybackStartTimeout":    "35",
		"MpvArgs":                    `["--hwdec=auto"]`,
		"DiscordPresence":            "false",
		"DiscordDisableAdult":        "false",
		"HideMatureContent":          "false",
		"HideRestrictedCovers":       "false",
		"TrackingRemote":             "myanimelist",
		"TrackingConfigured":         "true",
		"DownloadDir":                "/tmp/anime",
		"AnimeNameLanguage":          "romaji",
		"MetadataSource":             "myanimelist",
	}
	if err := SaveConfigToFile(configPath, custom); err != nil {
		t.Fatalf("SaveConfigToFile: %v", err)
	}

	for _, nextVer := range []string{"1.1.13", "1.2.0"} {
		cfg, err := LoadConfig(configPath)
		if err != nil {
			t.Fatalf("LoadConfig(%s): %v", nextVer, err)
		}
		if _, err := MigrateOnVersionUpgrade(configPath, &cfg, nextVer); err != nil {
			t.Fatalf("MigrateOnVersionUpgrade(%s): %v", nextVer, err)
		}

		if cfg.Provider != `["anikoto","anipm","myweb"]` {
			t.Fatalf("upgrade %s overwrote custom Provider: got %q", nextVer, cfg.Provider)
		}
		if cfg.ProviderOrderMode != "manual" || cfg.DisabledProviders != `["senshi"]` {
			t.Fatalf("upgrade %s overwrote source order/disabled: %q / %q", nextVer, cfg.ProviderOrderMode, cfg.DisabledProviders)
		}
		if cfg.Theme != "dracula" || cfg.UIScale != "large" || cfg.ImageProtocol != "kitty" {
			t.Fatalf("upgrade %s overwrote appearance: %q / %q / %q", nextVer, cfg.Theme, cfg.UIScale, cfg.ImageProtocol)
		}
		if cfg.Player != "vlc" || cfg.SubOrDub != "dub" || cfg.SubStyle != "hard" || cfg.StreamQuality != "720p" {
			t.Fatalf("upgrade %s overwrote playback: %q/%q/%q/%q", nextVer, cfg.Player, cfg.SubOrDub, cfg.SubStyle, cfg.StreamQuality)
		}
		if cfg.PercentageToMarkComplete != 70 || cfg.MpvPlaybackStartTimeout != 35 || len(cfg.MpvArgs) != 1 || cfg.MpvArgs[0] != "--hwdec=auto" {
			t.Fatalf("upgrade %s overwrote thresholds/mpv args: %d/%d/%v", nextVer, cfg.PercentageToMarkComplete, cfg.MpvPlaybackStartTimeout, cfg.MpvArgs)
		}
		if cfg.DiscordPresence || cfg.DiscordDisableAdult || cfg.HideMatureContent || cfg.HideRestrictedCovers {
			t.Fatalf("upgrade %s reset privacy/DRP bools: drp=%v adult=%v mature=%v covers=%v", nextVer, cfg.DiscordPresence, cfg.DiscordDisableAdult, cfg.HideMatureContent, cfg.HideRestrictedCovers)
		}
		if cfg.TrackingRemote != "myanimelist" || !cfg.TrackingConfigured || cfg.DownloadDir != "/tmp/anime" || cfg.AnimeNameLanguage != "romaji" || cfg.MetadataSource != "myanimelist" {
			t.Fatalf("upgrade %s reset tracking/paths: %+v", nextVer, cfg)
		}
	}

	onDisk, err := LoadConfigFromFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range custom {
		if got := onDisk[k]; got != want {
			t.Fatalf("on-disk config[%q] = %q, want %q", k, got, want)
		}
	}
}

func TestLoadConfigPreservesExistingTrackingRemoteWithoutFlag(t *testing.T) {
	origGlobal := GlobalConfigPath
	t.Cleanup(func() { GlobalConfigPath = origGlobal })

	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	raw := "StoragePath=" + storagePath + "\nTrackingRemote=anilist\nPlayer=vlc\n"
	if err := os.WriteFile(configPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.TrackingConfigured || cfg.TrackingRemote != "anilist" || cfg.Player != "vlc" {
		t.Fatalf("expected TrackingConfigured=true and preserved fields, got %+v", cfg)
	}
}

func TestSaveConfigToFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "kaidy.conf")
	want := map[string]string{"Player": "vlc", "Theme": "nord", "CheckUpdates": "true"}
	if err := SaveConfigToFile(path, want); err != nil {
		t.Fatalf("SaveConfigToFile: %v", err)
	}
	got, err := LoadConfigFromFile(path)
	if err != nil {
		t.Fatalf("LoadConfigFromFile: %v", err)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("key %s = %q, want %q", k, got[k], v)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".kaidy.conf-") {
			t.Fatalf("unexpected leftover temp file %q", e.Name())
		}
	}
}

func TestStartMenuIconPersistedInConfig(t *testing.T) {
	origGlobal := GlobalConfigPath
	t.Cleanup(func() { GlobalConfigPath = origGlobal })

	if got := defaultConfigMap()["StartMenuIcon"]; got != "false" {
		t.Fatalf("expected default StartMenuIcon='false', got %q", got)
	}

	tempDir := t.TempDir()
	cfgPath := filepath.Join(tempDir, "kaidy.conf")
	storagePath := filepath.Join(tempDir, "share")
	if err := SaveConfigToFile(cfgPath, map[string]string{
		"StoragePath":        storagePath,
		"TrackingRemote":     TrackingRemoteAniList,
		"TrackingConfigured": "true",
		"Theme":              "nord",
	}); err != nil {
		t.Fatal(err)
	}

	if err := PersistStartMenuIconSetting(cfgPath, true); err != nil {
		t.Fatalf("PersistStartMenuIconSetting(true): %v", err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.StartMenuIcon || cfg.Theme != "nord" {
		t.Fatalf("expected StartMenuIcon=true and preserved Theme='nord', got %+v", cfg)
	}

	if _, err := MigrateOnVersionUpgrade(cfgPath, &cfg, "1.1.15"); err != nil {
		t.Fatalf("MigrateOnVersionUpgrade: %v", err)
	}
	if !cfg.StartMenuIcon {
		t.Fatalf("expected StartMenuIcon preserved across version upgrade")
	}

	if err := PersistStartMenuIconSetting(cfgPath, false); err != nil {
		t.Fatalf("PersistStartMenuIconSetting(false): %v", err)
	}
	cfgAfter, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfgAfter.StartMenuIcon {
		t.Fatalf("expected StartMenuIcon=false after removal")
	}
}
