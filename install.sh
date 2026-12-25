#!/usr/bin/env bash
set -euo pipefail

REPO="v4vytsc-bit/kaidy"
BIN_NAME="kaidy"
INSTALL_ICON=0

for arg in "$@"; do
  case "$arg" in
    --icon|--desktop|--start-menu) INSTALL_ICON=1 ;;
  esac
done

info() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mWarning:\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mError:\033[0m %s\n' "$*" >&2; exit 1; }

OS="$(uname -s)"
ARCH="$(uname -m)"

case "$OS" in
  Linux)  PLATFORM="linux" ;;
  Darwin) PLATFORM="macos" ;;
  *)      die "Unsupported OS: $OS (use kaidy-windows-installer.exe on Windows)" ;;
esac

case "$ARCH" in
  x86_64|amd64)  GOARCH_NAME="x86_64" ;;
  arm64|aarch64) GOARCH_NAME="arm64" ;;
  *)             die "Unsupported architecture: $ARCH" ;;
esac

# Choose install directory: prefer ~/.local/bin if already in PATH (no sudo), else /usr/local/bin.
INSTALL_DIR="/usr/local/bin"
USE_SUDO=1
if [[ ":${PATH}:" == *":${HOME}/.local/bin:"* ]]; then
  INSTALL_DIR="${HOME}/.local/bin"
  USE_SUDO=0
elif [[ -w "/usr/local/bin" ]]; then
  USE_SUDO=0
fi

TMP_BIN="$(mktemp -t kaidy.XXXXXX)"
trap 'rm -f "$TMP_BIN"' EXIT

# If run inside a cloned kaidy repository with Go installed, build locally (just like Kaizen's ./install.sh).
if [[ -f "./go.mod" && -f "./cmd/kaidy/main.go" ]] && command -v go >/dev/null 2>&1; then
  VERSION="1.1.20"
  [[ -f "./VERSION.txt" ]] && VERSION="$(tr -d '[:space:]' < ./VERSION.txt)"
  info "Building Kaidy v${VERSION} from local source..."
  go build -ldflags="-X main.version=${VERSION} -s -w" -trimpath -o "$TMP_BIN" ./cmd/kaidy
else
  command -v curl >/dev/null 2>&1 || die "'curl' is required to download Kaidy."
  if [[ "$PLATFORM" == "macos" ]]; then
    ASSET="kaidy-macos-universal"
  else
    ASSET="kaidy-${PLATFORM}-${GOARCH_NAME}"
  fi
  URL="https://github.com/${REPO}/releases/latest/download/${ASSET}"
  info "Downloading ${ASSET}..."
  curl -fsSL "$URL" -o "$TMP_BIN" || die "Download failed (${URL}). If no GitHub Release is published yet, clone the repo and run ./install.sh."
fi

chmod +x "$TMP_BIN"
if [[ "$PLATFORM" == "macos" ]] && command -v xattr >/dev/null 2>&1; then
  xattr -d com.apple.quarantine "$TMP_BIN" 2>/dev/null || true
fi

info "Installing to ${INSTALL_DIR}/${BIN_NAME}..."
if [[ "$USE_SUDO" -eq 1 ]]; then
  sudo mkdir -p "$INSTALL_DIR"
  sudo install -m 755 "$TMP_BIN" "${INSTALL_DIR}/${BIN_NAME}"
else
  mkdir -p "$INSTALL_DIR"
  install -m 755 "$TMP_BIN" "${INSTALL_DIR}/${BIN_NAME}"
fi

if ! command -v mpv >/dev/null 2>&1 && [[ ! -d "/Applications/IINA.app" ]]; then
  warn "mpv was not found. Install mpv (or IINA on macOS) so Kaidy can play episodes."
fi

# Auto-preserve existing Start Menu / App Launcher icon or StartMenuIcon=true setting across updates.
CONF_FILE="${XDG_CONFIG_HOME:-$HOME/.config}/kaidy/kaidy.conf"
if [[ "$INSTALL_ICON" -eq 0 ]]; then
  if [[ -f "${HOME}/.local/share/applications/kaidy.desktop" || -d "${HOME}/Applications/Kaidy.app" ]]; then
    INSTALL_ICON=1
  elif [[ -f "$CONF_FILE" ]] && grep -qiE '^StartMenuIcon[[:space:]]*=[[:space:]]*true([[:space:]]|$)' "$CONF_FILE"; then
    INSTALL_ICON=1
  fi
fi

if [[ "$INSTALL_ICON" -eq 1 ]]; then
  info "Creating App Launcher / Start Menu icon..."
  "${INSTALL_DIR}/${BIN_NAME}" -install-icon || warn "Could not create app launcher icon automatically."
fi

info "Done! Run 'kaidy' to start (or 'kaidy -install-icon' to add it to your App Launcher)."
