// 1:1 palette sync with internal/theme/theme.go (all 18 built-in presets)
const THEMES = [
  // Dark (9)
  { id: 'kaizen', mode: 'dark', bg: '#11121a', surface: '#171826', s2: '#1f2133', border: '#44475a', text: '#f8f8f2', muted: '#7a8099', accent: '#9b6dff', accent2: '#ff6699', accentFg: '#11121a', code: '#0e0f17', glow: 'radial-gradient(circle at 18% 0%, #241b4b 0%, transparent 55%)' },
  { id: 'nord', mode: 'dark', bg: '#242933', surface: '#2e3440', s2: '#3b4252', border: '#4c566a', text: '#eceff4', muted: '#7b88a1', accent: '#88c0d0', accent2: '#8fbcbb', accentFg: '#2e3440', code: '#1e222a' },
  { id: 'catppuccin', mode: 'dark', bg: '#181825', surface: '#1e1e2e', s2: '#313244', border: '#45475a', text: '#cdd6f4', muted: '#7f849c', accent: '#cba6f7', accent2: '#f5c2e7', accentFg: '#1e1e2e', code: '#11111b' },
  { id: 'tokyo-night', mode: 'dark', bg: '#16161e', surface: '#1a1b26', s2: '#24283b', border: '#414868', text: '#c0caf5', muted: '#787c99', accent: '#7aa2f7', accent2: '#bb9af7', accentFg: '#1a1b26', code: '#13131a' },
  { id: 'dracula', mode: 'dark', bg: '#1f2029', surface: '#282a36', s2: '#343746', border: '#44475a', text: '#f8f8f2', muted: '#6272a4', accent: '#bd93f9', accent2: '#ff79c6', accentFg: '#282a36', code: '#191a21' },
  { id: 'gruvbox', mode: 'dark', bg: '#1d2021', surface: '#282828', s2: '#3c3836', border: '#504945', text: '#ebdbb2', muted: '#928374', accent: '#fe8019', accent2: '#fabd2f', accentFg: '#282828', code: '#181a1b' },
  { id: 'rose-pine', mode: 'dark', bg: '#191724', surface: '#1f1d2e', s2: '#26233a', border: '#403d52', text: '#e0def4', muted: '#908caa', accent: '#c4a7e7', accent2: '#ebbcba', accentFg: '#191724', code: '#14121f' },
  { id: 'kanagawa', mode: 'dark', bg: '#16161d', surface: '#1f1f28', s2: '#2a2a37', border: '#363646', text: '#dcd7ba', muted: '#727169', accent: '#7e9cd8', accent2: '#957fb8', accentFg: '#1f1f28', code: '#131318' },
  { id: 'monokai', mode: 'dark', bg: '#221f22', surface: '#2d2a2e', s2: '#383539', border: '#403e41', text: '#fcfcfa', muted: '#939293', accent: '#ffd866', accent2: '#ff6188', accentFg: '#2d2a2e', code: '#1b191b' },
  // Light (9)
  { id: 'mint', mode: 'light', bg: '#f0fdfa', surface: '#ffffff', s2: '#d7ece7', border: '#c2dcd6', text: '#1e3a34', muted: '#5b7a72', accent: '#0d9488', accent2: '#059669', accentFg: '#f0fdfa', code: '#e3f5f1' },
  { id: 'latte', mode: 'light', bg: '#eff1f5', surface: '#ffffff', s2: '#ccd0da', border: '#bcc0cc', text: '#4c4f69', muted: '#7c7f93', accent: '#1e66f5', accent2: '#ea76cb', accentFg: '#eff1f5', code: '#e6e9ef' },
  { id: 'daylight', mode: 'light', bg: '#f9fafb', surface: '#ffffff', s2: '#e5e7eb', border: '#d1d5db', text: '#1f2937', muted: '#6b7280', accent: '#2563eb', accent2: '#db2777', accentFg: '#f9fafb', code: '#eef2f6' },
  { id: 'paper', mode: 'light', bg: '#fdf6ec', surface: '#fffbf5', s2: '#eadfce', border: '#d6c7b0', text: '#433422', muted: '#8a7660', accent: '#b45309', accent2: '#c2410c', accentFg: '#fdf6ec', code: '#f3e9da' },
  { id: 'sakura', mode: 'light', bg: '#fff5f9', surface: '#ffffff', s2: '#f5e1ea', border: '#e5c7d4', text: '#4a2c3a', muted: '#8d6e7b', accent: '#db2777', accent2: '#ec4899', accentFg: '#fff5f9', code: '#fae8f0' },
  { id: 'lavender', mode: 'light', bg: '#f5f3ff', surface: '#ffffff', s2: '#e5e0f7', border: '#d4cef0', text: '#2e2a4a', muted: '#6d688f', accent: '#7c3aed', accent2: '#a855f7', accentFg: '#f5f3ff', code: '#ece8fa' },
  { id: 'nord-light', mode: 'light', bg: '#eceff4', surface: '#f8fafc', s2: '#e5e9f0', border: '#d8dee9', text: '#2e3440', muted: '#616e88', accent: '#5e81ac', accent2: '#88c0d0', accentFg: '#eceff4', code: '#e0e6ef' },
  { id: 'solarized-light', mode: 'light', bg: '#fdf6e3', surface: '#fefbf0', s2: '#eee8d5', border: '#d3cbb7', text: '#586e75', muted: '#93a1a1', accent: '#268bd2', accent2: '#d33682', accentFg: '#fdf6e3', code: '#f3ebd4' },
  { id: 'peach', mode: 'light', bg: '#fff7f2', surface: '#ffffff', s2: '#f7e4da', border: '#ebd2c5', text: '#43281c', muted: '#8c6a5a', accent: '#ea580c', accent2: '#e11d48', accentFg: '#fff7f2', code: '#faebe2' },
];

