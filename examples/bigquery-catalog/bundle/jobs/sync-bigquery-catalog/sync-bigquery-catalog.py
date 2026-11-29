#!/usr/bin/env python3
"""Project BigQuery table metadata into ochakai as BigQuery Table entries.

This is the `computation` of the Attested Computation entry beside it
(sync-bigquery-catalog.md). An agent asked to refresh the catalog supplies
parameter values and runs this file; per OKF SPEC §10.3 it must not author
a projection of its own instead.

ochakai has no connectors today: a harvester inside the server would need
warehouse credentials it deliberately does not hold. This runs outside,
under your own service account, against the same REST API the CLI uses.

With --confirm the same file is the projection's confirmation job
(confirm-bigquery-catalog.md): it projects again, writes nothing, and
verifies the published entries that still say what BigQuery says. It
runs under a different identity from the sync, because a writer
confirming its own write says nothing (decision 0160).

Reads BigQuery, writes ochakai, and holds no secret: BigQuery is reached
with Application Default Credentials, and ochakai with a Google-minted ID
token for the Cloud Run service — or with OCHAKAI_ID_TOKEN, for a person
whose own ADC cannot mint one.

    pip install google-cloud-bigquery google-auth requests

The run prints a receipt to stdout as JSON — the fields the entry's
executor declares — and progress to stderr.
"""

from __future__ import annotations

import argparse
import base64
import datetime
import hashlib
import json
import os
import re
import sys

import google.auth
import google.auth.transport.requests
import google.oauth2.id_token
import requests
from google.api_core.exceptions import NotFound
from google.cloud import bigquery

TIMEOUT = 30

# The stamp every write carries, as Ochakai-Producer (design doc 0052).
# Ownership below is keyed to it rather than to an account, so any run of
# this computation — the nightly service account, a person refreshing the
# dataset they need this morning — recognizes every other run's writes as
# the projection's. Bump the version when the documents change shape; the
# recognition is by family, so a bump does not orphan the last version's
# entries.
PRODUCER = "sync-bigquery-catalog/3"
PRODUCER_FAMILY = "sync-bigquery-catalog/"

# The stamp a --confirm run's verifications carry. It is another
# computation's name on purpose: the ledger then says which job confirmed,
# beside the account it ran as.
CONFIRM_PRODUCER = "confirm-bigquery-catalog/1"


# --------------------------------------------------------------- identity


def id_token_for(audience: str) -> str:
    """Mint a Google ID token for a private Cloud Run service.

    OCHAKAI_ID_TOKEN, when set, is used as-is and wins: a person's own ADC
    cannot mint an ID token, so a human running this by hand brings one in
    with

        OCHAKAI_ID_TOKEN=$(gcloud auth print-identity-token)

    Returns "" when the variable is unset and the environment cannot mint
    one either — which is fine against a local OCHAKAI_MODE=dev server and
    fatal against Cloud Run, where the server says so itself with a 403.
    """
    if token := os.environ.get("OCHAKAI_ID_TOKEN", ""):
        return token
    try:
        request = google.auth.transport.requests.Request()
        return google.oauth2.id_token.fetch_id_token(request, audience)
    except Exception as err:  # noqa: BLE001 — any failure means "no token"
        print(f"note: no ID token ({err}); sending unauthenticated", file=sys.stderr)
        return ""


def identity_from(token: str) -> str:
    """Read the email claim out of our own ID token.

    Not verified, and it does not need to be: we minted it a moment ago,
    and it is used only to recognize our own past writes. The server does
    verify — that is where the claim actually decides anything (design doc
    0065 §2).
    """
    try:
        payload = token.split(".")[1]
        payload += "=" * (-len(payload) % 4)
        return json.loads(base64.urlsafe_b64decode(payload)).get("email", "")
    except Exception:  # noqa: BLE001
        return ""


# --------------------------------------------------------------- document


def flatten(fields, prefix: str = "") -> list[dict]:
    """Flatten a BigQuery schema, so a RECORD's leaves read as items.sku."""
    out: list[dict] = []
    for f in fields:
        name = prefix + f.name
        out.append(
            {
                "name": name,
                "type": f.field_type + ("[]" if f.mode == "REPEATED" else ""),
                "required": f.mode == "REQUIRED",
                "description": (f.description or "").replace("|", r"\|").replace("\n", " "),
            }
        )
        out.extend(flatten(f.fields or (), name + "."))
    return out


