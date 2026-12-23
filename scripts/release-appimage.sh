#!/bin/sh
# Builds RimArcho-<version>-x86_64.AppImage (17 §5): the window, rimarcho, with GTK 3 and
# WebKitGTK 4.1 inside, so a player without WebKitGTK downloads it, makes it executable and
# opens the window. Built on Ubuntu 22.04 x86_64, the oldest system supported (17 §1 D4):
# its glibc and WebKitGTK are the floor. CI's linux-gui job builds a development one on every
# push and its linux-appimage job the release one; release.ps1 -AppImage takes that.
#
#   sh scripts/release-appimage.sh 1.2.0 --rimarcho <rimarcho> --monitor <archo-1.2.0-windows-amd64.zip>
#   sh scripts/release-appimage.sh dev --rimarcho ./rimarcho --no-monitor
#
# Needs what it bundles, with pkg-config's files (libgtk-3-dev, libwebkit2gtk-4.1-dev,
# librsvg2-common, glib-networking, the input-method modules ibus-gtk3, fcitx5-frontend-gtk3
# and fcitx-frontend-gtk3), dpkg-dev, patchelf, curl, unzip, readelf, go and sha256sum.
# -o sets the output folder (default dist); --tools a folder for the pinned tools (default
# ~/.cache/rimarcho-appimage).
#
# How it is made, the way Tauri bundles WebKitGTK:
#  1. AppDir/usr/bin holds rimarcho, the install-kind marker "appimage" and Archo Monitor
#     (monitor/ArchoMonitor beside the program, where FindMonitor looks); scripts/appimage
#     writes the desktop entry, the icon and AppRun.
#  2. WebKitGTK's helpers (WebKitWebProcess, WebKitNetworkProcess, the injected bundle) are
#     copied from their compiled-in folder, /usr/lib/x86_64-linux-gnu/webkit2gtk-4.1, to the
#     same path inside the AppDir.
#  3. linuxdeploy with linuxdeploy-plugin-gtk deploys the libraries of rimarcho and the
#     helpers (rpath $ORIGIN-relative), GTK's modules (with the input methods installed here),
#     pixbuf loaders, schemas and the AppRun hook. Its excludelist keeps the system's glibc, libGL/libEGL, Mesa, X11, fontconfig and
#     the GPU drivers out: those always come from the player's system.
#  4. In libwebkit2gtk-4.1.so.0 the helper folder is rewritten, same length, to
#     "././/lib/x86_64-linux-gnu/webkit2gtk-4.1": relative to the working folder, which AppRun
#     sets to $APPDIR/usr before it starts the window. Only that path is rewritten, not every
#     "/usr" as Tauri's sed does.
#  5. appimagetool packs the AppDir with the pinned type-2 runtime (static: needs no libfuse2).
set -eu
cd "$(dirname "$0")/.."
usage() { echo "usage: release-appimage.sh <version|dev> --rimarcho <file> (--monitor <dir|windows zip> | --no-monitor) [-o <dir>] [--tools <dir>]" >&2; exit 2; }
[ $# -ge 1 ] || usage
VERSION=$1; shift
GUI=""; MONITOR=""; NOMONITOR=""; OUT=dist; TOOLS=${XDG_CACHE_HOME:-$HOME/.cache}/rimarcho-appimage
while [ $# -gt 0 ]; do
	case $1 in
	--rimarcho) GUI=${2:?}; shift 2 ;;
	--monitor) MONITOR=${2:?}; shift 2 ;;
	--no-monitor) NOMONITOR=1; shift ;;
	-o) OUT=${2:?}; shift 2 ;;
	--tools) TOOLS=${2:?}; shift 2 ;;
	*) usage ;;
	esac
done
[ -n "$GUI" ] || usage
[ -n "$MONITOR" ] || [ -n "$NOMONITOR" ] || usage
if [ "$VERSION" != dev ] && ! echo "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'; then
	echo "version must look like 1.2.3 or 1.2.3-rc1" >&2; exit 2
fi
[ "$(uname -s)-$(uname -m)" = "Linux-x86_64" ] || { echo "build on Linux x86_64" >&2; exit 1; }
for t in go curl unzip sha256sum sed grep find ldd readelf patchelf; do command -v $t >/dev/null || { echo "$t not found" >&2; exit 1; }; done
head -c 4 "$GUI" | grep -q 'ELF' || { echo "$GUI is not a Linux program" >&2; exit 1; }

