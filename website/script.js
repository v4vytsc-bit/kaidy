// 1:1 palette sync with internal/theme/theme.go (all 18 built-in presets, WCAG AA/AAA verified).
const THEMES = [
  // Dark (9)
  { id: 'kaidy', mode: 'dark', bg: '#0f1018', surface: '#161724', s2: '#1f2134', border: '#44475a', text: '#f8f8f2', muted: '#a5abc7', accent: '#a77dff', accent2: '#ff75a4', accentFg: '#0f1018', code: '#0b0c13' },
  { id: 'nord', mode: 'dark', bg: '#222730', surface: '#2e3440', s2: '#3b4252', border: '#4c566a', text: '#eceff4', muted: '#b5c3d9', accent: '#88c0d0', accent2: '#8fbcbb', accentFg: '#222730', code: '#1c2028' },
  { id: 'catppuccin', mode: 'dark', bg: '#181825', surface: '#1e1e2e', s2: '#292a3d', border: '#45475a', text: '#cdd6f4', muted: '#a6adc8', accent: '#cba6f7', accent2: '#f5c2e7', accentFg: '#181825', code: '#11111b' },
  { id: 'tokyo-night', mode: 'dark', bg: '#15161f', surface: '#1a1b26', s2: '#24283b', border: '#414868', text: '#c8d3f5', muted: '#9aa5ce', accent: '#7aa2f7', accent2: '#bb9af7', accentFg: '#15161f', code: '#111219' },
  { id: 'dracula', mode: 'dark', bg: '#1e1f29', surface: '#282a36', s2: '#343746', border: '#4b4e63', text: '#f8f8f2', muted: '#a9b4e0', accent: '#bd93f9', accent2: '#ff79c6', accentFg: '#1e1f29', code: '#171820' },
  { id: 'gruvbox', mode: 'dark', bg: '#1d2021', surface: '#282828', s2: '#3c3836', border: '#504945', text: '#ebdbb2', muted: '#c5b79c', accent: '#fe8019', accent2: '#fabd2f', accentFg: '#1d2021', code: '#17191a' },
  { id: 'rose-pine', mode: 'dark', bg: '#191724', surface: '#1f1d2e', s2: '#26233a', border: '#403d52', text: '#e0def4', muted: '#a9a5c4', accent: '#c4a7e7', accent2: '#ebbcba', accentFg: '#191724', code: '#13111d' },
  { id: 'kanagawa', mode: 'dark', bg: '#16161d', surface: '#1f1f28', s2: '#2a2a37', border: '#3e3e52', text: '#dcd7ba', muted: '#aca898', accent: '#7fb4ca', accent2: '#b49ce0', accentFg: '#16161d', code: '#121217' },
  { id: 'monokai', mode: 'dark', bg: '#1e1f1c', surface: '#272822', s2: '#383630', border: '#4e4c44', text: '#fcfcfa', muted: '#b4b2a9', accent: '#ffd866', accent2: '#ff7597', accentFg: '#1e1f1c', code: '#181915' },
  // Light (9)
  { id: 'mint', mode: 'light', bg: '#f0fdfa', surface: '#ffffff', s2: '#dcf2ec', border: '#b6d6cf', text: '#14302a', muted: '#3d5e57', accent: '#0b6e66', accent2: '#046c4e', accentFg: '#ffffff', code: '#e5f6f2' },
  { id: 'latte', mode: 'light', bg: '#eff1f5', surface: '#ffffff', s2: '#e2e6ee', border: '#bcc0cc', text: '#2e3144', muted: '#50546b', accent: '#1d58d8', accent2: '#a82480', accentFg: '#ffffff', code: '#e6e9ef' },
  { id: 'daylight', mode: 'light', bg: '#f8fafc', surface: '#ffffff', s2: '#e5ebf2', border: '#cbd5e1', text: '#18212f', muted: '#475569', accent: '#1d4ed8', accent2: '#be185d', accentFg: '#ffffff', code: '#eef2f6' },
  { id: 'paper', mode: 'light', bg: '#fbf7ef', surface: '#fffdf9', s2: '#efe7d8', border: '#d6c5ad', text: '#362819', muted: '#604e3b', accent: '#9a4006', accent2: '#a6360a', accentFg: '#fffdf9', code: '#f4eadb' },
  { id: 'sakura', mode: 'light', bg: '#fff5f8', surface: '#ffffff', s2: '#f9e3ec', border: '#e5c5d4', text: '#3d1e2d', muted: '#6c4859', accent: '#b81d62', accent2: '#a81c68', accentFg: '#ffffff', code: '#fbe9f1' },
  { id: 'lavender', mode: 'light', bg: '#f5f3ff', surface: '#ffffff', s2: '#e8e3fa', border: '#cfc8ee', text: '#252040', muted: '#514b73', accent: '#6828d9', accent2: '#7e22ce', accentFg: '#ffffff', code: '#ede9fb' },
  { id: 'nord-light', mode: 'light', bg: '#eceff4', surface: '#fafbfd', s2: '#dfe5ee', border: '#c9d2e0', text: '#232833', muted: '#475266', accent: '#355c8a', accent2: '#2f6b7a', accentFg: '#ffffff', code: '#e3e8f1' },
  { id: 'solarized-light', mode: 'light', bg: '#fdf6e3', surface: '#fffdf5', s2: '#eee8d5', border: '#d3cbb7', text: '#2d434a', muted: '#52666d', accent: '#14669e', accent2: '#ad2064', accentFg: '#fffdf5', code: '#f4ecd6' },
  { id: 'peach', mode: 'light', bg: '#fff7f2', surface: '#ffffff', s2: '#f9e5da', border: '#e8cbbd', text: '#3b2015', muted: '#694a3c', accent: '#b83d07', accent2: '#be123c', accentFg: '#ffffff', code: '#fbede4' },
];

