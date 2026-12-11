# AGENTS.md — DeltaPrice

## 1. Project purpose

DeltaPrice is a portfolio project intended to be useful in real-world operation: a price and stock tracking system for Vietnamese electronics retailers. Its goals are to:

- Discover supported retailer catalogs automatically and track individual product URLs submitted by users.
- Collect and normalize product prices and availability from supported retailers.
- Preserve observed price changes and expose historical trends without fabricating historical data.
- Compare equivalent product variants across retailers without conflating different products or offers.
- Notify users when a tracked offer meets a price threshold or becomes available again.
- Keep deployment and recurring operating costs at zero for the initial release, subject to verified provider limits.

This is a periodic tracking system, not a real-time feed. The initial scheduling target is twice daily, at 08:00 and 20:00 Asia/Ho_Chi_Minh time. Display when data was last successfully observed.

AI agents may implement complete features, refactor code, write tests, and investigate failures. Prioritize correctness, simplicity, and maintainability over the amount of code produced.

## 2. Architecture and technology

The following stack and product scope are approved. They are requirements for new work, not claims about the current implementation. Inspect the repository before making changes.

- First retailer: GearVN. Support all discoverable product categories over time; do not impose an arbitrary category restriction. Start with a bounded sample before scaling up.
- Discovery: support both automatic catalog discovery and user-submitted product URLs. Share the same retailer adapters and listing identity rules across both paths.
- Geographic scope: the retailer's default online price and availability. Do not claim stock is guaranteed nationwide or merge location-specific offers into a single observation. Multi-region tracking is outside the initial scope.
- Backend and crawler: Go with `net/http`; use standard-library packages such as `encoding/json`, `context`, `log/slog`, and `testing` where appropriate. Do not add Gin, Fiber, Echo, or another HTTP framework without approval.
- Database: PostgreSQL with `pgx` and parameterized handwritten SQL. Use version-controlled SQL migrations; do not introduce an ORM or SQL code generator without approval. Migration tooling remains to be selected.
- Frontend: React + TypeScript + Vite; pnpm only. Preserve the existing lockfile and project conventions.
- Authentication: email/password with server-managed sessions and cookies. Resource ownership must be enforced server-side.
- Scheduled crawler: a Go CLI invoked by GitHub Actions, also runnable locally and on demand.
- Notifications: Telegram. Email alerts are not part of the initial scope.
- Deployment: Neon (PostgreSQL), Render (Go API), Vercel (frontend), and GitHub Actions (CI and scheduled crawler). Verify current free-tier limits, scheduling behavior, network access and cross-origin session requirements before deployment. Do not enable paid resources without approval.
- PostgreSQL is the source of truth. Do not introduce Redis, Kafka, a message broker, a separate search engine, or microservices without a demonstrated need and explicit approval.

Prefer one Go module with separate crawler and API entry points, shared internal packages, and one database. Do not force a monorepo layout or migrate existing files merely to match an example. A possible layout, if starting from an empty repository:

```text
cmd/crawler/        # Scheduled/on-demand crawler CLI
cmd/api/            # HTTP API
internal/          # Domain-specific packages and implementations
  crawler/         # Crawl orchestration, HTTP and retailer adapters
  product/         # Product/offer identity and normalization
  storage/         # PostgreSQL persistence
  alert/           # Alert evaluation and delivery
  httpapi/         # HTTP transport
migrations/        # SQL migrations
web/               # Frontend (when implemented)
.github/workflows/ # CI and scheduled runs
```

Use concrete types by default, small interfaces at meaningful boundaries, explicit dependencies, and composition. Avoid speculative abstraction, framework proliferation, and generic repository/service layers that add no value.

## 3. Agent workflow