# The pinned tools, each checked against its SHA-256.
WEBKIT=/usr/lib/x86_64-linux-gnu/webkit2gtk-4.1
PATCHED=././/lib/x86_64-linux-gnu/webkit2gtk-4.1
fetch() { # name url sha256
	f="$TOOLS/$1"
	if [ ! -f "$f" ] || ! echo "$3  $f" | sha256sum -c --status; then
		curl -fsSL --retry 3 -o "$f.part" "$2"
		echo "$3  $f.part" | sha256sum -c --status || { echo "$1: checksum mismatch ($2)" >&2; rm -f "$f.part"; exit 1; }
		mv "$f.part" "$f"
	fi
	chmod +x "$f"
}
mkdir -p "$TOOLS"
fetch linuxdeploy-x86_64.AppImage https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d
fetch linuxdeploy-plugin-gtk.sh https://raw.githubusercontent.com/linuxdeploy/linuxdeploy-plugin-gtk/3b67a1d1c1b0c8268f57f2bce40fe2d33d409cea/linuxdeploy-plugin-gtk.sh b0f4cbc684a0103a9651f0955b635eaea0096b3a66c0f5a2c2aa337960375171
fetch appimagetool-x86_64.AppImage https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0
fetch runtime-x86_64 https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d

name="RimArcho-$VERSION-x86_64.AppImage"
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
appdir="$work/AppDir"
rm -f "$OUT/$name" "$OUT/$name.sha256"
mkdir -p "$appdir/usr/bin" "$appdir/usr/share/doc/rimarcho"

# 1. The program, its marker, desktop entry, icon, AppRun; Archo Monitor; the licence.
install -m 755 "$GUI" "$appdir/usr/bin/rimarcho"
go run ./scripts/appimage -version "$VERSION" -appdir "$appdir" -apprun "$work/AppRun"
cp README.md LICENSE "$appdir/usr/share/doc/rimarcho/"
go run ./scripts/readmelinks -dir "$appdir/usr/share/doc/rimarcho" -version "$VERSION"
if [ -n "$MONITOR" ]; then
	mkdir -p "$appdir/usr/bin/monitor"
	case $MONITOR in
	*.zip)
		unzip -q "$MONITOR" -d "$work/zip"
		src=$(find "$work/zip" -type d -path '*monitor/ArchoMonitor' | head -1)
		[ -n "$src" ] || { echo "$MONITOR has no monitor/ArchoMonitor" >&2; exit 1; }
		cp -R "$src" "$appdir/usr/bin/monitor/ArchoMonitor" ;;
	*) cp -R "$MONITOR" "$appdir/usr/bin/monitor/ArchoMonitor" ;;
	esac
	[ -f "$appdir/usr/bin/monitor/ArchoMonitor/About/About.xml" ] || { echo "Archo Monitor has no About/About.xml" >&2; exit 1; }
else
	echo "no Monitor (--no-monitor): a development AppImage only"
fi

# 2. WebKitGTK's helpers at their compiled-in path.
for f in WebKitWebProcess WebKitNetworkProcess injected-bundle/libwebkit2gtkinjectedbundle.so; do
	[ -f "$WEBKIT/$f" ] || { echo "$WEBKIT/$f not found: install libwebkit2gtk-4.1-0" >&2; exit 1; }
	mkdir -p "$(dirname "$appdir$WEBKIT/$f")"
	cp "$WEBKIT/$f" "$appdir$WEBKIT/$f"
done

# GLib's TLS module for WebKit's network process; AppRun points GIO_MODULE_DIR here, so the
# system's GIO modules (built for its newer GLib) are not loaded.
tls=/usr/lib/x86_64-linux-gnu/gio/modules/libgiognutls.so
[ -f "$tls" ] || { echo "$tls not found: install glib-networking" >&2; exit 1; }
mkdir -p "$appdir/usr/lib/gio/modules"
cp "$tls" "$appdir/usr/lib/gio/modules/"

# 3. Libraries, GTK's modules and the AppRun hook; --deploy-deps-only gives the helpers an
# rpath into the AppDir too (without it they load the system's WebKitGTK, if any: another
# version than the window's, and the page never loads). The tools run without FUSE.
export APPIMAGE_EXTRACT_AND_RUN=1 ARCH=x86_64 DEPLOY_GTK_VERSION=3
PATH="$TOOLS:$PATH" "$TOOLS/linuxdeploy-x86_64.AppImage" --appdir "$appdir" \
	--executable "$appdir/usr/bin/rimarcho" \
	--deploy-deps-only "$appdir$WEBKIT/WebKitWebProcess" \
	--deploy-deps-only "$appdir$WEBKIT/WebKitNetworkProcess" \
	--deploy-deps-only "$appdir$WEBKIT/injected-bundle/libwebkit2gtkinjectedbundle.so" \
	--deploy-deps-only "$appdir/usr/lib/gio/modules/libgiognutls.so" \
	--desktop-file "$appdir/usr/share/applications/rimarcho.desktop" \
	--icon-file "$appdir/usr/share/icons/hicolor/256x256/apps/rimarcho.png" \
	--custom-apprun "$work/AppRun" \
	--plugin gtk
# linuxdeploy runs the hook first and then ours (AppRun.wrapped).
cmp -s "$work/AppRun" "$appdir/AppRun.wrapped" || { echo "AppRun.wrapped is not scripts/appimage's AppRun" >&2; exit 1; }
[ -f "$appdir/apprun-hooks/linuxdeploy-plugin-gtk.sh" ] || { echo "no GTK hook in the AppDir" >&2; exit 1; }