# A table name ending in a date, split into its stem and the date. The
# character before the date must not be a digit, so t_120260925 is not
# read as t_1 plus a date. `ochakai seed` folds by the same rule.
SHARD_NAME = re.compile(r"^(.*[^0-9])([0-9]{8})$")

def fold_shards(names: list[str]) -> list[tuple[str, list[str]]]:
    """Group a dataset's table names into entries: (entry name, members).

    A date-sharded table is one table to whoever queries it — BigQuery
    reads events_* with _TABLE_SUFFIX as a single wildcard table — but
    the listing returns every day as a table of its own. Projected as they
    come, two years of a GA4 export are 730 entries with one body between
    them, and every search one of them matches returns a page of them.

    Two or more names in one dataset that are one stem and a calendar date
    are shards, and become one entry named by the stem (events_) with its
    members oldest first; only the resource and title carry the wildcard,
    because events_* in an id is a glob to every shell it is typed into.
    One dated table alone stays itself: it may be a snapshot somebody
    named. Neither does a stem that is itself a table's name (sales beside
    sales20260101), which would put two tables at one address.
    """
    groups: dict[str, list[str]] = {}
    for name in names:
        m = SHARD_NAME.match(name)
        if not m:
            continue
        try:
            datetime.datetime.strptime(m[2], "%Y%m%d")
        except ValueError:
            continue
        groups.setdefault(m[1], []).append(name)
    out: list[tuple[str, list[str]]] = []
    folded: set[str] = set()
    for stem, members in groups.items():
        if len(members) < 2 or stem in names:
            continue
        folded.update(members)
        out.append((stem, sorted(members)))
    out += [(name, [name]) for name in names if name not in folded]
    return sorted(out)


def build_body(table, columns: list[dict], usage: dict | None, window: tuple[str, str],
               shards: list[str] | None = None, observe: bool = True) -> str:
    lines = []
    if shards:
        stem = SHARD_NAME.match(shards[0])[1]
        lines += [
            f"**Date-sharded**: {len(shards)} tables, `{shards[0]}` to `{shards[-1]}`, "
            f"folded into this one entry. Query them as `{stem}*`, narrowing with "
            "`_TABLE_SUFFIX`; the columns and layout below are the latest shard's.",
            "",
        ]
    lines += ["# Columns", "", "| column | type | description |", "|---|---|---|"]
    for c in columns:
        kind = c["type"] + (" (required)" if c["required"] else "")
        lines.append(f"| `{c['name']}` | {kind} | {c['description']} |")

    lines += ["", "# Physical layout", ""]
    part = table.time_partitioning
    if part:
        needs_filter = table.require_partition_filter or getattr(part, "require_partition_filter", False)
        line = f"- **Partitioned** by `{part.field or '_PARTITIONTIME'}` ({part.type_})"
        if needs_filter:
            line += " — **a partition filter is required**; a query without one is rejected"
        lines.append(line)
    else:
        lines.append("- Not partitioned")
    if table.clustering_fields:
        lines.append("- **Clustered** by " + ", ".join(f"`{f}`" for f in table.clustering_fields))
    if observe and table.num_rows is not None:
        lines.append(f"- Rows: {table.num_rows} (observed {window[1]})")
    if usage:
        lines.append(
            f"- Queried {usage['queries']} times by {usage['users']} accounts "
            f"between {window[0]} and {window[1]}"
        )

    if table.view_query:
        lines += ["", "# View definition", "", "```sql", table.view_query, "```"]

    lines += [
        "",
        "# Caveats",
        "",
        "_Nothing recorded yet._ What an agent has to know before it queries",
        "this table — the filter that is always required, the column that",
        "lies, the timezone the timestamps are in — is best written as an",
        "Insight that links here. Writing it here takes this entry out of the",
        "sync for good, and its columns stop following the table. Verifying",
        "it does not: the sync keeps the columns current, and when they",
        "change the verification lapses until it is confirmed again.",
    ]
    return "\n".join(lines) + "\n"


def frontmatter(keys: dict) -> str:
    """Render the entry's metadata as the YAML block an OKF document opens with.

    Values go through json.dumps because JSON is a subset of YAML 1.2:
    every string it emits is a valid double-quoted scalar and every list
    and map a valid flow collection, so a table description full of
    colons, quotes or newlines cannot break the document. That is worth
    more here than block style would be, and it keeps this file free of a
    YAML dependency.
    """
    return "".join(
        f"{k}: {json.dumps(v, ensure_ascii=False)}\n"
        for k, v in keys.items()
        if v not in ("", None, [], {})
    )