const INSTALL_COMMANDS = {
  linux: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs to <code>~/.local/bin/kaidy</code>. Requires <code>mpv</code> (or <code>vlc</code>).',
    dlLabel: 'Download AppImage',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-linux-x86_64.AppImage'
  },
  macos: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Universal Apple Silicon &amp; Intel binary. Works with <code>mpv</code> or <code>IINA</code>.',
    dlLabel: 'Download .dmg',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-macos-universal.dmg'
  },
  win: {
    cmd: '$dir="$env:LOCALAPPDATA\\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"',
    hint: 'Or use the Windows installer (includes <code>mpv</code>).',
    dlLabel: 'Download Installer (.exe)',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-installer.exe'
  },
  src: {
    cmd: 'git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy && install -m 755 kaidy ~/.local/bin/kaidy',
    hint: 'Dependencies are vendored; builds offline with Go 1.23+.',
    dlLabel: 'All Releases',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest'
  },
  nix: {
    cmd: 'nix run github:v4vytsc-bit/kaidy',
    hint: 'Runs directly via <code>flake.nix</code>.',
    dlLabel: 'flake.nix',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/blob/main/flake.nix'
  }
};

const GH_SHOT_BASE = 'https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/assets/screenshots/';
const SHOTS = [
  { src: GH_SHOT_BASE + 'demo.gif', fallback: './assets/screenshots/demo.gif?v=4', caption: 'Kaidy UI walkthrough' },
  { src: GH_SHOT_BASE + 'browse.png', fallback: './assets/screenshots/browse.png?v=2', caption: 'Watch — Sub/Dub episodes & cover art' },
  { src: GH_SHOT_BASE + 'library.png', fallback: './assets/screenshots/library.png?v=2', caption: 'Library — AniList/MAL sync & related anime' },
  { src: GH_SHOT_BASE + 'downloads.png', fallback: './assets/screenshots/downloads.png?v=2', caption: 'Downloads — MP4 & HLS queue with ffmpeg remux' },
  { src: GH_SHOT_BASE + 'settings.png', fallback: './assets/screenshots/settings.png?v=2', caption: 'Settings — Themes, sources, keybindings & Discord RPC' },
];

const themeGrid = document.getElementById('theme-grid');
const quickModeBtn = document.getElementById('quick-mode-btn');
const activeThemePill = document.getElementById('active-theme-pill');
const activeThemeName = document.getElementById('active-theme-name');
const activeThemeMode = document.getElementById('active-theme-mode');
const themeCliCmd = document.getElementById('theme-cli-cmd');
let currentTheme = THEMES[0];
let currentFilter = 'all';

