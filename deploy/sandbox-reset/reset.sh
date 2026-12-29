#!/bin/sh
# Restore a sandbox deployment to its seed. This is the entrypoint of the
# image build.sh makes, run by a Cloud Run job on a Cloud Scheduler
# trigger; demo.ochak.ai runs it every six hours.
#
# A sandbox is anonymous and writable (design doc 0087), so anyone can
# write, rule on, and destroy what is in it. Putting it back is the
# operator's job and not the product's (0087 §2): ochakai has no reset
# endpoint and is not getting one, because a knowledge store that can
# erase itself on request is a different product.
#
# The seed is a second database on the same instance, behind a private
# ochakai that checks who is calling, and this copies it over the
# sandbox's. Importing the bundle into the sandbox instead would lose the
# confirmations: an import never restores one, and a job that verified
# there would be recorded as human:anonymous — a machine's ruling shown
# as a person's. A row a person made on the seed is still that person's
# after the copy.
#
# The copy is one transaction. A visitor sees the old base or the new one,
# and a run that fails leaves the old one.
#
# Both databases have to be at the same schema version, so the seed's
# ochakai and the sandbox's run the same release.
set -eu

: "${PGHOST:?PGHOST must name the instance (/cloudsql/PROJECT:REGION:INSTANCE)}"
: "${PGUSER:?PGUSER must own the tables in both databases}"
: "${SEED_DB:?SEED_DB must name the database to copy from}"
: "${SANDBOX_DB:?SANDBOX_DB must name the database to overwrite}"

if [ "$SEED_DB" = "$SANDBOX_DB" ]; then
	echo "reset: SEED_DB and SANDBOX_DB are both ${SEED_DB}" >&2
	exit 1
fi

# Cloud SQL IAM authentication takes an access token as the password, so
# there is none to store.
if [ -z "${PGPASSWORD:-}" ]; then
	PGPASSWORD=$(wget -qO- --header 'Metadata-Flavor: Google' \
		http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token |
		jq -er .access_token)
fi
export PGPASSWORD

query() { psql -X -v ON_ERROR_STOP=1 -Atc "$2" "$1"; }

versions="SELECT string_agg(version, ' ' ORDER BY version) FROM public.schema_migrations"
seed_versions=$(query "$SEED_DB" "$versions")
if [ "$seed_versions" != "$(query "$SANDBOX_DB" "$versions")" ]; then
	echo "reset: the two databases are at different schema versions; run the same release on both" >&2
	exit 1
fi

n=$(query "$SEED_DB" "SELECT count(*) FROM public.object WHERE id IS NOT NULL AND deleted_at IS NULL")
if [ "$n" -eq 0 ]; then
	echo "reset: the seed holds no concept; refusing to empty the sandbox" >&2
	exit 1
fi

# What a database records about its own migrations stays its own.
own="tablename IN ('schema_migrations', 'base_birth') OR tablename LIKE '%\_backfill'"
each() {
	query "$SANDBOX_DB" "SELECT format('$1', tablename) FROM pg_tables WHERE schemaname = 'public' AND NOT ($own)"
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Written out before it is loaded: down a pipe, a dump that died half way
# would look like the end of the input, and be committed.
pg_dump --data-only --schema=public \
	--exclude-table='public.schema_migrations' \
	--exclude-table='public.base_birth' \
	--exclude-table='public.*_backfill' \
	--file="$work/seed.sql" "$SEED_DB"

{
	echo "SET lock_timeout = '60s';"
	echo "TRUNCATE $(each 'public.%I' | paste -sd, -);"
	# The triggers derive rows the dump already carries. pg_dump's own
	# --disable-triggers turns off the foreign keys' too, which only a
	# superuser may do.
	each 'ALTER TABLE public.%I DISABLE TRIGGER USER;'
	cat "$work/seed.sql"
	each 'ALTER TABLE public.%I ENABLE TRIGGER USER;'
} >"$work/reset.sql"

psql -X -q -v ON_ERROR_STOP=1 --single-transaction -f "$work/reset.sql" "$SANDBOX_DB" >/dev/null

echo "reset: ${SANDBOX_DB} is ${SEED_DB} again, ${n} concept(s)"
