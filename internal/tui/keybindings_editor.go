package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/v4vytsc-bit/kaidy/internal/theme"
)

type keybindingRowSpec struct {
	label  string
	scope  string
	get    func(KeyBindings) string
	set    func(*KeyBindings, string)
	defKey string
}

var keybindingRowSpecs = func() []keybindingRowSpec {
	def := DefaultKeyBindings()
	return []keybindingRowSpec{
		{label: "Watch Next / Continue", scope: "Library", get: func(k KeyBindings) string { return k.WatchNow }, set: func(k *KeyBindings, v string) { k.WatchNow = v }, defKey: def.WatchNow},
		{label: "Inspect Sub/Dub Episodes", scope: "Library", get: func(k KeyBindings) string { return k.OpenEpisodes }, set: func(k *KeyBindings, v string) { k.OpenEpisodes = v }, defKey: def.OpenEpisodes},
		{label: "Edit Tracker Entry", scope: "Library", get: func(k KeyBindings) string { return k.EditEntry }, set: func(k *KeyBindings, v string) { k.EditEntry = v }, defKey: def.EditEntry},
		{label: "Download Episode", scope: "Library / Watch", get: func(k KeyBindings) string { return k.Download }, set: func(k *KeyBindings, v string) { k.Download = v }, defKey: def.Download},
		{label: "Related Anime", scope: "Library / Watch", get: func(k KeyBindings) string { return k.Related }, set: func(k *KeyBindings, v string) { k.Related = v }, defKey: def.Related},
		{label: "Remap Streaming Provider", scope: "Library", get: func(k KeyBindings) string { return k.RemapProvider }, set: func(k *KeyBindings, v string) { k.RemapProvider = v }, defKey: def.RemapProvider},
		{label: "Reveal / Hide 18+ Cover", scope: "Library / Watch", get: func(k KeyBindings) string { return k.RevealCover }, set: func(k *KeyBindings, v string) { k.RevealCover = v }, defKey: def.RevealCover},
		{label: "Focus Search / Filter", scope: "Global", get: func(k KeyBindings) string { return k.SearchFocus }, set: func(k *KeyBindings, v string) { k.SearchFocus = v }, defKey: def.SearchFocus},
		{label: "Toggle AniList / Stack", scope: "Watch", get: func(k KeyBindings) string { return k.ToggleSource }, set: func(k *KeyBindings, v string) { k.ToggleSource = v }, defKey: def.ToggleSource},
		{label: "Open Action Menu", scope: "Watch", get: func(k KeyBindings) string { return k.ActionMenu }, set: func(k *KeyBindings, v string) { k.ActionMenu = v }, defKey: def.ActionMenu},
		{label: "Toggle Help Overlay", scope: "Global", get: func(k KeyBindings) string { return k.Help }, set: func(k *KeyBindings, v string) { k.Help = v }, defKey: def.Help},
		{label: "Quit Kaidy", scope: "Global", get: func(k KeyBindings) string { return k.Quit }, set: func(k *KeyBindings, v string) { k.Quit = v }, defKey: def.Quit},
		{label: "Pause / Resume Playback", scope: "Now Playing", get: func(k KeyBindings) string { return k.NowPlayPause }, set: func(k *KeyBindings, v string) { k.NowPlayPause = v }, defKey: def.NowPlayPause},
		{label: "Next Episode (Now Playing)", scope: "Now Playing", get: func(k KeyBindings) string { return k.NowPlayNext }, set: func(k *KeyBindings, v string) { k.NowPlayNext = v }, defKey: def.NowPlayNext},
		{label: "Skip Segment (+85s)", scope: "Now Playing", get: func(k KeyBindings) string { return k.NowPlaySkip }, set: func(k *KeyBindings, v string) { k.NowPlaySkip = v }, defKey: def.NowPlaySkip},
	}
}()

type keybindingsEditorModal struct {
	kb        KeyBindings
	cursor    int
	capturing bool
	notice    string
	noticeErr bool
}