function systemDefaultTheme() {
  const isLight = window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches;
  return THEMES.find((t) => t.id === (isLight ? 'mint' : 'kaizen')) || THEMES[0];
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
  root.setProperty('--header-bg', t.surface + 'e0');
  root.setProperty('--shadow', t.mode === 'light' ? 'rgba(15,23,42,0.12)' : 'rgba(0,0,0,0.42)');
  root.setProperty('--hero-glow', t.glow || 'none');
  const metaTheme = document.getElementById('meta-theme-color');
  if (metaTheme) metaTheme.setAttribute('content', t.bg);

  activeThemePill.textContent = t.id;
  activeThemeName.textContent = t.id;
  if (activeThemeMode) activeThemeMode.textContent = t.mode;
  themeCliCmd.textContent = `kaidy -theme ${t.id}`;
  quickModeBtn.textContent = t.mode === 'light' ? '☀ Light' : '☾ Dark';
  quickModeBtn.title = t.mode === 'light' ? 'Switch to dark' : 'Switch to light';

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
  themeGrid.innerHTML = '';
  THEMES.filter((t) => currentFilter === 'all' || t.mode === currentFilter).forEach((t) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'swatch' + (t.id === currentTheme.id ? ' selected' : '');
    btn.dataset.themeId = t.id;
    btn.style.setProperty('--sw-bg', t.bg);
    btn.style.setProperty('--sw-fg', t.text);
    btn.style.setProperty('--sw-accent', t.accent);
    btn.innerHTML = `<span>${t.id}</span><span class="swatch-tag">${t.mode}</span>`;
    btn.addEventListener('click', () => applyTheme(t, true));
    themeGrid.appendChild(btn);
  });
}

document.querySelectorAll('[data-theme-filter]').forEach((pill) => {
  pill.addEventListener('click', () => {
    document.querySelectorAll('[data-theme-filter]').forEach((p) => p.classList.remove('active'));
    pill.classList.add('active');
    currentFilter = pill.dataset.themeFilter;
    renderThemes();
  });
});

quickModeBtn.addEventListener('click', () => {
  const nextId = currentTheme.mode === 'light' ? 'kaizen' : 'mint';
  applyTheme(THEMES.find((t) => t.id === nextId), true);
});

(() => {
  // Clean up old auto-saved key from earlier builds so system default works cleanly
  try { localStorage.removeItem('kaidy-site-theme'); } catch {}
  let paramTheme = '';
  try { paramTheme = (new URLSearchParams(window.location.search).get('theme') || '').trim().toLowerCase(); } catch {}
  let saved = '';
  try { saved = localStorage.getItem('kaidy-site-theme-manual') || ''; } catch {}
  const match = THEMES.find((t) => t.id === paramTheme) || THEMES.find((t) => t.id === saved);
  if (match) {
    applyTheme(match, false);
  } else {
    applyTheme(systemDefaultTheme(), false);
  }
  renderThemes();

  // Follow live OS dark/light theme changes when the user hasn't manually picked a theme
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

const installTabsWrap = document.getElementById('install-tabs');
const cmdEl = document.querySelector('#install-cmd code');
const hintEl = document.querySelector('#install-hint');
const osDirectDl = document.getElementById('os-direct-dl');
const osPill = document.getElementById('os-detected-pill');
const copyBtn = document.querySelector('#copy-btn');
const copyThemeBtn = document.getElementById('copy-theme-btn');

function detectVisitorOS() {
  const plat = ((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || '').toLowerCase();
  const ua = (navigator.userAgent || '').toLowerCase();
  const src = `${plat} ${ua}`;
  // Mobile OSes (Android contains "linux", iPad/iPhone contains "mac os"): don't mislabel as desktop Linux/macOS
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
  document.querySelectorAll('#install-tabs .tab').forEach((t) => {
    t.classList.toggle('active', t.dataset.tab === key);
  });
  cmdEl.textContent = info.cmd;
  hintEl.innerHTML = info.hint;
  if (osDirectDl && info.dlUrl) {
    osDirectDl.textContent = info.dlLabel;
    osDirectDl.href = info.dlUrl;
  }
}

document.querySelectorAll('#install-tabs .tab').forEach((tab) => {
  tab.addEventListener('click', () => selectInstallTab(tab.dataset.tab));
});

(() => {
  const os = detectVisitorOS();
  if (os.label && osPill) {
    osPill.textContent = os.label;
    osPill.hidden = false;
  }
  const matchedTab = installTabsWrap && installTabsWrap.querySelector(`.tab[data-tab="${os.key}"]`);
  if (matchedTab) installTabsWrap.prepend(matchedTab);
  const dlGrid = document.getElementById('dl-grid');
  if (dlGrid && os.label) {
    const matched = Array.from(dlGrid.querySelectorAll(`.dl-item[data-os="${os.key}"]`));
    matched.reverse().forEach((card) => {
      card.classList.add('recommended');
      dlGrid.prepend(card);
    });
  }
  selectInstallTab(os.key);
})();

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
    btn.textContent = 'Copied';
    setTimeout(() => (btn.textContent = old), 1400);
  } catch {
    btn.textContent = 'Select';
    setTimeout(() => (btn.textContent = old), 1400);
  }
}
copyBtn.addEventListener('click', () => copyText(copyBtn, cmdEl.textContent));
copyThemeBtn.addEventListener('click', () => copyText(copyThemeBtn, themeCliCmd.textContent));

document.querySelectorAll('[data-shot-filter]').forEach((pill) => {
  pill.addEventListener('click', () => {
    document.querySelectorAll('[data-shot-filter]').forEach((p) => p.classList.remove('active'));
    pill.classList.add('active');
    const f = pill.dataset.shotFilter;
    document.querySelectorAll('#shot-grid .shot').forEach((card) => {
      card.style.display = f === 'all' || card.dataset.shotCat === f ? '' : 'none';
    });
  });
});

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
  lbImg.alt = s.caption;
  lbCap.textContent = s.caption;
  lightbox.hidden = false;
  document.body.style.overflow = 'hidden';
}
function closeLightbox() {
  lightbox.hidden = true;
  document.body.style.overflow = '';
}

