#!/usr/bin/env bash
# Fill in the Homebrew formula and cask templates for a release.
#   scripts/homebrew.sh <version, e.g. 0.3.0> <SHA256SUMS file> <output folder>
# Writes <out>/Formula/sqlgarden.rb and <out>/Casks/sql-garden.rb.
set -euo pipefail

version="${1#v}"
sums="$2"
out="$3"

sha() {
  local s
  s=$(awk -v f="$1" '$2 == f || $2 == "*"f { print $1 }' "$sums")
  if [[ ! "$s" =~ ^[0-9a-f]{64}$ ]]; then
    echo "homebrew.sh: no checksum for $1 in $sums" >&2
    exit 1
  fi
  echo "$s"
}

if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "homebrew.sh: version must look like 1.2.3, got '$1'" >&2
  exit 1
fi

# Look every checksum up first: a failure inside $(...) in an argument
# wouldn't stop the script.
sha_macos=$(sha sqlgarden-macos-universal.zip)
sha_linux=$(sha sqlgarden-linux-amd64.tar.gz)
sha_app=$(sha sql.garden-macos-universal.zip)

here="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$out/Formula" "$out/Casks"
sed -e "s/@VERSION@/$version/g" -e "s/@SHA_MACOS@/$sha_macos/" -e "s/@SHA_LINUX@/$sha_linux/" \
    "$here/packaging/homebrew/sqlgarden.rb" > "$out/Formula/sqlgarden.rb"
sed -e "s/@VERSION@/$version/g" -e "s/@SHA_APP@/$sha_app/" \
    "$here/packaging/homebrew/sql-garden.rb" > "$out/Casks/sql-garden.rb"
echo "wrote $out/Formula/sqlgarden.rb and $out/Casks/sql-garden.rb for $version"
