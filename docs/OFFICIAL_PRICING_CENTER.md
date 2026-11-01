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

## Price evidence and advisory reconciliation (2026-11-01)

Schema `286_official_pricing_quotes.sql` adds immutable operator-reviewed evidence linked to a stored official source snapshot. A quote contains exact decimal string, provider/model, metric/unit, region, service tier, context bracket, currency, effective date and source hash. The backend rejects invalid dimensions and mismatched provider domains. Quotes cannot mutate any runtime billing configuration.

New admin routes:
- `GET /api/v1/admin/official-pricing/quotes`
- `POST /api/v1/admin/official-pricing/quotes/review`
- `GET /api/v1/admin/official-pricing/quotes/changes`
- `GET /api/v1/admin/official-pricing/reconciliation/reviewed`

**Attestation: `operator_reviewed`, not `vendor_verified`**. Source hashes do not independently prove the price typed by an administrator. This workflow is meant to preserve evidence before dedicated verified vendor adapters exist.

The advisory reconciliation only compares exact same provider, exact model ID, matching metric, standard tier, USD/one million tokens, global unbracketed prices. Entries with region-specific, nonstandard tier, stepped pricing, wildcard model, currency mismatch, or incompatible units are excluded. This check compares a *channel configured base rate*, **not** final user cost, group multiplier or provider invoice. No user ledger balance or price is updated.

Quote change detection shows the two latest eligible reviewed submissions with the same dimensional key. Source date and review submission date are distinct. A new review of the same value is not a price increase.

### Remaining release blockers

1. Official provider-specific machine-validated per-model price and rule extraction (OpenAI, Claude, Gemini, AWS Bedrock, xAI and remaining supported vendors).
2. Exact binding of model aliases, regions, token/context brackets, service tier, prompt cache, image/video/audio and all other charge dimensions into the platform runtime billing engine.
3. Complete cross-group/user final charge reconciliation, promotions, discounts and precise monetary rounding behavior.
4. Database migrations, real provider endpoint checks, CI tests/lint/build, adversarial testing, legal-source usage and manual UAT.

**Do not deploy the branch as a completed official pricing synchronization service until these blockers are resolved.**

## Official xAI API provider adapter

- `POST /api/v1/admin/official-pricing/xai/sync` accepts a temporary xAI API key in its body. The key is not saved, and the API request body is excluded from the administrator audit payload.
- Fetches the canonical official `GET https://api.x.ai/v1/language-models` endpoint. Its model list is scoped to that key's access, not guaranteed to be globally exhaustive.
- Parses the xAI integer unit `USD cents / 100 million tokens` into exact decimal strings in `USD / 1 million tokens` by dividing by 10,000. Saves input, output, cache read and explicitly bracketed long-context prices.
- A documented zero long-context field means the standard rate also applies to the long-context bracket, not free usage.
- Stores the raw catalog response hash, an immutable structured source snapshot and dimension-specific `provider_api` observations atomically. Does not change group/channel/user prices.
- xAI regional endpoints charge separately from global, and priority/batch pricing may differ. These variants are **not** silently inferred from the default model API and must be separately verified.
- Dedicated tests for integer conversion, long-context threshold, fallback values and malformed price payloads are added but not yet executed in this environment.

Reference: [xAI Inference Models API](https://docs.x.ai/developers/rest-api-reference/inference/models) and [xAI API pricing](https://docs.x.ai/developers/pricing).

**Still a partial implementation:** Other vendor automated official price adapters, user-group effective billing replay, multi-tier charge comparison, deployed database migration and green CI remain unverified or unimplemented.
