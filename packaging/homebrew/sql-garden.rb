# Homebrew cask template for the sql.garden desktop app. The Homebrew workflow
# (.github/workflows/homebrew.yml) fills in the version and checksum when a
# release is published and pushes it to github.com/immannino/homebrew-tap as
# Casks/sql-garden.rb. Users then run:
#   brew install --cask immannino/tap/sql-garden
cask "sql-garden" do
  version "@VERSION@"
  sha256 "@SHA_APP@"

  url "https://github.com/immannino/sql.garden/releases/download/v#{version}/sql.garden-macos-universal.zip"
  name "sql.garden"
  desc "Infinite canvas for querying and charting data with DuckDB"
  homepage "https://sql.garden"

  # The app updates itself (Install and Restart), so brew upgrade leaves it to
  # the app.
  auto_updates true
  depends_on macos: ">= :ventura"

  app "sql.garden.app"

  caveats <<~EOS
    For the sqlgarden command-line tool, choose sql.garden > Install Command
    Line Tool… in the app, or install the formula:
      brew install immannino/tap/sqlgarden
  EOS

  zap trash: [
    "~/Library/Application Support/sql.garden",
    "~/Library/Preferences/com.wails.sql-garden.plist",
    "~/Library/Saved Application State/com.wails.sql-garden.savedState",
  ]
end
