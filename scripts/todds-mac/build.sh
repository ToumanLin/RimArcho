#!/bin/sh
# Builds todds 0.4.1 for macOS arm64 (10 §2, 17 §2.2): upstream publishes no Mac binary.
# Every library todds needs (Boost nowide and filesystem, fmt, oneTBB, OpenCV core and
# imgproc) is built here from its release source as a static library for macOS 13, the
# oldest system RimArcho runs on (Go's floor), so the result links only system libraries
# and runs on any Apple-silicon Mac without Homebrew. Regular expressions (Hyperscan, x86
# only) are left out: RimArcho never passes todds a regex. BC7 uses bc7e through ISPC's
# NEON target, as upstream's arm64 option does.
#
#   sh scripts/todds-mac/build.sh <work folder>
#
# Needs the Xcode Command Line Tools and cmake, ninja and ispc (brew install cmake ninja
# ispc). The work folder takes about 2 GB while building; the result is
# <work>/todds_macOS_arm64_0.4.1.zip (todds and its MPL-2.0 LICENSE) and its .sha256.
set -eu
WORK=${1:?usage: build.sh <work folder>}
mkdir -p "$WORK"
WORK=$(cd "$WORK" && pwd)
PREFIX="$WORK/prefix"
SRC="$WORK/src"
mkdir -p "$PREFIX" "$SRC"
export MACOSX_DEPLOYMENT_TARGET=13.0
JOBS=$(sysctl -n hw.ncpu)
[ "$(uname -s)-$(uname -m)" = "Darwin-arm64" ] || { echo "build on an Apple-silicon Mac" >&2; exit 1; }
for t in cmake ninja ispc clang curl shasum; do command -v $t >/dev/null || { echo "$t not found" >&2; exit 1; }; done

# name url sha256
fetch() {
	f="$SRC/$1"
	if [ ! -f "$f" ]; then curl -fsSL -o "$f.part" "$2" && mv "$f.part" "$f"; fi
	echo "$3  $f" | shasum -a 256 -c - >/dev/null || { echo "$1: checksum mismatch" >&2; exit 1; }
	d="$SRC/${1%.tar.*}"
	[ -d "$d" ] || { mkdir -p "$d" && tar xf "$f" -C "$d" --strip-components 1; }
}
fetch todds-0.4.1.tar.gz https://github.com/todds-encoder/todds/archive/refs/tags/0.4.1.tar.gz \
	3916332bc3dad434c97d2eb050bd178ebfc218004e8b45a75167a08566dab9ab
fetch boost-1.86.0.tar.xz https://github.com/boostorg/boost/releases/download/boost-1.86.0/boost-1.86.0-cmake.tar.xz \
	2c5ec5edcdff47ff55e27ed9560b0a0b94b07bd07ed9928b476150e16b0efc57
fetch fmt-10.2.1.tar.gz https://github.com/fmtlib/fmt/archive/refs/tags/10.2.1.tar.gz \
	1250e4cc58bf06ee631567523f48848dc4596133e163f02615c97f78bab6c811
fetch onetbb-2022.0.0.tar.gz https://github.com/uxlfoundation/oneTBB/archive/refs/tags/v2022.0.0.tar.gz \
	e8e89c9c345415b17b30a2db3095ba9d47647611662073f7fbf54ad48b7f3c2a
fetch opencv-4.10.0.tar.gz https://github.com/opencv/opencv/archive/refs/tags/4.10.0.tar.gz \
	b2171af5be6b26f7a06b1229948bbb2bdaa74fcf5cd097e0af6378fce50a6eb9

