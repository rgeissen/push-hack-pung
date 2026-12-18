# Shared by the hand recipes of legsmechanical's suites (schwung-plank, schwung-hatchet: an instrument, its PLAYER
# and its AMP in one repository, a folder each). Each module is built as its own scripts/build.sh builds it: one
# translation unit (the guitarix .cc files are fragments the amp's source includes, not units of their own), its
# maker's flags for the x86_64 of a Push, and the LICENSE of its own folder (the repository's root has none).
# The fixed folders stand in each recipe (R, D, S), where the Mac's build (macos/build-pack.py) points them at
# its checkout; this file names none.
#   legs_module <repo dir R> <folder> <out dir D> <schwung S> <source> <file name> [flags ...]
legs_module() {
    local R=$1 M=$2 D=$3 S=$4 SRC=$5 SO=$6
    shift 6
    rm -rf "$D"; mkdir -p "$D"
    ( cd "$R/$M" && g++ -march=x86-64-v2 -mtune=generic -fPIC -shared -DNDEBUG -fno-gnu-unique -std=c++14 -Wno-comment \
        "$@" -Isrc/dsp -I"$S"/src -I"$S"/src/host "$SRC" -o "$D/$SO" -lm -lpthread -ldl )
    ( cd "$R/$M/src" && find . -path ./dsp -prune -o -type f -print \
        | grep -Ev '\.(c|cc|cpp|cxx|h|hpp|hh|hxx|inc|ipp|o|a|s|S|rs|dsp|cmake|mk|so|py|sh|toml|lock)$|/(build|dist|tests?|node_modules)/' \
        | while read -r f; do mkdir -p "$D/$(dirname "$f")"; cp "$f" "$D/$f"; done )
    cp "$R/$M/LICENSE" "$D/LICENSE"
}