- Read relevant code, configuration, tests, and documentation before editing. Inspect `git status` and preserve unrelated user changes.
- For every major feature, first investigate the relevant code and present a concise implementation plan covering scope, data model/API changes, dependencies, failure modes, security, tests, and rollout. Stop before implementation and obtain explicit user approval. Planning and read-only investigation are permitted before approval.
- Major features include new retailer adapters or catalog discovery, schema or public API changes, authentication, alerts, substantial frontend flows, infrastructure, and material architecture changes. Do not split a large feature into small changes to bypass approval. Re-plan and request approval if the approved scope materially changes.
- Small bug fixes, localized refactors, documentation, and tests may proceed directly when they preserve existing contracts and do not change architecture or introduce dependencies.
- Implement the smallest coherent solution that satisfies the requirement. Do not expand scope or change external contracts without a reason.
- Add regression tests for bugs and tests for new behavior. Do not weaken assertions or silently redefine expected behavior to make a test pass.
- Verify changes using the actual repository tooling. Report commands run, results, skipped checks, and remaining risks. Never claim a check passed if it did not run.
- Commit, push, and create Pull Requests according to the Git and Pull Request Workflow below. Do not deploy, change paid resources, alter production data, or expose secrets unless requested or explicitly authorized. Do not execute destructive Git commands against user changes.
- Ask before irreversible changes, material architecture changes, or changes that introduce recurring costs. Otherwise make reasonable reversible choices, state assumptions, and continue.

### Git and Pull Request Workflow

- Inspect `git status`, the current branch, remotes, and existing changes before starting implementation. Preserve all unrelated user changes and untracked files.
- Never implement features directly on `main`. Create a dedicated branch for each approved feature, bug fix, or substantial refactor. Use descriptive names with prefixes such as `feat/`, `fix/`, `refactor/`, `test/`, `docs/`, and `chore/`.
- Use Conventional Commits with clear, meaningful messages. Keep commits focused; exclude unrelated changes, generated artifacts, credentials, and sensitive information.
- Run all relevant formatting, static analysis, tests, and build checks before committing and pushing.
- Approval of an implementation plan authorizes branch creation, implementation, relevant commits, pushing the feature branch, and PR creation. After completing the approved implementation and passing verification, commit the relevant changes, push the branch, and create a Pull Request using GitHub CLI (`gh`).
- PR descriptions must include summary and motivation, major implementation changes, testing and verification results, architecture decisions and deviations from the approved plan, and known limitations and remaining risks.
- Inspect GitHub Actions checks using `gh pr checks` when applicable. Fix relevant CI failures before declaring the feature ready for review.
- Report the branch name, commit summary, PR URL, and CI status upon completion.
- Never merge a PR without explicit user approval. Prefer squash merging when explicitly authorized.
- Never force-push, reset, discard, or overwrite user changes without explicit permission.
- If GitHub authentication, repository permissions, or remote configuration prevent delivery, report the blocker instead of attempting an unsafe workaround.

## 4. Retailer investigation and crawling

Use Chrome DevTools MCP if available to inspect public product pages, network requests, and actual response payloads. Browser tooling is for discovery and debugging; production crawling should use deterministic HTTP clients wherever feasible. Verify an observed request outside the browser before relying on it. Never invent endpoint URLs, GraphQL operations, selectors, or response fields.

Prefer permitted, stable structured data (documented API, structured JSON, or embedded product metadata) over brittle HTML selectors. Respect site terms, robots policies, access controls, and rate limits; do not bypass authentication, CAPTCHAs, blocks, or other access restrictions. If access is denied, record the limitation and stop or defer requests to that retailer.

