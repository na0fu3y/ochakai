---
name: mutation-sweep
description: Find what the Go tests do not check, by mutating the lines changed since the last sweep and reading the code beside each mutant no test noticed. Use when asked to run mutation testing, to look for test gaps, or to sweep what landed recently.
---

# Sweeping for what no test checks

**Swept through:** `04566ee` (2026-12-31)

A sweep covers the lines changed since that commit and ends by moving it.
Lines that did not change are not swept again: their survivors were
judged last time, and come back the same.

**The survivors are where to read, not the result.** The first sweep
(#1096–#1103) found an agent turn anybody could read and a verification
that covered content nobody had verified, beside mutants that were small
in themselves. So there is no score to reach, and nothing waits for a
sweep: not a PR, not a release.

## 1. Run it

The tool stays out of `go.mod`:

```bash
go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.10.2
```

Without a database the integration tests skip, and every line only they
cover looks untested. Use a throwaway one, never the dogfood instance's:

```bash
docker run -d --rm --name ochakai-sweep -p 127.0.0.1:55439:5432 \
  -e POSTGRES_USER=t -e POSTGRES_PASSWORD=t -e POSTGRES_DB=t \
  pgvector/pgvector:pg17 -c max_connections=800 -c fsync=off
export OCHAKAI_TEST_DATABASE_URL='postgres://t:t@localhost:55439/t?sslmode=disable'

git fetch origin && git switch -c claude/mutation-sweep origin/main
gremlins unleash ./... --diff <swept through> --coverpkg ./... \
  --workers 1 --timeout-coefficient 6 --output-diff-statuses l > sweep.txt 2>&1
grep -E '^ *(LIVED|NOT COVERED|RUN TIMED OUT)' sweep.txt
```

- `--workers 1`, because two test runs on one database fail each other's
  tests, and a test that failed for that reason counts as a kill.
- `--coverpkg ./...`, because much of `service`, `store` and `okf` is
  tested from `restapi`.

Ten days of changes, 187 mutants, took eleven minutes. Keep `sweep.txt`
out of the commit.

## 2. Drop the ones another package's test catches

The run above tries a mutant against its own package's tests only. Try
each `LIVED` one against all of them, one at a time, about half a minute
each:

```bash
gremlins unleash ./internal/<pkg> -i --mutant '<id in brackets>' \
  --coverpkg ./... --timeout-coefficient 6
```

`NOT COVERED` needs no second run: no test reaches the line. A `RUN TIMED
OUT` is a mutant that hung the tests, so they would notice it.

## 3. Read, then decide

Read the function around each one that is left, and what calls it, before
writing anything. Ask what the line is for and whether it does that — then
whether its neighbours have the same gap, since a line that did not change
was not mutated. Each survivor ends one of three ways:

- **A test is missing.** Write it, apply the mutation by hand, and see the
  test fail — the test, not the build. Test what a user or a caller would
  notice, not the mutated expression. A survivor whose only possible test
  repeats the code gets none, and the PR says so.
- **The code is wrong.** Fix it test first, in its own PR.
- **Nothing changes.** Some mutants behave the same as the code: `>` for
  `>=` where the two can never be equal. Say why in the PR. Do not
  rewrite the code to make one go away.

Where the right behaviour is not written down in `docs/spec`, ask the
person. A test that pins whatever the code does today settles the question
without anybody having answered it.

## 4. Close it

Move **Swept through** to the `origin/main` commit the run was made on, in
the same PR as the tests. The PR says how many mutants there were, how
many were left after step 2, and what became of each. Then
`docker stop ochakai-sweep`.

## What it does not find

A check nobody wrote: there is no line to mutate. The web UI's JavaScript
and the browser smoke, where #1142 found checks that were true of any
page: the tool reads Go only. SQL inside a string.
