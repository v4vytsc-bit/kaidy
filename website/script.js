// 1:1 palette sync with internal/theme/theme.go (all 18 built-in presets),
// tuned with accessible WCAG AA+ muted ink and harmonized color-theory tokens.
const THEMES = [
  // Dark (9)
  { id: 'kaidy', mode: 'dark', bg: '#11121a', surface: '#171826', s2: '#1f2133', border: '#44475a', text: '#f8f8f2', muted: '#9aa0bd', accent: '#9b6dff', accent2: '#ff6699', accentFg: '#11121a', code: '#0d0e15' },
  { id: 'nord', mode: 'dark', bg: '#222730', surface: '#2e3440', s2: '#3b4252', border: '#4c566a', text: '#eceff4', muted: '#9fb0cc', accent: '#88c0d0', accent2: '#8fbcbb', accentFg: '#222730', code: '#1c2028' },
  { id: 'catppuccin', mode: 'dark', bg: '#181825', surface: '#1e1e2e', s2: '#313244', border: '#45475a', text: '#cdd6f4', muted: '#9ca2bc', accent: '#cba6f7', accent2: '#f5c2e7', accentFg: '#1e1e2e', code: '#11111b' },
  { id: 'tokyo-night', mode: 'dark', bg: '#15161f', surface: '#1a1b26', s2: '#24283b', border: '#414868', text: '#c0caf5', muted: '#9199c0', accent: '#7aa2f7', accent2: '#bb9af7', accentFg: '#15161f', code: '#111219' },
  { id: 'dracula', mode: 'dark', bg: '#1e1f29', surface: '#282a36', s2: '#343746', border: '#4b4e63', text: '#f8f8f2', muted: '#9ba6d6', accent: '#bd93f9', accent2: '#ff79c6', accentFg: '#1e1f29', code: '#171820' },
  { id: 'gruvbox', mode: 'dark', bg: '#1d2021', surface: '#282828', s2: '#3c3836', border: '#504945', text: '#ebdbb2', muted: '#bdae93', accent: '#fe8019', accent2: '#fabd2f', accentFg: '#1d2021', code: '#17191a' },
  { id: 'rose-pine', mode: 'dark', bg: '#191724', surface: '#1f1d2e', s2: '#26233a', border: '#403d52', text: '#e0def4', muted: '#a4a0bd', accent: '#c4a7e7', accent2: '#ebbcba', accentFg: '#191724', code: '#13111d' },
  { id: 'kanagawa', mode: 'dark', bg: '#16161d', surface: '#1f1f28', s2: '#2a2a37', border: '#3e3e52', text: '#dcd7ba', muted: '#a19e8f', accent: '#7e9cd8', accent2: '#957fb8', accentFg: '#16161d', code: '#121217' },
  { id: 'monokai', mode: 'dark', bg: '#211e22', surface: '#2d2a2e', s2: '#3a363b', border: '#4e4a50', text: '#fcfcfa', muted: '#abaaab', accent: '#ffd866', accent2: '#ff6188', accentFg: '#211e22', code: '#1a181b' },
  // Light (9)
  { id: 'mint', mode: 'light', bg: '#f0fdfa', surface: '#ffffff', s2: '#ddf1ec', border: '#b6d6cf', text: '#16332d', muted: '#4b6e66', accent: '#0d9488', accent2: '#059669', accentFg: '#f0fdfa', code: '#e5f6f2' },
  { id: 'latte', mode: 'light', bg: '#eff1f5', surface: '#ffffff', s2: '#dce0e8', border: '#bcc0cc', text: '#3b3e54', muted: '#5c5f77', accent: '#1e66f5', accent2: '#ea76cb', accentFg: '#eff1f5', code: '#e6e9ef' },
  { id: 'daylight', mode: 'light', bg: '#f8fafc', surface: '#ffffff', s2: '#e9eef5', border: '#cbd5e1', text: '#18212f', muted: '#4e5b6e', accent: '#2563eb', accent2: '#db2777', accentFg: '#f8fafc', code: '#eef2f6' },
  { id: 'paper', mode: 'light', bg: '#fdf6ec', surface: '#fffcf7', s2: '#eee3d2', border: '#d6c5ad', text: '#3b2d1d', muted: '#6e5a45', accent: '#b45309', accent2: '#c2410c', accentFg: '#fdf6ec', code: '#f4eadb' },
  { id: 'sakura', mode: 'light', bg: '#fff5f9', surface: '#ffffff', s2: '#f7e4ed', border: '#e5c5d4', text: '#422332', muted: '#755364', accent: '#db2777', accent2: '#ec4899', accentFg: '#fff5f9', code: '#fbe9f1' },
  { id: 'lavender', mode: 'light', bg: '#f5f3ff', surface: '#ffffff', s2: '#e7e2f8', border: '#cfc8ee', text: '#282342', muted: '#59537a', accent: '#7c3aed', accent2: '#a855f7', accentFg: '#f5f3ff', code: '#ede9fb' },
  { id: 'nord-light', mode: 'light', bg: '#eceff4', surface: '#f9fbfd', s2: '#e1e7f0', border: '#c9d2e0', text: '#262b36', muted: '#4c566a', accent: '#5e81ac', accent2: '#4c93a8', accentFg: '#eceff4', code: '#e3e8f1' },
  { id: 'solarized-light', mode: 'light', bg: '#fdf6e3', surface: '#fffcf2', s2: '#eee8d5', border: '#d3cbb7', text: '#3d5157', muted: '#657b83', accent: '#268bd2', accent2: '#d33682', accentFg: '#fdf6e3', code: '#f4ecd6' },
  { id: 'peach', mode: 'light', bg: '#fff7f2', surface: '#ffffff', s2: '#f8e6dc', border: '#e8cbbd', text: '#3d2217', muted: '#735344', accent: '#ea580c', accent2: '#e11d48', accentFg: '#fff7f2', code: '#fbede4' },
];

