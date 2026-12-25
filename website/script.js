const INSTALL_COMMANDS = {
  unix: {
    cmd: 'curl -fsSL https://raw.githubusercontent.com/v4vytsc-bit/kaidy/main/install.sh | bash',
    hint: 'Installs into <code>~/.local/bin/kaidy</code>, checks for <code>mpv</code>/<code>ffmpeg</code>, and updates PATH if needed.'
  },
  win: {
    cmd: '$dir="$env:LOCALAPPDATA\\kaidy"; New-Item -ItemType Directory -Force -Path $dir | Out-Null; Invoke-WebRequest -Uri "https://github.com/v4vytsc-bit/kaidy/releases/latest/download/kaidy-windows-x86_64.exe" -OutFile "$dir\\kaidy.exe"; $p=[Environment]::GetEnvironmentVariable("Path","User"); if ($p -notlike "*$dir*") { [Environment]::SetEnvironmentVariable("Path","$p;$dir","User") }; Write-Host "Installed! Restart your terminal and run: kaidy"',
    hint: 'Or download <code>kaidy-windows-installer.exe</code> below — it bundles <code>mpv</code> automatically.'
  },
  src: {
    cmd: 'git clone https://github.com/v4vytsc-bit/kaidy.git && cd kaidy && go build -ldflags="-X main.version=$(cat VERSION.txt) -s -w" -trimpath -o kaidy ./cmd/kaidy && install -m 755 kaidy ~/.local/bin/kaidy',
    hint: 'All dependencies are vendored inside <code>vendor/</code> so building with Go 1.23+ works offline.'
  },
  nix: {
    cmd: 'nix run github:v4vytsc-bit/kaidy',
    hint: 'Runs Kaidy directly using the included <code>flake.nix</code>.'
  }
};

const tabs = document.querySelectorAll('.tab');
const cmdEl = document.querySelector('#install-cmd code');
const hintEl = document.querySelector('#install-hint');
const copyBtn = document.querySelector('#copy-btn');

tabs.forEach((tab) => {
  tab.addEventListener('click', () => {
    tabs.forEach((t) => t.classList.remove('active'));
    tab.classList.add('active');
    const info = INSTALL_COMMANDS[tab.dataset.tab];
    cmdEl.textContent = info.cmd;
    hintEl.innerHTML = info.hint;
  });
});

copyBtn.addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText(cmdEl.textContent);
    copyBtn.textContent = 'Copied!';
    setTimeout(() => (copyBtn.textContent = 'Copy'), 1500);
  } catch {
    copyBtn.textContent = 'Select & Copy';
    setTimeout(() => (copyBtn.textContent = 'Copy'), 1500);
  }
});