const INSTALL_COMMANDS = {
  linux: {
    label: 'Linux',
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs to <code>~/.local/bin/kaidy</code>. Works with <code>mpv</code> or <code>vlc</code>.',
    dlLabel: 'Download AppImage',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-linux-x86_64.AppImage',
  },
  macos: {
    label: 'macOS',
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Universal Apple Silicon &amp; Intel build. Works with <code>mpv</code> or <code>IINA</code>.',
    dlLabel: 'Download .dmg',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-macos-universal.dmg',
  },
  win: {
    label: 'Windows',
    cmd: '$dir="$env:LOCALAPPDATA\\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"',
    hint: 'Or grab the Windows installer (bundles <code>mpv</code>).',
    dlLabel: 'Download Installer (.exe)',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-installer.exe',
  },
  src: {
    label: 'From Source',
    cmd: 'git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy && install -m 755 kaidy ~/.local/bin/kaidy',
    hint: 'Dependencies are vendored; builds offline with Go 1.23+.',
    dlLabel: 'All Releases',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest',
  },
  nix: {
    label: 'Nix Flake',
    cmd: 'nix run github:v4vytsc-bit/kaidy',
    hint: 'Runs directly via <code>flake.nix</code>.',
    dlLabel: 'View flake.nix',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/blob/main/flake.nix',
  },
};

