#!/usr/bin/env bash
# Download the matching release. All installation and configuration happens on the host.
set -euo pipefail
version=v0.1.1
url=https://github.com/carlosmezquita/social-mcp/releases/download/$version
[[ $(uname -s) == Linux ]] || { echo 'Run setup on the target Linux server.' >&2; exit 1; }
case $(uname -m) in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo 'Supported processors are AMD64 and ARM64.' >&2; exit 1 ;;
esac
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
archive=social-mcp-linux-$arch.tar.gz
fetch() { curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL --retry 3 "$url/$1" -o "$work/$1"; }
fetch SHA256SUMS
fetch "$archive"
(cd "$work"; awk -v name="$archive" '$2 == name { print; n++ } END { if(n != 1) exit 1 }' SHA256SUMS > selected.sha256
 sha256sum --check --strict selected.sha256)
tar -xzf "$work/$archive" --no-same-owner -C "$work"
if [[ $EUID == 0 ]]; then
  python3 "$work/social-mcp/scripts/guided-setup.py" "$@"
else
  sudo python3 "$work/social-mcp/scripts/guided-setup.py" "$@"
fi