- Keep retailer-specific extraction and URL handling separate from shared crawl orchestration. Start with GearVN and introduce additional adapters only after the initial path is verified.
- Separate catalog discovery from product observation. Investigate permitted category/listing pages, pagination, sitemap or structured endpoints before choosing a discovery strategy. Do not assume any GearVN endpoint or pagination mechanism exists until verified.
- Discovery must be resumable and bounded by page/item/request budgets. Deduplicate discovered and manually submitted listings by stable retailer identity. Preserve variant-specific identifiers; avoid crawl loops and duplicate URLs. A partial or failed discovery run must not delete listings or mark them out of stock.
- Begin with a small catalog sample, then increase coverage across categories based on measured throughput, data quality, retailer limits and free-tier capacity.
- Use typed response models where stable and validate required fields. GraphQL responses may include `errors` even with HTTP 200; validate the fields required for a successful observation.
- Reuse an HTTP client and transport; set timeouts, propagate contexts, close response bodies, bound response sizes, and check HTTP status codes.
- Bound global concurrency and apply per-retailer rate limits. Use conservative defaults and make them configurable. Honor `Retry-After`; use bounded retries with backoff and jitter only for transient, retryable failures. Avoid retry storms and do not repeatedly retry blocked requests.
- Ensure workers exit on cancellation. Define channel ownership, close channels exactly once by the owning producer, wait for workers, and avoid concurrent unsynchronized mutations.
- Record structured outcomes per product and crawl run. Distinguish successful extraction from timeout, throttling, access denial, invalid content, and parsing failure.
- A failed request or missing stock field is not evidence of an out-of-stock product. Never convert unknown prices to zero. Preserve last valid data and make staleness visible.
- Do not store complete raw responses indefinitely. Use sanitized, minimal fixtures for parser tests; never capture credentials or personal information in fixtures or logs.

## 5. Product identity and data integrity

Keep a clear distinction between a canonical product variant and a retailer-specific offer/listing. A retailer listing can have its own price, availability, URL, seller-specific SKU, and regional context. Do not merge items based on a similar name alone.

- Use stable retailer identifiers where available, otherwise verified canonical URLs. Define uniqueness and normalization rules explicitly; preserve variant-identifying parameters.
- Cross-retailer matching must account for model, capacity, configuration, condition, and other material variant attributes. Treat uncertain matches as unresolved rather than asserting equivalence.
- Store VND prices as integer values (e.g. Go `int64` / PostgreSQL `BIGINT`); do not use floating-point arithmetic for monetary values. Unknown price is distinct from zero.
- Distinguish selling price, displayed original/reference price, and conditional promotions (e.g. trade-in, member, bank-card discounts). Do not silently treat conditional promotions as generally available prices.
- Use a consistent stock model that can distinguish in-stock, out-of-stock, and unknown. Where relevant, retain region and variant information rather than claiming nationwide availability.
- Use timezone-aware timestamps (`TIMESTAMPTZ`) for observations; store instants consistently and present Vietnam local time in the UI.
- Price history is observed evidence, not proof of fraudulent pricing. Label claims as observed changes and avoid asserting retailer intent from price data alone.

## 6. Persistence and delta storage

Use the handoff's product/listing, price-history, and alert concepts as a starting point, not a frozen schema. Do not assume a migration has already been applied. Keep schema changes versioned, reviewable, and compatible with existing data.

- Record an initial valid observation. Append history only when the tracked state changes (selling price, displayed reference price, or stock state), using explicit rules for missing or unknown fields.
- On a successful unchanged observation, update freshness metadata without appending a duplicate historical row. Track failed attempts separately from successful observations.
- Compare against the latest persisted state, not an unverified cache. Update current state and append history in a single database transaction.
- Handle concurrent or overlapping crawls and retries safely. Use a database-backed concurrency strategy (such as row locking or conditional updates) and reject stale observations from overwriting newer state. Define ties and deduplication using stable observation identity when needed.
- Use database constraints, foreign keys, parameterized SQL, appropriate connection-pool limits, and indexes that serve actual queries. Start with an index supporting listing-specific time-ordered history queries; validate optimization with realistic query plans.
- Keep transactions short; do not perform retailer HTTP calls or notification delivery inside a database transaction.
- Historical queries must include enough preceding state to render a delta history correctly at a requested range boundary. Show gaps/unknown periods honestly; do not imply that a price was verified continuously between crawls.
- Do not fabricate historical observations. Synthetic data is allowed only in clearly isolated test/demo datasets with explicit labeling.
- Benchmark realistic row widths, indexes, update churn and total database size before claiming savings or capacity. Free-tier storage targets are hypotheses, not guarantees.

## 7. Scheduling and notifications

