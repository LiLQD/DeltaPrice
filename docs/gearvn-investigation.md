# GearVN Phase 1 investigation

Investigated on 2026-12-11. These observations are a bounded sample, not a
guarantee of future retailer behavior or comprehensive catalog coverage.
Current delivery/verification state is recorded in [HANDOFF.md](HANDOFF.md).

## Verified sources

- [robots.txt](https://gearvn.com/robots.txt): general public paths allowed;
  `/api/`, cart, checkout, account, and design-system paths disallowed. Named bot
  restrictions and content-use signals are present. No numeric quota or
  crawl-delay was observed. Robots permission is not a data-reuse license.
- [Sitemap index](https://gearvn.com/sitemap.xml): advertises separate product,
  collection, static, content-page, blog, and comparison sitemaps.
- [Product sitemap](https://gearvn.com/sitemap-products.xml): 4,470 URL entries
  in the retrieved response, not proof that each listing is active.
- [Collection sitemap](https://gearvn.com/sitemap-collections.xml): 1,065 URLs.
- [Laptop collection](https://gearvn.com/collections/laptop): server-rendered
  product links, Next.js hydration listing data, and `rel=next` to `?page=2`.
  Embedded pagination reported limit 20, total 206, total_pages 11.
- [Page 2](https://gearvn.com/collections/laptop?page=2): fetched successfully
  with a standalone Go HTTP client, different products, previous link to page
  1 and next link to page 3. Final-page termination was not tested.
- [ASUS monitor](https://gearvn.com/products/man-hinh-asus-proart-pa279crv-27-ips-4k-usbc-chuyen-do-hoa)
  and [Acer laptop](https://gearvn.com/products/laptop-gaming-acer-aspire-7-a715-59g-59rd):
  public HTML includes canonical URLs and Product JSON-LD with name, SKU, brand,
  VND offer price, explicit availability and strikethrough metadata. The HTML
  has product headings, SKU labels and visible price blocks.

| Sample | Selling VND | Visible reference VND | JSON-LD reference VND | Stock |
| --- | ---: | ---: | ---: | --- |
| ASUS PA279CRV | 11,990,000 | 16,990,000 | 12,990,000 | InStock |
| Acer A715-59G-59RD | 23,590,000 | 35,990,000 | 35,990,000 | InStock |

The monitor hydration payload distinguishes `price`, `original_price`, and
`list_price`; visible reference matches `list_price`, while JSON-LD reference
matches `original_price`. Bundle/accessory and gift promotions are also present
and must not be treated as the primary product selling price. The monitor has
a flash deal; this result does not prove all promotional prices are unconditional.

Hydration contains UUID-like `id` and `variant_id` fields, equal within both
sampled products. Related listings can expose older identifiers. Their stability
and multi-variant relationships are unverified. Production parsing deliberately
does not depend on Next.js internals, JavaScript execution, or old identifiers.

No permitted product REST endpoint or GraphQL operation was verified. Disallowed
`/api/` paths were not requested. Public JSON endpoints from historical platform
conventions were not guessed.

## Standalone HTTP and browser limitations

Chrome DevTools MCP was available but could not start: the configured Chrome
executable `/opt/google/chrome/chrome` was absent. No browser network capture or
interaction claim is made. Curl/Python fetched public documents and a temporary
Go standard-library probe successfully fetched both advertised sitemaps, catalog
page 2, and a product page without cookies or browser execution. Four Go probe
responses were HTTP 200 with no Retry-After header. This is not a throughput test.

The implemented CLI smoke test on 2026-12-11 also succeeded: robots plus the two
sample product pages, three requests, two valid observations, zero failures or
skips. Both were InStock; the monitor retained the reference-price conflict as
a warning. Requests were sequential with at least two seconds between starts.

## Implementation decisions

- One Go module and three small concerns: product observation types, sequential
  crawl/HTTP orchestration, and GearVN URL/policy/extraction code. No public API
  or persistent schema. Only `golang.org/x/net/html` is added beyond stdlib.
- Canonical URL is listing identity. SKU supports identity but does not merge
  products. Product/variant IDs remain unset. Variant queries are explicitly
  unsupported, never stripped.
- Match one Product and one Offer to the fetched canonical URL; reject
  ambiguous/aggregate or explicitly conditional offers. Parse positive integer
  VND directly into int64, with no float conversion.
- Selling price comes from JSON-LD. Cross-check the primary visible selling
  price when recognized; disagreement fails extraction. Store visible and
  structured reference prices separately with provenance and conflict warnings.
- The two observed price layouts differ: a monitor price paragraph with VAT
  label and a laptop price div without it. Both use direct spans with the
  primary 22px price class. Scope this narrow HTML fallback to the unique
  verified `data-product-summary-region="true"` boundary containing the matching
  unique heading and standalone SKU. This attribute was verified in both saved
  public HTML responses and is retained in the minimized fixtures. Nested content
  slots, sections, product links, hidden content, and other product regions are
  excluded. Missing or ambiguous reference markup leaves only reference data
  unknown; visible selling prices are validated independently. Structured reference
  is never silently substituted for the displayed reference.
- Missing or unfamiliar availability stays unknown. Only explicit InStock and
  OutOfStock map to known stock. A failure emits no observation.
- Policy is refreshed before each run, request budgets include explicit retries
  and redirects, and denials/throttling end the run. Checked DNS addresses are
  dialed directly while retaining hostname TLS verification; proxies are disabled.

## Corrections verified during independent review

Review reproduced four defects in the PR #1 baseline: ancestor search could
borrow a recommendation reference price; optional-reference ambiguity suppressed
known selling-price conflicts; Retry-After was ignored after retries were disabled
or exhausted and on redirects; CR-only robots records became an unmatched group
and allowed prohibited paths. These are controlled synthetic reproductions, not
claims that GearVN served those malformed/changed pages or cooldown responses.

Regression tests were run against original production files at `a080f2c` through
a read-only Go overlay and failed as expected; all four groups pass with the
review fixes. The region attribute above was recovered from both previously
saved public HTML responses, not invented for the test fixtures. No additional
live retailer requests were made for this review/follow-up. Cooldown tests use
Go's virtual clock and cover delta-seconds, HTTP dates, disabled/exhausted retries,
redirects, cancellation and a cooldown beyond the remaining run budget. Robots
tests cover CR/LF/CRLF/mixed records, valid group merging and malformed tokens.

The code preserves current successfully fetched responses before deferring later
requests. An impossible cooldown ends the run immediately with a timeout outcome
and retry timestamp; it is not a claim that the network request timed out.

## Assumptions and unresolved risks

- These sample sources represent the default public online listing. They do not
  prove nationwide or branch-specific stock, continuous availability, checkout
  price, or stock quantity. Out-of-stock and variant edge cases in tests are
  explicitly synthetic; neither was observed live.
- JSON-LD may be stale or inconsistent on unsampled pages. Supported structured
  fields and narrow HTML signatures can change. Failure or unknown optional
  fields are preferable to fabricated values.
- Broader promotion conditions and variant selection need further investigation.
  Arbitrary bank/member/bundle price calculation is unsupported.
- No published numeric rate limit, automation agreement, or data-reuse license
  was established. Two-second pacing and tiny budgets are conservative project
  defaults, not a claim of retailer-approved sustained traffic.
- Sitemap completeness, catalog churn, all categories, and final-page behavior
  need later bounded discovery work. Discovery is not implemented here.
- No history, last-valid-state persistence, or cross-retailer matching exists.
  The CLI emits only evidence from the current successful request.
- No scheduled crawler is introduced in Phase 1. The approved review follow-up
  adds an offline verification workflow; it never fetches retailer data or deploys.