const INSTALL_COMMANDS = {
  linux: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs to <code>~/.local/bin/kaidy</code>. Works with <code>mpv</code> or <code>vlc</code>.',
    dlLabel: 'Download AppImage',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-linux-x86_64.AppImage'
  },
  macos: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Universal Apple Silicon &amp; Intel build. Works with <code>mpv</code> or <code>IINA</code>.',
    dlLabel: 'Download .dmg',
    dlUrl: 'https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-macos-universal.dmg'
  },
  win: {
    cmd: '$dir="$env:LOCALAPPDATA\\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"',
    hint: 'Or grab the Windows installer (bundles <code>mpv</code>).',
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
  { src: GH_SHOT_BASE + 'browse.png', fallback: './assets/screenshots/browse.png?v=2', caption: 'Watch — Trending auto-load, Sub/Dub lists & inline covers' },
  { src: GH_SHOT_BASE + 'library.png', fallback: './assets/screenshots/library.png?v=2', caption: 'Library — AniList & MAL sync, scores & related sequels' },
  { src: GH_SHOT_BASE + 'downloads.png', fallback: './assets/screenshots/downloads.png?v=2', caption: 'Downloads — MP4 & HLS queue with ffmpeg remux' },
  { src: GH_SHOT_BASE + 'settings.png', fallback: './assets/screenshots/settings.png?v=2', caption: 'Settings — 39 options, sources, keybindings & Discord RPC' },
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
  root.setProperty('--header-bg', t.surface + 'cc');
  root.setProperty('--shadow', t.mode === 'light' ? 'rgba(15,23,42,0.09)' : 'rgba(0,0,0,0.42)');
  root.setProperty('--mode-alpha', t.mode === 'light' ? '0.11' : '0.15');

  const metaTheme = document.getElementById('meta-theme-color');
  if (metaTheme) metaTheme.setAttribute('content', t.bg);

  if (activeThemePill) activeThemePill.textContent = t.id;
  if (activeThemeName) activeThemeName.textContent = t.id;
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
    btn.style.setProperty('--sw-bg', t.surface);
    btn.style.setProperty('--sw-fg', t.text);
    btn.style.setProperty('--sw-border', t.border);
    btn.style.setProperty('--sw-accent', t.accent);
    btn.innerHTML = `<span>${t.id}</span><span class="swatch-dots" aria-hidden="true"><i style="background:${t.bg};border:1px solid ${t.border}"></i><i style="background:${t.accent}"></i><i style="background:${t.accent2}"></i></span>`;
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
  const nextId = currentTheme.mode === 'light' ? 'kaidy' : 'mint';
  applyTheme(THEMES.find((t) => t.id === nextId), true);
});

