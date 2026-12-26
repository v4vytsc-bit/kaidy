<div align="center">

<img src="./assets/kaidy.png" width="128" height="128" alt="Kaidy Logo" />

# Kaidy

**Fast, ad-free multi-pane terminal dashboard for anime, downloads & tracker sync**

[![Latest Release](https://img.shields.io/github/v/release/v4vytsc-bit/kaidy?label=Release&color=9b6dff&style=flat-square)](https://github.com/v4vytsc-bit/kaidy/releases/latest)
[![Version 1.1.22](https://img.shields.io/badge/Version-1.1.22-7aa2f7?style=flat-square)](https://github.com/v4vytsc-bit/kaidy/releases/latest)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows-ff6699?style=flat-square)](#install)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-00d2d3?style=flat-square)](./LICENSE)
[![Zero Ads](https://img.shields.io/badge/Ads-Zero-00d2d3?style=flat-square)](#features)
[![Made with Love & Robot](https://img.shields.io/badge/Made%20with-%E2%9D%A4%EF%B8%8F%20%26%20%F0%9F%A4%96-ff6699?style=flat-square)](#credits)

*Stream anime, download episodes offline, and sync your watch history in a clean terminal interface — 100% free, ad-free, and zero telemetry.*

[🌐 Website](https://kaidy.nekoweb.org/) · [📖 About](#about) · [⚡ Quick Install](#install) · [🎬 Demo & Screenshots](#demo) · [✨ Features](#features) · [⌨️ Keybindings](#keybindings) · [🎨 Themes](#themes) · [⚙️ CLI Flags](#cli) · [⚖️ Disclaimer](#disclaimer) · [💖 Credits](#credits)

</div>

---

<a id="about"></a>

## 📖 About Kaidy

**Kaidy** is a lightweight, single-binary terminal anime client built in Go. It combines a responsive multi-pane **Bubble Tea** dashboard with an automatic multi-source streaming resolver, built-in **MP4 & HLS downloader**, smart **AniSkip / Jikan** episode skipping, customizable **Discord Rich Presence**, and automatic two-way tracking for **AniList** and **MyAnimeList**.

Designed for speed, readability, and privacy:
- **Zero ads, zero popups, zero tracking telemetry** — only your local binary talking directly to public APIs and trackers you configure.
- **Privacy-conscious on launch** — starts on the **Watch** search tab so your personal **Library** stays hidden until you switch to it, hides mature titles and covers by default, and includes a one-flag **Private Mode** (`kaidy -nh`).
- **Seamless recovery** — closing `mpv`, `vlc`, or `iina` mid-episode never exits Kaidy abruptly; you can continue to the next episode, jump to related anime, return to the exact screen you came from, or return to the homepage.

---

<a id="install"></a>

## ⚡ Quick Install (1 Command)

Pick your system and copy-paste **one command** into your terminal:

### 🐧 Linux & 🍎 macOS
```bash
curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
```
*Installs Kaidy into `~/.local/bin/kaidy`, checks dependencies (`mpv` / `ffmpeg`), and adds `~/.local/bin` to your shell `PATH` if needed.*

### 🪟 Windows (PowerShell)
```powershell
$dir="$env:LOCALAPPDATA\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"
```
*Prefer a click-through installer instead? Download **`kaidy-windows-installer.exe`** from the [**Latest Release**](https://github.com/v4vytsc-bit/kaidy/releases/latest) — it even bundles `mpv` automatically.*

### 🔄 Check Version & Update Anytime
```bash
kaidy -u    # Update in place to the latest GitHub Release
kaidy -v    # Print installed version (and cached update status if newer exists)
```
When a newer release is published on GitHub, **Kaidy** also notifies you live in the top header bar while running (`⬆ vX.Y.Z (kaidy -u)`).

> [!NOTE]
> **Video Player Requirement:** Kaidy uses **`mpv`** (recommended for IPC resume, AniSkip, and playlists), **`vlc`** (`-vlc`), or **`iina`** (macOS) to play video.
> - **Ubuntu / Debian:** `sudo apt update && sudo apt install -y mpv ffmpeg`
> - **Arch Linux:** `sudo pacman -S mpv ffmpeg`
> - **Fedora:** `sudo dnf install mpv ffmpeg`
> - **macOS:** `brew install mpv ffmpeg` *(or install [IINA](https://iina.io/))*
> - **Windows:** Included automatically in `kaidy-windows-installer.exe` *(or `winget install mpv.net` for portable use)*

<details>
<summary><strong>📦 All Platform Packages & Manual Downloads (9 Clean Files per Release)</strong></summary>

Download directly from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest):

| Platform | File Name | How to Use |
| :--- | :--- | :--- |
| **Windows** | `kaidy-windows-installer.exe` | Guided setup wizard *(bundles `mpv`; desktop icons unchecked by default)* |
| **Windows** | `kaidy-windows-x86_64.exe` | Portable single executable *(PowerShell one-liner uses this)* |
| **macOS** | `kaidy-macos-universal.dmg` | Apple Silicon (`M1`–`M4`) & Intel `.dmg` app bundle |
| **macOS** | `kaidy-macos-universal` | Direct universal CLI binary & `kaidy -u` target |
| **Ubuntu / Debian** | `kaidy-linux-x86_64.deb` | `sudo apt install ./kaidy-linux-x86_64.deb` |
| **Fedora / RHEL** | `kaidy-linux-x86_64.rpm` | `sudo dnf install ./kaidy-linux-x86_64.rpm` |
| **Any Linux** | `kaidy-linux-x86_64.AppImage` | `chmod +x kaidy-linux-x86_64.AppImage && ./kaidy-linux-x86_64.AppImage` |
| **Linux CLI / Arch** | `kaidy-linux-x86_64` / `kaidy-linux-arm64` | Standalone binary (`install.sh` & `kaidy -u`) |

</details>

<details>
<summary><strong>🛠️ Build from Source (Offline Vendored Go Build & Nix Flake)</strong></summary>

All Go dependencies are vendored inside `vendor/`, so building with **Go 1.23+** works offline:

```bash
git clone https://github.com/v4vytsc-bit/kaidy.git
cd kaidy
go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy
install -m 755 kaidy ~/.local/bin/kaidy
```

Run verification suite:
```bash
go vet ./...
go test -race -count=1 ./...
```

Nix Flake:
```bash
nix run github:v4vytsc-bit/kaidy
```

</details>

<details>
<summary><strong>📱 Run on Android with Termux (No Root Needed)</strong></summary>

You can run Kaidy's full Web UI right on your Android phone using **Termux** (install Termux from [F-Droid](https://f-droid.org/packages/com.termux/) — not the outdated Play Store version):

1. Open Termux and install Go & Git:
```bash
pkg update && pkg install -y golang git
```
2. Install Kaidy:
```bash
go install github.com/v4vytsc-bit/kaidy/cmd/kaidy@latest
```
3. Start Kaidy's local web app:
```bash
~/go/bin/kaidy -web -web-window none -web-port 8080
```
4. Open **`http://127.0.0.1:8080`** in Chrome or Brave on your phone, tap the browser menu (**⋮**) → **Add to Home screen** to use it like a native app!

> **Tip:** To stop it anytime, go back to Termux and press `Ctrl+C`.

</details>

> [!TIP]
> - **Setup Wizard Anytime:** Run `kaidy -setup` (or press <kbd>Shift</kbd>+<kbd>S</kbd> inside **Settings**) to reconfigure trackers, theme, UI scale, player, Discord RPC, and optional desktop icon.
> - **Optional Start Menu / App Icon *(off by default)*:** Toggle **Start Menu / App Icon** in **Settings**, or run `kaidy -install-icon` (`kaidy -remove-icon` to remove).
> - **Uninstall (Linux / macOS):** Run `./uninstall.sh` or `curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/uninstall.sh | bash`.

---

<a id="demo"></a>

## 🎬 Live Demo & Screenshots

<div align="center">

<img src="./assets/screenshots/demo.gif" width="860" alt="Kaidy Multi-Pane Terminal Dashboard Demo" />

<br/>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="./assets/screenshots/browse.png" alt="Watch Tab (Default Startup Homepage)" />
      <br/><sub><b>🔍 Watch & Episodes</b> — Default startup homepage with Sub/Dub lists & InfoBox</sub>
    </td>
    <td align="center" width="50%">
      <img src="./assets/screenshots/library.png" alt="Library Tab with Synopsis and Related Anime" />
      <br/><sub><b>📚 Library & Related Anime</b> — Tracker sync, live scores, synopsis & sequels</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="./assets/screenshots/downloads.png" alt="Downloads Tab with Kaidy Logo and Queue" />
      <br/><sub><b>⬇️ Built-In Downloader</b> — MP4 & HLS queue, ffmpeg remux & Kaidy branding</sub>
    </td>
    <td align="center" width="50%">
      <img src="./assets/screenshots/settings.png" alt="Settings Tab with Category Pills and Inspector" />
      <br/><sub><b>⚙️ Categorized Settings & Live Themes</b> — 18 dark/light themes, category pills & Inspector</sub>
    </td>
  </tr>
</table>

</div>

---

<a id="features"></a>

## ✨ Features

| Feature | What You Get |
| :--- | :--- |
| 🖥️ **Four UI Modes** | Multi-pane **Dashboard TUI** (`kaidy` / `-tui`), **Local Web Streaming App** (`kaidy -web` — standalone window or mobile-responsive PWA with built-in HLS/MP4 player, verified multi-server switcher, Sub & Dub captions with ASS→VTT conversion, AniSkip, smart search sorting, Sources manager & tracker sync), **Rofi `-show-icons`** cover grid (`kaidy -rofi`), and **Classic Fuzzy List** (`kaidy -classic`) — set any as your `DefaultMode` in Settings |
| 🧭 **First-Boot Setup Wizard** | Guided **Setup Wizard** (`kaidy -setup` / <kbd>Shift</kbd>+<kbd>S</kbd>) configures **AniList**, **MyAnimeList**, **Dual-Sync**, or **Local** history, player, audio, quality, theme, and privacy |
| 📡 **Smart & Custom Sources** | Automatic **Smart Sources** ranking by live latency and health (`Auto` or `Manual` order), per-anime **Remap Source**, **Easy Website URL** (<kbd>w</kbd> in Sources — tests 5 anime + episodes, merges split-card titles/posters & deduplicates repeated titles), plus Consumet (`TokenEnv` env-var bearer auth, HTTPS & same-origin checks) and CLI custom endpoints (<kbd>P</kbd> in Settings) |
| 🔍 **Watch Homepage Auto-Load** | Opens with deduplicated catalog/homepage titles and covers loaded automatically from enabled sources (falls back cleanly to search when none are configured) |
| 📚 **Rich Library & Inspector** | Action Menu (`Continue Ep` with exact `M:SS` timestamp, `Pick Ep`, `Edit Entry` with `WATCHING`/`REWATCHING` & episodes `+/-`, `+1 Progress`, `Related Anime`, `Download`, `Remap Source`) |
| 🔁 **Now Playing & Post-Playback** | Integrated **Now Playing** controller + **Post-Playback** prompt: close the player anytime without losing progress, then pick **Next Ep**, **Resume**, **Related Anime**, **Back**, or **Homepage** |
| ⚙️ **Library-Style Settings** | 39 live settings with category pills (`All`, `Appearance`, `Playback`, `Sources`, `Downloads`, `Privacy & DRP`, `Controls & System`), `/` live filter, `←`/`→` stepping, inline edits, right-pane **Inspector**, Default Start Tab (`watch`/`library`), Subtitle Language, Next Episode Prompt, Private `-nh` Tracker & Vim Keys |
| 🎮 **Customizable Shortcuts & DRP** | Live **Keyboard Shortcuts Editor** (`K` -> `keybindings.json`) and **Discord Rich Presence Editor** (`D` -> `discord_rpc.json` presets, templates, timestamps, Client ID & 18+ suppression) |
| 🔐 **Encrypted Tokens & Privacy** | AniList & MyAnimeList tokens encrypted at rest with **AES-256-GCM** (local `0600` `.token.key`, auto-migrates plaintext JSON), **Hide Mature Content** & **Hide R-17+/18+ Covers** (`v` to reveal) enabled by default, plus `-nh` private sessions with a one-time remembered tracker choice (`PrivateTrackingRemote`) |
| 🖼️ **Auto-Detected Cover Art** | Automatically picks **Kitty Graphics**, **Sixel**, **Überzug++** (X11, Hyprland, Sway, Wayfire), **Quadrant TrueColor**, or **ASCII** |
| ⬇️ **Built-in Download Manager** | Parallel resolver for **MP4** and **HLS `.m3u8`** streams (AES-128 decryption + `ffmpeg` lossless remux), subtitle sidecars, pause/resume, cancel, and `.part` cleanup |
| 🎬 **Flexible Players & Skips** | **MPV** (JSON IPC), **VLC** (`-vlc`), and **IINA**; in-MPV episode playlist, direct CLI jump (`kaidy -n 5 "title"`), **AniSkip** OP/ED skip, **Jikan** filler/recap skip, and quality presets |
| 🔔 **Live Update Notices** | Non-blocking GitHub Release check surfaces available updates directly in the TUI header (`⬆ vX.Y.Z`) and `kaidy -v` without slowing startup |

---

<a id="keybindings"></a>

## ⌨️ Keybindings

### Global Controls *(work across tabs when not typing; customizable via <kbd>K</kbd> in Settings)*

| Key | Action |
| :--- | :--- |
| <kbd>Tab</kbd> / <kbd>Shift</kbd>+<kbd>Tab</kbd> | Cycle tabs (`Watch` · `Library` · `Downloads` · `Settings`) — works even while typing |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Jump straight to the **Downloads** tab |
| <kbd>?</kbd> | Toggle interactive keyboard shortcut overlay |
| <kbd>Esc</kbd> | Close active modal / clear filter / step back |
| <kbd>q</kbd> / <kbd>Ctrl</kbd>+<kbd>C</kbd> | Quit Kaidy cleanly |

<details>
<summary><strong>🔍 Watch Tab Shortcuts (Default Startup Homepage)</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>/</kbd> | Focus Search bar (all printable symbols work inside search; <kbd>Enter</kbd> searches, <kbd>Esc</kbd> navigates results) |
| <kbd>←</kbd> / <kbd>→</kbd> | Move across Results Table, Sub Episodes, Dub Episodes, and InfoBox panes |
| <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> | Move selection inside the focused pane *(mouse click & scroll supported)* |
| <kbd>t</kbd> | Toggle search mode: **AniList (Tracked)** vs **10-Provider Stack (Direct)** |
| <kbd>m</kbd> | Open **Action Menu** (Continue/Watch, Pick Ep, Edit Entry, `+1`, Related, Download, Remap Source, Browser) |
| <kbd>R</kbd> / <kbd>v</kbd> | Open **Related Anime** browser · Toggle reveal of hidden `18+` cover |
| <kbd>Enter</kbd> / <kbd>d</kbd> | Watch selected anime or episode · Queue selected episode to **Downloads** |

</details>

<details>
<summary><strong>📚 Library Tab Shortcuts</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>h</kbd> / <kbd>l</kbd> or <kbd>[</kbd> / <kbd>]</kbd> | Switch Library category (`Watching`, `Planning`, `Completed`, `Paused`, `Dropped`, `Rewatching`) |
| <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> | Navigate entries *(mouse click & scroll wheel supported)* |
| <kbd>/</kbd> | Live-filter entries in the active category |
| <kbd>i</kbd> | Focus `InfoBox` to scroll synopsis & related anime (<kbd>Esc</kbd> returns to list) |
| <kbd>Enter</kbd> / Click | Open **Action Menu** (`Continue`, `Pick Ep`, `Edit Entry`, `Alt Audio`, `+1 Progress`, `Related`, `Download`, `Remap`, `Browser`) |
| <kbd>w</kbd> / <kbd>u</kbd> / <kbd>E</kbd> | Quick-watch next episode · Open **Entry Editor** (status, eps `+/-`, score, dates) |
| <kbd>R</kbd> / <kbd>e</kbd> / <kbd>d</kbd> / <kbd>+</kbd> | Browse **Related Anime** · Inspect episodes · Queue download · Increment progress `+1` |
| <kbd>c</kbd> / <kbd>r</kbd> | Continue last watched anime · Remap streaming source |

</details>

<details>
<summary><strong>🎬 Playback, ⬇️ Downloads & ⚙️ Settings Shortcuts</strong></summary>

**Now Playing & Post-Playback Prompt:**
- <kbd>n</kbd> / <kbd>r</kbd> — Play **Next Episode** or **Resume / Replay**
- <kbd>b</kbd> / <kbd>Esc</kbd> — **Back** to the exact Library/Browse view you launched from
- <kbd>h</kbd> — **Back to Homepage** (`Watch` tab)
- <kbd>1</kbd>–<kbd>9</kbd> / <kbd>Enter</kbd> — Select any listed action (including **Related Anime** after a final episode)

**Downloads Tab:**
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Select download job
- <kbd>p</kbd> / <kbd>Space</kbd> — Pause or Resume active job
- <kbd>x</kbd> — Cancel selected job *(cleans up `.part` files)*
- <kbd>c</kbd> — Clear completed, failed, and cancelled jobs

**Settings Tab:**
- <kbd>h</kbd> / <kbd>l</kbd> or <kbd>[</kbd> / <kbd>]</kbd> — Switch category pills (`All`, `Appearance`, `Playback`, `Sources`, `Downloads`, `Privacy & DRP`, `Controls & System`)
- <kbd>/</kbd> — Filter settings by name, category, value, or description (<kbd>Esc</kbd> clears filter)
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Select option *(details appear in the right-hand Inspector pane)*
- <kbd>←</kbd> / <kbd>→</kbd> / <kbd>Enter</kbd> / <kbd>Space</kbd> — Toggle, step value, open sub-editor, or edit text inline *(saved immediately to `kaidy.conf`)*
- <kbd>P</kbd> / <kbd>K</kbd> / <kbd>D</kbd> — Open **Sources Manager**, **Keyboard Shortcuts Editor**, or **Discord RPC Editor**
- <kbd>T</kbd> / <kbd>S</kbd> / <kbd>C</kbd> — Change tracker · Launch **Setup Wizard** · Switch to Classic Fuzzy-List TUI

</details>

---

<a id="themes"></a>

## 🎨 Themes & Customization

Switch presets live in **Settings** or launch with `-theme <name>`:

| Preset | Style & Accent Palette |
| :--- | :--- |
| **`kaidy`** | Midnight indigo, electric violet `#9b6dff`, sakura pink `#ff6699`, cyan `#00d2d3` |
| **`catppuccin`** | Soothing Mocha pastel mauve `#cba6f7`, pink `#f5c2e7`, blue `#89b4fa` |
| **`tokyo-night`** | Deep storm slate, vibrant blue `#7aa2f7`, soft purple `#bb9af7`, cyan `#7dcfff` |
| **`nord`** *(default dark)* | Arctic cyan `#88c0d0`, frost `#8fbcbb`, slate `#81a1c1` — matches Kaidy's cyan-on-obsidian logo |
| **`dracula`** | Classic vampire dark, purple `#bd93f9`, pink `#ff79c6`, green `#50fa7b` |
| **`gruvbox`** | Warm retro dark, orange `#fe8019`, yellow `#fabd2f`, aqua `#8ec07c` |
| **`rose-pine`** | Moody twilight dark, iris `#c4a7e7`, rose `#ebbcba`, foam `#9ccfd8` |
| **`kanagawa`** | Deep sumi-ink dark, crystal blue `#7e9cd8`, oni violet `#957fb8`, wave green `#98bb6c` |
| **`monokai`** | Classic crisp dark, yellow `#ffd866`, pink `#ff6188`, cyan `#78dce8`, green `#a9dc76` |
| **`latte`** *(light)* | Catppuccin Latte-style cool pastel light palette (`#1e66f5` blue, `#ea76cb` pink) |
| **`daylight`** *(light)* | Crisp neutral slate & blue daytime palette (`#2563eb` blue, `#db2777` pink) |
| **`paper`** *(light)* | Warm amber & sepia paper palette (`#b45309` amber, `#c2410c` terracotta) |
| **`sakura`** *(light)* | Soft cherry-blossom pink & purple (`#db2777` rose, `#9333ea` violet) |
| **`mint`** *(default light)* | Crisp teal/cyan-green & emerald (`#0d9488` teal, `#059669` emerald) — matches Kaidy's logo in light mode |
| **`lavender`** *(light)* | Gentle violet & royal blue (`#7c3aed` violet, `#2563eb` blue) |
| **`nord-light`** *(light)* | Cool Arctic Snow Storm light palette (`#5e81ac` frost blue, `#88c0d0` cyan) |
| **`solarized-light`** *(light)* | Classic warm Solarized Light palette (`#268bd2` blue, `#2aa198` cyan) |
| **`peach`** *(light)* | Warm soft apricot & coral light palette (`#ea580c` coral, `#e11d48` rose) |

> [!TIP]
> **Text Density & Terminal Zoom:** Switch **UI Scale** in **Settings** (`compact` · `normal` · `large`) to tune padding, row spacing, and cover sizing. Use your terminal's native zoom (<kbd>Ctrl</kbd>+<kbd>=</kbd> / <kbd>Ctrl</kbd>+<kbd>-</kbd> / <kbd>Ctrl</kbd>+<kbd>0</kbd>) to resize the terminal font.

<details>
<summary><strong>📂 Config, Theme & Data File Locations</strong></summary>

| File / Folder | Linux Path | Purpose |
| :--- | :--- | :--- |
| **Main config** | `~/.config/kaidy/kaidy.conf` | Playback, tracker, appearance, update & privacy options *(macOS: `~/Library/Application Support/kaidy/`, Windows: `%APPDATA%\kaidy\`)* |
| **Theme overrides** | `~/.config/kaidy/theme.yaml` | Custom palette hex codes and preset override |
| **Keyboard shortcuts** | `~/.config/kaidy/keybindings.json` | User-customized dashboard and Now Playing hotkeys |
| **Discord RPC config** | `~/.config/kaidy/discord_rpc.json` | DRP presets, custom line templates, timestamps, Client ID |
| **Custom sources** | `~/.config/kaidy/custom_sources.json` | User-added Consumet and CLI stream providers |
| **Data & stats** | `~/.local/share/kaidy/` | History (`kaidy_history.txt`), AES-256-GCM encrypted tokens + `.token.key`, `provider_stats.json`, update cache |
| **Cover art cache** | `~/.cache/kaidy/images/` | Shared cover cache for TUI & Rofi |
| **Downloads** | `~/Videos/kaidy/` | Saved episodes *(or current directory if `DownloadToWorkingDirectory=true`)* |

Example `~/.config/kaidy/theme.yaml`:
```yaml
preset: nord # dark: nord (default), kaidy, catppuccin, tokyo-night, dracula, gruvbox, rose-pine, kanagawa, monokai
#              light: mint (default light), latte, daylight, paper, sakura, lavender, nord-light, solarized-light, peach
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

<a id="cli"></a>

## ⚙️ CLI Flags & Architecture

```bash
kaidy                                 # Launch your configured default mode (TUI by default)
kaidy -web                            # Launch local Web Streaming App in a standalone window
kaidy -web -web-window none -web-port 8090  # Headless local Web UI on a fixed port (low-resource / mobile PWA)
kaidy -tui                            # Force full multi-pane dashboard TUI
kaidy -rofi                           # Launch theme-synced Rofi UI with cover art grid
kaidy -classic                        # Launch compact classic fuzzy-list TUI
kaidy -setup                          # Open the interactive Setup Wizard
kaidy -n 5 "solo leveling"            # Jump straight to Episode 5 without menus
kaidy -nh                             # Private session (no AniList/MAL updates, no local history, no DRP)
kaidy -no-discord                     # Disable Discord Rich Presence for this session
kaidy -vlc                            # Use VLC instead of MPV
kaidy -c                              # Continue last watched anime
kaidy -quality 720p                   # Override preferred stream quality (default: best)
kaidy -u                              # Self-update to the latest GitHub Release
```

<details>
<summary><strong>🧾 All CLI Flags</strong></summary>

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-setup` | `false` | Run the interactive Setup Wizard |
| `-tui` | `false` | Launch full multi-pane TUI dashboard (overrides `DefaultMode`) |
| `-web` | `false` | Launch local Web Streaming App on `127.0.0.1` (overrides `DefaultMode`) |
| `-web-window` | `app` | Window mode for `-web`: `app` (standalone window), `browser` (default browser tab), or `none` (headless) |
| `-web-port` | `0` | Fixed localhost TCP port for `-web` (`1`–`65535`; `0` picks a free port automatically) |
| `-classic` | `false` | Launch compact classic fuzzy-list TUI instead of the dashboard (overrides `DefaultMode`) |
| `-rofi` / `-no-rofi` | `false` | Enable / disable theme-synced Rofi selection frontend |
| `-image-preview` / `-no-image-preview` | `false` | Enable / disable Rofi cover art previews |
| `-n` | `0` | Direct episode jump when paired with a query (e.g. `kaidy -n 5 "title"`) |
| `-nh` / `-no-history` / `-private` | `false` | Private session: disables tracker sync, local history, and Discord RPC |
| `-hide-mature` / `-show-mature` | `true` / `false` | Hide (default) or show mature / 18+ entries across Library & searches |
| `-quality` | `best` | Preferred stream & download quality: `best`, `1080p`, `720p`, `480p`, `360p`, `worst` |
| `-theme` | `nord` | Theme preset (dark: `nord` [default], `kaidy`, `catppuccin`, `tokyo-night`, `dracula`, `gruvbox`, `rose-pine`, `kanagawa`, `monokai`; light: `mint` [default light], `latte`, `daylight`, `paper`, `sakura`, `lavender`, `nord-light`, `solarized-light`, `peach`) |
| `-image-protocol` | `auto` | Inline cover protocol: `auto`, `kitty`, `sixel`, `ueberzug`, `halfblock`, `ascii`, `off` |
| `-metadata-source` | `auto` | Synopsis, score, and details source (`auto`, `anilist`, `myanimelist`) |
| `-player` / `-vlc` | `mpv` / `false` | Video player binary (`mpv`, `vlc`, `iina`) or `-vlc` shortcut |
| `-download-dir` | `$HOME/Videos/kaidy` | Base folder for downloaded episodes |
| `-sub` / `-dub` | `sub` | Preferred audio track |
| `-softsub` / `-hardsub` | `ask` | Preferred subtitle style when both exist |
| `-skip-op` / `-skip-ed` | `true` | Auto-skip openings / endings via AniSkip |
| `-skip-filler` / `-skip-recap` | `true` | Skip filler / recap episodes via Jikan |
| `-percentage-to-mark-complete` | `85` | Watch percentage (`0`–`100`) required to mark an episode complete |
| `-discord-presence` / `-no-discord` | `true` / `false` | Enable / disable Discord Rich Presence |
| `-discord-disable-adult` | `true` | Suppress Discord Rich Presence while watching 18+ / mature anime |
| `-vim-keys` | `false` | Enable Vim motions (`j`/`k`/`h`/`l`, `/`) in classic menus |
| `-install-icon` / `-remove-icon` | `false` | Install or remove Kaidy's Start Menu / App Launcher icon |
| `-storage-path` | `$HOME/.local/share/kaidy` | Data, history, stats, and cache directory |
| `-new` / `-current` / `-c` | `false` | Add new anime · Open Watching list · Continue last watched |
| `-e` / `-change-token` / `-u` / `-v` / `-version` | `false` | Edit config · Re-auth tracker · Self-update · Print version & update status |

</details>

<details>
<summary><strong>🧩 Architecture Overview</strong></summary>

```mermaid
flowchart LR
    UI["4 Frontends: Dashboard TUI · Web App · Rofi · Classic List"] --> Bridge["Core Engine & TUI Bridge"]
    Bridge --> Resolvers["Smart & Custom Sources + HLSVerify"]
    Bridge --> Trackers["AniList · MyAnimeList · Dual-Sync · Local History"]
    Bridge --> DL["MP4 + HLS Downloader (AES-128 & ffmpeg remux)"]
    Bridge --> Player["In-Browser HLS/MP4 · MPV · VLC · IINA · AniSkip · Jikan · Discord RPC"]
```

</details>

---

<a id="disclaimer"></a>

## ⚖️ Disclaimer

**Kaidy** is a free, open-source terminal client and metadata/tracker utility. It **does not host, store, upload, or distribute any anime or copyrighted media files**. All metadata, cover art, and external streams are fetched dynamically from public third-party endpoints chosen or configured by the user. Trademarks and copyrights belong to their respective owners, and users are solely responsible for complying with applicable laws and the terms of service of any third-party service they access.

---

<a id="credits"></a>

## 💖 Credits & Made With Love

Kaidy is built with gratitude on top of pioneering open-source anime CLI & TUI projects:

- **[curd](https://github.com/Wraient/curd)** by **Wraient** — core Go streaming engine, MPV JSON IPC & playlist controller, AniList/MyAnimeList dual-sync, AniSkip, Jikan filler skipping, Discord RPC, and Rofi mode.
- **[Kaizen](https://github.com/serene-brew/Kaizen)** by **Serene Brew** — inspiration for the multi-pane Bubble Tea dashboard layout, `InfoBox` + inline cover art UX, Sakura ASCII aesthetics, and built-in Download Manager.
- **[jerry](https://github.com/justchokingaround/jerry)** by **justchokingaround** — classic shell predecessor that pioneered AniList-tracked CLI anime streaming, Rofi cover previews, and MPV progress syncing.
- **[ani-cli](https://github.com/pystardust/ani-cli)** by **pystardust** — foundational inspiration for terminal-first anime streaming.

<div align="center">

### ✨ Made with ❤️, open-source passion, and 🤖 ✨

Built for anime fans who want speed, beauty, privacy, and zero ads in the terminal.<br/>
If you enjoy **Kaidy**, consider giving the repository a ⭐ on GitHub!

Licensed under the [GNU General Public License v3.0](./LICENSE).

</div>
