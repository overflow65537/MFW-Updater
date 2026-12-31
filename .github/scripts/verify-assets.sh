#!/usr/bin/env bash
# The CFA fetcher expects exactly one executable at the root of each archive.
set -euo pipefail
cd "$1"

expected=()
for arch in x86_64 aarch64; do
  expected+=("MFWUpdater-win-$arch.zip" "MFWUpdater-linux-$arch.tar.gz" "MFWUpdater-macos-$arch.tar.gz")
done
shopt -s dotglob nullglob
files=(*)
if (( ${#files[@]} != ${#expected[@]} )); then
  printf 'Expected six archives, found %s\n' "${#files[@]}" >&2
  exit 1
fi

for file in "${expected[@]}"; do
  if [[ ! -s "$file" || ! -f "$file" ]]; then
    echo "Missing or empty asset: $file" >&2
    exit 1
  fi
  if [[ $file == *.zip ]]; then
    unzip -tqq "$file"
    entry=$(unzip -Z1 "$file")
    wanted=MFWUpdater.exe
  else
    entry=$(tar -tzf "$file")
    wanted=MFWUpdater
  fi
  if [[ $entry != "$wanted" ]]; then
    echo "$file must contain only $wanted at the archive root" >&2
    exit 1
  fi
done

sha256sum "${expected[@]}"