- Make the crawler runnable locally and in CI through the same CLI entry point. Use explicit exit status, bounded execution, and a crawl-run summary.
- Keep job timing, worker limits, retry limits, and retailer selection configurable. Verify the CI scheduler's timezone semantics and avoid overlapping scheduled and manual runs.
- Evaluate price and restock alerts only against valid observations; never trigger a restock alert from a parsing failure or an unknown stock value.
- Define alert behavior explicitly: threshold crossing vs. already below threshold, restock transition, one-shot vs. repeating, and reset/re-arm rules. Do not invent these product decisions.
- Persist alert delivery intent and deduplication state when reliable delivery is required. Prefer a small database-backed mechanism before adding infrastructure. Implement transactional outbox only when justified.
- External delivery can have ambiguous outcomes. Do not promise exactly-once notification delivery; use idempotency/deduplication where feasible and document retry semantics.
- Protect Telegram tokens and recipient identifiers; do not log secrets or send real notifications during ordinary automated tests.

## 8. API, frontend, and security

- Prefer straightforward resource-oriented REST endpoints. Define request and response shapes, validation, status codes, error conventions, and bounded pagination before exposing them to clients. Preserve established contracts unless a change is requested.
- Validate user-supplied product URLs before any server-side fetch. Prefer an explicit supported-retailer allowlist, enforce allowed schemes/ports and validate redirects. Prevent SSRF, including internal/private/link-local addresses and DNS-rebinding risks. Do not allow arbitrary URL fetching.
- Apply bounded request sizes, timeouts, input validation, and rate limits. Use parameterized SQL. Do not expose raw upstream errors, internal URLs, or credentials to clients.
- Use environment-based configuration and a placeholder-only `.env.example` if applicable. Do not commit real credentials, tokens, cookies, HAR files with secrets, or private user data.
- Implement email/password authentication with a maintained password-hashing implementation (e.g. Argon2id or bcrypt with appropriate parameters). Never store plaintext passwords. Use opaque cryptographically random session identifiers, server-side session state, expiry, rotation at login, and revocation at logout. Do not use JWTs as a substitute for the approved session design.
- Use HttpOnly cookies and Secure cookies in production. Choose SameSite, CORS, credentialed requests and CSRF defenses according to the actual frontend/API origins. Prefer a same-origin deployment path when practical; verify whether the selected Vercel/Render setup supports reliable cookie sessions before committing to a cross-origin design. Never use wildcard credentialed CORS. Protect state-changing endpoints and rate-limit authentication attempts.
- Enforce ownership of watchlists, alerts, sessions and Telegram recipient associations on the server. Never trust client-supplied user IDs or chat IDs as proof of ownership; verify Telegram linking before allowing notifications. Account verification, recovery, and Telegram linking flows require approved product decisions.
- Keep the UI accessible, responsive, and useful for price history, store comparisons, tracking and alerts. Include loading, empty, stale, unknown-stock, and error states. Charts must communicate observation time and distinguish observed history from demo data.
- Use the approved React + TypeScript + Vite stack. Do not add a state library, chart library, or UI kit without checking existing dependencies and actual needs.

## 9. Testing and verification

Use actual project commands when available. For a conventional Go module, the baseline is:

```sh
gofmt -w <changed Go files>
go vet ./...
go test ./...
go test -race ./...
```

The race detector requires a supported environment; report if it cannot run. Format only relevant files to avoid unrelated diffs. For the frontend, use existing pnpm scripts from `package.json` (format/lint, typecheck, test, build as applicable); do not invent scripts.

Tests should cover:

- Retailer parsing: recorded JSON/HTML fixtures, missing fields, malformed responses, GraphQL errors, variant and promotional price handling.
- HTTP behavior: `httptest` or controlled test servers for timeouts, retry policies, cancellation, invalid redirects and relevant security cases.
- Worker pool: concurrency bounds, cancellation, channel closure, completion, and race detection.
- PostgreSQL integration: actual migrations against an isolated database, initial and unchanged observations, price/reference-price/stock changes, rollback, concurrent writes, duplicate and stale observations.
- Alerts: threshold and stock transitions, duplicate jobs, retries, delivery failures, and no notification on failed observations.
- API/UI: input validation, authentication, session lifecycle, CSRF and resource ownership, bounded history, stale/unknown/error states, and critical user journeys.
- Catalog discovery: pagination termination, deduplication with submitted URLs, bounded execution, partial failures, and preservation of existing listings.

