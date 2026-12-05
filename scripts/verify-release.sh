#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
VERSION="$(tr -d '[:space:]' < VERSION)"
OUTPUT="dist/release/$VERSION"
SMOKE="${GO_TAB_SMOKE_DIR:-$OUTPUT/smoke}"
PORT="${GO_TAB_SMOKE_PORT:-18100}"

[[ -f "$OUTPUT/SHA256SUMS" ]] || { echo "缺少 $OUTPUT/SHA256SUMS" >&2; exit 1; }
[[ ! -e "$SMOKE" ]] || { echo "smoke 目录已存在，拒绝覆盖：$SMOKE" >&2; exit 1; }

(
  cd "$OUTPUT"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c SHA256SUMS
  else
    shasum -a 256 -c SHA256SUMS
  fi
)

while read -r _ ARCHIVE; do
  [[ -n "$ARCHIVE" ]] || continue
  case "$ARCHIVE" in
    *.tar.gz)
      CONTENTS="$(tar -tzf "$OUTPUT/$ARCHIVE")"
      if grep -Eq '(^|/)(\.env([^/]*)?|[^/]+\.(db|sqlite)(-[^/]*)?)$' <<<"$CONTENTS"; then
        echo "归档包含禁止的数据库或环境文件：$ARCHIVE" >&2
        exit 1
      fi
      grep -q '/frontend/index.html$' <<<"$CONTENTS"
      grep -q '/schema/http/go-tab.openapi.yaml$' <<<"$CONTENTS"
      ;;
    *.zip)
      CONTENTS="$(unzip -Z1 "$OUTPUT/$ARCHIVE")"
      if grep -Eq '(^|/)(\.env([^/]*)?|[^/]+\.(db|sqlite)(-[^/]*)?)$' <<<"$CONTENTS"; then
        echo "归档包含禁止的数据库或环境文件：$ARCHIVE" >&2
        exit 1
      fi
      grep -q '/frontend/index.html$' <<<"$CONTENTS"
      grep -q '/schema/http/go-tab.openapi.yaml$' <<<"$CONTENTS"
      ;;
    *)
      echo "未知归档格式：$ARCHIVE" >&2
      exit 1
      ;;
  esac
done < "$OUTPUT/SHA256SUMS"

case "$(uname -s)" in
  Linux) GOOS=linux ;;
  Darwin) GOOS=darwin ;;
  *) echo "当前平台不支持自动 smoke：$(uname -s)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) GOARCH=amd64 ;;
  arm64|aarch64) GOARCH=arm64 ;;
  *) echo "当前架构不支持自动 smoke：$(uname -m)" >&2; exit 1 ;;
esac
ARCHIVE="$OUTPUT/go-tab_${VERSION}_${GOOS}_${GOARCH}.tar.gz"
[[ -f "$ARCHIVE" ]] || { echo "缺少当前平台归档：$ARCHIVE" >&2; exit 1; }

mkdir -p "$SMOKE"
tar -xzf "$ARCHIVE" -C "$SMOKE"
PACKAGE="$SMOKE/go-tab_${VERSION}_${GOOS}_${GOARCH}"
BINARY="$PACKAGE/go-tab"
[[ -x "$BINARY" ]] || { echo "发行二进制不可执行：$BINARY" >&2; exit 1; }
[[ "$("$BINARY" version)" == "go-tab $VERSION" ]] || { echo "发行二进制版本不匹配" >&2; exit 1; }

DB="$SMOKE/go_tab.db"
"$BINARY" migrate -db "$DB" -dry-run
"$BINARY" migrate -db "$DB"
"$BINARY" migrate-content -db "$DB" -package demo-operations
GO_TAB_ADMIN_PASSWORD='release-smoke-password' "$BINARY" bootstrap-admin -db "$DB"

GIN_MODE=release "$BINARY" serve -db "$DB" -frontend "$PACKAGE/frontend" -addr "127.0.0.1:$PORT" >"$SMOKE/server.log" 2>&1 &
SERVER_PID=$!
cleanup() {
  kill "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
}
trap cleanup EXIT

READY=0
for _ in $(seq 1 50); do
  if curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.1
done
[[ "$READY" == "1" ]] || { echo "发行服务未就绪" >&2; exit 1; }
curl -fsS "http://127.0.0.1:$PORT/api/health" | grep -q '"status":"ok"'

LOGIN_JSON="$(curl -fsS -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"release-smoke-password"}' \
  "http://127.0.0.1:$PORT/api/auth/login")"
TOKEN="$(printf '%s' "$LOGIN_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')"
[[ -n "$TOKEN" ]] || { echo "登录响应缺少 token" >&2; exit 1; }
curl -fsS -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:$PORT/api/auth/me" | grep -q '"username":"admin"'
curl -fsS -H "Authorization: Bearer $TOKEN" "http://127.0.0.1:$PORT/api/boards" | grep -q 'demo-operations'

cleanup
trap - EXIT
echo "发行包 smoke 通过：$ARCHIVE"
