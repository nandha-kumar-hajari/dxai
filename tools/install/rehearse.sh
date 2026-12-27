#!/usr/bin/env bash
# Rehearses a release on this computer: builds two versions with a throwaway
# key, installs the first, updates to the second, then offers bad releases,
# which must all be refused. Works in a temporary copy and touches nothing else.
set -euo pipefail

work=$(mktemp -d)
port=18431
# Windows keeps a folder that a program just used for a moment longer. A left-over
# temporary folder must not fail the rehearsal.
cleanup() {
  code=$?
  kill "$server" 2>/dev/null || true
  wait "$server" 2>/dev/null || true
  rm -rf "$work" 2>/dev/null || true
  exit "$code"
}
trap cleanup EXIT
python=$(command -v python3 || command -v python)

mkdir "$work/src" "$work/www"
git ls-files -z --cached --others --exclude-standard cmd internal tools go.mod go.sum LICENSE | xargs -0 tar -cf - | tar -xf - -C "$work/src"
(cd "$work/www" && exec "$python" -m http.server "$port" --bind 127.0.0.1 >/dev/null 2>&1) &
server=$!

cd "$work/src"
key=$(go run ./tools/release keygen)
perl -pi -e "s#^var base = .*#var base = \"http://127.0.0.1:$port/latest\"#" internal/release/release.go
for v in 9.0.0 9.0.1; do
  go run ./tools/release build "$v" "$work/$v"
  cp tools/install/install.sh tools/install/install.ps1 "$work/$v/"
  DXAI_SIGNING_KEY=$key go run ./tools/release sign "$work/$v"
done

serve() { rm -rf "$work/www/latest"; cp -r "$1" "$work/www/latest"; }
expect() { [ "$("$dxai" version)" = "dxai $1" ] || { echo "FAILED: expected $1, have $("$dxai" version)"; exit 1; }; echo "ok: $2"; }
install() {
  if [ "${OS:-}" = Windows_NT ]; then
    powershell -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w "$1/install.ps1")"
  else
    sh "$1/install.sh"
  fi
}

export DXAI_RELEASE_URL="http://127.0.0.1:$port/latest"
if [ "${OS:-}" = Windows_NT ]; then
  DXAI_HOME=$(cygpath -w "$work/home")
  DXAI_INSTALL_DIR=$(cygpath -w "$work/bin")
  dxai="$work/bin/dxai.exe"
else
  DXAI_HOME="$work/home"
  DXAI_INSTALL_DIR="$work/bin"
  dxai="$work/bin/dxai"
fi
export DXAI_HOME DXAI_INSTALL_DIR
for _ in $(seq 50); do curl -fs "http://127.0.0.1:$port/" >/dev/null && break; sleep 0.2; done

serve "$work/9.0.0"; install "$work/9.0.0"
expect 9.0.0 "installed"
serve "$work/9.0.1"; "$dxai" update
expect 9.0.1 "updated itself"
serve "$work/9.0.0"; "$dxai" update
expect 9.0.1 "ignored an older release"

cp -r "$work/9.0.1" "$work/bad"
for f in "$work"/bad/dxai_*; do echo x >> "$f"; done
serve "$work/bad"
if install "$work/9.0.1"; then echo "FAILED: installed a damaged file"; exit 1; fi
expect 9.0.1 "refused a damaged download"

# A stranger's release: everything matches, but another key signed it.
sed 's/9\.0\.1/9.0.2/' "$work/9.0.1/SHA256SUMS" > "$work/bad/SHA256SUMS"
serve "$work/bad"
if "$dxai" update; then echo "FAILED: accepted a stranger's release"; exit 1; fi
expect 9.0.1 "refused a release signed by someone else"
