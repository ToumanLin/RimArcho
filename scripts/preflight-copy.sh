#!/usr/bin/env bash
# preflight.ps1's copy of a checkout on WSL's own disk:
#   preflight-copy.sh <repository .git> <commit> <checkout> <file with NUL-separated changed paths>
# ~/.local/share/rimarcho-preflight becomes that commit plus the changed files, and nothing else.
# Not under ~/.cache: staticcheck ignores staticcheck.conf there.
set -euo pipefail
repo=$1 commit=$2 from=$3 changed=$4
to=~/.local/share/rimarcho-preflight
[ -d "$to/.git" ] || { mkdir -p "$to"; git init -q "$to"; }
cd "$to"
# the repository belongs to a Windows user, which git refuses to read otherwise
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0='*'
git fetch -q --no-tags --force --upload-pack="env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.directory GIT_CONFIG_VALUE_0=* git-upload-pack" \
    "$repo" "$commit" "+refs/heads/master:refs/remotes/origin/master"
git checkout -q --force --detach "$commit"
git update-ref refs/heads/master refs/remotes/origin/master
git clean -fdxq
while IFS= read -r -d '' f; do
    if [ -e "$from/$f" ]; then mkdir -p "$(dirname "./$f")"; cp "$from/$f" "./$f"; else rm -f "./$f"; fi
done < "$changed"
