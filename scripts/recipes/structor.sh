#!/usr/bin/env bash
# hand recipe: Structor (filliformes/structor-move), the generated recipe run on a copy of its source with Pung's
# one change to it, so the package says it (this recipe travels in it).
#
# Its FFT library (src/pffft.c, a copy of pffft) lost four pairs of brackets: `(v4sf *) out + N` casts first and adds
# after, so the reorder after every FFT of the spectral estimate (estimate_spectral_center, every block) writes N whole
# vectors, four floats each, into an output of N floats: past the end of the buffer, on every processor with SIMD (the
# Push's SSE, an Arm computer's NEON). It damages whatever the allocator put next to it. Found 2026-12-19 by Pung's
# Linux check (glibc stopped at "corrupted size vs. prev_size" as an older device outlived a newer), and named by
# AddressSanitizer: heap-buffer-overflow in reversed_copy, pffft.c:1376, on arm64 and on x86-64 alike; the Windows
# build's "0xC0000005 when an older device outlives a newer" was the same. pffft's own source reads
# `(v4sf*)(out + N)`. With the brackets back AddressSanitizer is clean through every mode.
#
# The change is made only to a source that still needs it.
set -euo pipefail
W=/tmp/w-structor; rm -rf "$W"; mkdir -p "$W"
cp -a /modsrc/structor-move "$W/structor-move"; rm -rf "$W/structor-move/.git"
P="$W/structor-move/src/pffft.c"
if grep -q '(v4sf \*) out + N' "$P"; then
    sed -i -e 's|(v4sf \*) out + N / 2)|(v4sf *) (out + N / 2))|' -e 's|(v4sf \*) out + N)|(v4sf *) (out + N))|' \
           -e 's|(v4sf \*) out + N - 6 \* SIMD_SZ,|(v4sf *) (out + N - 6 * SIMD_SZ),|' \
           -e 's|(v4sf \*) out + N - 2 \* SIMD_SZ,|(v4sf *) (out + N - 2 * SIMD_SZ),|' "$P"
    [ "$(grep -c '(v4sf \*) (out + N' "$P")" = 4 ] && ! grep -q '(v4sf \*) out + N' "$P" ||
        { echo "structor: the change to pffft.c no longer fits the source"; grep -n 'v4sf \*) out' "$P"; exit 1; }
fi
sed "s|^R=/modsrc/structor-move;|R=$W/structor-move;|" /recipes/structor.sh > "$W/recipe.sh"
grep -q "^R=$W/structor-move;" "$W/recipe.sh" || { echo "structor: the generated recipe names another folder"; exit 1; }
bash "$W/recipe.sh"
rm -rf "$W"
