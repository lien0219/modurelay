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

## Administrator UI switch — OFF by default

**No `.env` or frontend build-time feature variables are required.**

The `/admin/official-pricing` page is always reachable by authorized administrators and always displays a persisted **Enable official pricing monitoring** switch.

- Initially **OFF** for new and existing databases (the missing setting is interpreted as false).
- Switch is stored under `official_pricing_mvp_enabled` in the existing settings repository. No new setting-specific SQL migration required.
- When OFF, monitoring API endpoints refuse all requests even if opened directly. The settings-status and update endpoints remain available to authenticated administrators to re-enable monitoring.
- When ON, manual official source checks and read-only history/Azure raw meter views become available immediately without restarting services or rebuilding frontend images.
- All advanced API operations (manual price entry, model discovery, xAI API sync, reconciliation write paths) remain **unregistered** in this release regardless of toggle state.
- The switch does not modify channel billing, group multipliers, balances, or user charges.

Administrative endpoints: `GET/PUT /api/v1/admin/official-pricing/state`, request body `{"enabled":true|false}`.

## Dependencies

Requires PostgreSQL migration `285_official_pricing_snapshots.sql`. Newer migrations `286` and `287` may be applied by the normal migration runner but are not called by the MVP API. Verify normal migration sequencing and rollback on a staging database before deployment.

All existing production billing configuration and charges must remain unchanged.

## Staging acceptance checklist (release gate)

1. **Disabled by default:** navigation entry shows the switch with OFF; monitoring endpoints return 404. Existing gateway billing unchanged.
2. **Admin access:** enabled feature visible only for admin. Unauthenticated and normal users cannot access the admin pricing API.
3. **Fresh database:** normal migrations successfully create snapshots; GET list/history and Azure meters work with no snapshots.
4. **Source checks:** check a provider; confirm a successful response stores source URL, SHA-256, timestamp; failures report status and do not erase previous evidence. Some official websites may reject automated requests; these are not price data errors.
5. **Azure:** show raw meters with true SKU/region/unit/currency metadata and verify copy. Never claim each SKU maps directly to a ModuRelay model.
6. **Security:** never expose API keys in this MVP UI. Advanced POST routes `/xai/sync`, `/models/discover`, `/quotes/review` must return 404 when advanced flag is OFF.
7. **Billing regression:** compare channel/groups/user invoices and gateway charges before/after monitoring; no writes or ledger mutations.
8. **Build and CI:** Go unit/integration tests, race/static checks where configured, frontend typecheck/lint/build/Vitest and all mandatory GitHub checks PASS on release candidate.
9. **Rollback:** turn the page switch OFF (no restart). If the application itself must roll back, use your previous immutable image and retain compatible database migrations/backups.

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
