---
name: release
description: Cut an ochakai release — the version-bump PR, the annotated tag, the release body, and the post-tag verification. Use when asked to release, cut a version, tag, or prepare a release PR.
---

# Cutting an ochakai release

A release is a tag. Everything else is automation — but three files carry
a version number the tag does not update, the release body is only as
good as the tag message it is copied from, and a pushed tag is permanent
because the Go module proxy caches it forever. So the work is: a reviewed
PR, then a tag, then verification.

[CONTRIBUTING.md](../../../CONTRIBUTING.md) is the reference; this skill
is the running order and the traps.

## 0. Find out where you actually are

Never infer the current version from `CHANGELOG.md` alone — it is what a
PR *proposes*, not what is published.

```bash
gh release list --limit 5 && git fetch --tags && git log --oneline -5 origin/main
```

Then decide the number. While the major version is 0:

- any **BREAKING** entry in the unreleased section → bump the **minor**
- otherwise → bump the patch

Check CI is green on `main` before starting. Do not prepare a release on
top of a red main.

Then look for `### Unfinished` under `## [Unreleased]`. If it is there,
`main` cannot be released: ask whether to finish the work or take it out.
Never delete the line, or move it into the fresh `Unreleased`, to get a
green PR. A fix that cannot wait goes out from the last tag instead:

```bash
git switch -c claude/<topic> v<prev>
# one commit: the fix, and the five version files of step 1
git merge origin/main   # keep main's Unreleased above the new section
```

Open the PR from that branch and merge it with a merge commit. In step 2,
tag the one commit, not `origin/main`.

## 1. The preparation PR

Branch off `origin/main`. Five files carry a version number.
`TestReleaseVersionsAgree` fails on four of
them, so a forgotten bump is a red test rather than a stale page:

1. **`CHANGELOG.md`**
   - `## [Unreleased]` → `## [x.y.z] - YYYY-MM-DD` (tag date, JST)
   - add a fresh empty `## [Unreleased]` above it
   - at the bottom: add `[x.y.z]: …/compare/v<prev>...vx.y.z` and
     repoint `[Unreleased]` at the new tag
2. **`api/openapi.yaml`** — `info.version`
3. **`.github/ISSUE_TEMPLATE/bug_report.yml`** — the version placeholder
4. **`deploy/cloudrun/README.md`** — the hand-set `export VERSION=`
   example, for the reader with no `gh` CLI
5. **`deploy/terraform/terraform.tfvars.example`** — `image_tag`. Unlike
   the four above it is not a sentence about a version but a value that
   gets applied, so a stale pin deploys the stale image

`grep -rn '<prev>' --exclude-dir=.git .` catches a sixth if one appears;
`CHANGELOG.md` and `docs/decisions` name old versions legitimately, so read
the hits rather than replacing them.

Read the unreleased entries as you go and confirm they match what
actually landed. The commits that go missing are the ones that widen no
surface — a search fix, a ranking change — because nothing counts them;
`git log v<prev>..origin/main --stat` and a look at every PR that moved
a non-test file under `internal/` is the sweep that found #709, #715 and
#716 after the fact. The `changelog` workflow now asks this of every PR,
so a miss here means somebody labeled one `no-changelog`; read those.
Then check that nothing landed *below* `## [Unreleased]`: a PR branched
before the previous release and merged after it drops its entry into the
section that was just tagged, and git raises no conflict. A missing
entry is much cheaper to fix now than after the tag.

Run `scripts/check` and open the PR. Merge it before tagging.

## 2. Tag the merged commit

Annotated, and **the message is the release notes** — that is the repo's
habit. Commits and code comments are English, but Japanese is fine in a
tag message and release body.

```bash
git fetch origin && git checkout -B rel origin/main
git tag -a vX.Y.Z --cleanup=verbatim -F notes.md
git push origin vX.Y.Z
```

**`--cleanup=verbatim` is not optional.** Without it git strips every
line that starts with `#` as a comment — and the release notes are
Markdown, so `## 検索` and every heading under it vanish silently. The
tag looks fine in `git tag -l`; the gap shows on the Releases page.
v0.26.3 was tagged twice for this reason. Read the result back before
pushing: `git tag -l --format='%(contents)' vX.Y.Z | head -20`.

Pushing runs [release.yaml](../../../.github/workflows/release.yaml). Its
`gate` job runs all of `ci.yaml` on the tagged commit first, and nothing
is published until that passes. A red gate has shipped nothing: re-run the
failed jobs if the runner was at fault, otherwise fix it in a PR and tag
the next patch — do not move the tag. Then one
job publishes the multi-arch image to GHCR with SBOM and provenance, the
other runs goreleaser for the archives, `checksums.txt`, and provenance.

## 3. The release body

**goreleaser's own changelog generation is disabled** (`.goreleaser.yaml`
— notes are written by hand), so the release it creates would come out
with an **empty** body. The workflow fills it from the annotated tag's
message, so the tag you wrote in step 2 is already on the Releases page —
which is the real reason to write that message properly rather than
leaving it for later.

**A published release here is immutable, so the workflow assembles a
draft and publishes it last.** goreleaser creates the release as a draft
(`release.draft`), the bundle, the notes and the attestations go on, and
a final step flips `--draft=false`. Anything that tries to add an asset
to an already-published release gets HTTP 422 — which is how v0.21.0
shipped with no bundle, no notes and no archive attestations: the upload
failed first and `set -e` took the steps behind it down. If you ever see
that 422 again, the fix is the *order*, not a retry. A release body can
still be edited after publication (`gh release edit --notes-file`);
assets cannot.

