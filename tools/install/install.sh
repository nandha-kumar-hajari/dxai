#!/bin/sh
# Installs dxai into ~/.local/bin, or into $DXAI_INSTALL_DIR.
#   curl -fsSL https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.sh | sh
# The download is compared with the release's list of checksums. Later updates
# through "dxai update" also check the release's signature.
set -eu

main() {
  base="${DXAI_RELEASE_URL:-https://github.com/nandha-kumar-hajari/dxai/releases/latest/download}"
  dir="${DXAI_INSTALL_DIR:-$HOME/.local/bin}"

  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "this script is for macOS and Linux" ;;
  esac
  case "$(uname -m)" in
    arm64 | aarch64) arch=arm64 ;;
    x86_64 | amd64) arch=amd64 ;;
    *) fail "there is no dxai for $(uname -m)" ;;
  esac
  # A terminal under Rosetta says x86_64 on an Apple chip.
  if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then arch=arm64; fi

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  get SHA256SUMS
  line=$(grep -E "^[0-9a-f]{64}  dxai_[0-9a-z.-]+_${os}_${arch}\.tar\.gz\$" "$tmp/SHA256SUMS") || fail "the release has no program for $os $arch"
  want=${line%% *}
  name=${line##* }
  get "$name"
  if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$name"); else got=$(shasum -a 256 "$tmp/$name"); fi
  [ "${got%% *}" = "$want" ] || fail "the download does not match its checksum"

  tar -xzf "$tmp/$name" -C "$tmp" dxai
  mkdir -p "$dir"
  # Move into place, so a running dxai is not cut off.
  cp "$tmp/dxai" "$dir/.dxai.new"
  chmod 755 "$dir/.dxai.new"
  mv -f "$dir/.dxai.new" "$dir/dxai"
  echo "Installed $("$dir/dxai" version) in $dir"
  case ":$PATH:" in
    *":$dir:"*) echo "Start with: dxai" ;;
    *) echo "Add $dir to your PATH, then start with: dxai" ;;
  esac
}

get() { curl -fsSL --proto '=https,http' --retry 3 -o "$tmp/$1" "$base/$1" || fail "could not download $1"; }
fail() { echo "dxai: $1" >&2; exit 1; }

# Everything runs from here, so a download cut short does nothing.
main
