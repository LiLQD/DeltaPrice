# Project context

Durable requirements and decisions as of 2026-12-11. Start with
[HANDOFF.md](HANDOFF.md) for Git/CI status and the next action, and
[ROADMAP.md](ROADMAP.md) for approval gates. Approved targets below are not
claims that those components are already implemented or deployed.

## Product requirements — confirmed

DeltaPrice is a useful portfolio project for periodically tracking Vietnamese
electronics retailers. Discover catalogs and accept supported product URLs;
normalize price/availability, preserve observed changes, compare equivalent
offers, and notify users about approved price/restock conditions. Show the last
successful observation and stale/unknown/error states. This is not a real-time
feed; the initial scheduling target is 08:00 and 20:00 Asia/Ho_Chi_Minh, not an SLA.

- First retailer: GearVN. Expand across all discoverable categories over time;
  start with a bounded representative sample, not 4,000 listings immediately.
- Geography: the default public online listing. Do not claim nationwide stock
  or merge branch/region inventory. Multi-region tracking is deferred.
- Automatic discovery and manually submitted URLs must eventually share the
  same retailer adapter, URL validation, identity and deduplication rules.
- Discovery must be bounded and resumable. Partial/failing runs must not delete
  listings or imply out-of-stock. Catalog visibility, submission privileges and
  whether submitted URLs join a shared catalog remain product decisions.

## Technology and operating cost — confirmed targets

| Concern | Approved choice | Current implementation |
| --- | --- | --- |
| Backend/crawler | Go, `net/http`, stdlib JSON/context/slog/testing | Sequential CLI; no server |
| HTML | `golang.org/x/net/html` | Only external runtime package used |
| Database | PostgreSQL, `pgx`, parameterized handwritten SQL, versioned migrations | Not implemented; migration tool unselected |
| Frontend | React, TypeScript, Vite; pnpm only | Not implemented |
| Authentication | Email/password, maintained password hashing, opaque server-side sessions and cookies | Not implemented |
| Notifications | Telegram | Not implemented |
| Collection automation | Same Go CLI locally/on demand and in GitHub Actions | Offline CI only; collection is not scheduled |
| Deployment | Neon DB, Render Go API, Vercel frontend, GitHub Actions | Approved targets; no deployment verified |

Initial deployment and recurring operation must cost zero. Before deployment or
scaling, verify current provider storage/compute/egress limits, sleep behavior,
scheduler timezone/delays, network access, and Vercel/Render cookie reliability.
Do not enable paid resources without approval. No free-tier capacity estimate is
established yet. Prefer a reliable same-origin session path where practical;
otherwise explicitly design credentialed CORS, cookie attributes and CSRF defense.

## Identity — confirmed requirements, future schema unresolved

Keep three concepts distinct:

1. **Product family:** a model line/range useful for grouping (for example,
   Aspire 7). Membership does not prove interchangeable commercial variants.
2. **Exact commercial product:** the material sellable configuration: model or
   part number, CPU/GPU, RAM/storage/capacity, size, color where material,
   condition and other variant attributes. This is the unit of exact matching.
3. **Retailer listing/offer:** retailer-specific canonical URL, SKU/verified
   identifiers, price, availability, promotion eligibility and regional context.

Do not merge by similar name or SKU alone. Cross-retailer matching must establish
the exact configuration and condition; uncertain matches stay unresolved. The
present CLI identifies only a retailer listing by canonical URL, with SKU as
supporting evidence. Internal product/variant IDs are unset; no family, canonical
product database or matching algorithm exists. The three-level conceptual model
does not prescribe a table layout or authorize a schema implementation.

## Price and historical evidence — confirmed

- Store VND as integer `int64`/future `BIGINT`; unknown is distinct from zero.
  Current extraction requires a positive valid selling price.
- Preserve selling price, displayed crossed-out/reference price, and structured
  reference metadata separately with provenance. They can disagree. Never
  substitute an accessory, bundle, bank-card, trade-in or member price for a
  generally available selling price. Broader promotion rules remain unverified.
- Only explicit in/out signals establish stock. Missing or unfamiliar stock is
  unknown. Failed requests/parsing produce attempts, not observations.
- Historical analysis must distinguish observed selling-price changes from
  changing reference prices and conditional promotions. It is evidence of
  observed changes, not proof of retailer intent or fraudulent pricing.
- No backfilled/fabricated history. Synthetic examples must be isolated and
  labeled. Time is stored as an instant (future `TIMESTAMPTZ`) and presented in
  Vietnam time. Show gaps/staleness; a retained value was not continuously verified.
- History range queries need preceding state to render the requested boundary
  correctly. Promotion retention/analysis fields and retention policy require a
  later approved data model; the current CLI does not persist history.

## Architecture and storage strategy

**Confirmed:** one Go module, separate CLI/API entry points when needed, shared
small internal packages, and one PostgreSQL source of truth. Use concrete types
and explicit dependencies; introduce small interfaces only at useful boundaries.
Retailer URL/extraction rules remain separate from crawl/HTTP orchestration.

**Confirmed future persistence invariants:** record an initial valid observation;
append history only when tracked state changes; refresh successful unchanged
observations without duplicate history; track failed attempts separately. Compare
with persisted state, and update current state plus delta history transactionally.
Reject stale writes and handle overlap/retries through database-backed locking or
conditional writes. Keep retailer HTTP and notification delivery outside DB
transactions. Unknown/missing-field transition rules and tie identities need an
approved specification before implementation.

**Proposed measurement targets, not guarantees:** roughly 4,000 listings and two
daily runs eventually imply around 8,000 attempted observations/day before
discovery, retries and failures. Benchmark representative rows, indexes, freshness
update churn, delta frequency, retention and total database size before claiming
savings or free-tier capacity. Begin with an index serving listing-specific
time-ordered history, then validate query plans. Increase scale only from evidence.

## Rejected/deferred choices and approval boundaries

- No Gin/Fiber/Echo, ORM, SQL generator, additional state/chart/UI framework,
  Redis, Kafka, broker, separate search service, or microservices without an
  approved demonstrated need. Do not add infrastructure because a skill suggests it.
- JWTs are not a substitute for the approved server-managed session design.
  Email alerts, multi-region tracking and additional retailers are deferred.
- Browser tools are for investigation/debugging. Production extraction uses
  deterministic HTTP; no CAPTCHA solving, access-control bypass or API guessing.
- New major features, schemas/public APIs, authentication, infrastructure and
  material scope changes require an investigated plan and explicit approval.
  Approved implementation normally authorizes focused commits, branch push and
  PR creation. Merging, deployments, paid resources and production data changes
  require separate authorization. Preserve unrelated work; never force-push/reset
  or overwrite user changes without explicit permission.

Open product decisions: public/private catalog and submission ownership;
threshold crossing versus already-below alerts; one-shot/repeating/re-arm rules;
verified Telegram linking; account verification/recovery/session expiry; origin
strategy; migration tooling; initial discovery budgets; retention and capacity.