def build_document(table, fq: str, dataset: str, usage: dict | None,
                   window: tuple[str, str], frequent: int,
                   shards: list[str] | None = None, *, status: str = "draft",
                   observe: bool = True) -> str:
    """The entry as an OKF document: YAML frontmatter, then the body.

    A concept *is* the document (design doc 0075 §3) — there is no typed
    write surface beside the format, and a JSON body at a concept's
    address is a 415 naming this shape. The frontmatter is the metadata
    and the markdown is the body.

    `status: draft` is written rather than left out. Leaving it out does
    not mean draft: OKF SPEC §5.4 gives `status` a default and that
    default is `stable` (internal/domain's LifecycleOf). A projection
    that arrives stable is one this job then reads back as ruled on by a
    person and skips forever after — the catalog is written once and
    never updated again, and the receipt calls that a clean night. The
    lifecycle is the writer's declaration, so the writer declares it.

    A published entry keeps the status it has: a person published it,
    usually by verifying the draft (decision 0157), and a projection that
    put it back to draft would be the job overruling that person. The
    caller passes the standing status in.

    With observe=False the document leaves out what the warehouse merely
    observed today — row count, query counts, last modification — and
    keeps what the table *is*: columns, layout, view, description. That
    is the entry's shape (see `stamped`), and only a change in it is
    worth lapsing a verification for.

    `title` is absent too — the
    id's last segment is the display name (design doc 0074 §1), and that
    segment is already the table id. A date-sharded table is the
    exception: its segment is the stem (events_), so it is titled by the
    wildcard it is queried through. The keys this instance owns —
    `generated`, `verified`, `x-ochakai-created-by` — are never written from here:
    provenance is the server's observation of who called, not something a
    caller asserts (design doc 0009).
    """
    resource = f"bigquery://{fq}"
    if not observe:
        usage = None
    tags = ["bigquery", dataset]
    if table.view_query:
        tags.append("view")
    if usage and usage["queries"] >= frequent:
        tags.append("frequently-queried")

    # The table cites itself: `ochakai search --source bigquery://…` then
    # returns this entry together with every insight and computation
    # someone wrote citing the same table (design doc 0069 §2.3).
    source: dict = {"resource": resource, "title": fq}
    if observe and table.modified:
        source["last_modified"] = table.modified.date().isoformat()
    if usage:
        # Query counts belong here, never in ochakai's own usage
        # telemetry: that counts how often *knowledge* was retrieved, this
        # counts how often a *table* was queried. Mixing the two would
        # corrupt the --sort usage review feed.
        source["usage_count"] = usage["queries"]

    keys = {
        "type": "BigQuery Table",
        "resource": resource,
        "title": fq.rsplit(".", 1)[1] if shards else "",
        "description": (table.description or "").split("\n")[0][:280],
        "tags": tags,
        "status": status,
        "sources": [source],
    }
    if usage:
        keys["usage_window"] = {"from": window[0], "to": window[1]}
    body = build_body(table, flatten(table.schema), usage, window, shards, observe)
    return f"---\n{frontmatter(keys)}---\n\n{body}"


def build_dataset_document(ds, project: str, dataset: str,
                           tables: list[tuple[str, str]], prefix: str,
                           *, status: str = "draft") -> str:
    """The dataset as an entry: what it is, and which tables it holds.

    Written only by a run that enumerated the whole dataset. The table
    list is a claim about everything in it, and a run that looked at less
    — one table, one glob — has no business making it; narrow this script
    down and the right move is to leave the dataset entry alone rather
    than have it recite tables the run never saw. The OKF reference
    bundle keeps a dataset concept beside its table concepts for the same
    reason: "what is in shop?" is a question with an address.

    That address is `<prefix>/<project>/<dataset>` — the same name its
    tables sit under as a directory. A concept and a directory of the
    same name coexist by design (design doc 0075 §2).
    """
    resource = f"bigquery://{project}.{dataset}"
    keys = {
        "type": "BigQuery Dataset",
        "resource": resource,
        "description": (ds.description or "").split("\n")[0][:280],
        "tags": ["bigquery", dataset],
        "status": status,
        "sources": [{"resource": resource, "title": f"{project}.{dataset}"}],
    }
    lines = ["# Tables", ""]
    if tables:
        lines += ["| table | description |", "|---|---|"]
        for name, desc in tables:
            link = f"/{prefix}/{project}/{dataset}/{name}.md"
            lines.append(f"| [{name}]({link}) | {desc.replace('|', r'\|')} |")
    else:
        lines.append("_No tables the run could read._")
    lines += [
        "",
        "# Caveats",
        "",
        "_Nothing recorded yet._ What an agent has to know before it works",
        "in this dataset — which table is the source of truth, which ones are",
        "deprecated, where the bodies are buried — is best written as an",
        "Insight that links here. Writing it here takes this entry out of the",
        "sync for good; verifying it does not.",
    ]
    return f"---\n{frontmatter(keys)}---\n\n" + "\n".join(lines) + "\n"