(() => {
  try { localStorage.removeItem('kaidy-site-theme'); } catch {}
  const normalizeThemeId = (v) => (v === 'kaizen' ? 'kaidy' : v);
  let paramTheme = '';
  try { paramTheme = normalizeThemeId((new URLSearchParams(window.location.search).get('theme') || '').trim().toLowerCase()); } catch {}
  let saved = '';
  try { saved = normalizeThemeId(localStorage.getItem('kaidy-site-theme-manual') || ''); } catch {}
  const match = THEMES.find((t) => t.id === paramTheme) || THEMES.find((t) => t.id === saved);
  if (match) {
    applyTheme(match, false);
  } else {
    applyTheme(systemDefaultTheme(), false);
  }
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

const installTabsWrap = document.getElementById('install-tabs');
const cmdEl = document.querySelector('#install-cmd code');
const hintEl = document.querySelector('#install-hint');
const osDirectDl = document.getElementById('os-direct-dl');
const osPill = document.getElementById('os-detected-pill');
const copyBtn = document.querySelector('#copy-btn');
const copyThemeBtn = document.querySelector('#copy-theme-btn');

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
    osPill.textContent = `Detected · ${os.label}`;
    osPill.hidden = false;
  }
  const matchedTab = installTabsWrap && installTabsWrap.querySelector(`.tab[data-tab="${os.key}"]`);
  if (matchedTab) installTabsWrap.prepend(matchedTab);
  const dlGrid = document.getElementById('dl-grid');
  if (dlGrid && os.label) {
    const matched = Array.from(dlGrid.querySelectorAll(`.dl-item[data-os="${os.key}"]`));
    const primary = matched.find((el) => el.dataset.primary === 'true') || matched[0];
    const ordered = primary ? [primary, ...matched.filter((el) => el !== primary)] : matched;
    ordered.reverse().forEach((card) => dlGrid.prepend(card));
    if (primary) {
      primary.classList.add('recommended');
      const strong = primary.querySelector('strong');
      if (strong && !primary.querySelector('.rec-badge')) {
        const head = document.createElement('div');
        head.className = 'dl-item-head';
        strong.replaceWith(head);
        head.appendChild(strong);
        const badge = document.createElement('span');
        badge.className = 'rec-badge';
        badge.textContent = 'Best for ' + os.label;
        head.appendChild(badge);
      }
    }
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
    btn.textContent = 'Copied ✓';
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
const refGrid = document.querySelector('.ref-grid');
const refEmpty = document.getElementById('ref-empty');
refSearch.addEventListener('input', () => {
  const q = refSearch.value.trim().toLowerCase();
  let visiblePanels = 0;
  document.querySelectorAll('.ref-panel').forEach((panel) => {
    let matches = 0;
    panel.querySelectorAll('li').forEach((li) => {
      const ok = !q || li.textContent.toLowerCase().includes(q);
      li.style.display = ok ? '' : 'none';
      if (ok) matches++;
    });
    panel.hidden = Boolean(q) && matches === 0;
    if (!panel.hidden) visiblePanels++;
  });
  if (refGrid) refGrid.classList.toggle('single-result', visiblePanels === 1);
  if (refEmpty) refEmpty.hidden = visiblePanels > 0;
});

const backTop = document.getElementById('back-top');
const navMap = new Map();
document.querySelectorAll('.nav-links a[href^="#"]').forEach((a) => {
  navMap.set(a.getAttribute('href').slice(1), a);
});
const navSections = Array.from(document.querySelectorAll('main section[id]'));

function updateScrollSpy() {
  backTop.classList.toggle('visible', window.scrollY > 400);
  const firstSec = navSections[0];
  const heroCutoff = firstSec ? Math.max(220, firstSec.offsetTop - 220) : 260;
  if (window.scrollY < heroCutoff) {
    navMap.forEach((link) => link.classList.remove('active'));
    return;
  }
  const probeY = window.scrollY + window.innerHeight * 0.35;
  let activeId = '';
  for (const sec of navSections) {
    if (sec.offsetTop <= probeY) activeId = sec.id;
  }
  navMap.forEach((link, id) => link.classList.toggle('active', id === activeId));
}

window.addEventListener('scroll', updateScrollSpy, { passive: true });
window.addEventListener('resize', updateScrollSpy, { passive: true });
updateScrollSpy();
backTop.addEventListener('click', () => window.scrollTo({ top: 0, behavior: 'smooth' }));
const brandTop = document.querySelector('.brand[href="#top"]');
if (brandTop) {
  brandTop.addEventListener('click', (e) => {
    e.preventDefault();
    window.scrollTo({ top: 0, behavior: 'smooth' });
    try { window.history.replaceState(null, '', window.location.pathname + window.location.search); } catch {}
  });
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
