# Gateway performance acceptance — 2026-11-01

## Delivered

- Added administrator-only `fast_first_token_display_enabled`, default `false`, persisted through the existing settings service and forwarding cache. A request snapshots the switch before authentication and queueing; later toggles do not reinterpret existing rows.
- Preserved `first_token_ms`, OpenAI `semantic`/`visible`, billing, Ops metrics, health colors, retries, SSE ordering, and the legacy `duration_ms` used by throughput and monitoring.
- Added nullable request-time fields: `display_first_token_ms`, `upstream_internal_ttft_ms`, `first_output_ms`, `upstream_header_ms`, `gateway_duration_ms`, `ttft_display_source`, and `upstream_ttft_source`. Migration `284_gateway_performance.sql` is additive and does not backfill historical rows.
- Ordinary users retain the existing columns and use the saved display value with a historical raw fallback. Administrators receive five timing columns plus the separate gateway total, sorting/filtering, CSV, and Excel export.

## Provider and route coverage

| Existing path | Coverage | Implementation boundary |
|---|---|---|
| OpenAI Responses / Chat Completions | Covered | Shared `HTTPUpstream` instrumentation plus Responses output predicate; OpenAI OAuth plugin responses are observed at the plugin header-return boundary. |
| Anthropic Messages / Claude compatibility | Covered | Shared `HTTPUpstream` and Anthropic SSE output predicate. |
| AWS Bedrock | Covered | Shared TLS upstream; trusted `amazon-bedrock-invocationMetrics.firstByteLatency` is recorded before payload conversion. |
| Gemini native `generateContent` / `streamGenerateContent` | Covered | `/v1beta` and Antigravity route groups plus shared upstream; Gemini candidate/tool/media output predicates. |
| Gemini Messages / Chat compatibility | Covered | `GeminiMessagesCompatService` shared upstream path. |
| OpenAI-compatible providers, Grok, Kimi, Zhipu, DeepSeek, MiniMax, OpenCode, TypeSafe/Jev, CommandCode, Cline | Covered where they use existing generation HTTP paths | Composite routing continues through the same instrumented constructors and route middleware. Non-generation TypeSafe `/v1/systemone` is intentionally excluded. |
| Azure-like custom OpenAI endpoint | Covered as OpenAI-compatible forwarding | The existing compatible path is instrumented; this change does not add a new Azure-specific adapter. |
| OpenRouter | Covered only when using the existing compatible forwarding path | No separate production OpenRouter adapter was found in the current registry. |
| WebSocket, non-streaming, image/audio/video-only endpoints | Not applicable / original fallback | HTTP 101 is not treated as 2xx success; no synthetic TTFT is generated. Inline generation SSE tool/media output remains eligible. |

All public generation aliases are mounted before body-limit/auth middleware: `/v1`, `/v1beta`, root aliases, `/backend-api/codex`, and both Antigravity groups.

## Verification

- Focused backend performance/settings/API tests: PASS.
- Focused race tests for collector and settings: PASS.
- Fresh isolated PostgreSQL 17 database on loopback: migration idempotence, legacy NULL compatibility, single/batch/best-effort inserts, scans, stable pagination, all seven metric sorts, bounds, and source filters: PASS. The old disposable database was not reused after its migration checksum changed.
- Backend build: PASS (`go build ./cmd/server`).
- Frontend: PASS — 452 files / 3,547 Vitest tests; typecheck, i18n, changed-file ESLint, isolated production build, and gateway-duration follow-up tests passed.
- `govulncheck ./...`: PASS for reachable code; it reported seven unreachable dependency vulnerabilities.
- Full Go unit run: BLOCKED by pre-existing Windows backup dumper tests invoking unavailable `sh`, and existing Redis-dependent tests pointed at refused localhost ports. New focused suites pass.
- `golangci-lint v2.14.0`: FAIL on 17 existing repository issues (detection-center depguard/unused, unchecked closes, and nil-context tests); no new gateway-performance issue remains after formatting/fixes.
- Frontend production audit: FAIL on unchanged `follow-redirects 1.16.1` via Axios (`GHSA-mrwp-f3q8-3g9p`); lockfile, manifest, and audit exceptions were intentionally unchanged.
- Real provider, Docker, Redis-cluster, browser/live settings toggle, and deployment acceptance: NOT RUN locally.

## Manual acceptance

1. As an administrator, open System Settings → Gateway Service → Request Forwarding Behavior and toggle the fast display switch.
2. Send one streaming request with the switch off and one with it on; confirm the user table keeps its existing layout and the saved display value differs only for the enabled request.
3. Toggle the switch again and confirm prior records retain their original display source/value.
4. In administrator usage, verify display TTFT, upstream internal TTFT, first output, upstream headers, gateway total, raw total, sources, sorting, filters, CSV, and Excel.
5. Confirm user health colors and Ops/TPS metrics still use raw `first_token_ms` and legacy `duration_ms`.