const MODES = {
  tui: {
    badge: 'Default mode',
    cmd: 'kaidy -tui',
    heading: 'Full TUI Dashboard',
    desc: 'Five synchronized panes built for keyboard speed: trending discovery, Sub/Dub episode lists, AniList & MyAnimeList library tracking, offline download queue, and 39 live settings.',
    points: [
      'Inline covers via Kitty, Sixel, Halfblock, or ASCII',
      'Smart 10-provider fallback with automatic latency ranking',
      'Rebindable keys (<code>K</code>), Sources manager (<code>P</code>), Discord RPC editor (<code>D</code>)',
      'Encrypted AniList/MAL tokens &amp; private <code>-nh</code> sessions',
    ],
  },
  web: {
    badge: 'Local streaming app',
    cmd: 'kaidy -web',
    heading: 'Local Web Streaming App',
    desc: 'Launches an isolated, frameless desktop app window on <code>127.0.0.1</code> with an embedded HLS/MP4 video player, rotating spotlight hero, AniSkip intro/outro skip, and one-click MPV handoff.',
    points: [
      'Binds strictly to loopback (<code>127.0.0.1</code>) with CSRF origin protection',
      'Built-in HLS.js player + subtitle SRT→VTT proxy + 85% auto-sync',
      'Standalone window on Linux, macOS, and Windows Portable (<code>-web-window app|browser|none</code>)',
      'Live 18-theme switcher, offline Downloads tab, and Discord Rich Presence',
    ],
  },
  rofi: {
    badge: 'Desktop launcher',
    cmd: 'kaidy -rofi',
    heading: 'Theme-Synced Rofi UI',
    desc: 'Opens Kaidy inside a rounded Rofi popup or poster grid that automatically inherits your exact Kaidy theme palette — zero manual <code>.rasi</code> editing.',
    points: [
      'Live palette injection for all 18 dark &amp; light Kaidy themes',
      'Cover-art poster grid for Currently Watching &amp; Show All',
      'Instant Continue Last Session, Untracked Watching, and Remap Provider',
      'Works cleanly as a normal switchable window on Linux X11 &amp; Wayland',
    ],
  },
  classic: {
    badge: 'Lightweight',
    cmd: 'kaidy -classic',
    heading: 'Classic Fuzzy Picker',
    desc: 'A centered, distraction-free terminal menu with live fuzzy filtering, mouse scroll/click support, and instant navigation back and forth with <code>Esc</code>.',
    points: [
      'Works in any minimal terminal or SSH session',
      'Instant live filter as you type across all 8 menu actions',
      'Zero image dependencies; respects your active Kaidy color theme',
      'Set <code>DefaultMode=classic</code> in Settings to launch it by default',
    ],
  },
};

const GH_SHOT_BASE = 'https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/assets/screenshots/';
const SHOTS = [
  { tag: 'Walkthrough', src: GH_SHOT_BASE + 'demo.gif', fallback: './assets/screenshots/demo.gif?v=4', caption: 'Full multi-theme UI tour' },
  { tag: 'Watch', src: GH_SHOT_BASE + 'browse.png', fallback: './assets/screenshots/browse.png?v=2', caption: 'Trending auto-load, Sub/Dub lists & inline covers' },
  { tag: 'Library', src: GH_SHOT_BASE + 'library.png', fallback: './assets/screenshots/library.png?v=2', caption: 'AniList & MAL sync, scores & related sequels' },
  { tag: 'Downloads', src: GH_SHOT_BASE + 'downloads.png', fallback: './assets/screenshots/downloads.png?v=2', caption: 'MP4 & HLS queue with pause/resume & ffmpeg remux' },
  { tag: 'Settings', src: GH_SHOT_BASE + 'settings.png', fallback: './assets/screenshots/settings.png?v=2', caption: '39 options, sources, keybindings & live Discord RPC editor' },
];

// ── Theme Engine ──────────────────────────────────────────────────────────
const themeGrid = document.getElementById('theme-grid');
const quickModeBtn = document.getElementById('quick-mode-btn');
const navThemeName = document.getElementById('nav-theme-name');
const activeThemeName = document.getElementById('active-theme-name');
const activeThemeMode = document.getElementById('active-theme-mode');
const themeCliCmd = document.getElementById('theme-cli-cmd');
let currentTheme = THEMES[0];
let currentFilter = 'all';

function systemDefaultTheme() {
  const isLight = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches;
  return THEMES.find((t) => t.id === (isLight ? 'mint' : 'kaidy')) || THEMES[0];
}

function applyTheme(t, persist = false) {
  currentTheme = t;
  const root = document.documentElement.style;
  root.setProperty('--bg', t.bg);
  root.setProperty('--surface', t.surface);
  root.setProperty('--surface-2', t.s2);
  root.setProperty('--border', t.border);
  root.setProperty('--text', t.text);
  root.setProperty('--muted', t.muted);
  root.setProperty('--accent', t.accent);
  root.setProperty('--accent-2', t.accent2);
  root.setProperty('--accent-fg', t.accentFg);
  root.setProperty('--code-bg', t.code);
  root.setProperty('--header-bg', t.surface + 'dc');
  root.setProperty('--shadow', t.mode === 'light' ? 'rgba(15,23,42,0.09)' : 'rgba(0,0,0,0.42)');

  const metaTheme = document.getElementById('meta-theme-color');
  if (metaTheme) metaTheme.setAttribute('content', t.bg);

  if (navThemeName) navThemeName.textContent = t.id;
  if (activeThemeName) activeThemeName.textContent = t.id;
  if (activeThemeMode) activeThemeMode.textContent = t.mode;
  if (themeCliCmd) themeCliCmd.textContent = `kaidy -theme ${t.id}`;
  if (quickModeBtn) {
    quickModeBtn.textContent = t.mode === 'light' ? '☀ Light' : '☾ Dark';
    quickModeBtn.title = t.mode === 'light' ? 'Switch to dark' : 'Switch to light';
  }

  document.querySelectorAll('.swatch').forEach((el) => {
    el.classList.toggle('selected', el.dataset.themeId === t.id);
  });

  if (persist) {
    try {
      localStorage.setItem('kaidy-site-theme-manual', t.id);
      const u = new URL(window.location.href);
      u.searchParams.set('theme', t.id);
      window.history.replaceState(null, '', u.pathname + u.search + u.hash);
    } catch {}
  }
}

