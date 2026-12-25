const THEMES = [
  // Dark (9)
  { id: 'kaizen', mode: 'dark', label: 'kaizen ★', desc: 'Site default · vibrant midnight indigo, purple & sakura pink', bg: '#0f101a', surface: '#171826', s2: '#1f2133', border: '#2c2f48', text: '#e6e8f4', muted: '#9aa0bc', accent: '#9b6dff', accent2: '#ff6699', accentFg: '#ffffff', code: '#12131f', glow: 'radial-gradient(circle at 18% 0%, #241b4b 0%, #0f101a 52%)' },
  { id: 'nord', mode: 'dark', label: 'nord', desc: 'App default dark · arctic cyan & slate-navy matching logo', bg: '#242933', surface: '#2e3440', s2: '#3b4252', border: '#434c5e', text: '#eceff4', muted: '#a3bece', accent: '#88c0d0', accent2: '#81a1c1', accentFg: '#1f2430', code: '#1e222a' },
  { id: 'catppuccin', mode: 'dark', label: 'catppuccin', desc: 'Soothing Mocha pastel mauve & blue', bg: '#181825', surface: '#1e1e2e', s2: '#313244', border: '#45475a', text: '#cdd6f4', muted: '#a6adc8', accent: '#cba6f7', accent2: '#89b4fa', accentFg: '#11111b', code: '#11111b' },
  { id: 'tokyo-night', mode: 'dark', label: 'tokyo-night', desc: 'Deep storm slate & vibrant blue', bg: '#16161e', surface: '#1a1b26', s2: '#24283b', border: '#414868', text: '#c0caf5', muted: '#9aa5ce', accent: '#7aa2f7', accent2: '#bb9af7', accentFg: '#15161e', code: '#13131a' },
  { id: 'dracula', mode: 'dark', label: 'dracula', desc: 'Classic vampire purple & neon pink', bg: '#1f2029', surface: '#282a36', s2: '#343746', border: '#44475a', text: '#f8f8f2', muted: '#a7b2d6', accent: '#bd93f9', accent2: '#ff79c6', accentFg: '#1f2029', code: '#191a21' },
  { id: 'gruvbox', mode: 'dark', label: 'gruvbox', desc: 'Warm retro orange, yellow & aqua', bg: '#1d2021', surface: '#282828', s2: '#3c3836', border: '#504945', text: '#ebdbb2', muted: '#a89984', accent: '#fe8019', accent2: '#fabd2f', accentFg: '#1d2021', code: '#181a1b' },
  { id: 'rose-pine', mode: 'dark', label: 'rose-pine', desc: 'Moody twilight iris, rose & foam', bg: '#191724', surface: '#1f1d2e', s2: '#26233a', border: '#403d52', text: '#e0def4', muted: '#908caa', accent: '#c4a7e7', accent2: '#ebbcba', accentFg: '#191724', code: '#14121f' },
  { id: 'kanagawa', mode: 'dark', label: 'kanagawa', desc: 'Deep sumi-ink crystal blue & violet', bg: '#16161d', surface: '#1f1f28', s2: '#2a2a37', border: '#363646', text: '#dcd7ba', muted: '#938aa9', accent: '#7e9cd8', accent2: '#957fb8', accentFg: '#16161d', code: '#131318' },
  { id: 'monokai', mode: 'dark', label: 'monokai', desc: 'Crisp dark with yellow, pink & cyan', bg: '#221f22', surface: '#2d2a2e', s2: '#383539', border: '#4d4a4f', text: '#fcfcfa', muted: '#939293', accent: '#ffd866', accent2: '#ff6188', accentFg: '#221f22', code: '#1b191b' },
  // Light (9)
  { id: 'mint', mode: 'light', label: 'mint ★', desc: 'Default light · matches Kaidy\'s cyan/teal logo in daylight', bg: '#f0fdfa', surface: '#ffffff', s2: '#d7ece7', border: '#b2d8d0', text: '#1e3a34', muted: '#4d6f67', accent: '#0d9488', accent2: '#059669', accentFg: '#f0fdfa', code: '#e3f5f1' },
  { id: 'latte', mode: 'light', label: 'latte', desc: 'Catppuccin Latte cool pastel light', bg: '#eff1f5', surface: '#ffffff', s2: '#ccd0da', border: '#bcc0cc', text: '#4c4f69', muted: '#6c6f85', accent: '#1e66f5', accent2: '#ea76cb', accentFg: '#eff1f5', code: '#e6e9ef' },
  { id: 'daylight', mode: 'light', label: 'daylight', desc: 'Crisp neutral slate & blue daytime', bg: '#f8fafc', surface: '#ffffff', s2: '#e5e7eb', border: '#cbd5e1', text: '#1f2937', muted: '#526071', accent: '#2563eb', accent2: '#db2777', accentFg: '#f8fafc', code: '#eef2f6' },
  { id: 'paper', mode: 'light', label: 'paper', desc: 'Warm amber & sepia paper palette', bg: '#fdf6ec', surface: '#fffbf5', s2: '#eadfce', border: '#d6c7b0', text: '#433422', muted: '#7a6650', accent: '#b45309', accent2: '#c2410c', accentFg: '#fdf6ec', code: '#f3e9da' },
  { id: 'sakura', mode: 'light', label: 'sakura', desc: 'Soft cherry-blossom pink & violet', bg: '#fff5f9', surface: '#ffffff', s2: '#f5e1ea', border: '#e5c7d4', text: '#4a2c3a', muted: '#7f5e6d', accent: '#db2777', accent2: '#9333ea', accentFg: '#fff5f9', code: '#fae8f0' },
  { id: 'lavender', mode: 'light', label: 'lavender', desc: 'Gentle violet & royal blue light', bg: '#f5f3ff', surface: '#ffffff', s2: '#e5e0f7', border: '#d4cef0', text: '#2e2a4a', muted: '#615c82', accent: '#7c3aed', accent2: '#2563eb', accentFg: '#f5f3ff', code: '#ece8fa' },
  { id: 'nord-light', mode: 'light', label: 'nord-light', desc: 'Cool Arctic Snow Storm light palette', bg: '#eceff4', surface: '#f8fafc', s2: '#e5e9f0', border: '#cdd5e0', text: '#2e3440', muted: '#536079', accent: '#5e81ac', accent2: '#88c0d0', accentFg: '#eceff4', code: '#e0e6ef' },
  { id: 'solarized-light', mode: 'light', label: 'solarized-light', desc: 'Classic warm Solarized Light palette', bg: '#fdf6e3', surface: '#fefbf0', s2: '#eee8d5', border: '#d3cbb7', text: '#586e75', muted: '#7b8b8e', accent: '#268bd2', accent2: '#2aa198', accentFg: '#fdf6e3', code: '#f3ebd4' },
  { id: 'peach', mode: 'light', label: 'peach', desc: 'Warm soft apricot & coral light', bg: '#fff7f2', surface: '#ffffff', s2: '#f7e4da', border: '#ebd2c5', text: '#43281c', muted: '#7d5b4b', accent: '#ea580c', accent2: '#e11d48', accentFg: '#fff7f2', code: '#faebe2' },
];

