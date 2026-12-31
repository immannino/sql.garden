#!/usr/bin/env bash
# Bumps the app version everywhere it is recorded, commits, tags, and pushes
# the tag (which triggers the Release workflow).
set -euo pipefail

VERSION=v0.17.0   # git tag and in-app version (app.go appVersion)
NUM=${VERSION#v} # numeric form required by macOS/Windows metadata

sed -i '' "s/const appVersion = \".*\"/const appVersion = \"$VERSION\"/" app.go
sed -i '' -E "s/^(  version: )\"[^\"]*\"/\1\"$NUM\"/" build/config.yml
perl -0pi -e "s#(<key>CFBundle(?:ShortVersionString|Version)</key>\s*<string>)[^<]*#\${1}$NUM#g" \
  build/darwin/Info.plist build/darwin/Info.dev.plist
sed -i '' -E "s/(\"(file_version|product_version|FileVersion|ProductVersion)\": )\"[^\"]*\"/\1\"$NUM\"/" \
  build/windows/info.json
sed -i '' -E "s/(<assemblyIdentity type=\"win32\" name=\"com\.wails\.sql-garden\" version=)\"[^\"]*\"/\1\"$NUM\"/" \
  build/windows/wails.exe.manifest

git add app.go build/config.yml build/darwin/Info.plist build/darwin/Info.dev.plist \
  build/windows/info.json build/windows/wails.exe.manifest
git commit -m "Bump version to $VERSION"
git tag "$VERSION"
# git push origin main
git push origin "$VERSION"
