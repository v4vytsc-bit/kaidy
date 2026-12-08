#!/usr/bin/env bash
set -euo pipefail

removed=0
for path in "${HOME}/.local/bin/kaidy" "/usr/local/bin/kaidy" "/usr/bin/kaidy"; do
  if [[ -f "$path" ]]; then
    if [[ -w "$(dirname "$path")" ]]; then
      rm -f "$path"
    else
      sudo rm -f "$path"
    fi
    echo "Removed $path"
    removed=1
  fi
done

if [[ "$removed" -eq 0 ]]; then
  echo "No installed kaidy binary found."
else
  echo "Kaidy uninstalled. (Your config & history in ~/.config/kaidy and ~/.local/share/kaidy were kept.)"
fi