function renderThemes() {
  if (!themeGrid) return;
  themeGrid.innerHTML = '';
  THEMES.filter((t) => currentFilter === 'all' || t.mode === currentFilter).forEach((t) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'swatch' + (t.id === currentTheme.id ? ' selected' : '');
    btn.dataset.themeId = t.id;
    btn.style.setProperty('--sw-bg', t.surface);
    btn.style.setProperty('--sw-fg', t.text);
    btn.style.setProperty('--sw-border', t.border);
    btn.style.setProperty('--sw-accent', t.accent);
    btn.innerHTML = `<span>${t.id}</span><span class="swatch-dots" aria-hidden="true"><i style="background:${t.bg};border:1px solid ${t.border}"></i><i style="background:${t.accent}"></i><i style="background:${t.accent2}"></i></span>`;
    btn.addEventListener('click', () => applyTheme(t, true));
    themeGrid.appendChild(btn);
  });
}

document.querySelectorAll('[data-theme-filter]').forEach((seg) => {
  seg.addEventListener('click', () => {
    document.querySelectorAll('[data-theme-filter]').forEach((s) => s.classList.remove('active'));
    seg.classList.add('active');
    currentFilter = seg.dataset.themeFilter;
    renderThemes();
  });
});

if (quickModeBtn) {
  quickModeBtn.addEventListener('click', () => {
    const nextId = currentTheme.mode === 'light' ? 'kaidy' : 'mint';
    applyTheme(THEMES.find((t) => t.id === nextId), true);
  });
}

(() => {
  try { localStorage.removeItem('kaidy-site-theme'); } catch {}
  const normalizeThemeId = (v) => (v === 'kaizen' ? 'kaidy' : v);
  let paramTheme = '';
  try { paramTheme = normalizeThemeId((new URLSearchParams(window.location.search).get('theme') || '').trim().toLowerCase()); } catch {}
  let saved = '';
  try { saved = normalizeThemeId(localStorage.getItem('kaidy-site-theme-manual') || ''); } catch {}
  const match = THEMES.find((t) => t.id === paramTheme) || THEMES.find((t) => t.id === saved);
  applyTheme(match || systemDefaultTheme(), false);
  renderThemes();

  if (window.matchMedia) {
    const mq = window.matchMedia('(prefers-color-scheme: light)');
    const onSystemChange = () => {
      let hasManual = false;
      try {
        hasManual = Boolean(localStorage.getItem('kaidy-site-theme-manual') || new URLSearchParams(window.location.search).get('theme'));
      } catch {}
      if (!hasManual) applyTheme(systemDefaultTheme(), false);
    };
    if (mq.addEventListener) mq.addEventListener('change', onSystemChange);
    else if (mq.addListener) mq.addListener(onSystemChange);
  }
})();

// ── Copy Helper ───────────────────────────────────────────────────────────
async function copyText(btn, text) {
  const old = btn.textContent;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      document.body.removeChild(ta);
    }
    btn.textContent = 'Copied ✓';
    setTimeout(() => (btn.textContent = old), 1400);
  } catch {
    btn.textContent = 'Select';
    setTimeout(() => (btn.textContent = old), 1400);
  }
}