# ------------------------------------------------------------------ stamp


def _frontmatter_lines(document: str) -> tuple[list[str], int]:
    """The document's lines, and the index of the line closing its frontmatter."""
    lines = document.split("\n")
    if not lines or lines[0] != "---":
        return lines, -1
    for i in range(1, len(lines)):
        if lines[i] == "---":
            return lines, i
    return lines, -1


def frontmatter_value(document: str, key: str) -> str:
    """The raw value of one top-level frontmatter key, or ""."""
    lines, end = _frontmatter_lines(document)
    for line in lines[1:end] if end > 0 else ():
        if line.startswith(key + ":"):
            return line[len(key) + 1:].strip()
    return ""


# The frontmatter keys a digest leaves out, each with its continuation
# lines. `status`: verifying a draft rewrites that one line and keeps
# every other byte (decision 0157), so a person who only verified an
# entry has not written in it. `projection`: the stamp that carries the
# digest. The rest are the instance's observations, which a read adds to
# the document and a write strips again (docs/spec/okf.md, 主張と観測);
# `x-ochakai-received` is where a document's own claims to them are kept.
UNSIGNED = ("status", "projection", "generated", "verified", "x-ochakai-created-by", "x-ochakai-received")


def digest(document: str) -> str:
    """A hash of the document as its writer wrote it.

    Any byte that differs from what the projection wrote, outside the
    UNSIGNED keys, is somebody's edit.
    """
    lines, end = _frontmatter_lines(document)
    kept, skipping = [], False
    for i, line in enumerate(lines):
        if 0 < i < end:
            if line[:1] not in (" ", "\t"):
                skipping = line.split(":", 1)[0] in UNSIGNED
            if skipping:
                continue
        kept.append(line)
    return "sha256:" + hashlib.sha256("\n".join(kept).encode("utf-8")).hexdigest()


def stamped(document: str, shape: str) -> str:
    """The document with its `projection` stamp: whose text it is, and what it says.

    `text` is the digest of the document as written, so the next run can
    tell an entry nobody has written in — verified or not — from one a
    person has edited. The producer stamp could not: verifying a draft is
    an edit by the verifier, so after the first confirmation the last
    writer is never the projection again. `shape` is the digest of the
    same document without today's observations (build_document's
    observe=False), so a row count moving does not count as the table
    changing. Both are plain values in the document, which ochakai stores
    byte for byte; it reads neither.
    """
    stamp = json.dumps({"text": digest(document), "shape": digest(shape)})
    lines, end = _frontmatter_lines(document)
    return "\n".join(lines[:end] + [f"projection: {stamp}"] + lines[end:])


def stamp_of(document: str) -> dict | None:
    try:
        stamp = json.loads(frontmatter_value(document, "projection") or "null")
    except ValueError:
        return None
    return stamp if isinstance(stamp, dict) else None


def status_of(document: str) -> str:
    """The lifecycle the document declares; absent reads as stable (SPEC §5.4)."""
    return frontmatter_value(document, "status").strip("\"'") or "stable"


# ----------------------------------------------------------------- upsert


