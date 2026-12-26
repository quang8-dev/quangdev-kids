#!/usr/bin/env bash
# Đóng gói QuangDev Kids thành một file Setup Windows duy nhất.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/workspace/tools/go/bin:$PATH"
mkdir -p dist cmd/setup/payload
cp docs/Huong-dan-QuangDevKids.md cmd/setup/payload/
cp assets/icon.ico cmd/setup/payload/
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o cmd/setup/payload/QuangDevKids.exe .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/QuangDevKids-Setup-v0.8.exe ./cmd/setup
ls -la dist/
