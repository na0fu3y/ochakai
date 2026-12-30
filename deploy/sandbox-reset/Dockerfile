# The sandbox reset job's image: reset.sh and the PostgreSQL client it
# copies the seed with, and seed.sh with the ochakai CLI and the bundle it
# imports. The client is the server's major or newer: pg_dump refuses an
# older one. Build it with build.sh, which assembles the context this file
# expects (./ochakai, ./seed/) from a published release.
FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
# ca-certificates is upgraded rather than taken from the base: the base is
# pinned by digest, and a bundle frozen in it keeps trusting whatever it
# shipped with (the eMudhra roots, 2026-10).
RUN apk upgrade --no-cache ca-certificates-bundle && apk add --no-cache jq postgresql17-client
COPY ochakai /usr/local/bin/ochakai
COPY seed/ /seed/
COPY reset.sh /usr/local/bin/reset
COPY seed.sh /usr/local/bin/seed
RUN chmod +x /usr/local/bin/ochakai /usr/local/bin/reset /usr/local/bin/seed
ENTRYPOINT ["/usr/local/bin/reset"]
