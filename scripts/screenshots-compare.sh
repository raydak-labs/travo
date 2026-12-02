#!/bin/sh
# Before/after screenshots for a PR (docs/testing.md "Screenshots"). Builds the screenshots of
# BASE (default origin/main) in a temporary worktree, then of this tree, and compares them into
# web/screenshots-diff/ (+ index.md).
# Usage: scripts/screenshots-compare.sh [BASE] [MATCH] [MARKS]   MATCH filters names, default -1280-light
# Without MARKS: every changed shot, full page with the changes boxed, for the author's triage.
# MARKS: JSON {"<shot>": [{"caption": "...", "selectors": ["<css>", ...]}]}: only the crops of
# those elements, before and after, for the PR (screenshots:publish).
# Needs the mise tools on PATH (run it as `mise run screenshots:compare`).
set -eu
cd "$(dirname "$0")/.."
base=${1:-origin/main}
match=${2:--1280-light}
marks=${3:-}
if [ -n "$marks" ]; then
  [ -f "$marks" ] || { echo "marks file $marks not found" >&2; exit 2; }
  SCREENSHOT_MARKS=$(cd "$(dirname "$marks")" && pwd)/$(basename "$marks")
  export SCREENSHOT_MARKS
fi
wt=$(mktemp -d "${TMPDIR:-/tmp}/tg-shots-base.XXXXXX")
cleanup() { git worktree remove --force "$wt" >/dev/null 2>&1 || true; rm -rf "$wt"; }
trap cleanup EXIT INT TERM

git worktree add --detach "$wt" "$base" >/dev/null
# The base shoots with this tree's capture script, so it records marks in the current format.
cp web/scripts/screenshots.mjs web/scripts/screenshots-overlays.mjs web/scripts/screenshot-marks.mjs "$wt/web/scripts/"
echo "screenshots of $base"
(cd "$wt" && pnpm -C web install --frozen-lockfile --prefer-offline >/dev/null &&
  pnpm -C web build >/dev/null && scripts/with-mock.sh -- node web/scripts/screenshots.mjs >/dev/null)
echo "screenshots of this tree"
pnpm -C web build >/dev/null
scripts/with-mock.sh -- node web/scripts/screenshots.mjs >/dev/null
node web/scripts/screenshot-diff.mjs --base "$wt/web/screenshots" --head web/screenshots \
  --out web/screenshots-diff --match "$match" ${marks:+--marks "$SCREENSHOT_MARKS"}
echo "wrote web/screenshots-diff/ (see index.md)"
