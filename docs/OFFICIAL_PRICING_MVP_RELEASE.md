# ModuRelay official pricing monitor — controlled MVP release

## Scope

This is a **read-only-to-billing** administrative monitoring MVP, NOT full official price synchronization or billing reconciliation.

**Included:**
- Admin-only, feature-gated `/admin/official-pricing` route
- Provider official URL checks and immutable source SHA-256 observations
- Source-check history
- Azure Retail Prices raw meters (exact SKU, region and unit), with copy action
- Explicit warning that source content changes and raw meters are not verified per-model token pricing
- No runtime user/group/channel billing configuration writes

**Explicitly frozen / excluded:**
- xAI API model price synchronization, official model discovery with API keys
- operator-entered official quotes, reviewed quote comparisons, audit-price change endpoints
- official provider-specific model price matching and full charge reconciliation
- automated user selling-rate changes, group multiplier updates, ledger writes
- automatic provider price refresh and price-change notifications

Previous advanced implementation remains in Git history and backend code but the admin endpoints are not registered in MVP mode.

## Feature gates — both OFF by default

Backend: `MODURELAY_OFFICIAL_PRICING_MVP_ENABLED=true` enables MVP admin endpoints. Without it, none of this module's endpoints are registered.

Frontend build: `VITE_OFFICIAL_PRICING_MVP_ENABLED=true` exposes the MVP menu. It is a build-time setting and must be present during frontend build.

Backend **advanced** endpoints additionally require `MODURELAY_OFFICIAL_PRICING_ADVANCED_ENABLED=true`. **Leave this OFF in production.** Advanced routes are not required for the MVP page.

Settings are deliberately split so merely turning on the frontend menu never grants access to a disabled backend.

## Dependencies

Requires PostgreSQL migration `285_official_pricing_snapshots.sql`. Newer migrations `286` and `287` may be applied by the normal migration runner but are not called by the MVP API. Verify normal migration sequencing and rollback on a staging database before deployment.

All existing production billing configuration and charges must remain unchanged.

## Staging acceptance checklist (release gate)

1. **Disabled by default:** without both MVP flags, no new navigation; backend pricing routes return 404. Existing gateway billing unchanged.
2. **Admin access:** enabled feature visible only for admin. Unauthenticated and normal users cannot access the admin pricing API.
3. **Fresh database:** normal migrations successfully create snapshots; GET list/history and Azure meters work with no snapshots.
4. **Source checks:** check a provider; confirm a successful response stores source URL, SHA-256, timestamp; failures report status and do not erase previous evidence. Some official websites may reject automated requests; these are not price data errors.
5. **Azure:** show raw meters with true SKU/region/unit/currency metadata and verify copy. Never claim each SKU maps directly to a ModuRelay model.
6. **Security:** never expose API keys in this MVP UI. Advanced POST routes `/xai/sync`, `/models/discover`, `/quotes/review` must return 404 when advanced flag is OFF.
7. **Billing regression:** compare channel/groups/user invoices and gateway charges before/after monitoring; no writes or ledger mutations.
8. **Build and CI:** Go unit/integration tests, race/static checks where configured, frontend typecheck/lint/build/Vitest and all mandatory GitHub checks PASS on release candidate.
9. **Rollback:** disable `MODURELAY_OFFICIAL_PRICING_MVP_ENABLED`, restart backend; rebuild frontend with `VITE_OFFICIAL_PRICING_MVP_ENABLED` unset. Snapshot DB tables can remain, as they are not on the billing path.

## Production caveats

- The `Check official sources` button checks official URL availability; it **does not** fetch/confirm all official price tables and new models.
- Azure Retail API meter data has unit, region and deployment semantics. It cannot be used as a model token price without validated mapping.
- The MVP is not a revenue assurance tool and cannot verify users' final effective selling prices.
- Do not deploy this module as "Official price auto-sync" or "Fully reconciled billing".

## Frozen backlog

1. Verified official price adapters for OpenAI, Anthropic, Gemini, AWS Bedrock, xAI, DeepSeek, Alibaba/Qwen, GLM, Moonshot, MiniMax and other supported providers.
2. Full pricing dimensions: cache write/read/retention, long context, batch/flex/priority, regional, images/video/audio/tool costs.
3. Model ID/alias and SKU mapping; official provider model catalog and true new-model detection.
4. Bill replay with group/user pricing multipliers, discounts, conversion, time tiers, rounding and invoice evidence.
5. Historical price comparison by effective date with source parser version, audit, scheduling, notifications, failures and rate limiting.
6. Automated verified-price CI and live-provider integration suites, production-level adversarial security tests and deploy health telemetry.

No branch merge, release or production deployment is implied by this document.
