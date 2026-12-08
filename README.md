# Kaidy

**Kaidy** merges **Curdy's** full anime streaming, tracking, and playback engine with a rebuilt, async **Kaizen-inspired** multi-pane Bubble Tea TUI.

## Features

- **Three UI Modes over One Shared Engine:**
  - **Multi-Pane Dashboard (default `kaidy`):** 4 tabs (`Library`, `Browse`, `Downloads`, `Settings/About`) with search bar, results table, Sub & Dub episode lists, scrollable `InfoBox` with inline cover art, and live theme switching.
  - **Rofi Mode (`kaidy -rofi`, `-image-preview`):** Full Rofi `-show-icons` 8-column cover art grid and `notify-send` alerts.
  - **Classic List TUI (`kaidy -classic`):** Compact single-list fuzzy Bubble Tea menu.
- **Auto-Detected Inline Cover Art (`-image-protocol auto|kitty|sixel|halfblock|ascii|off`):**
  - Automatically picks **Kitty Graphics Protocol** (Kitty, Ghostty, WezTerm), **Sixel** (Foot, mlterm, iTerm2, Contour), **24-bit TrueColor Half-Block** (Alacritty, tmux, Konsole, GNOME Terminal, Windows Terminal), or **Braille/ASCII** fallback.
  - Shared disk cache (`~/.cache/kaidy/images/`) + bounded in-memory LRU cache rendered asynchronously off the UI thread.
- **10-Provider Concurrent Streaming Engine:**
  - Default enabled stack: `anipm`, `anikoto`, `anilight`, `animex`, `aniwaves`, `anipub` (plus opt-in `senshi`, `anineko`, `allanime`, `animepahe`).
  - Concurrent stack-order resolution, HLS ad-decoy verifier (`hlsverify`), local decryption/PNG-strip proxies, and strict identity-only matching.
- **Provider-Backed Download Manager (`Downloads` tab / `d` key):**
  - Resolves streams through the 10-provider stack with proper `Referer`/`User-Agent` headers and subtitle sidecars.
  - Supports both progressive **MP4** and **HLS `.m3u8`** (including AES-128 decryption + lossless `ffmpeg -c copy` remux to `.mp4`), with pause, resume, cancel, and automatic `.part` cleanup.
- **Playback & Tracking:**
  - **MPV JSON IPC** (Unix sockets / Windows named pipes), **in-MPV Episode Playlist Controller**, **AniSkip** OP/ED auto-skip & chapters, **Jikan** filler/recap skip (disk-cached + circuit breaker), saved playback speed, and **Discord Rich Presence**.
  - **AniList**, **MyAnimeList**, **Dual-Sync (`anilist+myanimelist`)**, and **Local History** (`kaidy_history.txt`).
- **Customizable Themes (`-theme` & `~/.config/kaidy/theme.yaml`):**
  - Built-in presets: `kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula` with per-color YAML overrides.

## Quick Start

```bash
go build -ldflags="-X main.version=$(cat VERSION.txt)" -o kaidy ./cmd/kaidy
./kaidy                   # Multi-pane dashboard TUI
./kaidy -rofi             # Rofi mode
./kaidy -classic          # Classic compact list TUI
./kaidy -theme catppuccin # Launch with a theme preset
./kaidy -v                # Print version
```

## Keybindings (Dashboard)

- `Tab` / `Shift+Tab` — Switch tabs (`Library`, `Browse`, `Downloads`, `Settings`)
- `?` — Toggle full keyboard shortcut overlay
- `1`–`5` (in Browse, when not typing) — Focus Search, Table, Sub list, Dub list, or InfoBox
- `/` — Focus Search / Filter (`Esc` blurs; all printable keys type normally while focused)
- `Enter` — Watch selected anime/episode in MPV
- `d` — Queue selected anime/episode to the Download Manager
- `t` (in Browse) — Toggle between AniList search and direct 10-provider search
- `p` / `x` / `c` (in Downloads) — Pause/Resume, Cancel, Clear finished

## Testing

```bash
go vet ./...
go test -race -count=1 ./internal/theme ./internal/tui/... ./internal/downloader
go test -count=1 ./...
```
