#!/bin/sh
# Attaches the cropped images listed in web/screenshots-diff/index.md, each under its caption,
# to PR N with `gh pr edit --attach` (gh uploads them and rewrites the image references). The
# PR body keeps everything above its "## Screenshots" heading; that section is replaced, so
# re-running after new commits is safe.
# Usage: scripts/screenshots-publish.sh N
set -eu
cd "$(dirname "$0")/.."
pr=${1:?usage: scripts/screenshots-publish.sh PR-NUMBER}
case $pr in *[!0-9]*) echo "PR number must be digits" >&2; exit 2 ;; esac
src=web/screenshots-diff
head -1 "$src/index.md" 2>/dev/null | grep -qx '# Screenshots' ||
  { echo "no PR images in $src: run mise run screenshots:compare with a marks file first" >&2; exit 1; }
count=$(grep -c '^- ' "$src/index.md" || true)
[ "$count" -gt 0 ] || { echo "the marks file produced no images" >&2; exit 1; }
[ "$count" -le 50 ] || { echo "$count images: gh attaches at most 50; show fewer" >&2; exit 1; }

# The body file lives next to the images: gh resolves ./name.png relative to it.
body=$src/.pr-body.md
gh pr view "$pr" --json body --jq .body | awk '/^## Screenshots[[:space:]]*$/ { exit } { print }' >"$body"
{
  echo "## Screenshots"
  echo
  # index.md lines: "- <file>.png: <caption>"
  awk '/^- [^ ]+\.png: / {
    i = index($0, ".png: "); file = substr($0, 3, i + 1)
    printf "%s\n\n![%s](./%s)\n\n", substr($0, i + 6), substr(file, 1, length(file) - 4), file
  }' "$src/index.md"
} >>"$body"

set --
# shellcheck disable=SC2013 # crop names never contain spaces
for f in $(awk '/^- [^ ]+\.png: / { print substr($2, 1, length($2) - 1) }' "$src/index.md"); do set -- "$@" --attach "$src/$f"; done
gh pr edit "$pr" --body-file "$body" "$@"
rm -f "$body"
echo "attached $count images to #$pr"