class Ochakai:
    """A client of /api/v1/bundle — one object, one address.

    A concept lives at `<id>.md` in the bundle and that is the only
    address it has (design doc 0075 §4): the same path reads it, writes
    it and deletes it, and what the bytes become is decided by the
    document rather than by which endpoint was called.
    """

    def __init__(self, url: str, token: str, producer: str = PRODUCER):
        self.url = url.rstrip("/")
        # Every request names its software. The server records the value
        # beside the authenticated actor, never in place of it (design doc
        # 0052) — which is exactly what lets the next run tell a
        # projection from a person, whoever ran this one.
        self.headers = {"Ochakai-Producer": producer}
        if token:
            self.headers["Authorization"] = f"Bearer {token}"

    def _at(self, entry_id: str) -> str:
        return f"{self.url}/api/v1/bundle/{entry_id}.md"

    def read(self, entry_id: str) -> tuple[dict | None, str]:
        """The entry as it stands and the ETag to write against, or (None, "").

        The ETag is a hash of the stored bytes and is opaque: hand it back
        in If-Match exactly as it arrived (design doc 0030). It is not a
        timestamp, and nothing here parses it.
        """
        # The View is asked for by name: a concept's address answers its
        # document to a plain GET (design doc 0153).
        r = requests.get(self._at(entry_id), headers={**self.headers, "Accept": "application/json"},
                         timeout=TIMEOUT)
        if r.status_code == 404:
            return None, ""
        r.raise_for_status()
        return r.json(), r.headers.get("ETag", "")

    def document(self, entry_id: str) -> tuple[str, str]:
        """The stored document, byte for byte, and its ETag.

        The View does not carry the bytes, and the stamp is judged on the
        bytes: ochakai stores a document exactly as it was written, so
        what comes back is what the projection (or a person) sent.
        """
        r = requests.get(self._at(entry_id), headers=self.headers, timeout=TIMEOUT)
        r.raise_for_status()
        return r.content.decode("utf-8"), r.headers.get("ETag", "")

    def verify(self, entry_id: str) -> None:
        """Record the caller's verification of the entry as it stands.

        There is no precondition on a ruling, so the caller reads the ETag
        again afterwards to learn whether what it checked is what it
        verified (see `confirm`).
        """
        r = requests.post(f"{self.url}/api/v1/review/{entry_id}",
                          json={"ruling": "verified"}, headers=self.headers, timeout=TIMEOUT)
        r.raise_for_status()

    def write(self, entry_id: str, document: str, *, if_match: str = "",
              only_if_absent: bool = False) -> bool:
        """PUT the document. Returns whether anything actually changed.

        One call for both cases, because a PUT states what the object
        should say and existence is expressed by the precondition:
        `If-None-Match: *` for "only if the id is free", `If-Match` for
        "only if it still says this". A body identical to what is stored
        writes nothing and says so with Ochakai-Unchanged, so a daily run
        over an unchanged table leaves no revision behind.
        """
        headers = dict(self.headers, **{"Content-Type": "text/markdown"})
        if only_if_absent:
            headers["If-None-Match"] = "*"
        elif if_match:
            headers["If-Match"] = if_match
        r = requests.put(self._at(entry_id), data=document.encode("utf-8"),
                         headers=headers, timeout=TIMEOUT)
        r.raise_for_status()
        return r.headers.get("Ochakai-Unchanged") != "true"


def ruled_on(view: dict) -> str:
    """Why an unstamped entry is a person's now, or "" while it is the sync's.

    The rule for entries written before the `projection` stamp existed,
    and only for those. Without the stamp a verified entry cannot be told
    from an edited one — verifying a draft is an edit by the verifier —
    so both stay frozen, as they always were. The lifecycle and the trust
    tier are read separately because ochakai keeps them separate (design
    doc 0075 §4.1): verifying does not move a stable entry's status.
    """
    summary = view.get("summary", {})
    if summary.get("trust", "unverified") != "unverified":
        return summary["trust"]
    status = summary.get("status", "stable")
    return "" if status == "draft" else status


