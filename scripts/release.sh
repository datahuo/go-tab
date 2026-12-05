#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="$(tr -d '[:space:]' < VERSION)"
if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
  echo "VERSION 不是有效版本号：$VERSION" >&2
  exit 1
fi

OUTPUT="dist/release/$VERSION"
if [[ -e "$OUTPUT" ]]; then
  echo "发行目录已存在，拒绝覆盖：$OUTPUT" >&2
  exit 1
fi
mkdir -p "$OUTPUT"

if [[ "${GO_TAB_RELEASE_SKIP_FRONTEND:-0}" != "1" ]]; then
  pnpm --dir frontend install --frozen-lockfile
  pnpm --dir frontend run check
  pnpm --dir frontend run check:engines
  pnpm --dir frontend run check:shell
  pnpm --dir frontend run check:boards
  pnpm --dir frontend run build
fi
if [[ ! -f frontend/dist/index.html ]]; then
  echo "缺少 frontend/dist/index.html，请先构建前端" >&2
  exit 1
fi

PLATFORMS="${GO_TAB_RELEASE_PLATFORMS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64}"
ARCHIVES=()
for PLATFORM in $PLATFORMS; do
  if [[ ! "$PLATFORM" =~ ^[a-z0-9]+/[a-z0-9]+$ ]]; then
    echo "无效平台：$PLATFORM" >&2
    exit 1
  fi
  GOOS="${PLATFORM%/*}"
  GOARCH="${PLATFORM#*/}"
  PACKAGE="go-tab_${VERSION}_${GOOS}_${GOARCH}"
  STAGE="$OUTPUT/$PACKAGE"
  BINARY="go-tab"
  if [[ "$GOOS" == "windows" ]]; then
    BINARY="go-tab.exe"
  fi

  echo "构建 $GOOS/$GOARCH"
  mkdir -p "$STAGE/frontend" "$STAGE/schema/http" "$STAGE/docs"
  CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
    -o "$STAGE/$BINARY" ./backend/cmd/server
  cp -R frontend/dist/. "$STAGE/frontend/"
  cp VERSION LICENSE README.md "$STAGE/"
  cp schema/http/go-tab.openapi.yaml "$STAGE/schema/http/"
  cp docs/migration-compatibility.md docs/release-matrix.md docs/retirement-checklist.md docs/pro-module.md "$STAGE/docs/"

  if [[ "$GOOS" == "windows" ]]; then
    ARCHIVE="$OUTPUT/$PACKAGE.zip"
    (cd "$OUTPUT" && zip -qr "$PACKAGE.zip" "$PACKAGE")
  else
    ARCHIVE="$OUTPUT/$PACKAGE.tar.gz"
    tar -C "$OUTPUT" -czf "$ARCHIVE" "$PACKAGE"
  fi
  ARCHIVES+=("$(basename "$ARCHIVE")")
done

(
  cd "$OUTPUT"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${ARCHIVES[@]}" > SHA256SUMS
  else
    shasum -a 256 "${ARCHIVES[@]}" > SHA256SUMS
  fi
)

echo "发行完成：$OUTPUT"
