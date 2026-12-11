# Session handoff — 2026-12-11

Primary entry point for the next coding session. Read local `AGENTS.md` if
present, then this file, [PROJECT_CONTEXT.md](PROJECT_CONTEXT.md), and
[ROADMAP.md](ROADMAP.md). Read source selectively after identifying the task.
Git/CI observations below are dated snapshots; refresh them before acting.

## Current state and delivery

- Branch: `fix/gearvn-crawler-correctness`, based on `origin/main` at `82b0194`.
- [PR #1](https://github.com/LiLQD/DeltaPrice/pull/1) merged baseline extraction
  at `b3835f3` from `a080f2c`. It did **not** include the four later fix commits.
- `main` subsequently deleted tracked `AGENTS.md` in `82b0194`. This deletion is
  preserved. The local file survives, is ignored, and has updated bootstrap/end
  procedures. Do not force-add it. On a fresh clone it may be absent; durable
  product decisions and approval rules are in PROJECT_CONTEXT.md.
- [PR #2](https://github.com/LiLQD/DeltaPrice/pull/2) is the open follow-up for
  the four correctness fixes, offline CI, and this documentation. **Not merged.**
- Phase 1 is not complete until the fixes are reviewed and merged with explicit
  approval. Phase 2 has not started and is not authorized.

Original commits remain on local branch `feat/gearvn-product-crawler`; no reset,
force-push, or history replacement was used:

| Preserved original | Transferred commit | Purpose |
| --- | --- | --- |
| `bea917b` | `6b043eb` | Bound primary prices; independently validate selling |
| `f1e3f02` | `dd399b4` | Origin-wide cooldowns across retries/requests |
| `cac436d` | `1bdcb64` | Robots separators and group validation |
| `f08a388` | `16fad35` | Pinned offline CI; excludes tracked AGENTS.md edit |

The original four commits were not pushed before PR #1 merged. Use PR #2 rather
than trying to update/reopen PR #1. Documentation commits follow these four
transferred commits; `git log origin/main..HEAD` gives the complete local series.

## Verification and CI

After transfer onto current main, all passed locally with Go
`go1.27.5-X:nodwarf5` on Linux:

```sh
gofmt -w <changed Go files>       # subsequent gofmt -l was empty
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build ./cmd/crawler
git diff --check origin/main...HEAD
```

Standalone `actionlint` v1.7.12 passed for `.github/workflows/ci.yml`; no tool
dependency was added to go.mod. Tests needed sandbox permission for isolated
loopback sockets. Go cache/module cache were placed under `/tmp`; normal CI uses
the standard cache. The suite is offline; no live scraping was repeated for the
review fixes or follow-up delivery.

Remote CI: `verify` **passed** at code/CI commit `16fad35` on 2026-12-11
([run 48800799814](https://github.com/LiLQD/DeltaPrice/actions/runs/48800799814)).
Every formatting/vet/test/race/build step succeeded. Subsequent changes in this
delivery are documentation only; refresh the [live PR checks](https://github.com/LiLQD/DeltaPrice/pull/2/checks)
for the latest documentation commit's result rather than assuming this snapshot
is current. No implementation or CI blocker was known at that verified run.
The workflow uses pinned official checkout/setup-go v6 commits, go.mod version,
dependency caching, read-only permissions, superseded-run cancellation and a
ten-minute timeout. It checks formatting, vet, tests, race detection and build;
there is no schedule, live fetch, deployment, or secret requirement.

## Completed functionality

Explicit `-live` CLI for 1–5 GearVN URLs; canonical-URL deduplication; JSON Lines
observations/failures and stderr summary; positive integer VND with provenance;
separate visible/structured references; known/unknown stock; default online scope.
The reusable sequential HTTP client validates URLs/redirects/public DNS addresses,
pins checked numeric IPs, verifies TLS, disables proxies, and bounds response size,
requests, retries, timeouts and pacing. Cancellation and failed observations do
not fabricate stock or price. No database, history, workers, API, auth, frontend,
notifications or scheduled collection exists.

## Four independent review findings and fixes

All regression groups were confirmed failing against original production files
at `a080f2c` via a read-only Go overlay, then passing with fixes. Existing test
assertions were preserved. Edge cases are synthetic, not live GearVN claims.

| Finding/root cause | Implemented fix | Regression location |
| --- | --- | --- |
| P1: ancestor search escaped into recommendations | Require unique verified primary-summary region and matching heading/SKU; skip nested offer/content/hidden regions; unsupported reference is unknown with warning | `internal/crawler/gearvn/price_regression_test.go`: `TestReferencePriceCannotEscapePrimaryRegion`, `TestPrimaryRegionBoundaries` |
| P2: Retry-After existed only inside retry eligibility | Persist retailer cooldown, gate every next request/redirect, parse seconds/date, cancel waits; impossible cooldown defers immediately with timeout outcome + retry timestamp | `internal/crawler/cooldown_regression_test.go`: disabled/exhausted retries, redirects, budget, cancellation and retained successful response |
| P2: optional reference ambiguity discarded selling evidence | Parse/validate primary selling independently; missing/malformed/duplicate reference cannot suppress conflict rejection | `internal/crawler/gearvn/price_regression_test.go`: `TestSellingConflictSurvivesReferenceFailures` |
| P2: LF scanner treated CR-only policy as one unmatched agent | Normalize CR/LF/CRLF; validate RFC agent tokens, UTF-8 and malformed rule characters; retain group/rule precedence | `internal/crawler/gearvn/policy_regression_test.go`: line endings, malformed agents/paths, mixed-record grouping |

## Important source files

| File | Responsibility |
| --- | --- |
| `cmd/crawler/main.go` | Opt-in, flags, signal cancellation, output/exit status |
| `internal/crawler/runner.go` | Policy preflight, sequential orchestration, results/summary |
| `internal/crawler/http.go` | Safe transport, budgets, pacing, cooldowns/retries, body limits |
| `internal/crawler/gearvn/url.go` | Exact host/scheme/product-path allowlist; reject queries/fragments/ports |
| `internal/crawler/gearvn/parse.go` | Typed JSON-LD selection and bounded primary visible prices |
| `internal/crawler/gearvn/policy.go` | Robots groups/path rules and crawl delay |
| `internal/product/observation.go` | Listing observation, nullable prices, stock and provenance |
| `internal/crawler/gearvn/testdata/` | Two minimal recorded fixtures and provenance README |
| `.github/workflows/ci.yml` | Offline verification only |

## GearVN evidence and remaining risks

See [gearvn-investigation.md](gearvn-investigation.md) for dated links/counts.
Unauthenticated Go HTTP retrieved HTML, product JSON-LD and sitemaps. Both saved
sample pages contain `data-product-summary-region="true"`; require the matching
heading and standalone SKU inside it. Never broaden extraction when it is missing.
Selling price comes from the matching JSON-LD Offer, cross-checked against visible
evidence; crossed-out HTML and JSON-LD strikethrough can differ and remain separate.
Next.js hydration exposes IDs but is intentionally not a production dependency.

Robots observations: public product/collection pages allowed; `/api/`, cart,
checkout, account and design-system paths disallowed; named-bot/content-use
restrictions exist. No numeric quota or crawl-delay was observed. Do not bypass
blocks or infer a reuse license. The client refreshes policy and stops/defer on
denial/throttling. Two-second pacing is a project safeguard, not a retailer quota.

Only monitor/laptop samples were verified live. Multi-variant URLs, broader
promotion eligibility, out-of-stock/region semantics, all-category completeness,
final-page termination and sustainable throughput remain unverified. Canonical
listing identity is not an exact-product match. Browser MCP could not start
because configured Chrome was missing. Provider limits/session deployment and
storage savings are unverified. Source drift can yield unknown/failed extraction.

## Exact next task and approval gates

Pending delivery state: PR #2 remains unmerged and requires human review and
explicit merge authorization. This handoff/context/roadmap is part of that PR;
local-only AGENTS.md is intentionally excluded. No Phase 2 work is pending in
the working tree. Use `git status` to distinguish later edits from this snapshot.

**Next task:** refresh status and independently review PR #2's final diff/CI and
handoff. Resolve only relevant review failures under the approved fixes scope.
Obtain explicit user approval before merging. Do not begin Phase 2 automatically.

```sh
git status --short
git branch --show-current
git fetch origin
gh pr view 2 --repo LiLQD/DeltaPrice
gh pr checks 2 --repo LiLQD/DeltaPrice
git diff origin/main...HEAD --stat
```

After Phase 1 is accepted, the next separately approved planning task would be
Phase 2 bounded discovery and representative profiling: source permissions,
category sample/budgets, identity/resume strategy and measured data quality.
No Phase 2 implementation plan has been approved. Later schema/API/auth/alerts,
matching, paid resources and deployments require approval; see PROJECT_CONTEXT.md
for outstanding product decisions. Keep this handoff and ROADMAP current and
remove obsolete status after each substantial task.
