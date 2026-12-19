#!/usr/bin/env bash
# Builds the "full" ged: one binary that also carries Python, Node.js and
# the language servers, so every language works out of the box.
#
#   scripts/bundle.sh <goos> <goarch> [version] [out-file]
#
# Needs: go, node + npm (any recent version, only to fetch the npm packages),
# curl, tar, unzip. Cross-building works: the npm packages are fetched for
# the target with npm's --os/--cpu.
set -euo pipefail

GOOS_T=${1:?goos}
GOARCH_T=${2:?goarch}
VERSION=${3:-dev}
EXT=""
[ "$GOOS_T" = windows ] && EXT=".exe"
OUT=${4:-dist/ged-full_${VERSION}_${GOOS_T}_${GOARCH_T}${EXT}}
mkdir -p "$(dirname "$OUT")"
OUT="$(cd "$(dirname "$OUT")" && pwd)/$(basename "$OUT")"

# Pinned runtimes. Language servers take their latest release, as ged's own
# installer does.
NODE_VERSION=${NODE_VERSION:-v26.15.1}
PYTHON_VERSION=${PYTHON_VERSION:-3.14.11}
PYTHON_BUILD=${PYTHON_BUILD:-20261215}
NPM_PACKAGES=(
  @typescript/native-preview
  # The fallback TypeScript server, for projects tsgo does not handle yet.
  typescript-language-server
  basedpyright
  vscode-langservers-extracted
  yaml-language-server
  bash-language-server
  @tailwindcss/language-server
)
# Taken as given. TypeScript 7 has no tsserver, which the fallback needs.
NPM_PINNED=(typescript@6)

REPO=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
STAGE="$WORK/stage"
DL="$WORK/dl"
mkdir -p "$STAGE/bin" "$DL"

case "$GOOS_T/$GOARCH_T" in
  linux/amd64)   NODE_PLAT=linux-x64;    NODE_EXT=tar.gz; PY_TRIPLE=x86_64-unknown-linux-gnu;   NPM_OS=linux;  NPM_CPU=x64;   MARKSMAN=marksman-linux-x64;   RUFF=ruff-x86_64-unknown-linux-musl.tar.gz; SHELLCHECK=linux.x86_64.tar.xz ;;
  linux/arm64)   NODE_PLAT=linux-arm64;  NODE_EXT=tar.gz; PY_TRIPLE=aarch64-unknown-linux-gnu;  NPM_OS=linux;  NPM_CPU=arm64; MARKSMAN=marksman-linux-arm64; RUFF=ruff-aarch64-unknown-linux-musl.tar.gz; SHELLCHECK=linux.aarch64.tar.xz ;;
  darwin/amd64)  NODE_PLAT=darwin-x64;   NODE_EXT=tar.gz; PY_TRIPLE=x86_64-apple-darwin;        NPM_OS=darwin; NPM_CPU=x64;   MARKSMAN=marksman-macos;       RUFF=ruff-x86_64-apple-darwin.tar.gz; SHELLCHECK=darwin.x86_64.tar.xz ;;
  darwin/arm64)  NODE_PLAT=darwin-arm64; NODE_EXT=tar.gz; PY_TRIPLE=aarch64-apple-darwin;       NPM_OS=darwin; NPM_CPU=arm64; MARKSMAN=marksman-macos;       RUFF=ruff-aarch64-apple-darwin.tar.gz; SHELLCHECK=darwin.aarch64.tar.xz ;;
  windows/amd64) NODE_PLAT=win-x64;      NODE_EXT=zip;    PY_TRIPLE=x86_64-pc-windows-msvc;     NPM_OS=win32;  NPM_CPU=x64;   MARKSMAN=marksman.exe;         RUFF=ruff-x86_64-pc-windows-msvc.zip; SHELLCHECK=zip ;;
  # marksman has no arm64 Windows build; Windows on Arm runs the x64 one.
  windows/arm64) NODE_PLAT=win-arm64;    NODE_EXT=zip;    PY_TRIPLE=aarch64-pc-windows-msvc;    NPM_OS=win32;  NPM_CPU=arm64; MARKSMAN=marksman.exe;         RUFF=ruff-aarch64-pc-windows-msvc.zip; SHELLCHECK=zip ;;
  *) echo "unsupported target $GOOS_T/$GOARCH_T" >&2; exit 1 ;;
esac

fetch() { echo "  fetch $1" >&2; curl -fsSL --retry 4 -o "$2" "$1"; }

echo "== Node.js $NODE_VERSION ($NODE_PLAT)"
fetch "https://nodejs.org/dist/$NODE_VERSION/node-$NODE_VERSION-$NODE_PLAT.$NODE_EXT" "$DL/node.$NODE_EXT"
if [ "$NODE_EXT" = zip ]; then
  unzip -q "$DL/node.zip" -d "$WORK"
else
  tar -xzf "$DL/node.tar.gz" -C "$WORK"
fi
mv "$WORK/node-$NODE_VERSION-$NODE_PLAT" "$STAGE/node"
# Headers and docs are only for building native addons.
rm -rf "$STAGE/node/include" "$STAGE/node/share" "$STAGE/node/"*.md

