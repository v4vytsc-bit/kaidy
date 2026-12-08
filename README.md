# Kaidy

> **Curd's streaming & tracking engine × Kaizen's multi-pane terminal UI**

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Version](https://img.shields.io/badge/Version-1.0.1-9b6dff?style=flat)](./VERSION.txt)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](./LICENSE)

**Kaidy** is a cross-platform Go CLI & TUI anime streaming, downloading, and tracking client. It unites **[Curd's](https://github.com/Wraient/curd)** 10-provider streaming stack, MPV JSON IPC + in-player playlist controller, AniList/MyAnimeList dual-sync, AniSkip, Jikan filler skipping, Discord Rich Presence, and Rofi mode with an async, responsive **Kaizen-inspired** multi-pane Bubble Tea dashboard, auto-detected inline cover art, and a built-in HLS/MP4 Download Manager.

---

## Highlights

- **Three UI Modes over One Shared Engine**
  - **Multi-Pane Dashboard (`kaidy` — default):** 4 tabs (`Library`, `Browse`, `Downloads`, `Settings`) with a Kaizen-inspired 5-pane Browse workspace (Search bar, Results table, Sub & Dub episode lists, scrollable `InfoBox` with cover art & synopsis).
  - **Rofi Mode (`kaidy -rofi`, `-image-preview`):** Full Rofi `-show-icons` 8-column cover grid, `notify-send` alerts, and Pango release notes.
  - **Classic Fuzzy List (`kaidy -classic`):** Compact single-list Bubble Tea picker (also accessible from Settings via `Shift+C`).
- **Auto-Detected Inline Terminal Cover Art (`-image-protocol`)**
  - Automatically chooses the best protocol for your terminal:
    - **Kitty Graphics Protocol** — Kitty, Ghostty, WezTerm
    - **Sixel** — Foot, mlterm, iTerm2, Contour, mintty
    - **24-bit TrueColor Half-Block (`▀`)** — Alacritty, tmux, Konsole, GNOME Terminal, Windows Terminal
    - **Braille/ASCII** — Fallback for minimal terminals
  - Async rendering off the UI thread with a bounded LRU cache and disk cache (`~/.cache/kaidy/images/`) shared with Rofi.
- **10-Provider Concurrent Streaming Stack**
  - Default enabled stack (priority order): `anipm` → `anikoto` → `anilight` → `animex` → `aniwaves` → `anipub`
  - Additional opt-in providers: `senshi`, `anineko`, `allanime`, `animepahe`
  - Concurrent stack-order resolution, HLS ad-decoy verification (`hlsverify`), local decryption & PNG-stripping proxies, and strict identity-only show matching. See [docs/providers.md](./docs/providers.md) for provider details.
- **Provider-Backed Download Manager (`Downloads` tab / `d` key)**
  - Resolves streams via the full 10-provider stack with proper `Referer` / `User-Agent` headers and automatic subtitle sidecars (`.ass` / `.vtt` / `.srt`).
  - Supports both progressive **MP4** and **HLS `.m3u8`** (including AES-128-CBC segment decryption + lossless `ffmpeg -c copy` remux to `.mp4`, with `.ts` fallback if `ffmpeg` is absent).
  - Queue management with real-time progress bar, transfer speed, pause/resume (`p`), cancel (`x`), and atomic `.part` cleanup.
- **Smart Playback & Tracking**
  - **MPV JSON IPC** (Unix sockets / Windows named pipes) + **IINA** (macOS) + Android intent support.
  - **In-MPV Episode Playlist Controller** — switch episodes directly inside MPV with lazy stream resolution and automatic progress sync.
  - **AniSkip** OP/ED auto-skipping & MPV chapters (`skipType`-aware).
  - **Jikan** filler & recap skipping with a 7-day disk cache and 10-minute host circuit breaker.
  - **AniList**, **MyAnimeList**, **Dual-Sync (`anilist+myanimelist`)** with automatic backups, and **Local History** (`kaidy_history.txt`).
  - **Discord Rich Presence** with cover artwork, live elapsed/remaining timestamps, and AniList/MAL buttons.
- **Customizable Themes (`-theme` & `~/.config/kaidy/theme.yaml`)**
  - Built-in presets: `kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula` (live-switchable in Settings) plus per-field YAML hex overrides.

---

## Download & Install

Pick your operating system below. No coding experience needed — just follow the numbered steps.

> **What is `mpv`?** Kaidy is the menu and tracker; **`mpv`** is the lightweight video player that pops open to play your episodes. (On Windows, the installer includes it automatically!)

---

### Windows

#### Easiest Way (Recommended Installer)
1. Open the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest) and download **`kaidy-windows-installer.exe`**.
2. Double-click the downloaded file to run the installer (`mpv` is bundled inside — you don't need to install anything else).
   - *If Windows shows "Windows protected your PC", click **More info** → **Run anyway**.*
3. Open **Windows Terminal** (or **Command Prompt** from the Start menu), type:
   ```powershell
   kaidy
   ```
   and press **Enter**!

#### Portable Option (No Installer)
1. Install `mpv` first (open PowerShell and run `winget install mpv.net` or download from [mpv.io](https://mpv.io/installation/)).
2. Download **`kaidy-windows-x86_64.exe`** (or **`kaidy-windows-x86_64.zip`**) from the [Releases Page](https://github.com/v4vytsc-bit/kaidy/releases/latest).
3. Double-click it (or run it from Terminal).

---

### macOS (Apple Silicon M1/M2/M3/M4 & Intel)

1. **Install a video player:** Download **[IINA](https://iina.io/)** (drag it to Applications) **or** install `mpv` with [Homebrew](https://brew.sh/):
   ```bash
   brew install mpv ffmpeg
   ```
2. **Install Kaidy:**
   - **Option A — Installer / Disk Image (No terminal install steps):** Download **`kaidy-macos-universal.pkg`** (standard Mac installer) or **`kaidy-macos-universal.dmg`** from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest) (also available as `.zip` / `.tar.gz`).
   - **Option B — 1-line Terminal install:** Open **Terminal** (`Cmd + Space`, type `Terminal`, press Enter) and run:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
     ```
3. **Start watching:** Type `kaidy` (or `kaidy -player iina` if you use IINA) and press **Enter**!

---

### Linux

1. **Install `mpv`** (and optionally `ffmpeg` for MP4 downloads, plus `rofi` for Rofi mode):
   - **Ubuntu / Debian / Mint / Pop!_OS:** `sudo apt update && sudo apt install -y mpv ffmpeg`
   - **Arch / Manjaro / EndeavourOS:** `sudo pacman -S mpv ffmpeg`
   - **Fedora:** `sudo dnf install mpv ffmpeg`
2. **Install Kaidy:**
   - **Option A — 1-line Terminal install (works on all distros):**
     ```bash
     curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
     ```
   - **Option B — Packaged downloads from the [Releases Page](https://github.com/v4vytsc-bit/kaidy/releases/latest):**
     - **Ubuntu / Debian:** Download **`kaidy-linux-x86_64.deb`** (or `arm64.deb`) and run `sudo apt install ./kaidy-linux-x86_64.deb`
     - **Fedora / RHEL:** Download **`kaidy-linux-x86_64.rpm`** (or `arm64.rpm`) and run `sudo dnf install ./kaidy-linux-x86_64.rpm`
     - **Universal AppImage:** Download **`kaidy-linux-x86_64.AppImage`**, mark executable, and run it anywhere
     - **Archives / Disk Image:** Also available as **`.tar.gz`** and portable **`.img`**
   - **Option C — Clone & build locally with Go:**
     ```bash
     git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && ./install.sh
     ```
3. **Start watching:** Type `kaidy` and press **Enter**!

---

### Updating, App Icon & Uninstalling

- **Add / Remove Start Menu or App Launcher Icon:** Toggle **Start Menu / App Icon** inside the **Settings** tab, or run:
  ```bash
  kaidy -install-icon    # Adds Kaidy to Windows Start Menu, macOS ~/Applications, or Linux App Launcher
  kaidy -remove-icon     # Removes it cleanly
  ```
  *(Want your own custom icon? Drop `kaidy.png` on Linux/macOS or `kaidy.ico` on Windows into `~/.local/share/kaidy/` and re-run `kaidy -install-icon`.)*
- **Update:** `kaidy -u`
- **Uninstall (Linux / macOS):** `./uninstall.sh` (or `curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/uninstall.sh | bash`)

---

<details>
<summary><strong>For Developers: Build from Source or Install via Nix</strong></summary>

Dependencies are vendored in `vendor/`, so building with **Go 1.23+** works completely offline:

```bash
git clone https://github.com/v4vytsc-bit/kaidy.git
cd kaidy
go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy
sudo install -m 755 kaidy /usr/local/bin/kaidy
```

Cross-platform release scripts:
```bash
./Build/buildlinux     # Linux x86_64 & arm64
./Build/buildmac       # macOS x86_64 & arm64
./Build/buildwindows   # Windows x86_64
```

Nix Flake:
```bash
nix run github:v4vytsc-bit/kaidy
```

</details>

---

## Usage & CLI Flags

```bash
kaidy                         # Launch multi-pane dashboard TUI
kaidy -rofi                   # Launch in Rofi mode
kaidy -rofi -image-preview    # Rofi mode with cover art icon grid
kaidy -classic                # Launch compact classic fuzzy-list TUI
kaidy -c                      # Continue last watched anime
kaidy -new                    # Add a new anime to your tracker list
kaidy -current                # Jump straight into your Watching list
kaidy -theme catppuccin       # Override dashboard color theme
kaidy -quality 720p           # Set stream/download quality (default: best)
kaidy -image-protocol kitty   # Force cover art protocol
kaidy -e                      # Edit kaidy.conf in $EDITOR
kaidy -change-token           # Re-authenticate AniList / MyAnimeList
kaidy -u                      # Self-update binary from GitHub Releases
kaidy -v                      # Print version
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-classic` | `false` | Use compact classic fuzzy-list TUI instead of the multi-pane dashboard |
| `-rofi` / `-no-rofi` | `false` | Enable / disable Rofi menu frontend |
| `-image-preview` / `-no-image-preview` | `false` | Enable / disable Rofi cover art previews |
| `-theme` | `kaizen` | Theme preset: `kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula` |
| `-image-protocol` | `auto` | Inline cover protocol: `auto`, `kitty`, `sixel`, `halfblock`, `ascii`, `off` |
| `-download-dir` | `$HOME/Videos/kaidy` | Base folder for downloaded episodes |
| `-quality` | `best` | Preferred stream & download quality: `best`, `1080p`, `720p`, `480p`, `360p`, `worst` |
| `-sub` / `-dub` | `sub` | Preferred audio track |
| `-softsub` / `-hardsub` | `ask` | Preferred subtitle style when both exist |
| `-player` | `mpv` | Media player binary (`mpv`, `iina`) |
| `-skip-op` / `-skip-ed` | `true` | Auto-skip openings / endings via AniSkip |
| `-skip-filler` / `-skip-recap` | `true` | Skip filler / recap episodes via Jikan |
| `-percentage-to-mark-complete` | `85` | Watch percentage (`0`–`100`) to mark episode completed |
| `-discord-presence` | `true` | Enable Discord Rich Presence |
| `-vim-keys` | `false` | Enable Vim motions (`j`/`k`/`h`/`l`, `/`) in classic selection menus |
| `-install-icon` / `-remove-icon` | `false` | Add or remove Kaidy's Start Menu / App Launcher icon |
| `-storage-path` | `$HOME/.local/share/kaidy` | Data, history, and cache directory |

---

## Dashboard Keybindings

### Global (when not typing in Search / Filter)
| Key | Action |
| :--- | :--- |
| `Tab` / `Shift+Tab` | Switch tabs (`Library` · `Browse` · `Downloads` · `Settings`) — works even from Search |
| `Ctrl+D` | Jump straight to Downloads tab |
| `?` | Toggle keyboard shortcuts overlay |
| `Esc` | Close help / blur search input / step back |
| `q` / `Ctrl+C` | Quit Kaidy |

### Library Tab
| Key | Action |
| :--- | :--- |
| `h` / `l` or `[` / `]` | Switch tracker category (`Watching`, `Planning`, `Completed`, `Paused`, `Dropped`, `Rewatching`) |
| `↑` / `↓` or `j` / `k` | Navigate entries |
| `/` | Live-filter the current category |
| `i` | Focus InfoBox to scroll synopsis (`Esc` returns to list) |
| `Enter` | Play next episode in MPV |
| `e` | Open anime's Sub & Dub episode lists in Browse tab |
| `d` | Queue next episode to Download Manager |
| `+` | Increment tracked episode progress by 1 |
| `c` | Continue last watched anime |
| `r` | Remap streaming provider |

### Browse Tab (Kaizen 5-Pane Layout)
| Key | Action |
| :--- | :--- |
| `/` or `1` | Focus Search bar (all characters including `? ! @ # $ %` type normally; `Enter` searches, `Esc` blurs) |
| `2` / `3` / `4` / `5` | Jump focus to Results Table / Sub Episodes / Dub Episodes / InfoBox (`Shift+1..5` also supported) |
| `t` | Toggle search source: **AniList (Tracked)** vs **10-Provider Stack (Untracked)** |
| `Enter` | Search / Select anime / Watch selected episode |
| `d` | Queue selected Sub or Dub episode to Download Manager |

### Downloads Tab
| Key | Action |
| :--- | :--- |
| `↑` / `↓` or `j` / `k` | Select job in queue |
| `p` / `Space` | Pause / Resume active download |
| `x` | Cancel selected download (cleans up `.part` files) |
| `c` | Clear completed, failed, and cancelled jobs |

### Settings Tab
| Key | Action |
| :--- | :--- |
| `↑` / `↓` or `j` / `k` | Select setting |
| `Enter` / `Space` | Toggle or cycle value (saved immediately to `kaidy.conf`; Theme applies live) |
| `Shift+T` | Reconfigure tracker (AniList / MyAnimeList / Dual-Sync / Local) |
| `Shift+C` | Switch to Classic List TUI |

---

## Configuration & Themes

### Config Locations
- **Main config:** `~/.config/kaidy/kaidy.conf` (macOS: `~/Library/Application Support/kaidy/kaidy.conf`, Windows: `%APPDATA%\kaidy\kaidy.conf`)
- **Theme overrides:** `~/.config/kaidy/theme.yaml`
- **Data & history:** `~/.local/share/kaidy/` (`kaidy_history.txt`, tokens, tracker & Jikan caches, tracking backups)
- **Cover art cache:** `~/.cache/kaidy/images/` (shared between TUI and Rofi)

### Customizing `theme.yaml`

Kaidy creates `~/.config/kaidy/theme.yaml` on first dashboard launch. Pick any preset and override individual hex colors:

```yaml
preset: kaizen # kaizen, catppuccin, tokyo-night, nord, dracula
border_active: "#9b6dff"
border_inactive: "#44475a"
accent: "#ff6699"
accent_secondary: "#00d2d3"
table_selected_fg: "#11121a"
table_selected_bg: "#9b6dff"
download_accent: "#ff6699"
```

---

## Development & Testing

```bash
go vet ./...
go test -race -count=1 ./internal/theme ./internal/tui/... ./internal/downloader
go test -count=1 ./...
```

Live provider integration suites are opt-in via environment variables (see [AGENTS.md](./AGENTS.md) and [docs/providers.md](./docs/providers.md)).

---

## Acknowledgments & Lineage

Kaidy stands on the shoulders of great open-source anime CLI/TUI projects:

- **[curd](https://github.com/Wraient/curd)** by **Wraient** — core Go streaming engine, 10-provider stack, MPV JSON IPC & playlist controller, AniList/MyAnimeList dual-sync, AniSkip, Jikan filler skipping, Discord RPC, and Rofi mode.
- **[Kaizen](https://github.com/serene-brew/Kaizen)** by **Serene Brew** — inspiration for the multi-pane Bubble Tea dashboard layout, InfoBox + inline cover art UX, Sakura ASCII aesthetics, and built-in Download Manager.
- **[jerry](https://github.com/justchokingaround/jerry)** by **justchokingaround** — the original shell predecessor that pioneered AniList-tracked anime CLI streaming, Rofi cover previews, and MPV progress syncing and inspired `curd`.
- **[ani-cli](https://github.com/pystardust/ani-cli)** — foundational inspiration for terminal-first anime streaming and AllAnime scraping.

---

## License

Licensed under the [GNU General Public License v3.0](./LICENSE).
