# Roadmap

Status snapshot: 2026-12-11. This sequence supersedes earlier suggested ordering.
See [HANDOFF.md](HANDOFF.md) for live Git/PR/CI facts. Major implementation in each
phase requires a separate investigated plan and explicit approval. Nothing here
authorizes merging, deployment, spending, or starting the next phase.

| Phase | Status |
| --- | --- |
| 1. Extraction and crawler correctness | Baseline merged in PR #1; fixes/CI in [open PR #2](https://github.com/LiLQD/DeltaPrice/pull/2), code CI passed, not merged. **Not complete.** |
| 2. Catalog discovery and representative profiling | Not started; investigation facts only |
| 3. PostgreSQL schema, benchmarking and delta persistence | Not started |
| 4. Concurrent crawling and rate limiting | Not started; sequential request pacing already exists |
| 5. Automated collection | Not started; offline verification CI is not scheduled collection |
| 6. REST API and authentication | Not started |
| 7. Frontend and Telegram notifications | Not started |
| 8. Multi-retailer support and matching | Not started |

## 1. Product extraction and crawler correctness

- Scope: bounded explicit GearVN URLs, structured extraction, source-separated
  integer prices, unknown stock, SSRF-safe HTTP, robots policy, pacing, timeouts,
  cancellation/retries, fixtures and offline CI. No workers or persistence.
- Dependencies: public source/policy verification; supported Go toolchain.
- Acceptance: all four independent review regressions fail on old code and pass
  on fixes; complete local checks and PR CI pass; follow-up reviewed and merged
  only with explicit user approval. No claim of full catalog coverage.
- Open: markup drift, variants/promotions and retailer request quotas remain
  unverified; retain those limitations rather than expanding this phase.

## 2. Catalog discovery and representative data profiling

- Scope: investigate sitemap and collection coverage, choose a bounded/resumable
  discovery path, share identity/deduplication with manually supplied URLs, sample
  representative categories and measure field completeness/throughput.
- Dependencies: Phase 1 correctness; approved investigation/implementation plan.
- Acceptance: page/item/request budgets, cancellation, resume/checkpoint behavior,
  pagination termination, duplicate handling, sanitized fixtures, partial-failure
  preservation, and measured data quality. No arbitrary permanent category limit.
- Open: sampling categories/size, catalog visibility/submission ownership, variant
  identity, checkpoint format and initial budgets. Do not begin automatically.

## 3. PostgreSQL schema, storage benchmarking and delta persistence

- Scope: select migration tooling, model exact products/listings, current state,
  attempts and observed delta history; benchmark before scaling.
- Dependencies: approved schema and Phase 2 representative measurements.
- Acceptance: isolated real-PostgreSQL migrations/tests; initial/unchanged/changed,
  unknown, duplicate, stale and concurrent observations; rollback; atomic history
  writes; boundary queries; measured row/index/update/storage costs.
- Open: nullable transition rules, observation identity/ties, retention, migration
  tool, pool limits and sustainable free-tier capacity. No ORM/code generator.

## 4. Concurrent crawling and rate limiting

- Scope: add bounded workers only after sequential/persistence behavior is sound;
  preserve per-retailer pacing, cooldowns and request budgets across workers.
- Dependencies: Phase 3 consistency rules and measured Phase 2 retailer limits.
- Acceptance: race-tested worker limits, cancellation/closure, no retry storms,
  origin-wide Retry-After handling and honest run outcomes under partial failure.
- Open: worker count, queue/budget allocation and whether concurrency is beneficial.

## 5. Automated data collection

- Scope: invoke the same CLI in scheduled/manual GitHub Actions with diagnostics
  and overlap prevention. Initial target: 08:00/20:00 Asia/Ho_Chi_Minh.
- Dependencies: safe crawl/storage operation, measured capacity and approved
  scheduling/secrets plan; verify current scheduler semantics/free limits first.
- Acceptance: correct timezone configuration, bounded runtime, no overlapping
  scheduled/manual writes, explicit exit/run summaries and visible failures.
- Open: scheduler delays/reliability, permissions/secrets, failure recovery,
  retention and cost budgets. Current CI performs no live requests.

## 6. REST API and authentication

- Scope: resource-oriented REST, bounded history, URL submission/watchlists,
  email/password authentication and opaque cookie sessions with ownership checks.
- Dependencies: persisted data, approved visibility/ownership and origin decisions.
- Acceptance: validation/SSRF, bounded payloads/pagination, password hashing,
  session rotation/expiry/logout, CSRF/CORS/cookie defenses, auth rate limits and
  ownership tests; verify deployment origins/provider limits before release.
- Open: public catalog, verification/recovery, session duration and same-origin
  versus cross-origin deployment. No JWT substitution or HTTP framework by default.

## 7. Frontend and Telegram notifications

- Scope: React/TypeScript/Vite UI for catalog, history, tracking and alerts;
  verified Telegram association and approved threshold/restock behavior.
- Dependencies: Phase 6 API/security; alert/linking product decisions and plan.
- Acceptance: responsive accessible loading/empty/stale/unknown/error states;
  honest observed-history charts; valid transitions only; ownership/linking proof;
  delivery dedup/retry semantics tested without real Telegram messages.
- Open: threshold versus already-below behavior, one-shot/repeat/re-arm, linking
  flow, delivery ambiguity and whether a small DB-backed delivery mechanism is needed.

## 8. Multi-retailer support and product matching

- Scope: empirically investigate additional permitted retailers; match exact
  commercial variants across listings, with product families as grouping only.
- Dependencies: stable first-retailer operation, profiling/storage capacity,
  approved retailer adapters and matching decisions.
- Acceptance: material configuration/condition attributes preserved; uncertain
  matches unresolved; no name-only merging; retailer-specific fixtures, budgets
  and policy handling; measured multi-retailer quality/cost.
- Open: next retailer, identifiers, confidence/review strategy, family taxonomy
  and regional scope. No additional retailer is currently approved for implementation.