func newKeybindingsEditorModal(kb KeyBindings) *keybindingsEditorModal {
	return &keybindingsEditorModal{
		kb: kb.WithDefaults(),
	}
}

func isReservedBindingKey(key string) bool {
	switch key {
	case "up", "down", "left", "right", "tab", "shift+tab", "enter", "esc", "ctrl+c":
		return true
	}
	return false
}

// handleKey processes input; returns (saved, closed).
func (k *keybindingsEditorModal) handleKey(msg tea.KeyMsg) (saved bool, closed bool) {
	key := msg.String()
	if k.capturing {
		if key == "esc" {
			k.capturing = false
			k.notice = "Rebind cancelled"
			k.noticeErr = false
			return false, false
		}
		if isReservedBindingKey(key) {
			k.notice = fmt.Sprintf("Key %q is reserved for navigation", key)
			k.noticeErr = true
			return false, false
		}
		spec := keybindingRowSpecs[k.cursor]
		spec.set(&k.kb, key)
		k.capturing = false
		k.notice = fmt.Sprintf("Bound %s → %q (press s to save)", spec.label, key)
		k.noticeErr = false
		return false, false
	}

	switch key {
	case "esc":
		return false, true
	case "s", "ctrl+s":
		return true, true
	case "up", "k":
		if k.cursor > 0 {
			k.cursor--
		}
	case "down", "j":
		if k.cursor+1 < len(keybindingRowSpecs) {
			k.cursor++
		}
	case "enter", " ":
		k.capturing = true
		k.notice = "Press any key to bind (Esc to cancel)..."
		k.noticeErr = false
	case "r":
		spec := keybindingRowSpecs[k.cursor]
		spec.set(&k.kb, spec.defKey)
		k.notice = fmt.Sprintf("Reset %s to default (%q)", spec.label, spec.defKey)
		k.noticeErr = false
	case "R":
		k.kb = DefaultKeyBindings()
		k.notice = "Reset all shortcuts to defaults — press s to save"
		k.noticeErr = false
	}
	return false, false
}

func (k *keybindingsEditorModal) render(styles theme.Styles, width, height int) string {
	boxW := 76
	if width-6 < boxW {
		boxW = width - 6
	}
	if boxW < 46 {
		boxW = 46
	}
	innerW := boxW - 6

	lines := []string{
		styles.PaneTitle.Render("Keyboard Shortcuts — Custom Keybindings"),
		styles.Muted.Render(truncateDisplayWidth("Saved to keybindings.json (text inputs never trigger single-key shortcuts)", innerW)),
		"",
	}

	vis := height - 14
	if vis < 5 {
		vis = 5
	}
	if vis > 14 {
		vis = 14
	}
	if vis > len(keybindingRowSpecs) {
		vis = len(keybindingRowSpecs)
	}
	start := scrollWindow(k.cursor, vis, len(keybindingRowSpecs))
	end := minInt(len(keybindingRowSpecs), start+vis)

	for i := start; i < end; i++ {
		spec := keybindingRowSpecs[i]
		val := fmt.Sprintf("[%s]", spec.get(k.kb))
		if i == k.cursor && k.capturing {
			val = "[PRESS KEY...]"
		}
		row := fmt.Sprintf(" %-28s %-17s %s", spec.label, spec.scope, val)
		row = truncateDisplayWidth(row, innerW)
		if i == k.cursor {
			lines = append(lines, styles.TableSelected.Width(innerW).Render(row))
		} else {
			lines = append(lines, styles.Foreground.Width(innerW).Render(row))
		}
	}

	if k.notice != "" {
		st := styles.Success
		if k.noticeErr {
			st = styles.Error
		} else if k.capturing {
			st = styles.Warning
		}
		lines = append(lines, "", st.Render(truncateDisplayWidth(k.notice, innerW)))
	}

	footer := "Enter: rebind  •  r: reset row  •  R: reset all  •  s: save  •  Esc: cancel"
	lines = append(lines, "", styles.Muted.Render(truncateDisplayWidth(footer, innerW)))

	box := styles.ModalBox.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