document.querySelectorAll('[data-shot]').forEach((el) => {
  el.addEventListener('click', () => showShot(Number(el.dataset.shot)));
});
document.getElementById('lb-close').addEventListener('click', closeLightbox);
document.getElementById('lb-prev').addEventListener('click', () => showShot(lbIdx - 1));
document.getElementById('lb-next').addEventListener('click', () => showShot(lbIdx + 1));
lightbox.addEventListener('click', (e) => { if (e.target === lightbox) closeLightbox(); });
let touchStartX = 0;
lightbox.addEventListener('touchstart', (e) => {
  if (e.touches && e.touches.length === 1) touchStartX = e.touches[0].clientX;
}, { passive: true });
lightbox.addEventListener('touchend', (e) => {
  if (!e.changedTouches || e.changedTouches.length !== 1) return;
  const dx = e.changedTouches[0].clientX - touchStartX;
  if (Math.abs(dx) > 45) showShot(dx < 0 ? lbIdx + 1 : lbIdx - 1);
}, { passive: true });
document.addEventListener('keydown', (e) => {
  if (lightbox.hidden) return;
  if (e.key === 'Escape') closeLightbox();
  if (e.key === 'ArrowLeft') showShot(lbIdx - 1);
  if (e.key === 'ArrowRight') showShot(lbIdx + 1);
});

const refSearch = document.getElementById('ref-search');
refSearch.addEventListener('input', () => {
  const q = refSearch.value.trim().toLowerCase();
  document.querySelectorAll('#keys-list li, #flags-list li').forEach((li) => {
    li.style.display = !q || li.textContent.toLowerCase().includes(q) ? '' : 'none';
  });
});

const backTop = document.getElementById('back-top');
window.addEventListener('scroll', () => {
  backTop.classList.toggle('visible', window.scrollY > 400);
});
backTop.addEventListener('click', () => window.scrollTo({ top: 0, behavior: 'smooth' }));

// Lightweight scroll-spy for active nav link
if ('IntersectionObserver' in window) {
  const navMap = new Map();
  document.querySelectorAll('.nav-links a[href^="#"]').forEach((a) => {
    navMap.set(a.getAttribute('href').slice(1), a);
  });
  const io = new IntersectionObserver((entries) => {
    entries.forEach((entry) => {
      if (!entry.isIntersecting) return;
      navMap.forEach((link, id) => link.classList.toggle('active', id === entry.target.id));
    });
  }, { rootMargin: '-35% 0px -55% 0px' });
  document.querySelectorAll('main section[id]').forEach((sec) => io.observe(sec));
}

fetch('https://api.github.com/repos/v4vytsc-bit/kaidy/releases/latest')
  .then((r) => (r.ok ? r.json() : null))
  .then((d) => {
    if (!d || !d.tag_name) return;
    const tag = d.tag_name;
    const count = Array.isArray(d.assets) && d.assets.length > 0 ? d.assets.length : 9;
    const badge = document.getElementById('version-badge');
    if (badge) badge.textContent = tag;
    const dlBtn = document.getElementById('download-btn');
    if (dlBtn) dlBtn.textContent = `Download ${tag}`;
    const tuiVer = document.getElementById('tui-ver');
    if (tuiVer) tuiVer.textContent = `${tag} · sub · best`;
    const note = document.getElementById('live-release-note');
    if (note) note.textContent = `· ${tag} (${count} files)`;
  })
  .catch(() => {});
