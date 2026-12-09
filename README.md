<div align="center">

<img src="./assets/kaidy.png" width="128" height="128" alt="Kaidy Logo" />

# Kaidy

**Curd's streaming & tracking engine × Kaizen's multi-pane terminal UI**

[![Latest Release](https://img.shields.io/github/v/release/v4vytsc-bit/kaidy?label=Release&color=9b6dff&style=flat-square)](https://github.com/v4vytsc-bit/kaidy/releases/latest)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows-ff6699?style=flat-square)](#-download--install)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-00d2d3?style=flat-square)](./LICENSE)
[![Made with Love & AI](https://img.shields.io/badge/Made%20with-%E2%9D%A4%EF%B8%8F%20%26%20AI-ff6699?style=flat-square)](#-credits--made-with-love)

*Watch, download, and sync your anime in a fast, lightweight terminal dashboard — or launch straight from Rofi.*

[📥 Download](#-download--install) · [✨ Features](#-features) · [⌨️ Keybindings](#%EF%B8%8F-keybindings) · [🎨 Themes](#-themes--customization) · [⚙️ CLI Flags](#%EF%B8%8F-cli-flags--architecture) · [💖 Credits](#-credits--made-with-love)

</div>

---

## ✨ Features

**Kaidy** brings **[Curd's](https://github.com/Wraient/curd)** resilient Go streaming engine together with an async, responsive **Kaizen-inspired** Bubble Tea dashboard — built to feel instant and effortless without heavy browser tabs.

| Feature | What You Get |
| :--- | :--- |
| 🖥️ **Three UI Modes** | **Multi-Pane Dashboard** (`kaidy` default), **Rofi `-show-icons` Cover Grid** (`kaidy -rofi`), and **Classic Fuzzy List** (`kaidy -classic`) over one shared engine |
| 🖼️ **Auto-Detected Cover Art** | Automatically picks **Kitty Graphics** (Kitty, Ghostty, WezTerm), **Sixel** (Foot, mlterm, iTerm2, Contour), **24-bit TrueColor Half-Block (`▀`)** (tmux, Alacritty, Konsole, GNOME/Windows Terminal), or **Braille/ASCII** — rendered asynchronously with a shared disk + LRU cache |
| 📡 **10-Provider Stack** | Default concurrent stack: `anipm` → `anikoto` → `anilight` → `animex` → `aniwaves` → `anipub` (+ opt-in `senshi`, `anineko`, `allanime`, `animepahe`), HLS ad-decoy verifier, local decrypt/PNG-strip proxies, and strict identity matching |
| ⬇️ **Built-in Download Manager** | Resolves streams via all 10 providers with proper `Referer` / `User-Agent` headers + subtitle sidecars; supports **MP4** and **HLS `.m3u8`** (AES-128 + lossless `ffmpeg -c copy` remux), pause/resume, cancel, and `.part` cleanup |
| 🎬 **Smart Playback** | **MPV JSON IPC** (Unix sockets / Windows pipes), **IINA** (macOS), **in-MPV Episode Playlist Controller**, **AniSkip** OP/ED auto-skip, **Jikan** filler/recap skip, and **Stream Quality** selector (default `best` — auto-picks 1080p or highest available) |
| 📊 **Trackers & Discord RPC** | **AniList**, **MyAnimeList**, **Dual-Sync** (`anilist+myanimelist` w/ automatic backups), **Local History** (`kaidy_history.txt`), and live **Discord Rich Presence** |
| ⚡ **Fast & Lightweight** | Native compiled Go binary: **~4 ms startup**, **~17 MiB RSS**, **~0% idle CPU**, zero Electron or browser overhead |
| 🎨 **5 Live Themes & App Icon** | Instant theme switching (`kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula`) + optional Start Menu / App Launcher icon (**off by default**) |

---

## 📥 Download & Install

Pick your operating system below — no coding experience needed, just expand your platform and follow the steps!

> [!NOTE]
> **What is `mpv`?** Kaidy is your menu, downloader, and anime tracker; **`mpv`** is the lightweight video player window that opens to play episodes. *(On Windows, the installer includes `mpv` automatically!)*

<details open>
<summary><strong>🪟 Windows (Easiest Installer or Portable)</strong></summary>

#### Option A — Recommended Installer (Includes `mpv`)
1. Open the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest) and download **`kaidy-windows-installer.exe`**.
2. Double-click it and step through the setup wizard *(Start Menu & Desktop icon checkboxes are **unchecked by default** — tick them only if you want shortcuts)*.
   - *If Windows SmartScreen appears, click **More info** → **Run anyway**.*
3. Open **Windows Terminal** (or **Command Prompt**), type `kaidy`, and press <kbd>Enter</kbd>!

#### Option B — Portable (No Installer)
1. Install `mpv` first (`winget install mpv.net` in PowerShell, or grab it from [mpv.io](https://mpv.io/installation/)).
2. Download **`kaidy-windows-x86_64.exe`** or **`kaidy-windows-x86_64.zip`** from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest).
3. Double-click `kaidy.exe` (or run it from Terminal).

</details>

<details>
<summary><strong>🍎 macOS (Apple Silicon M1–M4 & Intel)</strong></summary>

1. **Install a video player:** Download **[IINA](https://iina.io/)** (drag to Applications) **or** install `mpv` via [Homebrew](https://brew.sh/):
   ```bash
   brew install mpv ffmpeg
   ```
2. **Install Kaidy — choose your favorite way:**
   - **Graphical Installer / Disk Image:** Download **`kaidy-macos-universal.pkg`** (standard Mac installer) or **`kaidy-macos-universal.dmg`** (also available as `.zip` / `.tar.gz`) from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest).
   - **1-Line Terminal Install:** Open **Terminal** (<kbd>Cmd</kbd>+<kbd>Space</kbd>, type `Terminal`, hit <kbd>Enter</kbd>) and paste:
     ```bash
     curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
     ```
3. **Start watching:** Type `kaidy` (or `kaidy -player iina` if you use IINA) and press <kbd>Enter</kbd>!

</details>

<details>
<summary><strong>🐧 Linux (Ubuntu, Debian, Fedora, Arch, AppImage, & More)</strong></summary>

1. **Install `mpv`** (and `ffmpeg` for MP4 downloads, plus `rofi` if you want Rofi mode):
   - **Ubuntu / Debian / Mint / Pop!_OS:** `sudo apt update && sudo apt install -y mpv ffmpeg`
   - **Arch / Manjaro / EndeavourOS:** `sudo pacman -S mpv ffmpeg`
   - **Fedora:** `sudo dnf install mpv ffmpeg`
2. **Install Kaidy — choose any option:**
   - **Option A — 1-Line Install Script (Recommended, works on all distros):**
     ```bash
     curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
     ```
   - **Option B — Packaged Downloads from the [Releases Page](https://github.com/v4vytsc-bit/kaidy/releases/latest):**
     - **Ubuntu / Debian:** Download `kaidy-linux-x86_64.deb` (or `arm64.deb`) → `sudo apt install ./kaidy-linux-x86_64.deb`
     - **Fedora / RHEL:** Download `kaidy-linux-x86_64.rpm` (or `arm64.rpm`) → `sudo dnf install ./kaidy-linux-x86_64.rpm`
     - **Universal AppImage:** Download `kaidy-linux-x86_64.AppImage`, make executable, and run anywhere
     - **Archives & Portable Disk Image:** Also available as `.tar.gz` and `.img`
   - **Option C — Clone & Build Locally:**
     ```bash
     git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && ./install.sh
     ```
3. **Start watching:** Type `kaidy` and press <kbd>Enter</kbd>!

</details>

<details>
<summary><strong>🛠️ For Developers: Build Offline from Source or Run via Nix</strong></summary>

All Go dependencies are vendored in `vendor/`, so building with **Go 1.23+** works completely offline:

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

> [!TIP]
> - **Update anytime:** Run `kaidy -u` in your terminal.
> - **Optional Start Menu / App Launcher Icon *(off by default)*:** Toggle **Start Menu / App Icon** in the **Settings** tab, or run `kaidy -install-icon` (`kaidy -remove-icon` to remove). To use your own custom icon, drop `kaidy.png` (Linux/macOS) or `kaidy.ico` (Windows) into `~/.local/share/kaidy/` and re-run `kaidy -install-icon`.
> - **Uninstall (Linux / macOS):** Run `./uninstall.sh` or `curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/uninstall.sh | bash`.

---

## ⌨️ Keybindings

### Global Controls *(work everywhere when not typing)*

| Key | Action |
| :--- | :--- |
| <kbd>Tab</kbd> / <kbd>Shift</kbd>+<kbd>Tab</kbd> | Switch tabs (`Library` · `Browse` · `Downloads` · `Settings`) — works even from Search |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Jump straight to the **Downloads** tab |
| <kbd>?</kbd> | Toggle interactive keyboard shortcut overlay |
| <kbd>Esc</kbd> | Close help · Blur search input · Step back |
| <kbd>q</kbd> / <kbd>Ctrl</kbd>+<kbd>C</kbd> | Quit Kaidy cleanly |

<details>
<summary><strong>📚 Library Tab Shortcuts</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>h</kbd> / <kbd>l</kbd> or <kbd>[</kbd> / <kbd>]</kbd> | Switch tracker category (`Watching`, `Planning`, `Completed`, `Paused`, `Dropped`, `Rewatching`) |
| <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> | Navigate entries |
| <kbd>/</kbd> | Live-filter the active category |
| <kbd>i</kbd> | Focus `InfoBox` to scroll synopsis (<kbd>Esc</kbd> returns to list) |
| <kbd>Enter</kbd> | Play next episode in MPV |
| <kbd>e</kbd> | Open Sub & Dub episode lists in **Browse** tab |
| <kbd>d</kbd> | Queue next episode to **Download Manager** |
| <kbd>+</kbd> | Increment watched episode progress by `1` |
| <kbd>c</kbd> | Continue last watched anime |
| <kbd>r</kbd> | Remap streaming provider |

</details>

<details>
<summary><strong>🔍 Browse Tab Shortcuts (Kaizen 5-Pane Layout)</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>/</kbd> or <kbd>1</kbd> | Focus Search bar (every character including `? ! @ # $ %` types normally; <kbd>Enter</kbd> searches, <kbd>Esc</kbd> blurs) |
| <kbd>2</kbd> / <kbd>3</kbd> / <kbd>4</kbd> / <kbd>5</kbd> | Jump focus to **Results Table** / **Sub Episodes** / **Dub Episodes** / **InfoBox** (<kbd>Shift</kbd>+<kbd>1</kbd>–<kbd>5</kbd> also works) |
| <kbd>t</kbd> | Toggle search source: **AniList (Tracked)** vs **10-Provider Stack (Untracked)** |
| <kbd>Enter</kbd> | Search · Select anime · Watch selected episode |
| <kbd>d</kbd> | Queue selected Sub or Dub episode to **Download Manager** |

</details>

<details>
<summary><strong>⬇️ Downloads & ⚙️ Settings Tab Shortcuts</strong></summary>

**Downloads Tab:**
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Select job in queue
- <kbd>p</kbd> / <kbd>Space</kbd> — Pause or Resume active download
- <kbd>x</kbd> — Cancel selected download (cleans up `.part` files)
- <kbd>c</kbd> — Clear finished, failed, and cancelled jobs

**Settings Tab:**
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Navigate options
- <kbd>Enter</kbd> / <kbd>Space</kbd> — Toggle or cycle setting *(saved immediately to `kaidy.conf`; Theme applies live)*
- <kbd>Shift</kbd>+<kbd>T</kbd> — Configure tracker (`AniList` / `MyAnimeList` / `Dual-Sync` / `Local`)
- <kbd>Shift</kbd>+<kbd>C</kbd> — Switch to Classic Fuzzy-List TUI

</details>

---

## 🎨 Themes & Customization

Switch themes live in the **Settings** tab or pass `-theme <name>` at launch:

| Preset | Style & Accent Palette |
| :--- | :--- |
| **`kaizen`** *(default)* | Midnight indigo, electric violet `#9b6dff`, sakura pink `#ff6699`, cyan `#00d2d3` |
| **`catppuccin`** | Soothing Mocha pastel mauve `#cba6f7`, pink `#f5c2e7`, blue `#89b4fa` |
| **`tokyo-night`** | Deep storm slate, vibrant blue `#7aa2f7`, soft purple `#bb9af7`, cyan `#7dcfff` |
| **`nord`** | Arctic frost palette `#88c0d0`, `#8fbcbb`, `#81a1c1` |
| **`dracula`** | Classic vampire dark, purple `#bd93f9`, pink `#ff79c6`, green `#50fa7b` |

<details>
<summary><strong>📂 Config, Theme & Data File Locations</strong></summary>

- **Main config:** `~/.config/kaidy/kaidy.conf` *(macOS: `~/Library/Application Support/kaidy/kaidy.conf`, Windows: `%APPDATA%\kaidy\kaidy.conf`)*
- **Theme overrides:** `~/.config/kaidy/theme.yaml` *(auto-created on first dashboard launch)*
- **Data & history:** `~/.local/share/kaidy/` *(watch history, tracker tokens, Jikan cache, backups)*
- **Cover art cache:** `~/.cache/kaidy/images/` *(shared between TUI and Rofi)*
- **Downloaded episodes:** `~/Videos/kaidy/` *(or current directory if `DownloadToWorkingDirectory=true`)*

Example `~/.config/kaidy/theme.yaml`:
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

</details>

---

## ⚙️ CLI Flags & Architecture

```bash
kaidy                         # Launch multi-pane dashboard TUI
kaidy -rofi -image-preview    # Launch Rofi with cover art icon grid
kaidy -classic                # Launch compact classic fuzzy-list TUI
kaidy -c                      # Continue last watched anime
kaidy -quality 720p           # Override preferred stream quality (default: best)
kaidy -theme catppuccin       # Launch with a theme preset
```

<details>
<summary><strong>🧾 All CLI Flags</strong></summary>

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-classic` | `false` | Use compact classic fuzzy-list TUI instead of the multi-pane dashboard |
| `-rofi` / `-no-rofi` | `false` | Enable / disable Rofi menu frontend |
| `-image-preview` / `-no-image-preview` | `false` | Enable / disable Rofi cover art previews |
| `-quality` | `best` | Preferred stream & download quality: `best`, `1080p`, `720p`, `480p`, `360p`, `worst` |
| `-theme` | `kaizen` | Theme preset: `kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula` |
| `-image-protocol` | `auto` | Inline cover protocol: `auto`, `kitty`, `sixel`, `ueberzug`, `halfblock`, `ascii`, `off` |
| `-manga` / `-manga-provider` | `stacked` | Built-in Manga Reader (`MangaDex` → `WeebCentral` → `MangaDot` → `Comix` via `mycomix.info`) |
| `-manga-login` | `false` | Configure optional site login cookies/tokens for MangaDot, Comix, WeebCentral, or MangaDex |
| `-nh` / `-no-history` / `-private` | `false` | Private session for anime & manga: disables AniList/MAL updates, local history, and Discord RPC |
| `-download-dir` | `$HOME/Videos/kaidy` | Base folder for downloaded episodes |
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
| `-new` / `-current` / `-c` | `false` | Add new anime · Open Watching list · Continue last watched |
| `-e` / `-change-token` / `-u` / `-v` | `false` | Edit config · Re-auth tracker · Self-update · Print version |

</details>

<details>
<summary><strong>🧩 Architecture Overview & Developer Tests</strong></summary>

```mermaid
flowchart LR
    UI["3 Frontends: Dashboard TUI · Rofi · Classic List"] --> Bridge["Engine & TUI Bridge"]
    Bridge --> Providers["10-Provider Stack + HLSVerify + Local Proxies"]
    Bridge --> Trackers["AniList · MyAnimeList · Dual-Sync · Local History"]
    Bridge --> DL["MP4 + HLS Downloader (AES-128 & ffmpeg remux)"]
    Bridge --> Player["MPV JSON IPC · In-Player Playlist · AniSkip · Jikan · Discord RPC"]
```

Run verification tests:
```bash
go vet ./...
go test -race -count=1 ./internal/theme ./internal/tui/... ./internal/downloader ./internal/desktop
go test -count=1 ./...
```

Live provider integration suites are opt-in via environment variables — see [AGENTS.md](./AGENTS.md) and [docs/providers.md](./docs/providers.md).

</details>

---

## 💖 Credits & Made With Love

Kaidy is standing on the shoulders of awesome open-source anime CLI & TUI projects:

- **[curd](https://github.com/Wraient/curd)** by **Wraient** — core Go streaming engine, 10-provider stack, MPV JSON IPC & playlist controller, AniList/MyAnimeList dual-sync, AniSkip, Jikan filler skipping, Discord RPC, and Rofi mode.
- **[Kaizen](https://github.com/serene-brew/Kaizen)** by **Serene Brew** — inspiration for the multi-pane Bubble Tea dashboard layout, `InfoBox` + inline cover art UX, Sakura ASCII aesthetics, and built-in Download Manager.
- **[jerry](https://github.com/justchokingaround/jerry)** by **justchokingaround** — the classic shell predecessor that pioneered AniList-tracked CLI anime streaming, Rofi cover previews, and MPV progress syncing.
- **[ani-cli](https://github.com/pystardust/ani-cli)** by **pystardust** — foundational inspiration for terminal-first anime streaming.

<div align="center">

### ✨ Made with ❤️, open-source passion, and help from Artificial Intelligence ✨

Built for anime fans who want speed, beauty, and zero bloat in the terminal.<br/>
If you enjoy **Kaidy**, consider giving the repository a ⭐ on GitHub!

Licensed under the [GNU General Public License v3.0](./LICENSE).

</div>