common="-G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=$PREFIX -DCMAKE_PREFIX_PATH=$PREFIX -DCMAKE_OSX_ARCHITECTURES=arm64 -DCMAKE_OSX_DEPLOYMENT_TARGET=13.0 -DBUILD_SHARED_LIBS=OFF"
build() { # name, cmake options...
	n=$1; shift
	[ -f "$WORK/$n.done" ] && return
	rm -rf "$WORK/build-$n"
	cmake -S "$SRC/$n" -B "$WORK/build-$n" $common "$@" >"$WORK/$n.log" 2>&1
	cmake --build "$WORK/build-$n" -j "$JOBS" >>"$WORK/$n.log" 2>&1
	cmake --install "$WORK/build-$n" >>"$WORK/$n.log" 2>&1
	rm -rf "$WORK/build-$n"
	touch "$WORK/$n.done"
	echo "built $n"
}
build boost-1.86.0 -DBOOST_INCLUDE_LIBRARIES="filesystem;nowide" -DBOOST_ENABLE_PYTHON=OFF
build fmt-10.2.1 -DFMT_TEST=OFF -DFMT_DOC=OFF
build onetbb-2022.0.0 -DTBB_TEST=OFF -DTBB_EXAMPLES=OFF -DTBB_DISABLE_HWLOC_AUTOMATIC_SEARCH=ON -DTBBMALLOC_BUILD=OFF
build opencv-4.10.0 -DBUILD_LIST=core,imgproc -DBUILD_TESTS=OFF -DBUILD_PERF_TESTS=OFF -DBUILD_EXAMPLES=OFF \
	-DBUILD_opencv_apps=OFF -DBUILD_DOCS=OFF -DWITH_IPP=OFF -DWITH_ITT=OFF -DWITH_OPENCL=OFF -DWITH_EIGEN=OFF \
	-DWITH_LAPACK=OFF -DWITH_TBB=OFF -DWITH_OPENMP=OFF -DWITH_PTHREADS_PF=OFF -DWITH_KLEIDICV=OFF -DWITH_CAROTENE=OFF \
	-DBUILD_ZLIB=ON -DOPENCV_GENERATE_PKGCONFIG=OFF -DBUILD_JAVA=OFF -DBUILD_opencv_python3=OFF \
	-DWITH_TIFF=OFF -DWITH_JPEG=OFF -DWITH_PNG=OFF -DWITH_WEBP=OFF -DWITH_OPENJPEG=OFF -DWITH_JASPER=OFF \
	-DWITH_OPENEXR=OFF -DWITH_AVIF=OFF -DWITH_IMGCODEC_HDR=OFF -DWITH_FFMPEG=OFF -DWITH_GSTREAMER=OFF \
	-DWITH_PROTOBUF=OFF -DWITH_ADE=OFF -DWITH_QUIRC=OFF -DWITH_OBSENSOR=OFF -DWITH_AVFOUNDATION=OFF

rm -rf "$WORK/build-todds"
cmake -S "$SRC/todds-0.4.1" -B "$WORK/build-todds" $common -DBoost_USE_STATIC_LIBS=ON -DOpenCV_STATIC=ON \
	-DTODDS_REGULAR_EXPRESSIONS=OFF -DTODDS_ISPC=ON -DTODDS_NEON_SIMD=ON -DOpenCV_DIR="$PREFIX/lib/cmake/opencv4" >"$WORK/todds.log" 2>&1
cmake --build "$WORK/build-todds" -j "$JOBS" >>"$WORK/todds.log" 2>&1
bin="$WORK/build-todds/src/main/todds"
strip "$bin"
codesign --force -s - "$bin"
# Only system libraries: a Homebrew or prefix path here would not exist on a player's Mac.
if otool -L "$bin" | tail -n +2 | grep -v -E '^\s+/(usr/lib|System/Library)/'; then echo "todds links a non-system library" >&2; exit 1; fi
"$bin" --help | head -1 | grep -q '^todds 0.4.1' || { echo "todds --help does not say todds 0.4.1" >&2; exit 1; }

out="$WORK/todds_macOS_arm64_0.4.1.zip"
pkg="$WORK/pkg"
rm -rf "$pkg" "$out"
mkdir -p "$pkg"
cp "$bin" "$pkg/todds"
cp "$SRC/todds-0.4.1/LICENSE" "$pkg/LICENSE"
(cd "$pkg" && zip -q -X "$out" todds LICENSE)
(cd "$WORK" && shasum -a 256 "$(basename "$out")" >"$out.sha256")
ls -l "$out"
cat "$out.sha256"