def upsert(api: Ochakai, entry_id: str, render, identity: str, counts: dict) -> None:
    """Write the projection, unless a person has written in the entry.

    `render(status)` returns the stamped document with that status.

    The rule, in full: an entry is the projection's while the text
    standing there is the text the projection wrote — the stamp's `text`
    digest still matches. A person who **edits** it takes it over for
    good. A person who only **verifies** it does not: the sync goes on
    following the table, and when the table's shape changes the write
    lapses the verification, the entry turns unverified, and it waits in
    the edited queue for a person or the confirmation job (decision
    0160). A published entry whose shape has not changed is left alone —
    today's row count is not worth a lapsed verification — and keeps the
    status a person gave it. Every write is conditional on the version it
    read, so an edit landing between the read and the write loses the
    race instead of being erased by it (design doc 0030).
    """
    view, etag = api.read(entry_id)
    if view is None:
        api.write(entry_id, render("draft"), only_if_absent=True)
        counts["written"] += 1
        print(f"create {entry_id}", file=sys.stderr)
        return

    stored, stored_etag = api.document(entry_id)
    if stored_etag != etag:
        counts["skipped"] += 1
        print(f"skip   {entry_id} — changed while being read; the next run looks again",
              file=sys.stderr)
        return
    stamp = stamp_of(stored)
    trust = view.get("summary", {}).get("trust", "unverified")

    if stamp is None:
        # Written before the stamp: the old rule decides, and a write it
        # allows brings the stamp in, so the rule converges.
        if verdict := ruled_on(view):
            counts["skipped"] += 1
            print(f"skip   {entry_id} — {verdict}, unstamped", file=sys.stderr)
            return
        by = view.get("observed", {}).get("generated", {}).get("by", {})
        ours = (by.get("producer", "").startswith(PRODUCER_FAMILY)
                or not identity or by.get("name", "") == identity)
        if not ours:
            counts["skipped"] += 1
            print(f"skip   {entry_id} — last written by {by.get('name', '?')}", file=sys.stderr)
            return
        status = "draft"
        document = render(status)
    else:
        if digest(stored) != stamp.get("text"):
            counts["skipped"] += 1
            print(f"skip   {entry_id} — a person has written in it", file=sys.stderr)
            return
        status = status_of(stored)
        document = render(status)
        if status != "draft" and stamp_of(document)["shape"] == stamp.get("shape"):
            counts["unchanged"] += 1
            print(f"same   {entry_id} — shape unchanged", file=sys.stderr)
            return

    if api.write(entry_id, document, if_match=etag):
        counts["written"] += 1
        if trust != "unverified":
            counts["lapsed"] += 1
            print(f"follow {entry_id} — the table changed; the {trust} verification lapses",
                  file=sys.stderr)
        else:
            print(f"sync   {entry_id}", file=sys.stderr)
    else:
        counts["unchanged"] += 1
        print(f"same   {entry_id}", file=sys.stderr)


def confirm(api: Ochakai, entry_id: str, render, identity: str, counts: dict) -> None:
    """Verify the entry if it still says what BigQuery says. Writes nothing.

    This is a confirmation job's ruling, recorded under its own
    `process:` identity and read as `machine-confirmed` (decision 0160).
    It confirms only what a person delegated it, and the delegation is
    narrow on purpose:

    - **published entries only.** Verifying a draft publishes it
      (decision 0157); publishing is a person's call, so a draft waits.
    - **the projection's own text only.** An entry a person has written
      in holds their words, and a person confirms those.
    - **never its own write.** The last writer is not this identity: a
      writer confirming its own write says nothing.
    - **what the source says now.** The shape projected from BigQuery
      this minute matches the stamped shape. An entry that drifted is
      left for the next sync, which corrects it.

    A ruling takes no precondition, so the ETag is read again after the
    verification; if it moved, a write landed in between and the
    verification stands on content this run never checked. That is
    reported as `raced`, for a person to look at.
    """
    view, etag = api.read(entry_id)
    if view is None:
        counts["missing"] += 1
        print(f"gone   {entry_id} — no entry; the sync writes it first", file=sys.stderr)
        return
    if view.get("summary", {}).get("trust", "unverified") != "unverified":
        counts["standing"] += 1
        return
    stored, stored_etag = api.document(entry_id)
    stamp = stamp_of(stored)
    by = view.get("observed", {}).get("generated", {}).get("by", {})
    if stored_etag != etag:
        reason, bucket = "changed while being read", "skipped"
    elif status_of(stored) == "draft":
        reason, bucket = "a draft; a person publishes it first", "drafts"
    elif stamp is None or digest(stored) != stamp.get("text"):
        reason, bucket = "a person has written in it; a person confirms it", "edited"
    elif by.get("name", "") == identity:
        reason, bucket = "this identity wrote it; the writer does not confirm", "own"
    elif stamp_of(render(status_of(stored)))["shape"] != stamp.get("shape"):
        reason, bucket = "no longer what BigQuery says; the next sync corrects it", "drifted"
    else:
        api.verify(entry_id)
        _, after = api.read(entry_id)
        if after != etag:
            counts["raced"] += 1
            print(f"RACED  {entry_id} — written while being confirmed; check it", file=sys.stderr)
            return
        counts["confirmed"] += 1
        print(f"verify {entry_id}", file=sys.stderr)
        return
    counts[bucket] += 1
    print(f"skip   {entry_id} — {reason}", file=sys.stderr)


