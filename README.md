# DeltaPrice

Periodic price and stock tracking for Vietnamese electronics retailers.
Phase 1 implements a bounded GearVN product extraction CLI. It writes observed
data to JSON Lines; it does not store history or discover the catalog.

## Requirements

- Go 1.27 or newer.
- Direct HTTPS access to `gearvn.com` for explicitly enabled live runs.
- `golang.org/x/net/html` is the only external package used. Dependencies and
  checksums are pinned in `go.mod` and `go.sum`.

## Local setup

From the repository root:

```sh
go mod download
go build ./cmd/crawler
./crawler -help
```

No database, frontend, environment file, or credentials are required for this
phase. Live requests require direct network access and explicit opt-in below.

## Run

Network requests require an explicit `-live` flag:

```sh
go run ./cmd/crawler -live \
  https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa \
  https://gearvn.com/products/laptop-gaming-acer-aspire-7-a715-59g-59rd
```

Supply one to five absolute HTTPS product URLs. Exact duplicate inputs are
observed once. Only the exact host `gearvn.com` and product slug paths are
supported; queries (including variant selectors), fragments, explicit ports,
credentials, and other hosts are rejected rather than silently normalized.
Place flags before URLs. `go run ./cmd/crawler -help` lists available flags.

Each stdout line contains the submitted URL, attempt time, and either an
`observation` or a `failure`. Prices are integer VND with source provenance.
Visible prices must belong to a verified primary product summary region;
recommendation, content-slot, and accessory regions cannot supply them. Unknown
layouts leave the displayed reference price unknown with a warning. Visible
selling-price conflicts fail extraction even if reference markup is malformed.
The visible reference price and JSON-LD reference price remain separate;
disagreements produce a warning. Missing reference prices are `null`. Stock
is `in_stock`, `out_of_stock`, or `unknown`; stock refers only to the default
online listing, not nationwide or branch inventory.

Successful observations require a valid positive selling price. A failed
fetch/extraction never emits an observation, zero price, or out-of-stock claim.
Missing/unrecognized availability remains unknown. Internal product/variant IDs
remain unset; the canonical URL identifies the retailer listing and SKU is
supporting evidence. There is no cross-retailer product matching.

A JSON summary and any diagnostic error go to stderr. Summary counts distinguish
successful, failed, and skipped unique URLs. Exit status is 0 for a complete run
(warnings allowed) or help, 1 for an incomplete run/output error, and 2 for flag
or configuration errors. Invalid URLs fail before network access and exit 1.

## Safety limits

| Setting | Default / bound |
| --- | --- |
| Product URLs | 1–5 |
| Active requests | 1 |
| `-interval` | 2s minimum; robots crawl-delay may increase it |
| `-request-timeout` | 25s maximum |
| `-run-timeout` | 3m maximum |
| `-max-requests` | 10 maximum, including robots, redirects, and explicit retries |
| `-max-body-bytes` | 5 MiB maximum, after HTTP decompression |
| `-retries` | 1 maximum |

These are project safeguards, not GearVN-published quotas. A fresh robots policy
is required for each run. CR, LF, and CRLF records and validated user-agent
tokens prevent malformed grouping from becoming allow-all. Its applicable
groups, allow/disallow rules, wildcard paths, and crawl-delay are checked.
Missing, denied, malformed, or unsupported policy responses stop the run.
This is a small robots parser for the observed
policy, not a general crawler framework. Review access terms before broader use.

The client uses an identifiable User-Agent, verifies TLS, disables environment
proxies, checks DNS answers against public-address restrictions, and dials the
checked numeric IP. Redirects must remain supported product URLs and pass the
same policy checks; at most three redirects are followed. Redirected robots
responses are rejected. No API paths, login, CAPTCHA solving, or block evasion
are supported.

Network failures and HTTP 500/502/503/504 may receive one explicit retry with
backoff and jitter. `Retry-After` applies across subsequent products and redirects,
including exhausted or disabled retries. Delta-seconds and HTTP-date values are
supported. A cooldown that cannot fit the remaining deadline defers the run
immediately as a `timeout` failure with a `retry_after` timestamp. Successful
responses already received are retained before deferring further requests. HTTP 429
ends the run and reports the earliest retry time when supplied; no further
request is sent. Denial, recognized challenge pages, policy rejection, timeout,
cancellation, and exhausted request budget also stop the run. Other listing
failures are reported and the next bounded input can proceed. Requests and
waits are cancellable using SIGINT/SIGTERM. Full responses are not retained.

## Verify offline

```sh
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build ./cmd/crawler
```

Format changed Go files with `gofmt -w <files>`. Tests use recorded minimal
fixtures, synthetic edge cases, and isolated loopback HTTP servers. They require
no live retailer, database, credentials, or notifications. The command above
under Run is the opt-in live smoke test; it uses three requests in the normal
case (robots plus two products). Do not run it as an ordinary automated test.

GitHub Actions runs the same offline verification on pull requests targeting
`main` and pushes to `main`, including formatting checks. Official checkout and
setup-go actions are pinned to verified v6 commits; Go comes from `go.mod`.
The workflow has read-only permissions, dependency caching, superseded-run
cancellation, and a ten-minute timeout. It performs no live crawling or deployment.

Start a coding session with [the handoff](docs/HANDOFF.md), then read
[project context](docs/PROJECT_CONTEXT.md) and [the roadmap](docs/ROADMAP.md).
See [the GearVN investigation](docs/gearvn-investigation.md) for source provenance
and remaining limitations. Catalog discovery,
concurrent workers, persistence, authentication, scheduling, alerts, API, and
frontend work are outside Phase 1.
