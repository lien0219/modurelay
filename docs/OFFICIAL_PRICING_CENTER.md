# Official Pricing & Billing Center (initial implementation)

Admin route: `/admin/official-pricing`
API: `/api/v1/admin/official-pricing`.

## Status: PARTIAL IMPLEMENTATION — NOT PRODUCTION-READY

The latest incremental update adds a read-only channel/reference differential calculation for exact model names with token billing, normalized into USD/token without modifying runtime rates. This comparison is against unverified catalogue values; its result cannot be interpreted as a vendor invoice mismatch. Provider-specific verified official price reconciliation is not implemented yet.

The page has three tabs for official source monitoring, platform reference pricing and source-check history. It supports temporary official OpenAI/Anthropic/Gemini model discovery (without persisting the provided Key), copyable configured channel rates, copyable local reference numbers, Azure structured retail meters (including SKU/region/unit), two-snapshot Azure meter price differences, and historical official source response hashes.

**Important accuracy boundary**

- `reference_prices` contains the platform's existing LiteLLM and fallback catalogue. It is **not an authenticated live official rate feed** and is **not the user's configured sale price**.
- Source retrieval and SHA-256 prove only what was fetched at a URL. They cannot verify every official model SKU or billing rule.
- Non-Azure providers currently store `review_required` with **no verified price records**. Those providers still require dedicated official price parsers or reviewed source evidence.
- Channel configuration rows show stored base rates only. They do not account for all runtime group/user multipliers, discounts, model aliases, long-context tiers, or actual effective user charges.
- Official-model discovery returns models visible to the temporary official API key, not every published model. Discovery results do not imply official price validation.
- Azure official Retail Prices API provides structured **raw meters**; it is not automatically safe to map a meter to a model's token/input/output/cache charge. Exact SKU, region, deployment and unit are shown; mapping is not yet automatic.
- Azure bulk snapshot only succeeds if all pages under its safety budget were retrieved and validated. Incomplete snapshots are rejected rather than presented as complete.
- No official source snapshot automatically modifies BillingService, channel pricing, group multiplier, or user charging.
- This implementation **does not yet** provide full model discovery across providers or reconciled live platform selling prices. Dedicated provider price adapters and explicit billing-rule mapping remain required.

## Database

Migration `backend/migrations/285_official_pricing_snapshots.sql` adds append-only source snapshots. Price changes are computed only for matching Azure meter keys: meter ID, SKU, region, unit and currency.

## Manual acceptance

1. Use an administrator account. Non-admin must not access the page or APIs.
2. Click provider check and confirm results are persisted. Check SHA-256/history.
3. Check Azure official meter listing, unit/region labels, and copy values.
3a. Use temporary official OpenAI/Anthropic/Gemini keys to verify model IDs; inspect results against the local catalogue and confirm keys are not persisted or audited.
4. Refresh Azure twice after a verified data change and inspect before/after meter prices. Do not infer a model price change from a different SKU.
5. Confirm 2xx responses are not treated as authenticated official model prices.
6. Verify no price source monitoring action changes channel pricing or a user's balance.
7. Run backend unit tests, frontend lint/typecheck/Vitest/build, database migrations and CI before merging.

## Future production requirements

Provider-by-provider official pricing and model catalogue adapters; immutable evidence and parsing rule versions; full billing comparison using *actual* channels/groups/region/service-tier/cache semantics; complete price-change workflow; verified source freshness and notification; adversarial and live-provider validation.

## Incremental fixes (2026-11-01)

- Token reference differences are displayed to 18 decimal places to avoid rounding small prices to zero.
- Channel/reference comparison refuses cross-provider matches and never interprets wildcard/alias models as definite official SKUs.
- Official source-content hash changes are independently shown as *documentation changed*, never *official price changed*.
- Unit tests cover fail-closed absence of price catalogue and noncomparable billing modes/wildcard models.
- Azure meter date parsing accepts RFC3339, timezone-less timestamps and date-only effective dates, while rejecting future prices.

**Verification warning:** The connector-based edits have not undergone full backend/frontend CI or provider live API validation in this session. The source change watcher cannot detect changes where content dynamically loads prices, and zero webpage change alone does not confirm unchanged prices.