echo "== Python $PYTHON_VERSION ($PY_TRIPLE)"
fetch "https://github.com/astral-sh/python-build-standalone/releases/download/$PYTHON_BUILD/cpython-$PYTHON_VERSION+$PYTHON_BUILD-$PY_TRIPLE-install_only_stripped.tar.gz" "$DL/python.tar.gz"
tar -xzf "$DL/python.tar.gz" -C "$STAGE" # makes python/
if [ "$GOOS_T" != windows ]; then
  [ -e "$STAGE/python/bin/python" ] || ln -s python3 "$STAGE/python/bin/python"
  [ -e "$STAGE/python/bin/pip" ] || ln -s pip3 "$STAGE/python/bin/pip"
fi
# Tests and the Tk GUI kit are a third of the size and unused by an editor.
find "$STAGE/python" -type d \( -name test -o -name tests -o -name idlelib -o -name turtledemo \) -path '*/lib*/python3*/*' -prune -exec rm -rf {} + 2>/dev/null || true

echo "== language servers (npm, $NPM_OS-$NPM_CPU)"
mkdir -p "$STAGE/servers"
(cd "$STAGE/servers" && npm install --prefix . --os="$NPM_OS" --cpu="$NPM_CPU" \
  --ignore-scripts --omit=dev --no-audit --no-fund --no-package-lock --loglevel=error \
  "${NPM_PACKAGES[@]/%/@latest}" "${NPM_PINNED[@]}")
rm -rf "$STAGE/servers/node_modules/.bin"
# Launchers in bin/ start each server with the bundled node.
node "$REPO/scripts/launchers.mjs" "$STAGE" "$GOOS_T" "${NPM_PACKAGES[@]}"

echo "== gopls"
GOPLS_VERSION=$(go list -m -json golang.org/x/tools/gopls@latest | sed -n 's/.*"Version": "\(.*\)".*/\1/p')
(
  mkdir -p "$WORK/gopls" && cd "$WORK/gopls"
  go mod init bundle >/dev/null 2>&1
  go get "golang.org/x/tools/gopls@$GOPLS_VERSION" >/dev/null 2>&1
  CGO_ENABLED=0 GOOS=$GOOS_T GOARCH=$GOARCH_T go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/gopls$EXT" golang.org/x/tools/gopls
)

echo "== marksman"
fetch "https://github.com/artempyanykh/marksman/releases/latest/download/$MARKSMAN" "$STAGE/bin/marksman$EXT"
chmod +x "$STAGE/bin/marksman$EXT"

echo "== ruff"
RUFF_VERSION=$(curl -fsSL https://pypi.org/pypi/ruff/json | node -p "JSON.parse(require('fs').readFileSync(0)).info.version")
fetch "https://github.com/astral-sh/ruff/releases/download/$RUFF_VERSION/$RUFF" "$DL/$RUFF"
mkdir -p "$WORK/ruff"
case "$RUFF" in
  *.zip) unzip -q "$DL/$RUFF" -d "$WORK/ruff" ;;
  *) tar -xzf "$DL/$RUFF" -C "$WORK/ruff" ;;
esac
find "$WORK/ruff" -type f \( -name ruff -o -name ruff.exe \) -exec cp {} "$STAGE/bin/" \;
chmod +x "$STAGE/bin/ruff$EXT"

echo "== shellcheck"
# Bash problems come from ShellCheck. Windows has an x64 build only.
SHELLCHECK_VERSION=$(curl -fsSL https://pypi.org/pypi/shellcheck-py/json | node -p "JSON.parse(require('fs').readFileSync(0)).info.version.split('.').slice(0,3).join('.')")
fetch "https://github.com/koalaman/shellcheck/releases/download/v$SHELLCHECK_VERSION/shellcheck-v$SHELLCHECK_VERSION.$SHELLCHECK" "$DL/shellcheck.$SHELLCHECK"
mkdir -p "$WORK/shellcheck"
case "$SHELLCHECK" in
  zip) unzip -q "$DL/shellcheck.zip" -d "$WORK/shellcheck" ;;
  *) tar -xJf "$DL/shellcheck.$SHELLCHECK" -C "$WORK/shellcheck" ;;
esac
find "$WORK/shellcheck" -type f \( -name shellcheck -o -name shellcheck.exe \) -exec cp {} "$STAGE/bin/" \;
chmod +x "$STAGE/bin/shellcheck$EXT"

echo "== manifest"
npm_version() { node -p "require('$STAGE/servers/node_modules/$1/package.json').version"; }
{
  echo "python $PYTHON_VERSION"
  echo "node $NODE_VERSION"
  for p in "${NPM_PACKAGES[@]}" "${NPM_PINNED[@]%@*}"; do echo "$p $(npm_version "$p")"; done
  echo "gopls $GOPLS_VERSION"
  echo "marksman latest"
  echo "ruff $RUFF_VERSION"
  echo "shellcheck $SHELLCHECK_VERSION"
  echo "target $GOOS_T/$GOARCH_T"
} > "$WORK/manifest.txt"
cat "$WORK/manifest.txt"

echo "== payload"
tar -czf "$WORK/payload.tar.gz" -C "$STAGE" .
du -h "$WORK/payload.tar.gz"
cp "$WORK/payload.tar.gz" "$WORK/manifest.txt" "$REPO/internal/bundle/"
trap 'rm -rf "$WORK" "$REPO/internal/bundle/payload.tar.gz" "$REPO/internal/bundle/manifest.txt"' EXIT

echo "== ged ($GOOS_T/$GOARCH_T)"
(cd "$REPO" && CGO_ENABLED=0 GOOS=$GOOS_T GOARCH=$GOARCH_T go build -tags bundle -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" -o "$OUT" ./cmd/ged)
ls -lh "$OUT"