# 4. The helper folder in libwebkit2gtk, same length, relative to $APPDIR/usr.
lib=$(find "$appdir/usr/lib" -name 'libwebkit2gtk-4.1.so.0*' -type f | head -1)
[ -n "$lib" ] || { echo "linuxdeploy did not deploy libwebkit2gtk-4.1" >&2; exit 1; }
n=$(grep -c -a -F "$WEBKIT" "$lib" || true)
[ "$n" -ge 1 ] || { echo "$lib does not name $WEBKIT" >&2; exit 1; }
LC_ALL=C sed -i "s|$WEBKIT|$PATCHED|g" "$lib"
if grep -q -a -F "$WEBKIT" "$lib"; then echo "$WEBKIT is still in $lib" >&2; exit 1; fi
echo "libwebkit2gtk: $WEBKIT -> $PATCHED ($n lines)"

# Nothing of the system's graphics stack is bundled (linuxdeploy's excludelist).
bad=$(find "$appdir" \( -name 'libEGL.so*' -o -name 'libGL.so*' -o -name 'libGLX*.so*' -o -name 'libGLdispatch.so*' -o -name 'libgbm.so*' -o -name 'libdrm.so*' -o -name 'libvulkan.so*' -o -name '*_dri.so' -o -name 'libc.so.6' -o -name 'libstdc++.so*' -o -name 'libX11.so*' -o -name 'libfontconfig.so*' \) -print)
[ -z "$bad" ] || { echo "bundled what the system must provide:" >&2; echo "$bad" >&2; exit 1; }
# The plugin leaves GTK's modules below usr/lib (input methods, pixbuf loaders, print
# backends) with the rpath $ORIGIN, so im-ibus.so would load the system's libibus (built for
# its newer GLib) and the SVG loader the system's librsvg, or none: point them at usr/lib.
find "$appdir/usr/lib" -mindepth 2 -name '*.so' -type f | while read -r f; do
	up=$(dirname "${f#"$appdir/usr/lib/"}" | sed 's|[^/][^/]*|..|g')
	patchelf --set-rpath "\$ORIGIN/$up:\$ORIGIN" "$f"
done
# Every program, helper and module finds its libraries, and each library it names (NEEDED)
# that the AppDir carries in the AppDir, never the system's copy (another version: WebKitGTK's
# helpers would talk to a different WebKitGTK and the page would never load). Libraries the
# system's own libraries need (libxcb's libXau) come from the system.
for f in "$appdir/usr/bin/rimarcho" "$appdir$WEBKIT/WebKitWebProcess" "$appdir$WEBKIT/WebKitNetworkProcess"; do
	readelf -d "$f" | grep -E 'R(UN)?PATH' | grep -q 'ORIGIN' || { echo "$f has no \$ORIGIN rpath" >&2; exit 1; }
	if ldd "$f" | grep -q 'not found'; then ldd "$f" | grep 'not found' >&2; echo "$f: libraries not found" >&2; exit 1; fi
done
find "$appdir/usr/bin/rimarcho" "$appdir$WEBKIT" "$appdir/usr/lib" -type f \( -name 'rimarcho' -o -name 'WebKit*Process' -o -name '*.so*' \) | while read -r f; do
	needed=$(readelf -d "$f" 2>/dev/null | sed -n 's/.*(NEEDED).*\[\(.*\)\]/\1/p')
	ldd "$f" 2>/dev/null | awk '$2 == "=>" && $3 ~ /^\// {print $1, $3}' | while read -r n p; do
		case $p in "$appdir"/*) continue ;; esac
		if [ -e "$appdir/usr/lib/$n" ] && echo "$needed" | grep -qxF "$n"; then echo "$f: $n from $p"; fi
	done
done >"$work/system-copies"
[ ! -s "$work/system-copies" ] || { echo "these load the system's copy of a bundled library:" >&2; cat "$work/system-copies" >&2; exit 1; }

# 5. Pack, checksum, and ask the packed program its version (never on real data, 17 §4).
"$TOOLS/appimagetool-x86_64.AppImage" --no-appstream --runtime-file "$TOOLS/runtime-x86_64" "$appdir" "$OUT/$name"
(cd "$OUT" && sha256sum "$name" >"$name.sha256")
home=$(mktemp -d)
built=$(RIMARCHO_HOME="$home" "$OUT/$name" version | head -1)
rm -rf "$home"
echo "$built"
case $built in "archo $VERSION ("*) ;; *) echo "the AppImage says '$built', not $VERSION" >&2; exit 1 ;; esac
echo "$name: $(du -k "$OUT/$name" | cut -f1) KiB packed, $(du -sk "$appdir" | cut -f1) KiB unpacked"
cat "$OUT/$name.sha256"
