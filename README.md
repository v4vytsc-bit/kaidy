<div align="center">

<img src="./assets/kaidy.png" width="128" height="128" alt="Kaidy Logo" />

# Kaidy

**Fast, ad-free multi-pane terminal dashboard for anime, downloads & tracker sync**

[![Latest Release](https://img.shields.io/github/v/release/v4vytsc-bit/kaidy?label=Release&color=9b6dff&style=flat-square)](https://github.com/v4vytsc-bit/kaidy/releases/latest)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Platforms](https://img.shields.io/badge/Platforms-Linux%20%7C%20macOS%20%7C%20Windows-ff6699?style=flat-square)](#install)
[![License: GPLv3](https://img.shields.io/badge/License-GPLv3-00d2d3?style=flat-square)](./LICENSE)
[![Zero Ads](https://img.shields.io/badge/Ads-Zero-00d2d3?style=flat-square)](#features)
[![Made with Love & Robot](https://img.shields.io/badge/Made%20with-%E2%9D%A4%EF%B8%8F%20%26%20%F0%9F%A4%96-ff6699?style=flat-square)](#credits)

*Watch anime, download episodes, and sync trackers in a lightweight terminal dashboard — 100% free, ad-free, and zero telemetry.*

[🎬 Demo & Screenshots](#demo) · [📥 Download](#install) · [✨ Features](#features) · [⌨️ Keybindings](#keybindings) · [🎨 Themes](#themes) · [⚙️ CLI Flags](#cli) · [⚖️ Disclaimer](#disclaimer) · [💖 Credits](#credits)

</div>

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
      <img src="./assets/screenshots/library.png" alt="Watchlist Tab with Synopsis and Related Anime" />
      <br/><sub><b>📚 Watchlist & Related Anime</b> — Tracker sync, live scores, synopsis & sequels</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="100%" colspan="2">
      <img src="./assets/screenshots/settings.png" alt="Live Settings and Theme Switcher" />
      <br/><sub><b>🎨 Live Settings & Themes</b> — Switch presets, UI scale, title language, DRP & privacy toggles</sub>
    </td>
  </tr>
</table>

</div>

---

<a id="features"></a>

## ✨ Features

**Kaidy** delivers instant terminal startup, HD inline cover art, smooth episode workflows, and multi-tracker syncing with zero ads, zero popups, and zero browser bloat.

| Feature | What You Get |
| :--- | :--- |
| 🖥️ **Three UI Modes** | **Multi-Pane Dashboard** (`kaidy` default), **Rofi `-show-icons` Cover Grid** (`kaidy -rofi`), and **Classic Fuzzy List** (`kaidy -classic`) over one shared engine |
| 🧭 **Interactive Setup Wizard** | First-boot **Setup Wizard** (`kaidy -setup` / <kbd>Shift</kbd>+<kbd>S</kbd>) configures tracker login (`AniList + MyAnimeList` / single / Local Only), player, theme, UI scale, Discord RPC, cover privacy & optional app icon |
| 🛡️ **Privacy-First Defaults** | Opens on **Watch** by default so your personal **Watchlist** isn't exposed on launch, **Hide Mature / 18+ Content** & **Hide R-17+/18+ Covers** (`v` to reveal) are **ON by default**, and **Private / No-History Mode** (`kaidy -nh`) disables tracker sync, history & DRP |
| 🖼️ **Auto-Detected Cover Art** | Picks **Kitty Graphics**, **Sixel**, **Überzug++** (X11, Hyprland, Sway, Wayfire), **2×2 Quadrant TrueColor**, or **ASCII** automatically *(use **Konsole**, **Kitty**, **Ghostty**, **WezTerm**, or **Foot** for pixel-sharp HD covers)* |
| 🔍 **Rich Metadata & Editing** | Action Menu (<kbd>Enter</kbd> / Click — Watch, Alt Audio, Pick Ep, Edit, `+1` Progress, Quick Status, Related, Download, Browser), **Full Entry Editor** (`E` / `u`), **Related Anime Browser** (`R`), live **Anime Title Language** (`english` / `romaji`), Age Ratings, and configurable Synopsis Source (**AniList** or **MyAnimeList**) |
| 🔁 **Smart Post-Playback Prompt** | Closing the player window at any point never quits Kaidy unexpectedly — prompts for **Next Episode**, **Resume / Replay**, **Related Anime** (on final episode), or **Back to Homepage** |
| 📡 **Modular Multi-Source Engine** | Concurrent multi-source streaming resolver with automated fallback, ad-free stream verification, strict identity matching, and sub/dub detection |
| ⬇️ **Built-in Download Manager** | Parallel resolver with **MP4** and **HLS `.m3u8`** downloads (AES-128 + lossless `ffmpeg -c copy` remux), subtitle sidecars, pause/resume, cancel, and `.part` cleanup |
| 🎬 **Flexible Playback & Skips** | **MPV** (JSON IPC), **VLC** (`-vlc`), and **IINA** (macOS); in-MPV episode playlist, direct CLI jump (`kaidy -n 5 "title"`), **AniSkip** OP/ED skip, **Jikan** filler/recap skip, and **Stream Quality** selector (default `best`) |
| 📊 **Trackers & Discord RPC** | **AniList**, **MyAnimeList**, **Dual-Sync** (`anilist+myanimelist` w/ local backups), **Local History** (`kaidy_history.txt`), and **Discord Rich Presence** (`-no-discord` or auto-suppress for 18+ anime) |
| ⚡ **Fast, Scalable & Ad-Free** | Native compiled Go binary (~4 ms startup, ~17 MiB RSS, ~0% idle CPU), live **UI Scale** (`compact` / `normal` / `large`) for readability — **zero ads, zero telemetry, zero nag screens** |
| 🎨 **5 Live Themes & App Icon** | Instant theme switching (`kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula`) + theme-matched modals + optional Start Menu / App Launcher icon (**off by default**) |

---

<a id="install"></a>

## 📥 Download & Install

Pick your operating system below — no coding experience needed, just expand your platform and follow the steps!

> [!NOTE]
> **What is `mpv`?** Kaidy is your menu, downloader, and tracker; **`mpv`** (or **VLC** with `-vlc` / **IINA** on macOS) is the lightweight video player window that opens to play episodes. *(On Windows, the installer bundles `mpv` automatically!)*

<details open>
<summary><strong>🪟 Windows (Easiest Installer or Portable)</strong></summary>

#### Option A — Recommended Installer (Includes `mpv`)
1. Open the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest) and download **`kaidy-windows-installer.exe`**.
2. Double-click it and step through the setup wizard *(Start Menu & Desktop icon checkboxes are **unchecked by default** — tick them only if you want shortcuts)*.
   - *If Windows SmartScreen appears, click **More info** → **Run anyway**.*
3. Open **Windows Terminal** (or **Command Prompt**), type `kaidy`, and press <kbd>Enter</kbd>!

#### Option B — Portable (Single Executable)
1. Install `mpv` first (`winget install mpv.net` in PowerShell, or grab it from [mpv.io](https://mpv.io/installation/)).
2. Download **`kaidy-windows-x86_64.exe`** from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest).
3. Double-click `kaidy-windows-x86_64.exe` (or run it from Terminal).

</details>

<details>
<summary><strong>🍎 macOS (Apple Silicon M1–M4 & Intel)</strong></summary>

1. **Install a video player:** Download **[IINA](https://iina.io/)** (drag to Applications) **or** install `mpv` via [Homebrew](https://brew.sh/):
   ```bash
   brew install mpv ffmpeg
   ```
2. **Install Kaidy — choose either option:**
   - **Disk Image:** Download **`kaidy-macos-universal.dmg`** from the [**Releases Page**](https://github.com/v4vytsc-bit/kaidy/releases/latest).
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
   - **Option A — 1-Line Install Script (Recommended, works on `x86_64` & `arm64`):**
     ```bash
     curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash
     ```
   - **Option B — Direct Package from the [Releases Page](https://github.com/v4vytsc-bit/kaidy/releases/latest):**
     - **Ubuntu / Debian (`x86_64`):** Download `kaidy-linux-x86_64.deb` → `sudo apt install ./kaidy-linux-x86_64.deb`
     - **Fedora / RHEL (`x86_64`):** Download `kaidy-linux-x86_64.rpm` → `sudo dnf install ./kaidy-linux-x86_64.rpm`
     - **Universal AppImage (`x86_64`):** Download `kaidy-linux-x86_64.AppImage` → `chmod +x kaidy-linux-x86_64.AppImage && ./kaidy-linux-x86_64.AppImage`
     - **Standalone Binaries:** `kaidy-linux-x86_64` or `kaidy-linux-arm64`
   - **Option C — Clone & Build Locally:**
     ```bash
     git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && ./install.sh
     ```
3. **Start watching:** Type `kaidy` and press <kbd>Enter</kbd>!

</details>

<details>
<summary><strong>📦 Release Files Quick Reference (9 Clean Files per Release)</strong></summary>

| Platform | File Name | Best For |
| :--- | :--- | :--- |
| Windows | `kaidy-windows-installer.exe` | Easiest guided setup (bundles `mpv`) |
| Windows | `kaidy-windows-x86_64.exe` | Portable single executable |
| macOS | `kaidy-macos-universal.dmg` | Apple Silicon & Intel graphical bundle |
| macOS | `kaidy-macos-universal` | Direct CLI binary / `kaidy -u` |
| Linux | `kaidy-linux-x86_64.deb` | Ubuntu, Debian, Mint, Pop!\_OS |
| Linux | `kaidy-linux-x86_64.rpm` | Fedora, RHEL, openSUSE |
| Linux | `kaidy-linux-x86_64.AppImage` | Any Linux distro without installing |
| Linux | `kaidy-linux-x86_64` / `kaidy-linux-arm64` | Arch, standalone binary, `install.sh` & `kaidy -u` |

</details>

<details>
<summary><strong>🛠️ For Developers: Build Offline from Source or Run via Nix</strong></summary>

All Go dependencies are vendored in `vendor/`, so building with **Go 1.23+** works completely offline:

```bash
git clone https://github.com/v4vytsc-bit/kaidy.git
cd kaidy
go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy
install -m 755 kaidy ~/.local/bin/kaidy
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
> - **Automatic Update:** Run `kaidy -u` in your terminal to update in place to the latest GitHub Release.
> - **Manual Update (Linux / macOS):** Run `curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash` (or re-run the Windows installer on Windows).
> - **Setup Wizard Anytime:** Run `kaidy -setup` (or press <kbd>Shift</kbd>+<kbd>S</kbd> in **Settings**) to reconfigure modules, tracker accounts, theme, UI scale, and desktop icon.
> - **Optional Start Menu / App Launcher Icon *(off by default)*:** Toggle **Start Menu / App Icon** in **Settings**, or run `kaidy -install-icon` (`kaidy -remove-icon` to remove). Drop a custom `kaidy.png` (Linux/macOS) or `kaidy.ico` (Windows) into `~/.local/share/kaidy/` first if desired.
> - **Uninstall (Linux / macOS):** Run `./uninstall.sh` or `curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/uninstall.sh | bash`.

---

<a id="keybindings"></a>

## ⌨️ Keybindings

### Global Controls *(work everywhere when not typing)*

| Key | Action |
| :--- | :--- |
| <kbd>Tab</kbd> / <kbd>Shift</kbd>+<kbd>Tab</kbd> | Switch tabs (`Watch` · `Watchlist` · `Downloads` · `Settings`) — works even while typing |
| <kbd>Ctrl</kbd>+<kbd>D</kbd> | Jump straight to the **Downloads** tab |
| <kbd>?</kbd> | Toggle interactive keyboard shortcut overlay |
| <kbd>Esc</kbd> | Close modal / help · Blur search input · Step back |
| <kbd>q</kbd> / <kbd>Ctrl</kbd>+<kbd>C</kbd> | Quit Kaidy cleanly |

<details>
<summary><strong>🔍 Watch Tab Shortcuts (Default Startup Homepage)</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>/</kbd> or <kbd>1</kbd> | Focus Search bar (every character including `? ! @ # $ %` types normally; <kbd>Enter</kbd> searches, <kbd>Esc</kbd> blurs) |
| <kbd>2</kbd> / <kbd>3</kbd> / <kbd>4</kbd> / <kbd>5</kbd> | Jump focus to **Results Table** / **Sub Episodes** / **Dub Episodes** / **InfoBox** (<kbd>Shift</kbd>+<kbd>1</kbd>–<kbd>5</kbd> also works) |
| <kbd>t</kbd> | Toggle search source: **AniList (Tracked)** vs **Direct Search (Untracked)** |
| <kbd>m</kbd> / <kbd>R</kbd> | Open **Action Menu** (Watch, Alt Audio, Pick Ep, Edit, `+1`, Status, Related, Browser) / **Related Anime** modal |
| <kbd>Enter</kbd> | Search · Select anime · Watch selected episode |
| <kbd>d</kbd> | Queue selected Sub or Dub episode to **Download Manager** |

</details>

<details>
<summary><strong>📚 Watchlist Tab Shortcuts</strong></summary>

| Key | Action |
| :--- | :--- |
| <kbd>h</kbd> / <kbd>l</kbd> or <kbd>[</kbd> / <kbd>]</kbd> | Switch tracker category (`Watching`, `Planning`, `Completed`, `Paused`, `Dropped`, `Rewatching`) |
| <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> | Navigate entries (mouse click & scroll wheel supported) |
| <kbd>/</kbd> | Live-filter the active category |
| <kbd>i</kbd> | Focus `InfoBox` to scroll synopsis & related anime (<kbd>Esc</kbd> returns to list) |
| <kbd>Enter</kbd> / Click | Open **Action Menu** (`Watch`, `Alt Audio`, `Pick Ep`, `Edit Entry`, `+1 Progress`, `Quick Status`, `Related`, `Download`, `Remap`, `Browser`) |
| <kbd>w</kbd> | Quick-watch next episode immediately |
| <kbd>E</kbd> or <kbd>u</kbd> | Open **Full Entry Editor** (episodes `+/-`, score, status, repeat count, dates) |
| <kbd>R</kbd> | Open **Related Anime** browser (Sequel, Prequel, OVA, Movie, Spin-off) |
| <kbd>e</kbd> / <kbd>d</kbd> / <kbd>+</kbd> | Inspect Sub/Dub episodes · Queue download · Increment progress `+1` |
| <kbd>c</kbd> / <kbd>r</kbd> | Continue last watched · Remap streaming source |

</details>

<details>
<summary><strong>🎬 Post-Playback, ⬇️ Downloads & ⚙️ Settings Shortcuts</strong></summary>

**Post-Playback Prompt (after closing player or finishing an episode):**
- <kbd>Enter</kbd> / <kbd>1</kbd>–<kbd>9</kbd> — Choose **Next Episode**, **Resume / Replay**, a **Related Anime** (on final episode), **Back to Homepage**, or **Quit Kaidy**
- <kbd>n</kbd> / <kbd>r</kbd> — Quick-play **Next Episode** or **Resume / Replay**
- <kbd>h</kbd> / <kbd>Esc</kbd> — **Back to Homepage**

**Downloads Tab:**
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Select job in queue
- <kbd>p</kbd> / <kbd>Space</kbd> — Pause or Resume active download
- <kbd>x</kbd> — Cancel selected download (cleans up `.part` files)
- <kbd>c</kbd> — Clear finished, failed, and cancelled jobs

**Settings Tab:**
- <kbd>↑</kbd> / <kbd>↓</kbd> or <kbd>j</kbd> / <kbd>k</kbd> — Navigate options (including **Theme Preset**, **UI Scale**, **Discord Rich Presence (DRP)**, **Disable DRP for 18+ Anime**, **Anime Title Language**, **Hide Mature Content**, **Hide R-17+/18+ Covers**, etc.)
- <kbd>Enter</kbd> / <kbd>Space</kbd> — Toggle or cycle setting *(saved immediately to `kaidy.conf` and applied live)*
- <kbd>Shift</kbd>+<kbd>T</kbd> — Configure tracker (`AniList` / `MyAnimeList` / `Dual-Sync` / `Local`)
- <kbd>Shift</kbd>+<kbd>S</kbd> — Open the interactive **Setup Wizard**
- <kbd>Shift</kbd>+<kbd>C</kbd> — Switch to Classic Fuzzy-List TUI

</details>

---

<a id="themes"></a>

## 🎨 Themes & Customization

Switch themes live in the **Settings** tab or pass `-theme <name>` at launch:

| Preset | Style & Accent Palette |
| :--- | :--- |
| **`kaizen`** *(default)* | Midnight indigo, electric violet `#9b6dff`, sakura pink `#ff6699`, cyan `#00d2d3` |
| **`catppuccin`** | Soothing Mocha pastel mauve `#cba6f7`, pink `#f5c2e7`, blue `#89b4fa` |
| **`tokyo-night`** | Deep storm slate, vibrant blue `#7aa2f7`, soft purple `#bb9af7`, cyan `#7dcfff` |
| **`nord`** | Arctic frost palette `#88c0d0`, `#8fbcbb`, `#81a1c1` |
| **`dracula`** | Classic vampire dark, purple `#bd93f9`, pink `#ff79c6`, green `#50fa7b` |

> [!TIP]
> **Text Size & Density:** Switch **UI Scale** in **Settings** (`compact` · `normal` · `large`) or **Setup Wizard** to adjust list row spacing, padding, and cover proportions. To change actual terminal font size, use your terminal's zoom shortcut (<kbd>Ctrl</kbd>+<kbd>=</kbd> / <kbd>Ctrl</kbd>+<kbd>-</kbd> / <kbd>Ctrl</kbd>+<kbd>0</kbd>).

<details>
<summary><strong>📂 Config, Theme & Data File Locations</strong></summary>

- **Main config:** `~/.config/kaidy/kaidy.conf` *(macOS: `~/Library/Application Support/kaidy/kaidy.conf`, Windows: `%APPDATA%\kaidy\kaidy.conf`)*
- **Theme overrides:** `~/.config/kaidy/theme.yaml` *(auto-created on first dashboard launch)*
- **Data & history:** `~/.local/share/kaidy/` *(watch history, tracker tokens, metadata cache, backups)*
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

<a id="cli"></a>

## ⚙️ CLI Flags & Architecture

```bash
kaidy                         # Launch multi-pane dashboard TUI (opens on Watch)
kaidy -setup                  # Open the interactive Setup Wizard
kaidy -n 5 "solo leveling"    # Jump straight to Episode 5 without menus
kaidy -nh                     # Private session (no AniList/MAL updates, no local history)
kaidy -no-discord             # Disable Discord Rich Presence for this session
kaidy -rofi -image-preview    # Launch Rofi with cover art icon grid
kaidy -vlc                    # Use VLC instead of MPV
kaidy -c                      # Continue last watched anime
kaidy -quality 720p           # Override preferred stream quality (default: best)
```

<details>
<summary><strong>🧾 All CLI Flags</strong></summary>

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-setup` | `false` | Run the interactive Setup Wizard (Tracker, Theme, UI Scale, DRP, Icon) |
| `-classic` | `false` | Use compact classic fuzzy-list TUI instead of the multi-pane dashboard |
| `-rofi` / `-no-rofi` | `false` | Enable / disable Rofi menu frontend |
| `-image-preview` / `-no-image-preview` | `false` | Enable / disable Rofi cover art previews |
| `-n` | `0` | Direct episode jump when paired with a search query (e.g. `kaidy -n 5 "title"`) |
| `-nh` / `-no-history` / `-private` | `false` | Private session: disables tracker sync, local history, and Discord RPC |
| `-hide-mature` / `-show-mature` | `true` / `false` | Hide (default) or show mature / 18+ entries across front pages & searches |
| `-quality` | `best` | Preferred stream & download quality: `best`, `1080p`, `720p`, `480p`, `360p`, `worst` |
| `-theme` | `kaizen` | Theme preset: `kaizen`, `catppuccin`, `tokyo-night`, `nord`, `dracula` |
| `-image-protocol` | `auto` | Inline cover protocol: `auto`, `kitty`, `sixel`, `ueberzug`, `halfblock`, `ascii`, `off` |
| `-metadata-source` | `auto` | Synopsis, score, and details source (`auto`, `anilist`, `myanimelist`) |
| `-player` / `-vlc` | `mpv` / `false` | Media player binary (`mpv`, `vlc`, `iina`) or `-vlc` shortcut |
| `-download-dir` | `$HOME/Videos/kaidy` | Base folder for downloaded episodes |
| `-sub` / `-dub` | `sub` | Preferred audio track |
| `-softsub` / `-hardsub` | `ask` | Preferred subtitle style when both exist |
| `-skip-op` / `-skip-ed` | `true` | Auto-skip openings / endings via AniSkip |
| `-skip-filler` / `-skip-recap` | `true` | Skip filler / recap episodes via Jikan |
| `-percentage-to-mark-complete` | `85` | Watch percentage (`0`–`100`) to mark episode completed |
| `-discord-presence` / `-no-discord` | `true` / `false` | Enable/disable Discord Rich Presence |
| `-discord-disable-adult` | `true` | Automatically suppress Discord Rich Presence while watching 18+ / mature anime |
| `-vim-keys` | `false` | Enable Vim motions (`j`/`k`/`h`/`l`, `/`) in classic selection menus |
| `-install-icon` / `-remove-icon` | `false` | Add or remove Kaidy's Start Menu / App Launcher icon |
| `-storage-path` | `$HOME/.local/share/kaidy` | Data, history, and cache directory |
| `-new` / `-current` / `-c` | `false` | Add new anime · Open Watching list · Continue last watched |
| `-e` / `-change-token` / `-u` / `-v` | `false` | Edit config · Re-auth tracker · Self-update · Print version |

</details>

<details>
<summary><strong>🧩 Architecture & Verification</strong></summary>

```mermaid
flowchart LR
    UI["3 Frontends: Dashboard TUI · Rofi · Classic List"] --> Bridge["Engine & TUI Bridge"]
    Bridge --> Resolvers["Modular Multi-Source Resolver + HLSVerify"]
    Bridge --> Trackers["AniList · MyAnimeList · Dual-Sync · Local History"]
    Bridge --> DL["MP4 + HLS Downloader (AES-128 & ffmpeg remux)"]
    Bridge --> Player["MPV · VLC · IINA · AniSkip · Jikan · Discord RPC"]
```

Run verification tests:
```bash
go vet ./...
go test -race -count=1 ./...
```

</details>

---

<a id="disclaimer"></a>

## ⚖️ Disclaimer

**Kaidy** is a free, open-source terminal client and metadata/tracker utility. It **does not host, store, upload, or distribute any anime or copyrighted media files**. All metadata, cover art, and external streams are fetched dynamically from public third-party endpoints chosen or configured by the user. Trademarks and copyrights belong to their respective owners, and users are solely responsible for complying with applicable laws and the terms of service of any third-party service they access.

---

<a id="credits"></a>

## 💖 Credits & Made With Love

Kaidy is standing on the shoulders of awesome open-source anime CLI & TUI projects:

- **[curd](https://github.com/Wraient/curd)** by **Wraient** — core Go streaming engine, MPV JSON IPC & playlist controller, AniList/MyAnimeList dual-sync, AniSkip, Jikan filler skipping, Discord RPC, and Rofi mode.
- **[Kaizen](https://github.com/serene-brew/Kaizen)** by **Serene Brew** — inspiration for the multi-pane Bubble Tea dashboard layout, `InfoBox` + inline cover art UX, Sakura ASCII aesthetics, and built-in Download Manager.
- **[jerry](https://github.com/justchokingaround/jerry)** by **justchokingaround** — the classic shell predecessor that pioneered AniList-tracked CLI anime streaming, Rofi cover previews, and MPV progress syncing.
- **[ani-cli](https://github.com/pystardust/ani-cli)** by **pystardust** — foundational inspiration for terminal-first anime streaming.

<div align="center">

### ✨ Made with ❤️, open-source passion, and 🤖 ✨

Built for anime fans who want speed, beauty, privacy, and zero ads in the terminal.<br/>
If you enjoy **Kaidy**, consider giving the repository a ⭐ on GitHub!

Licensed under the [GNU General Public License v3.0](./LICENSE).

</div>
