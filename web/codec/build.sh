#!/bin/sh
set -eu

out=$1
src=$PWD/web/codec/av1.c
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"

fetch() {
    if command -v curl >/dev/null; then
        curl -fsSL --retry 3 -o "$1" "$2"
    else
        wget -qO "$1" "$2"
    fi
    echo "$3  $1" | sha256sum -c -
}

# Workers Builds supplies Node and Python. Install the WebAssembly tools locally.
if ! command -v emcc >/dev/null; then
    # Emscripten 3.1.69
    sdk=https://storage.googleapis.com/webassembly/emscripten-releases-builds/linux/8fe01288bc35668c13316324336ea00195dfb814
    case $(uname -m) in
        x86_64) fetch sdk.tar.xz "$sdk/wasm-binaries.tar.xz" 24a786666e6f48ed3c3944b44df5cf146c45cf4faece4cb2686312a3d052a00c ;;
        aarch64) fetch sdk.tar.xz "$sdk/wasm-binaries-arm64.tar.xz" 48e670501d215ac5b6b2680c900c517d9028dbc4de43be5dd6f25211a3640f2b ;;
        *) echo "Install Emscripten or build with Docker" >&2; exit 1 ;;
    esac
    python3 -m tarfile -e sdk.tar.xz .
    export PATH="$tmp/install/emscripten:$tmp/install/bin:$PATH"
    export EM_CONFIG="$tmp/.emscripten"
    emcc --generate-config
fi
if ! command -v cmake >/dev/null || ! command -v make >/dev/null; then
    pip install --target "$tmp/tools" cmake==3.31.6 ninja==1.11.1.4
    export PATH="$tmp/tools/bin:$PATH" PYTHONPATH="$tmp/tools" CMAKE_GENERATOR=Ninja
fi

fetch aom.tgz https://storage.googleapis.com/aom-releases/libaom-3.15.3.tar.gz \
    12c01dc731ed7b5a999e28120b45bf58a002ba3435a4ba2cfbc1e084a27c9c04
tar xzf aom.tgz
cd libaom-3.15.3
emcmake cmake -B build -DCMAKE_BUILD_TYPE=Release -DAOM_TARGET_CPU=generic \
    -DENABLE_TESTS=0 -DENABLE_DOCS=0 -DENABLE_EXAMPLES=0 -DENABLE_TOOLS=0 \
    -DCONFIG_MULTITHREAD=0 -DCONFIG_WEBM_IO=0 -DCONFIG_LIBYUV=0 \
    -DCONFIG_SIZE_LIMIT=1 -DDECODE_WIDTH_LIMIT=640 -DDECODE_HEIGHT_LIMIT=480
cmake --build build --target aom -j4
emcc -O3 -I. "$src" build/libaom.a -o "$out/av1.js" \
    -sMODULARIZE -sEXPORT_NAME=AV1 -sENVIRONMENT=worker -sALLOW_MEMORY_GROWTH \
    -sMAXIMUM_MEMORY=128MB -sSTACK_SIZE=2MB -sFILESYSTEM=0
cat LICENSE PATENTS > "$out/aom-license.txt"

fetch jxl.tgz https://registry.npmjs.org/@jsquash/jxl/-/jxl-1.3.0.tgz \
    737c6e4749213a46aab1a2b39aed5bc527e06f0390d3a4e337ed006c349a876b
tar xzf jxl.tgz package/codec/dec/jxl_dec.js package/codec/dec/jxl_dec.wasm package/LICENSE
cp package/codec/dec/jxl_dec.* "$out/"
cp package/LICENSE "$out/jxl-license.txt"
