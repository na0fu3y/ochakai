#!/bin/sh
# Bring the seed deployment to the bundle in this image. Run once per
# release, as a Cloud Run job, before the reset that publishes it.
#
# A concept the release did not change keeps its confirmation. One it did
# change loses it until somebody reads it again (verify.sh): that is
# ochakai's rule, not this script's.
set -eu

: "${OCHAKAI_URL:?OCHAKAI_URL must name the seed deployment}"

# The seed checks who is calling. A deployment that does not is the
# sandbox itself, or a public demo, and this deletes concepts.
# Read first and tested after: a stats that failed inside the test would
# read as "not a sandbox".
stats=$(ochakai stats --json)
if [ "$(printf '%s' "$stats" | jq -r .sandbox)" = true ]; then
	echo "seed: ${OCHAKAI_URL} is a sandbox, not the seed behind one" >&2
	exit 1
fi

ochakai import /seed

# An import adds and updates. What the bundle dropped is removed here.
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd /seed && find . -name '*.md' ! -name index.md ! -name log.md) |
	sed 's|^\./||; s|\.md$||' | sort >"$work/bundle"
ochakai list --json --limit 1000 | jq -r '.hits[].id' | sort >"$work/seed"
comm -13 "$work/bundle" "$work/seed" | while read -r id; do
	echo "seed: ${id} is not in the bundle; removing it"
	ochakai delete "$id"
	ochakai purge "$id"
done
