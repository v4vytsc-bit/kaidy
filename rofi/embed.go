package rofi

import "embed"

// Themes bundles the default Rofi .rasi theme files so Rofi mode works
// offline without fetching templates from GitHub.
//
//go:embed *.rasi
var Themes embed.FS
