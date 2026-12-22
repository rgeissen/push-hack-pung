#!/usr/bin/env bash
# Builds every Schwung catalog module for Push 3 (x86_64, glibc 2.35) and
# packages them for provisioning (a web service, later).
#
#   scripts/build-push-modules.sh [fetch] [id ...]
#
#   fetch   clone/update the catalog repos into build/modsrc, build the module
#           image if missing, fetch the external deps (network; scripts/fetch-deps.sh)
#   id ...  only these modules (default: all)
#
# scripts/local-sources.json names module repos built from a local working
# copy instead of the catalog's clone (a fork with work not upstream yet).
#
# 1. scripts/gen-recipes.py reads each repo's build script (never runs it) and
#    writes build/recipes/<id>.sh; scripts/recipes/<id>.sh (hand-written) wins.
# 2. The recipes run in the builder image (Ubuntu 22.04) with no network:
#    sources read-only, external deps from build/deps (fetched on the host).
# 3. scripts/package-push-modules.py checks every ELF (x86_64, glibc <= 2.35)
#    and writes build/push-modules/{dist/*.tar.gz,index.json,REPORT.md}.
set -euo pipefail
cd "$(dirname "$0")/.."
CATALOG=${CATALOG:-../schwung/module-catalog.json}
SCHWUNG=${SCHWUNG:-$(cd ../schwung && pwd)}
IMAGE=${IMAGE:-push-hack-pung-modules}  # docker/Dockerfile.modules: the builder + Rust
OUT=build/push-modules

if [ "${1:-}" = fetch ]; then
    shift
    mkdir -p build/modsrc
    python3 - "$CATALOG" > build/repos.txt <<'EOF'
import json, sys
seen = set()
# Schwung's catalog, and what Pung adds beside it (scripts/extra-catalog.json: pending pull requests, makers' own)
for m in json.load(open(sys.argv[1]))["modules"] + json.load(open("scripts/extra-catalog.json"))["modules"]:
    r = m.get("github_repo")
    if r and r not in seen:
        seen.add(r)
        print(r, m.get("default_branch", "main"))
EOF
    while read -r repo branch; do
        d=build/modsrc/$(basename "$repo")
        if grep -q "\"$(basename "$repo")\"" scripts/local-sources.json; then
            continue # built from a local working copy (sync-local-sources.sh)
        fi
        if [ -d "$d/.git" ]; then
            # the catalog's repository, always: a module that moved to another owner kept
            # being fetched from the old one (beatbank, built as 0.1.5 for 0.1.6, 2026-12-02)
            git -C "$d" remote set-url origin "https://github.com/$repo.git"
            git -C "$d" fetch -q --depth 1 origin "$branch" && git -C "$d" reset -q --hard FETCH_HEAD \
                && git -C "$d" submodule update -q --init --recursive --depth 1 || echo "update failed: $repo"
        else
            git clone -q --depth 1 --recurse-submodules --shallow-submodules -b "$branch" \
                "https://github.com/$repo.git" "$d" || echo "clone failed: $repo"
        fi
    done < build/repos.txt
    docker image inspect "$IMAGE" >/dev/null 2>&1 || \
        docker build --platform linux/amd64 -q -t "$IMAGE" -f docker/Dockerfile.modules docker
    scripts/fetch-deps.sh
fi
scripts/sync-local-sources.sh # scripts/local-sources.json: forks built from their working copy
scripts/sync-native.sh        # native/catalog.json: Pung's own modules; writes build/catalog-merged.json
CATALOG=build/catalog-merged.json

rm -rf build/recipes
python3 scripts/gen-recipes.py "$CATALOG" build/modsrc build/recipes
mkdir -p "$OUT/modules" "$OUT/logs" build/deps
docker run --rm --platform linux/amd64 --network none -e JOBS="${JOBS:-6}" \
    -v "$PWD/build/modsrc:/modsrc:ro" -v "$SCHWUNG:/schwung:ro" -v "$PWD/build/deps:/deps:ro" \
    -v "$PWD/build/recipes:/recipes:ro" -v "$PWD/scripts/recipes:/hand:ro" -v "$PWD/scripts:/s:ro" \
    -v "$PWD/$OUT/modules:/out" -v "$PWD/$OUT/logs:/logs" \
    "$IMAGE" bash /s/build-all.sh "$@"
# A checkout that is a worktree keeps its history in the repository it was made from: its .git is a file that
# names a folder there. The packaging asks git for the last commit of each of Pung's own instruments
# (native_commit), and in the container that folder was not there: every own instrument went out with no
# commit and a "local" source archive (found 2026-12-08, before 0.13.0; until then the .git file was rewritten
# by hand for each release). The repository's folder is mounted, and the packaging told where this checkout's
# part of it is (PUNG_GIT_DIR: for this repository alone, the modules' own repositories answer for themselves).
GITDIR=()
if [ -f .git ]; then
    common=$(cd "$(git rev-parse --git-common-dir)" && pwd)
    mine=$(cd "$(git rev-parse --git-dir)" && pwd)
    GITDIR=(-v "$common:/pung-git:ro" -e "PUNG_GIT_DIR=/pung-git${mine#"$common"}")
fi
docker run --rm --platform linux/amd64 --network none -v "$PWD:/w" "${GITDIR[@]}" -v "$SCHWUNG:/schwung:ro" -w /w "$IMAGE" \
    python3 scripts/package-push-modules.py build/catalog-merged.json build/modsrc "$OUT"
