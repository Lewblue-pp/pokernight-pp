#!/usr/bin/env bash
set -e

APP_NAME="pokernight-pp"
VERSION=${1:-"v0.1.0"}
OUT_DIR="dist"

rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR"

echo "Сборка $APP_NAME $VERSION..."

# Linux (x86_64)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$OUT_DIR/${APP_NAME}-${VERSION}-linux-amd64" .

# Windows (x86_64)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$OUT_DIR/${APP_NAME}-${VERSION}-windows-amd64.exe" .

# macOS Apple Silicon (M1/M2/M3/M4)
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$OUT_DIR/${APP_NAME}-${VERSION}-darwin-arm64" .

# macOS Intel
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$OUT_DIR/${APP_NAME}-${VERSION}-darwin-amd64" .

echo "Готово! Файлы лежат в $OUT_DIR/:"
ls -lh "$OUT_DIR"
