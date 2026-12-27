#!/usr/bin/env bash
# Renders card.html for link previews (the site) and GitHub's social preview.
set -euo pipefail
cd "$(dirname "$0")"
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
profile=$(mktemp -d)
trap 'rm -rf "$profile"' EXIT
render() {
  "$CHROME" --headless=new --user-data-dir="$profile" --hide-scrollbars \
    --window-size="$1,$2" --screenshot="$3" "file://$PWD/card.html" 2>/dev/null
}
render 1200 630 "$PWD/../../docs/public/og.png"
render 1280 640 "$PWD/../../.github/social-preview.png"