This is why the trap is upstream: a thin tag message is now a thin
release page, immediately and publicly. Write for an operator upgrading —
which migrations run, whether `updated_at` moves (held ETags,
`generated.at`), whether re-embedding is needed, and what a client
reading the old shape must change.

To add upgrade and install sections on top of it, edit the release; the
body is replaced wholesale, so start from what is already there:

```bash
git tag -l --format='%(contents)' vX.Y.Z | tail -n +3 > notes.md
# add the upgrade + install sections to notes.md
gh release edit vX.Y.Z --notes-file notes.md
```

A release drafted with its body *before* the tag was pushed keeps that
body — the workflow only writes into an empty one.

## 4. Verify what shipped

Do this rather than trusting the green check.

```bash
gh release view vX.Y.Z --json assets -q '.assets[].name'
gh release view vX.Y.Z --json body -q '.body' | head -5
```

Expect **6 archives, `ochakai_X.Y.Z.mcpb`, and `checksums.txt`**, and a
body that is the tag message — an empty one means the copy step warned
and skipped (a lightweight tag, or a message with nothing under its title
line). The bundle is not in `checksums.txt`: goreleaser writes that file
before `scripts/mcpb` runs, and the bundle's guarantee is the build
provenance attestation instead
(`gh attestation verify ochakai_X.Y.Z.mcpb -R na0fu3y/ochakai`). Then,
in a scratch directory:

```bash
shasum -a 256 -c checksums.txt --ignore-missing
./ochakai version
gh attestation verify oci://ghcr.io/na0fu3y/ochakai:X.Y.Z -R na0fu3y/ochakai
gh attestation verify ochakai_X.Y.Z_linux_amd64.tar.gz -R na0fu3y/ochakai
gh attestation verify ochakai_X.Y.Z.mcpb -R na0fu3y/ochakai
curl -s https://proxy.golang.org/github.com/na0fu3y/ochakai/@latest
```

`./ochakai version` must print the tag — a mismatch means the ldflags
wiring broke, and it is the one failure the automation cannot see.

If `gh attestation verify oci://…` hangs — it does on some networks,
and so does `docker pull`, while a plain `curl` to the registry answers
— do not wait on it. Read the manifest digest over HTTP and ask the
attestation store directly; one hit is the same proof:

```bash
token=$(curl -s "https://ghcr.io/token?scope=repository:na0fu3y/ochakai:pull" | jq -r .token)
digest=$(curl -sI -H "Authorization: Bearer $token" \
  -H "Accept: application/vnd.oci.image.index.v1+json" \
  https://ghcr.io/v2/na0fu3y/ochakai/manifests/X.Y.Z | tr -d '\r' | awk 'tolower($1)=="docker-content-digest:" {print $2}')
gh api "repos/na0fu3y/ochakai/attestations/$digest" --jq '.attestations | length'   # expect 1
```

## 5. Update demo.ochak.ai

A release moves none of the demo by itself. It is three Cloud Run services
and two jobs: `ochakai-ui` is the page and what demo.ochak.ai points at,
`ochakai` is the sandbox it proxies to, `ochakai-seed` is the private
original the sandbox is restored from, `demo-seed` imports the release's
`examples/demo` into the original, and `demo-reset` copies the original
over the sandbox every six hours. The bundle is baked into the jobs'
image, so a release that changed `examples/demo` keeps serving the old
demo until the image is rebuilt. The services move together: the reset
refuses to copy between two schema versions, and the page is written for
its own release's API.

```bash
for s in ochakai-seed ochakai ochakai-ui; do
  gcloud run services update $s --project ochakai-demo --region asia-northeast1 \
    --image asia-northeast1-docker.pkg.dev/ochakai-demo/ghcr/na0fu3y/ochakai:X.Y.Z
done
deploy/sandbox-reset/build.sh X.Y.Z asia-northeast1-docker.pkg.dev/ochakai-demo/demo-ops/demo-reset
for j in demo-seed demo-reset; do
  gcloud run jobs update $j --project ochakai-demo --region asia-northeast1 \
    --image asia-northeast1-docker.pkg.dev/ochakai-demo/demo-ops/demo-reset:X.Y.Z
done
gcloud run jobs execute demo-seed --project ochakai-demo --region asia-northeast1 --wait
```

A concept the release changed has lost its confirmation. **Confirming it
again is the person's, not yours**: ask them to run this in their own
terminal. It shows each text and asks.

```bash
REVIEWER=human:suzuki@example.jp \
CALLER=demo-curator@ochakai-demo.iam.gserviceaccount.com \
  deploy/sandbox-reset/verify.sh "$(gcloud run services describe ochakai-seed \
    --project ochakai-demo --region asia-northeast1 --format='value(status.url)')"
```

Then publish it:

```bash
gcloud run jobs execute demo-reset --project ochakai-demo --region asia-northeast1 --wait
curl -s https://demo.ochak.ai/api/v1/stats | jq '{version, concepts: .concepts.total, trust: .concepts.trust}'
```

`build.sh` pushes, so docker needs to be signed in to Artifact Registry
first (`gcloud auth configure-docker asia-northeast1-docker.pkg.dev`).
Expect the new version, the bundle's concept count, and five
human-reviewed. That version is the sandbox's; open
<https://demo.ochak.ai> and look at the page too.

## Why the ceremony

A tag is effectively permanent: the module proxy caches it forever and a
bad one can only be retracted in `go.mod`, never withdrawn. That is why
the prep is a reviewed PR rather than a push to `main`, and why the
verification comes before announcing anything.
