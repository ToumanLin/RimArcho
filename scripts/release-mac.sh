#!/bin/sh
# Builds the macOS release (17 §5) on an Apple-silicon Mac: RimArcho.app with the window
# (RimArcho, Wails through cgo, so it cannot be cross-built from Windows) and archo in
# Contents/MacOS, README, CHANGELOG, LICENSE, skills/ and Archo Monitor in
# Contents/Resources, ad-hoc signed (codesign -s -; no Developer ID, not notarized), then
# dist/archo-<version>-darwin-arm64.zip (RimArcho.app at its top) and its .sha256.
#
#   sh scripts/release-mac.sh 1.2.0 --monitor <dir>      # Monitor from the Windows build
#   sh scripts/release-mac.sh 1.2.0 --monitor <archo-1.2.0-windows-amd64.zip>
#   sh scripts/release-mac.sh dev --no-monitor            # a development bundle, no Monitor
#
# Archo Monitor is built on Windows (monitor/build.ps1, signed there by SignPath with the
# rest of the Windows ZIP); --monitor takes its folder (monitor/ArchoMonitor of the staged
# Windows release) or the Windows ZIP itself. -o sets the output folder (default dist).
# release.ps1 -MacApp takes the zip this writes; the script never publishes.
set -eu
cd "$(dirname "$0")/.."
usage() { echo "usage: release-mac.sh <version|dev> (--monitor <dir|windows zip> | --no-monitor) [-o <dir>]" >&2; exit 2; }
[ $# -ge 1 ] || usage
VERSION=$1; shift
MONITOR=""; NOMONITOR=""; OUT=dist
while [ $# -gt 0 ]; do
	case $1 in
	--monitor) MONITOR=${2:?}; shift 2 ;;
	--no-monitor) NOMONITOR=1; shift ;;
	-o) OUT=${2:?}; shift 2 ;;
	*) usage ;;
	esac
done
[ -n "$MONITOR" ] || [ -n "$NOMONITOR" ] || usage
if [ "$VERSION" != dev ] && ! echo "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'; then
	echo "version must look like 1.2.3 or 1.2.3-rc1" >&2; exit 2
fi
[ "$(uname -s)-$(uname -m)" = "Darwin-arm64" ] || { echo "build on an Apple-silicon Mac" >&2; exit 1; }
for t in go codesign ditto shasum git; do command -v $t >/dev/null || { echo "$t not found" >&2; exit 1; }; done

commit=$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
[ -z "$(git status --porcelain 2>/dev/null)" ] || commit="$commit-dirty"
date=$(date -u +%F)
name="archo-$VERSION-darwin-arm64"
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
stage="$OUT/$name"
app="$stage/RimArcho.app"
rm -rf "$stage" "$OUT/$name.zip" "$OUT/$name.zip.sha256"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

# Go's own floor is macOS 13; the cgo parts are built for it too (LSMinimumSystemVersion).
export MACOSX_DEPLOYMENT_TARGET=13.0 GOOS=darwin GOARCH=arm64
pkg=github.com/ToumanLin/RimArcho/internal/buildinfo
ldflags="-s -w -X $pkg.Version=$VERSION -X $pkg.Commit=$commit -X $pkg.Date=$date"
echo "go build archo ($VERSION, $commit, $date)"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "$ldflags" -o "$app/Contents/MacOS/archo" ./cmd/archo
echo "go build RimArcho (window, cgo)"
CGO_ENABLED=1 CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0" \
	go build -trimpath -buildvcs=false -ldflags "$ldflags -X $pkg.GUI=1" -o "$app/Contents/MacOS/RimArcho" ./cmd/archo
unset GOOS GOARCH
go run ./scripts/macapp -version "$VERSION" -app "$app"

res="$app/Contents/Resources"
cp README.md README.zh-CN.md CHANGELOG.md LICENSE "$res/"
git ls-files skills | while read -r f; do mkdir -p "$res/$(dirname "$f")"; cp "$f" "$res/$f"; done
[ -d "$res/skills" ] || { echo "git ls-files skills found nothing" >&2; exit 1; }
go run ./scripts/readmelinks -dir "$res" -version "$VERSION"
if [ -n "$MONITOR" ]; then
	mkdir -p "$res/monitor"
	case $MONITOR in
	*.zip)
		tmp=$(mktemp -d)
		ditto -x -k "$MONITOR" "$tmp"
		src=$(find "$tmp" -type d -path '*monitor/ArchoMonitor' | head -1)
		[ -n "$src" ] || { echo "$MONITOR has no monitor/ArchoMonitor" >&2; exit 1; }
		cp -R "$src" "$res/monitor/ArchoMonitor"
		rm -rf "$tmp" ;;
	*) cp -R "$MONITOR" "$res/monitor/ArchoMonitor" ;;
	esac
	[ -f "$res/monitor/ArchoMonitor/About/About.xml" ] || { echo "Archo Monitor has no About/About.xml" >&2; exit 1; }
else
	echo "no Monitor (--no-monitor): a development bundle only"
fi

# Ad-hoc signatures: archo first (nested code), then the bundle, which seals Contents.
# Apple silicon runs only signed code; without a Developer ID, Gatekeeper asks once
# before the first start of a downloaded copy (right-click › Open).
codesign --force -s - --identifier io.github.toumanlin.rimarcho.archo "$app/Contents/MacOS/archo"
codesign --force -s - "$app"
codesign --verify --strict --deep "$app"

# The zip holds RimArcho.app alone, without extended attributes or AppleDouble files,
# which RimArcho's own update would refuse (selfupdate.ExtractMac).
(cd "$stage" && ditto -c -k --norsrc --noextattr --noqtn --noacl --keepParent RimArcho.app "$OUT/$name.zip")
(cd "$OUT" && shasum -a 256 "$name.zip" | sed 's/ \*/  /' >"$name.zip.sha256")

# A built program never runs against the player's real data folder (17 §4).
home=$(mktemp -d)
built=$(RIMARCHO_HOME="$home" "$app/Contents/MacOS/archo" version | head -1)
rm -rf "$home"
echo "$built"
case $built in "archo $VERSION ("*) ;; *) echo "the built archo says '$built', not $VERSION" >&2; exit 1 ;; esac
ls -l "$OUT/$name.zip"
cat "$OUT/$name.zip.sha256"
case $commit in *-dirty) echo "warning: built from a dirty tree; publish-github.ps1 refuses it. Commit and rebuild." ;; esac