Ordinary tests must not rely on live retailer websites, production databases, real Telegram delivery, or paid services. Keep live smoke tests opt-in and conservatively rate-limited.

## 10. Skill usage policy

Skills in `.agents/skills/` are optional task-specific references, not mandatory instructions to load for every task. Use only the few most relevant skills; usually one to three per task. Read additional references only when needed. Do not blindly copy examples, particularly concurrency examples. Official documentation, verified behavior and approved project invariants take precedence over generic advice.

Recommended active core for the crawler-first phase (10 skills):

| Task | Skills |
| --- | --- |
| Go implementation | `golang-architecture`, `golang-patterns` |
| HTTP reliability | `backend-resilience-patterns`, `rate-limiting` |
| Persistence and consistency | `backend-database-patterns`, `backend-idempotency` |
| Planning and review | `write-implementation-plan`, `code-review` |
| Verification | `quality-unit-testing`, `quality-integration-testing` |

Other installed skills remain optional. Use `security-api-security` and `security-secrets-management` when addressing URL fetching, authentication, credentials or deployment; security requirements apply regardless of whether a skill is loaded. Use `github-actions` and `backend-scheduling-cron` for automation; `backend-structured-logging` for diagnostics; `backend-api-design` for public endpoints; `react-architecture` and relevant frontend skills when building the UI. Basic Go, TypeScript, debugging, Docker and E2E skills can be consulted as needed.

Do not install, remove or update skills automatically. Check the filesystem before relying on a skill; report significant conflicts or incorrect examples. Do not add infrastructure simply because a skill recommends it.

## 11. Delivery sequence and open decisions

Suggested implementation order (approve a plan before each major feature):

1. Inspect GearVN and validate one product observation via an authorized HTTP request.
2. Build the retailer adapter, parser fixtures and bounded multi-product worker pool.
3. Add catalog discovery and shared deduplication for discovered and manually submitted URLs.
4. Implement PostgreSQL migrations, current state and transactional delta history.
5. Add GitHub Actions scheduling, run diagnostics and operational safeguards.
6. Implement API, email/password authentication, sessions and per-user watchlists.
7. Implement Telegram linking and alerts; build React UI for catalog, comparisons, history and alerts.
8. Verify deployment, free-tier budgets and scale gradually; add more retailers and validated cross-retailer matching later.

This sequence is a recommendation, not an approved implementation plan. Start small; 4,000 listings is an eventual initial scale target, not a first milestone. The twice-daily schedule is the initial target, not an SLA.

Approved Phase 1 scope (2026-12-11): a sequential Go CLI for at most five explicit GearVN product URLs, public HTML/JSON-LD extraction, bounded HTTP requests, fixtures and controlled tests. Canonical product URLs identify listings; internal product/variant IDs remain unset until a stable extraction source is supported. Catalog discovery, concurrent workers, persistence and later product features require separate approval. See `docs/gearvn-investigation.md` for verified sources and limitations.

Remaining decisions to resolve before the affected feature:

- Actual GearVN data sources, permissions, catalog pagination, product identity and default online price semantics; verify empirically, do not invent them.
- Catalog visibility and ownership: whether browsing/history is public, who may submit URLs, whether newly tracked URLs join the shared catalog, and administrative controls.
- Alert threshold and restock transitions, one-shot vs. repeating behavior, re-arm rules, and verified Telegram account linking.
- Account verification and password recovery requirements; session expiry and deployment origin strategy.
- Migration tooling, initial catalog budget, crawl limits, retention, and capacity targets after measurements.

Do not block unrelated work on unresolved decisions. Present recommended defaults and request approval when they materially affect the planned feature. Keep this file current as decisions are approved.