// ── OS Detection & Install Sync (Hero + Install + Packages) ──────────────
const installTabsWrap = document.getElementById('install-tabs');
const cmdEl = document.querySelector('#install-cmd code');
const hintEl = document.getElementById('install-hint');
const osDirectDl = document.getElementById('os-direct-dl');
const heroOsLabel = document.getElementById('hero-os-label');
const heroCmdEl = document.getElementById('hero-cmd');
const heroDlBtn = document.getElementById('hero-dl-btn');

function detectVisitorOS() {
  const plat = ((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || '').toLowerCase();
  const ua = (navigator.userAgent || '').toLowerCase();
  const src = `${plat} ${ua}`;
  if (src.includes('android') || src.includes('iphone') || src.includes('ipad') || src.includes('ipod')) {
    return { key: 'linux', label: '' };
  }
  if (src.includes('win')) return { key: 'win', label: 'Windows' };
  if (src.includes('mac') || src.includes('darwin')) return { key: 'macos', label: 'macOS' };
  if (src.includes('linux') || src.includes('x11') || src.includes('ubuntu') || src.includes('arch') || src.includes('fedora')) {
    return { key: 'linux', label: 'Linux' };
  }
  return { key: 'linux', label: '' };
}

function selectInstallTab(key) {
  const info = INSTALL_COMMANDS[key] || INSTALL_COMMANDS.linux;
  document.querySelectorAll('#install-tabs .itab').forEach((t) => {
    t.classList.toggle('active', t.dataset.tab === key);
  });
  if (cmdEl) cmdEl.textContent = info.cmd;
  if (hintEl) hintEl.innerHTML = info.hint;
  if (osDirectDl && info.dlUrl) {
    osDirectDl.textContent = info.dlLabel;
    osDirectDl.href = info.dlUrl;
  }
  if (heroOsLabel) heroOsLabel.textContent = `Quick install · ${info.label}`;
  if (heroCmdEl) heroCmdEl.textContent = info.cmd;
  if (heroDlBtn && info.dlUrl) {
    heroDlBtn.textContent = info.dlLabel;
    heroDlBtn.href = info.dlUrl;
  }
}

document.querySelectorAll('#install-tabs .itab').forEach((tab) => {
  tab.addEventListener('click', () => selectInstallTab(tab.dataset.tab));
});

(() => {
  const os = detectVisitorOS();
  const matchedTab = installTabsWrap && installTabsWrap.querySelector(`.itab[data-tab="${os.key}"]`);
  if (matchedTab) installTabsWrap.prepend(matchedTab);

  const dlGrid = document.getElementById('dl-grid');
  if (dlGrid && os.label) {
    const matched = Array.from(dlGrid.querySelectorAll(`.pkg-card[data-os="${os.key}"]`));
    const primary = matched.find((el) => el.dataset.primary === 'true') || matched[0];
    const ordered = primary ? [primary, ...matched.filter((el) => el !== primary)] : matched;
    ordered.reverse().forEach((card) => dlGrid.prepend(card));
    if (primary) {
      primary.classList.add('recommended');
      const top = primary.querySelector('.pkg-top');
      const ext = primary.querySelector('.pkg-ext');
      if (top && !primary.querySelector('.rec-badge')) {
        const badge = document.createElement('span');
        badge.className = 'rec-badge';
        badge.textContent = `Best for ${os.label}`;
        if (ext) ext.replaceWith(badge);
        else top.appendChild(badge);
      }
    }
  }
  selectInstallTab(os.key);
})();

document.getElementById('copy-btn')?.addEventListener('click', (e) => copyText(e.currentTarget, cmdEl.textContent));
document.getElementById('hero-copy-btn')?.addEventListener('click', (e) => copyText(e.currentTarget, heroCmdEl.textContent));
document.getElementById('copy-theme-btn')?.addEventListener('click', (e) => copyText(e.currentTarget, themeCliCmd.textContent));
document.getElementById('copy-mode-btn')?.addEventListener('click', (e) => copyText(e.currentTarget, document.getElementById('mode-cmd').textContent));

// ── Four Modes Interactive Switcher ──────────────────────────────────────
function selectMode(key) {
  const m = MODES[key] || MODES.tui;
  document.querySelectorAll('.mode-btn').forEach((btn) => {
    const active = btn.dataset.mode === key;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-selected', String(active));
  });
  document.getElementById('mode-badge').textContent = m.badge;
  document.getElementById('mode-cmd').textContent = m.cmd;
  document.getElementById('mode-heading').textContent = m.heading;
  document.getElementById('mode-desc').innerHTML = m.desc;
  document.getElementById('mode-points').innerHTML = m.points.map((p) => `<li>${p}</li>`).join('');
}

document.querySelectorAll('.mode-btn').forEach((btn) => {
  btn.addEventListener('click', () => selectMode(btn.dataset.mode));
});

// ── Hero Tabbed Stage & Lightbox ─────────────────────────────────────────
const stageImg = document.getElementById('stage-img');
const stageCap = document.getElementById('stage-caption');
let stageIdx = 0;

function setStage(i) {
  stageIdx = (i + SHOTS.length) % SHOTS.length;
  const s = SHOTS[stageIdx];
  stageImg.onerror = () => {
    stageImg.onerror = null;
    if (s.fallback) stageImg.src = s.fallback;
  };
  stageImg.src = s.src;
  stageImg.alt = `${s.tag} — ${s.caption}`;
  stageCap.innerHTML = `<strong>${s.tag}</strong> — ${s.caption}`;
  document.querySelectorAll('.stage-tab').forEach((tab) => {
    const active = Number(tab.dataset.stage) === stageIdx;
    tab.classList.toggle('active', active);
    tab.setAttribute('aria-selected', String(active));
  });
}

document.querySelectorAll('.stage-tab').forEach((tab) => {
  tab.addEventListener('click', () => setStage(Number(tab.dataset.stage)));
});
document.getElementById('stage-prev')?.addEventListener('click', () => setStage(stageIdx - 1));
document.getElementById('stage-next')?.addEventListener('click', () => setStage(stageIdx + 1));

// Swipe on stage image (mobile)
let stageTouchX = 0;
stageImg?.addEventListener('touchstart', (e) => {
  if (e.touches && e.touches.length === 1) stageTouchX = e.touches[0].clientX;
}, { passive: true });
stageImg?.addEventListener('touchend', (e) => {
  if (!e.changedTouches || e.changedTouches.length !== 1) return;
  const dx = e.changedTouches[0].clientX - stageTouchX;
  if (Math.abs(dx) > 45) setStage(dx < 0 ? stageIdx + 1 : stageIdx - 1);
}, { passive: true });

const lightbox = document.getElementById('lightbox');
const lbImg = document.getElementById('lb-img');
const lbCap = document.getElementById('lb-caption');
let lbIdx = 0;

function showShot(i) {
  lbIdx = (i + SHOTS.length) % SHOTS.length;
  const s = SHOTS[lbIdx];
  lbImg.onerror = () => {
    lbImg.onerror = null;
    if (s.fallback) lbImg.src = s.fallback;
  };
  lbImg.src = s.src;
  lbImg.alt = `${s.tag} — ${s.caption}`;
  lbCap.textContent = `${s.tag} — ${s.caption}`;
  lightbox.hidden = false;
  document.body.style.overflow = 'hidden';
}

function closeLightbox() {
  lightbox.hidden = true;
  document.body.style.overflow = '';
}

document.getElementById('stage-open-lb')?.addEventListener('click', () => showShot(stageIdx));
document.getElementById('lb-close')?.addEventListener('click', closeLightbox);
document.getElementById('lb-prev')?.addEventListener('click', () => showShot(lbIdx - 1));
document.getElementById('lb-next')?.addEventListener('click', () => showShot(lbIdx + 1));
lightbox?.addEventListener('click', (e) => { if (e.target === lightbox) closeLightbox(); });

let lbTouchX = 0;
lightbox?.addEventListener('touchstart', (e) => {
  if (e.touches && e.touches.length === 1) lbTouchX = e.touches[0].clientX;
}, { passive: true });
lightbox?.addEventListener('touchend', (e) => {
  if (!e.changedTouches || e.changedTouches.length !== 1) return;
  const dx = e.changedTouches[0].clientX - lbTouchX;
  if (Math.abs(dx) > 45) showShot(dx < 0 ? lbIdx + 1 : lbIdx - 1);
}, { passive: true });

document.addEventListener('keydown', (e) => {
  if (!lightbox || lightbox.hidden) return;
  if (e.key === 'Escape') closeLightbox();
  if (e.key === 'ArrowLeft') showShot(lbIdx - 1);
  if (e.key === 'ArrowRight') showShot(lbIdx + 1);
});

// ── Reference Search ─────────────────────────────────────────────────────
const refSearch = document.getElementById('ref-search');
const refGrid = document.getElementById('ref-grid');
const refEmpty = document.getElementById('ref-empty');
refSearch?.addEventListener('input', () => {
  const q = refSearch.value.trim().toLowerCase();
  let visibleCards = 0;
  document.querySelectorAll('.ref-card').forEach((card) => {
    let matches = 0;
    card.querySelectorAll('li').forEach((li) => {
      const ok = !q || li.textContent.toLowerCase().includes(q);
      li.style.display = ok ? '' : 'none';
      if (ok) matches++;
    });
    card.hidden = Boolean(q) && matches === 0;
    if (!card.hidden) visibleCards++;
  });
  if (refGrid) refGrid.classList.toggle('single-result', visibleCards === 1);
  if (refEmpty) refEmpty.hidden = visibleCards > 0;
});

// ── Scrollspy (Desktop Nav + Mobile Dock) & Smooth Top ──────────────────
const backTop = document.getElementById('back-top');
const deskLinks = Array.from(document.querySelectorAll('.desk-nav a[href^="#"]'));
const dockLinks = Array.from(document.querySelectorAll('.mobile-dock a[href^="#"]'));
const navSections = Array.from(document.querySelectorAll('main section[id]'));

function setActiveNav(activeId) {
  deskLinks.forEach((a) => a.classList.toggle('active', Boolean(activeId) && a.getAttribute('href').slice(1) === activeId));
  dockLinks.forEach((a) => a.classList.toggle('active', Boolean(activeId) && a.dataset.dock === activeId));
}

function updateScrollSpy() {
  const y = window.scrollY || document.documentElement.scrollTop || 0;
  backTop?.classList.toggle('visible', y > 420);
  const firstSec = navSections[0];
  const heroCutoff = firstSec ? Math.max(220, firstSec.offsetTop - 200) : 260;
  if (y <= 40 || y < heroCutoff) {
    setActiveNav('');
    return;
  }
  const probeY = y + window.innerHeight * 0.35;
  let activeId = '';
  for (const sec of navSections) {
    if (sec.offsetTop <= probeY) activeId = sec.id;
  }
  setActiveNav(activeId);
}

window.addEventListener('scroll', updateScrollSpy, { passive: true });
window.addEventListener('scrollend', updateScrollSpy, { passive: true });
window.addEventListener('resize', updateScrollSpy, { passive: true });
updateScrollSpy();

function scrollToTopClean(triggerEl, isPointerClick) {
  setActiveNav('');
  if (isPointerClick && triggerEl && typeof triggerEl.blur === 'function') {
    triggerEl.blur();
  }
  window.scrollTo({ top: 0, behavior: 'smooth' });
  setTimeout(updateScrollSpy, 350);
  setTimeout(updateScrollSpy, 750);
}

backTop?.addEventListener('click', (e) => scrollToTopClean(e.currentTarget, e.detail > 0));
document.querySelector('.brand[href="#top"]')?.addEventListener('click', (e) => {
  e.preventDefault();
  scrollToTopClean(e.currentTarget, e.detail > 0);
  try { window.history.replaceState(null, '', window.location.pathname + window.location.search); } catch {}
});

// ── Live Latest GitHub Release Version ───────────────────────────────────
fetch('https://api.github.com/repos/v4vytsc-bit/kaidy/releases/latest')
  .then((r) => (r.ok ? r.json() : null))
  .then((d) => {
    if (!d || !d.tag_name) return;
    const tag = d.tag_name;
    const count = Array.isArray(d.assets) && d.assets.length > 0 ? d.assets.length : 9;
    const badge = document.getElementById('version-badge');
    if (badge) badge.textContent = tag;
    const dlBtn = document.getElementById('download-btn');
    if (dlBtn) dlBtn.textContent = `Releases ${tag} ↗`;
    const note = document.getElementById('live-release-note');
    if (note) note.textContent = ` · ${tag} (${count} files)`;
  })
  .catch(() => {});