const INSTALL_COMMANDS = {
  linux: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs into <code>~/.local/bin/kaidy</code>, checks for <code>mpv</code>/<code>ffmpeg</code>, and updates PATH if needed.',
    dlLabel: 'Direct Download: Linux AppImage',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-linux-x86_64.AppImage'
  },
  macos: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs universal Apple Silicon + Intel CLI into <code>~/.local/bin/kaidy</code> (or grab the <code>.dmg</code> app bundle).',
    dlLabel: 'Direct Download: macOS Universal (.dmg)',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-macos-universal.dmg'
  },
  win: {
    cmd: '$dir="$env:LOCALAPPDATA\\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"',
    hint: 'Prefer a click-through wizard? Download <code>kaidy-windows-installer.exe</code> — it bundles <code>mpv</code> automatically.',
    dlLabel: 'Direct Download: Windows Installer (.exe)',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-installer.exe'
  },
  src: {
    cmd: 'git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy && install -m 755 kaidy ~/.local/bin/kaidy',
    hint: 'All dependencies are vendored inside <code>vendor/</code> so building with Go 1.23+ works offline.',
    dlLabel: 'Browse All 9 Release Files',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest'
  },
  nix: {
    cmd: 'nix run github:v4vytsc-bit/kaidy',
    hint: 'Runs Kaidy directly using the included <code>flake.nix</code>.',
    dlLabel: 'View flake.nix on GitHub',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/blob/main/flake.nix'
  }
};

const SHOTS = [
  { src: './assets/screenshots/demo.gif?v=3', caption: 'Live Feature Tour (v1.1.19) — Watch, Library, Action Menu, Smart/Custom Sources, Downloads logo, Discord RPC Editor, Keybindings, Private (-nh) Picker & Dark/Light Themes' },
  { src: './assets/screenshots/browse.png?v=2', caption: 'Watch & Episodes — Auto-loaded homepage titles, Sub/Dub lists & cover InfoBox' },
  { src: './assets/screenshots/library.png?v=2', caption: 'Library & Related Anime — AniList/MAL sync, live scores, synopsis & sequels' },
  { src: './assets/screenshots/downloads.png?v=2', caption: 'Downloads — Parallel MP4/HLS queue, ffmpeg remux & Kaidy Braille logo' },
  { src: './assets/screenshots/settings.png?v=2', caption: 'Settings & Themes — Category pills, 18 dark/light themes, inspector, DRP & sources manager' },
];

// Theme engine
const themeGrid = document.getElementById('theme-grid');
const quickModeBtn = document.getElementById('quick-mode-btn');
const activeThemePill = document.getElementById('active-theme-pill');
const activeThemeName = document.getElementById('active-theme-name');
const activeThemeDesc = document.getElementById('active-theme-desc');
const themeCliCmd = document.getElementById('theme-cli-cmd');
let currentTheme = THEMES[0];
let currentFilter = 'all';

