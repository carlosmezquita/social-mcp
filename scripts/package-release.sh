#!/usr/bin/env bash
# Run on Linux from a clean checkout. Produces the complete distribution for one CPU.
set -euo pipefail
arch=${1:?Usage: package-release.sh amd64|arm64 OUTPUT_DIRECTORY}
case $arch in amd64|arm64) ;; *) echo 'Expected amd64 or arm64' >&2; exit 2 ;; esac
mkdir -p -- "${2:?Supply an output directory}"
out=$(realpath "$2")
project=$(cd "$(dirname "$0")/.." && pwd)
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cd "$project"
mkdir -p "$stage/social-mcp/bin"
cp -R .env.example README.md LICENSE scripts deployments docs "$stage/social-mcp/"
# Git archives and working trees use executable bits for operational scripts.
chmod 755 "$stage"/social-mcp/scripts/*.sh
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -mod=readonly -buildvcs=false -trimpath \
  -ldflags='-s -w' -o "$stage/social-mcp/bin/social-mcp" ./cmd/server
tar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --mode='u+rwX,go+rX,go-w' \
  -C "$stage" -czf "$out/social-mcp-linux-$arch.tar.gz" social-mcp