# -------------------------------------------------------------------- run


def usage_counts(client: bigquery.Client, project: str, region: str, days: int) -> dict:
    """Query counts per table from the job history.

    Seeing anyone else's jobs needs bigquery.jobs.listAll
    (roles/bigquery.resourceViewer). Without it this counts only the jobs
    this account ran — which is worse than counting nothing, because the
    numbers still look plausible.
    """
    sql = f"""
        SELECT ref.dataset_id AS dataset_id,
               ref.table_id   AS table_id,
               COUNT(*)                     AS queries,
               COUNT(DISTINCT j.user_email) AS users
        FROM `region-{region}`.INFORMATION_SCHEMA.JOBS AS j,
             UNNEST(j.referenced_tables) AS ref
        WHERE j.creation_time >= TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL {days} DAY)
          AND j.job_type = 'QUERY'
          AND j.state = 'DONE'
          AND j.error_result IS NULL
          AND ref.project_id = @project
        GROUP BY dataset_id, table_id
    """
    config = bigquery.QueryJobConfig(
        query_parameters=[bigquery.ScalarQueryParameter("project", "STRING", project)]
    )
    return {
        f"{row.dataset_id}.{row.table_id}": {"queries": row.queries, "users": row.users}
        for row in client.query(sql, job_config=config).result()
    }


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--project", required=True, help="project holding the tables")
    p.add_argument("--datasets", required=True, nargs="+",
                   help="datasets to sync. There is no 'all datasets' default on "
                        "purpose: scope is the one knob that keeps a curated base curated")
    p.add_argument("--ochakai-url", required=True, help="e.g. https://ochakai-<hash>.run.app")
    p.add_argument("--jobs-region", default="",
                   help="region for INFORMATION_SCHEMA.JOBS, e.g. us or asia-northeast1. "
                        "Unset skips the job history and writes no usage counts")
    p.add_argument("--usage-days", type=int, default=30)
    p.add_argument("--frequent-threshold", type=int, default=30,
                   help="queries over the window at or above which the entry is "
                        "tagged frequently-queried")
    p.add_argument("--prefix", default="catalog/bigquery", help="id prefix")
    p.add_argument("--sync-identity", default="",
                   help="the account this runs as (default: the ID token's email claim)")
    p.add_argument("--confirm", action="store_true",
                   help="write nothing; verify the published entries that still say what "
                        "BigQuery says. Run it under a different identity from the sync")
    p.add_argument("--dry-run", action="store_true", help="print the documents instead of writing")
    args = p.parse_args()

    today = datetime.datetime.now(datetime.timezone.utc).date()
    window = ((today - datetime.timedelta(days=args.usage_days)).isoformat(), today.isoformat())

    token = "" if args.dry_run else id_token_for(args.ochakai_url)
    identity = args.sync_identity or identity_from(token)
    if args.confirm and not args.dry_run and not identity:
        # Without its own name the job cannot tell its own writes from
        # the sync's, and "never its own write" is the one rule it keeps
        # by itself.
        print("--confirm needs an identity: run it with an ID token for its own "
              "service account, or name it with --sync-identity", file=sys.stderr)
        return 2
    api = Ochakai(args.ochakai_url, token, CONFIRM_PRODUCER if args.confirm else PRODUCER)
    client = bigquery.Client(project=args.project)
    step = confirm if args.confirm else upsert

    usage = {}
    # A confirmation compares shapes, which leave the query counts out.
    if args.jobs_region and not args.confirm:
        print(f"reading job history for the last {args.usage_days} days "
              f"in region-{args.jobs_region}", file=sys.stderr)
        usage = usage_counts(client, args.project, args.jobs_region, args.usage_days)

    if args.confirm:
        counts = {"tables_seen": 0, "confirmed": 0, "standing": 0, "drafts": 0,
                  "edited": 0, "own": 0, "drifted": 0, "raced": 0,
                  "skipped": 0, "missing": 0, "failed": 0}
    else:
        counts = {"tables_seen": 0, "written": 0, "unchanged": 0, "lapsed": 0,
                  "skipped": 0, "missing": 0, "failed": 0}
    for dataset in args.datasets:
        # (name, first line of its description) for the dataset entry: the
        # tables this run actually read, which is the only list it may claim.
        tables: list[tuple[str, str]] = []
        listed = [item.table_id for item in client.list_tables(dataset)
                  if item.table_type in ("TABLE", "VIEW")]
        # A date-sharded table is one entry, read through its latest
        # shard, so tables_seen counts entries: one outcome each is what
        # the attester's fidelity check conserves.
        for name, members in fold_shards(listed):
            counts["tables_seen"] += 1
            shards = members if len(members) > 1 else None
            fq = f"{args.project}.{dataset}.{name}"
            if shards:
                fq = f"{args.project}.{dataset}.{name}*"
            entry_id = f"{args.prefix}/{args.project}/{dataset}/{name}"
            # Job history names the shard a query read, so a sharded
            # table's queries are its shards' added up. Its accounts are
            # the most any one shard saw — a floor, because one account
            # reading two shards is still one account.
            hits = [usage[f"{dataset}.{m}"] for m in members if f"{dataset}.{m}" in usage]
            used = {"queries": sum(h["queries"] for h in hits),
                    "users": max(h["users"] for h in hits)} if hits else None
            try:
                table = client.get_table(f"{args.project}.{dataset}.{members[-1]}")
                tables.append((name, (table.description or "").split("\n")[0]))

                def render(status, table=table, fq=fq, used=used, shards=shards):
                    full = build_document(table, fq, dataset, used, window,
                                          args.frequent_threshold, shards, status=status)
                    shape = build_document(table, fq, dataset, used, window,
                                           args.frequent_threshold, shards, status=status,
                                           observe=False)
                    return stamped(full, shape)

                if args.dry_run:
                    # The document, exactly as it would be written: what
                    # goes over the wire is what an export brings back and
                    # what `ochakai get` prints, so a dry run is readable
                    # by the person who would have to review the entry.
                    print(f"=== {entry_id}.md")
                    print(render("draft"))
                    continue
                step(api, entry_id, render, identity, counts)
            except NotFound:
                # Dropped between the listing and the read. Deletion is a
                # warehouse's ordinary day, so it is an outcome, not a
                # failure — a nightly job that turns red for it is a red
                # nobody reads. The entry it leaves behind stays (no
                # deletes, below); a catalog that actually collapses is the
                # attester's continuity check, not this run's exit code.
                counts["missing"] += 1
                print(f"gone   {entry_id} — dropped between list and read", file=sys.stderr)
            except Exception as err:  # noqa: BLE001 — one bad table is not a bad run
                counts["failed"] += 1
                print(f"FAIL   {entry_id} — {err}", file=sys.stderr)

        # One entry for the dataset itself, listing the tables read above —
        # written here, and only here, because this loop enumerated the
        # whole dataset and can vouch for the list it writes.
        entry_id = f"{args.prefix}/{args.project}/{dataset}"
        try:
            ds = client.get_dataset(dataset)

            def render(status, ds=ds, tables=tables):
                # A dataset entry observes nothing, so its shape is itself.
                document = build_dataset_document(ds, args.project, dataset, tables,
                                                  args.prefix, status=status)
                return stamped(document, document)

            if args.dry_run:
                print(f"=== {entry_id}.md")
                print(render("draft"))
            else:
                step(api, entry_id, render, identity, counts)
        except NotFound:
            counts["missing"] += 1
            print(f"gone   {entry_id} — dropped between list and read", file=sys.stderr)
        except Exception as err:  # noqa: BLE001
            counts["failed"] += 1
            print(f"FAIL   {entry_id} — {err}", file=sys.stderr)

    # The receipt the entry's executor declares. Every field here is one a
    # run has to bring back; checking them is the consumer's job, never
    # ochakai's (OKF SPEC §10.5).
    #
    # The scope fields are not decoration. Each entry id is derived as
    # <prefix>/<project>/<dataset>/<table>, so these four values decide
    # *which* catalog a run refreshed. A run under a different prefix
    # writes a whole second catalog at addresses nobody is watching and
    # leaves the first to go stale in silence — which is why
    # /attesters/catalog-sync.py compares them before it looks at a single
    # count, the way the reference bundle's sql_equality.py compares the
    # SQL that ran against the SQL that was sanctioned.
    print(json.dumps({
        ("confirm_identity" if args.confirm else "sync_identity"): identity,
        "project": args.project,
        "datasets": sorted(args.datasets),
        "prefix": args.prefix,
        **counts,
    }))
    return 1 if counts["failed"] or counts.get("raced") else 0


if __name__ == "__main__":
    sys.exit(main())
