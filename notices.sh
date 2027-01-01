#!/bin/sh
set -eu
dest=$1
mkdir -p "$dest"
root=$(go env GOROOT)
if [ ! -f "$root/LICENSE" ]; then root="$root/.."; fi
cp "$root/LICENSE" "$dest/Go.txt"
go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Dir}}{{end}}{{end}}' . | sort -u |
while IFS= read -r dir; do
  [ -n "$dir" ] || continue
  target="$dest/${dir#*pkg/mod/}"
  mkdir -p "$target"
  for file in "$dir"/LICENSE* "$dir"/NOTICE* "$dir"/COPYING* "$dir"/licenses/*.txt "$dir"/d2renderers/d2fonts/NOTICE.txt; do
    if [ -e "$file" ]; then cp -R "$file" "$target/"; fi
  done
  [ -n "$(ls -A "$target")" ] || { echo "Missing notice in $dir" >&2; exit 1; }
done