function applyTheme(t) {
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
  root.setProperty('--header-bg', t.mode === 'light' ? 'rgba(255,255,255,0.85)' : 'rgba(15,16,26,0.85)');
  root.setProperty('--shadow', t.mode === 'light' ? 'rgba(15,23,42,0.12)' : 'rgba(155,109,255,0.22)');
  root.setProperty('--hero-glow', t.glow || t.bg);

  activeThemePill.textContent = `${t.id} (${t.mode})`;
  activeThemeName.textContent = t.label;
  activeThemeDesc.textContent = t.desc;
  themeCliCmd.textContent = `kaidy -theme ${t.id}`;
  quickModeBtn.textContent = t.mode === 'light' ? '☀ Light' : '☾ Dark';
  quickModeBtn.title = t.mode === 'light' ? 'Currently Light — click for Dark mode' : 'Currently Dark — click for Light mode';

  document.querySelectorAll('.swatch').forEach((el) => {
    el.classList.toggle('selected', el.dataset.themeId === t.id);
  });
  try { localStorage.setItem('kaidy-site-theme', t.id); } catch {}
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
    btn.innerHTML = `<span>${t.label}</span><span class="swatch-tag">${t.mode}</span>`;
    btn.addEventListener('click', () => applyTheme(t));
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
  applyTheme(THEMES.find((t) => t.id === nextId));
});

// Restore saved theme or match OS color scheme
(() => {
  let saved = '';
  try { saved = localStorage.getItem('kaidy-site-theme') || ''; } catch {}
  const match = THEMES.find((t) => t.id === saved);
  if (match) {
    applyTheme(match);
  } else if (window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches) {
    applyTheme(THEMES.find((t) => t.id === 'mint'));
  } else {
    applyTheme(THEMES[0]);
  }
  renderThemes();
})();

// Install tabs, OS auto-detection & copy helpers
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

// Move detected OS tab & downloads first on load
(() => {
  const os = detectVisitorOS();
  if (os.label && osPill) {
    osPill.textContent = `Detected: ${os.label}`;
    osPill.hidden = false;
  }
  const matchedTab = installTabsWrap && installTabsWrap.querySelector(`.tab[data-tab="${os.key}"]`);
  if (matchedTab) {
    installTabsWrap.prepend(matchedTab);
  }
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
  try {
    await navigator.clipboard.writeText(text);
    const old = btn.textContent;
    btn.textContent = 'Copied!';
    setTimeout(() => (btn.textContent = old), 1400);
  } catch {
    btn.textContent = 'Select';
    setTimeout(() => (btn.textContent = 'Copy'), 1400);
  }
}
copyBtn.addEventListener('click', () => copyText(copyBtn, cmdEl.textContent));
copyThemeBtn.addEventListener('click', () => copyText(copyThemeBtn, themeCliCmd.textContent));

// Screenshot filter & lightbox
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
  lbImg.src = SHOTS[lbIdx].src;
  lbImg.alt = SHOTS[lbIdx].caption;
  lbCap.textContent = SHOTS[lbIdx].caption;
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
document.addEventListener('keydown', (e) => {
  if (lightbox.hidden) return;
  if (e.key === 'Escape') closeLightbox();
  if (e.key === 'ArrowLeft') showShot(lbIdx - 1);
  if (e.key === 'ArrowRight') showShot(lbIdx + 1);
});

// Live search for keybindings & CLI flags
const refSearch = document.getElementById('ref-search');
refSearch.addEventListener('input', () => {
  const q = refSearch.value.trim().toLowerCase();
  document.querySelectorAll('#keys-list li, #flags-list li').forEach((li) => {
    li.style.display = !q || li.textContent.toLowerCase().includes(q) ? '' : 'none';
  });
});

// Back-to-top button
const backTop = document.getElementById('back-top');
window.addEventListener('scroll', () => {
  backTop.classList.toggle('visible', window.scrollY > 400);
});
backTop.addEventListener('click', () => window.scrollTo({ top: 0, behavior: 'smooth' }));

// Always sync version labels & asset count from the live GitHub Release
fetch('https://api.github.com/repos/v4vytsc-bit/kaidy/releases/latest')
  .then((r) => (r.ok ? r.json() : null))
  .then((d) => {
    if (!d || !d.tag_name) return;
    const tag = d.tag_name;
    const count = Array.isArray(d.assets) && d.assets.length > 0 ? d.assets.length : 9;
    const badge = document.getElementById('version-badge');
    if (badge) badge.textContent = tag;
    const dlBtn = document.getElementById('download-btn');
    if (dlBtn) dlBtn.textContent = `Download ${tag} (${count} files)`;
    const tuiVer = document.getElementById('tui-ver');
    if (tuiVer) tuiVer.textContent = `${tag} · sub · best`;
    const note = document.getElementById('live-release-note');
    if (note) note.textContent = `· Latest live: ${tag} (${count} files)`;
  })
  .catch(() => {});
