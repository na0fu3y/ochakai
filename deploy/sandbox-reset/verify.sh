#!/bin/sh
# Read the seed's concepts and confirm them, one at a time. A person runs
# this at a terminal; what they answer is recorded as their ruling.
#
#   REVIEWER=human:demo-reviewer@example.jp \
#   CALLER=demo-curator@PROJECT.iam.gserviceaccount.com \
#     deploy/sandbox-reset/verify.sh https://SEED-URL [ID...]
#
# The sandbox shows its rulings to everyone, so the reviewer is recorded
# under a name made for it instead of a mailbox. The seed accepts that
# name from CALLER alone (OCHAKAI_DELEGATING_CALLERS), and keeps CALLER
# beside it. An already confirmed concept is skipped.
set -eu

url=${1:?usage: verify.sh SEED-URL [ID...]}
shift
: "${REVIEWER:?REVIEWER must be human:NAME, the name to record}"

if [ ! -t 0 ]; then
	echo "verify: a person has to answer; run this at a terminal" >&2
	exit 1
fi

# What demo.ochak.ai shows confirmed: what a question about revenue meets.
# The drafts are left for a visitor to rule on.
if [ $# -eq 0 ]; then
	set -- metrics/revenue metrics/completion-rate glossary/completed-order \
		computations/monthly-revenue insights/reading-revenue
fi

token=
if [ -n "${CALLER:-}" ]; then
	token=$(gcloud auth print-identity-token --impersonate-service-account="$CALLER" \
		--include-email --audiences="$url")
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

call() {
	curl -fsS ${token:+-H "Authorization: Bearer $token"} -H "Ochakai-On-Behalf-Of: $REVIEWER" "$@"
}

for id in "$@"; do
	call -H 'Accept: application/json' -D "$work/headers" -o "$work/view.json" "$url/api/v1/bundle/$id.md"
	if [ "$(jq -r .summary.trust "$work/view.json")" = human-reviewed ]; then
		echo "$id: already confirmed"
		continue
	fi
	call -H 'Accept: text/markdown' "$url/api/v1/bundle/$id.md" | "${PAGER:-less}"
	printf '%s: confirm it? [y/N] ' "$id"
	read -r answer
	if [ "$answer" != y ]; then
		echo "$id: left as it was"
		continue
	fi
	# If-Match: the ruling is on the text that was just read.
	etag=$(tr -d '\r' <"$work/headers" | awk 'tolower($1) == "etag:" { print $2 }')
	call -X POST -H 'Content-Type: application/json' -H "If-Match: $etag" \
		-d '{"ruling":"verified"}' -o /dev/null "$url/api/v1/review/$id"
	echo "$id: confirmed as $REVIEWER"
done
