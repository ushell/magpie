#!/bin/sh
# nohome-check: what to run after upstream is merged into local/no-telemetry.
#
# This tree is a build that doesn't call home (update.CallsHome, false in
# internal/update/calls_home.go). The gates stand where the requests were
# made, so a merge can do two things this finds:
#
#   a gate the merge dropped, by the marker each gate reads;
#   a line of Go that names usemagpie.ai or PostHog and isn't in the
#   baseline, build/nohome-baseline.txt: a new place that may ask or send.
#
# Reads the tree with git grep. Starts and stops nothing.
#
#   sh build/nohome-check.sh          compare with the baseline; exit 1 on a gate gone or anything new
#   sh build/nohome-check.sh --test   also run the NoHome tests of the five gated packages
#   sh build/nohome-check.sh --write  take what the tree has now as the baseline
#                                     (run it once what's new has been read)
#
# A line that only comments on the site is left out: it asks nothing. A link
# a click opens, or a share the user asks for, names the site too and is in
# the baseline as such; what's listed is for you to read.

set -u
cd "$(git rev-parse --show-toplevel)" || exit 2

BASE=build/nohome-baseline.txt

# sites: every line of the app's Go that isn't a test or a fixture and
# names the site or PostHog, as "file<TAB>line", sorted.
sites() {
  git grep -n -I -i -e 'usemagpie\.ai' -e 'posthog' -e 'phc_' -- '*.go' ':!*_test.go' ':!*/testdata/*' ':!site/*' |
    grep -v -E '^[^:]+:[0-9]+:[[:space:]]*//' |
    sed -E 's/^([^:]+):[0-9]+:(.*)$/\1\t\2/' |
    awk -F'\t' '{ l = $2; gsub(/^[ \t]+|[ \t]+$/, "", l); print $1 "\t" l }' |
    LC_ALL=C sort -u
}

# gates: a file, and the code of the gate there, as a non-comment line
# must still have it. (A name alone would do: comments name it too.)
gates() {
  cat <<'EOF'
internal/update/calls_home.go	const CallsHome = false
internal/update/update.go	if !feedRead(feed) {
internal/update/notes.go	if !notesRead() {
internal/stats/stats.go	if !sends() {
internal/stats/stats.go	if Off() || !sends() {
internal/stats/stats.go	return update.CallsHome ||
internal/stats/plugins.go	if !update.CallsHome && os.Getenv("MAGPIE_SITE_HOST") == "" {
internal/provider/partners.go	if inTest || !update.CallsHome {
internal/provider/partner_events.go	if partnersSource() == "off" {
internal/groupshare/groupshare.go	|| !askedSite(site) {
internal/gui/update.go	if !update.AsksForReleases() {
EOF
}

case "${1:-}" in
--write)
  sites > "$BASE.tmp" && mv "$BASE.tmp" "$BASE"
  echo "baseline: $(wc -l < "$BASE" | tr -d ' ') lines in $BASE"
  exit 0
;;
""|--test) ;;
*)
  echo "usage: sh build/nohome-check.sh [--write | --test]" >&2
  exit 2
;;
esac

[ -f "$BASE" ] || { echo "no $BASE: run with --write first" >&2; exit 2; }
now=$(mktemp) || exit 2
trap 'rm -f "$now" "$now.gates" "$now.new" "$now.old"' EXIT
sites > "$now"
gates > "$now.gates"
red=0

# gates first: one missing lets everything behind it through again
gone=0
while IFS="$(printf '\t')" read -r file marker; do
  if git grep -n -F "$marker" -- "$file" | grep -q -v -E '^[^:]+:[0-9]+:[[:space:]]*//'; then :; else
    echo "GATE GONE  $file no longer reads: $marker"
    gone=$((gone + 1))
  fi
done < "$now.gates"
if [ "$gone" -gt 0 ]; then red=1; else echo "gates: all $(wc -l < "$now.gates" | tr -d ' ') where they were put"; fi

if [ "${1:-}" = "--test" ]; then
  tags=production
  [ "$(uname -s)" = Linux ] && tags="$tags,gtk3"
  echo "--- NoHome tests (-tags $tags) ---"
  # each names a stand-in of its own and refuses every other request
  go test -tags "$tags" -count=1 -run 'TestNoHome' \
    ./internal/update ./internal/stats ./internal/provider ./internal/groupshare ./internal/gui ||
    { echo "TESTS RED  a NoHome test failed: read its output above"; red=1; }
fi

echo "--- lines that name the site or PostHog and aren't in $BASE ---"
LC_ALL=C comm -13 "$BASE" "$now" > "$now.new"
if [ -s "$now.new" ]; then
  cut -c1-220 "$now.new"
  echo "READ: $(wc -l < "$now.new" | tr -d ' ') new. One that sends or asks on its own needs the gate (update.CallsHome); one that only names the site goes into the baseline (sh build/nohome-check.sh --write)."
  red=1
else
  echo "(none)"
fi

echo "--- baseline lines the tree no longer has ---"
LC_ALL=C comm -23 "$BASE" "$now" > "$now.old"
if [ -s "$now.old" ]; then cut -c1-220 "$now.old"; else echo "(none)"; fi

[ "$red" -eq 0 ] && echo "nothing new"
exit "$red"
