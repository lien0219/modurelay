# ModuRelay AI Provider Verification Engine Design

**Date:** 2026-10-31
**Branch:** `sync-upstream`
**Base:** `b66c924207a554016db3fb20b79187b8fb8ff8ec`

## Scope

Upgrade the existing administrator Detection Center into a provider
verification engine while preserving the current routes, permissions, request
fields, response meanings, and existing UI selectors. The engine must test
protocol behavior and report evidence without treating model names, headers,
signatures, or a single HTTP 200 as proof of a provider source.

The first delivery is local and testable. Real OpenAI, Anthropic, Azure, AWS,
and third-party credentials are optional inputs for acceptance; unavailable
credentials remain `NOT RUN` and never become synthetic passes.

## Architecture

The implementation keeps the current admin route surface and introduces five
boundaries behind it:

1. **Provider adapters** normalize authentication and endpoint differences for
   OpenAI-compatible, Anthropic Messages, Gemini Native, Azure OpenAI,
   Bedrock Runtime, Bedrock Mantle, and explicit compatibility modes.
2. **Probe registry** defines deterministic probes and mode policies. Each
   probe has a stable ID, capability category, applicability rule, bounded
   request budget, and a parser that returns `success`, `partial`, `failed`,
   `inconclusive`, `not_applicable`, or `unavailable`.
3. **Evidence collector and classifier** record redacted request/response
   metadata, request ID, returned model, usage, rate-limit fields, error
   semantics, counter-evidence, and source-verification level. The classifier
   is fail-closed for official-source claims.
4. **Report and export service** creates a redacted canonical report, computes a
   SHA-256 digest, and derives JSON, CSV, Markdown, and a standards-compliant
   minimal PDF without including credentials.
5. **History store** persists only redacted reports, summaries, rule version,
   actor, timestamps, and digest. It supports bounded history listing and
   report comparison.

The existing handler package remains the HTTP adapter. New domain types live in
focused files so future provider adapters do not grow the route handler into a
single implementation file.

## Request and authentication model

The existing `base_url`, `api_key`, `protocol`, `model`, and `mode` fields stay
valid. Optional fields add `auth_type`, `azure_api_version`,
`azure_deployment`, `aws_region`, `aws_access_key_id`, `aws_secret_access_key`,
`aws_session_token`, `bedrock_model_id`, `source_authorization`, and
`budget_usd`. Secret fields are never logged, stored, or copied into a report.

Authentication is explicit. OpenAI-compatible and Anthropic adapters use the
current key behavior. Azure accepts API-key and bearer modes and supports both
deployment-style and v1 paths. Bedrock accepts bearer API-key mode and SigV4
credentials; the signer uses the existing AWS SDK implementation. Mantle and
Runtime are separate adapter capabilities and are never merged in the source
classifier.

Every outbound request has a context deadline, a bounded response reader,
redirect rejection, TLS 1.2 minimum, DNS resolution pinning, and a host policy.
Requests are limited by a process-wide semaphore and per-run budget. A client
disconnect cancels the run. Deep mode returns an estimate before executing and
refuses a request whose declared budget is below the estimated minimum.

## Evidence and classification

Evidence records contain a stable kind, label, expected behavior, observed
behavior, status, duration, request ID, returned model, usage fields, rate-limit
fields, and a redacted response excerpt. Counter-evidence is first-class.

Source levels are:

- `verified_official`: an allowed official endpoint plus an authorized
  service-side identity or account evidence was obtained;
- `endpoint_verified`: the endpoint and protocol are consistent with an
  official host, but no service-side identity was authorized;
- `compatible_unverified`: behavior matches a documented compatibility
  protocol, with no source proof;
- `unable_to_confirm`: evidence is missing, contradictory, or supplied only by
  a proxy.

Thinking signatures are only reported as present/round-trippable when the
provider accepted the official request/response continuation path. The engine
does not infer an AWS source from a signature or response behavior. A signature
tamper probe is run only when the adapter explicitly supports an official
round-trip continuation; otherwise it is `not_applicable`.

Model-list presence, key authorization, real inference completion, and source
verification are separate claims and separate evidence entries.

## Persistence and APIs

Migration `283_provider_verification_reports.sql` creates a report table with a
UUID/text report ID, actor ID, timestamps, protocol, mode, redacted base URL,
model, source level, summary JSON, report JSON, rule version, and SHA-256. A
digest index supports integrity checks; a timestamp index bounds history reads.

The admin API adds:

- `GET /admin/detection-center/history`
- `GET /admin/detection-center/history/:report_id`
- `POST /admin/detection-center/compare`
- `GET /admin/detection-center/reports/:report_id/export?format=json|csv|md|pdf`

The existing discover/run endpoints continue to return their current shape,
with additive report metadata and source/evidence fields.

## Frontend behavior

The existing Detection Center page gains:

- provider/auth mode and optional Azure/Bedrock fields;
- standard/deep/source-auth mode explanation and cost estimate;
- an interruptible phase/status region with accessible live updates;
- separate capability, source-verification, and evidence sections;
- history and comparison controls;
- JSON, CSV, Markdown, and PDF export plus summary/full-copy actions.

The page keeps existing test selectors, routes, permissions, theme behavior,
and i18n. New controls use semantic design tokens, opaque surfaces for dense
results, and responsive overflow handling. No official `/home` styles or
custom portal surfaces are changed.

## Testing strategy

Tests are written before production changes for each boundary:

- unit tests for request normalization, source-level classification,
  redaction, budget estimation, digest generation, export escaping, and PDF
  structure;
- adapter tests against deterministic `httptest` official and malicious-proxy
  fixtures covering model replacement, filtered fields, fake usage, fake
  request IDs, incomplete streams, and conflicting responses;
- handler tests for compatibility, cancellation, rate limiting, SSRF rejection,
  and report/history authorization;
- migration/repository integration tests with isolated PostgreSQL;
- frontend Vitest tests for progress, source conclusion, history/compare,
  export/copy, and mobile-safe evidence rendering;
- accuracy benchmark fixtures with labelled official, compatible, and adversarial
  cases. Precision/recall/FPR/FNR/coverage/abstention are calculated from the
  fixture labels and reported without rounding a missed target into a pass.

No real-provider result is claimed unless a credentialed run produces fresh
evidence. The final report separates local PASS, external NOT RUN, BLOCKED, and
unverified acceptance items.

## Non-goals and safety boundaries

The engine does not persist credentials, infer a provider from a model name,
implement private signing algorithms, or claim a cloud source based only on
proxy headers. It does not alter gateway routing, billing, account storage, or
other unrelated UI behavior. Real cloud-side identity/log reconciliation is
implemented as an opt-in evidence input; without that input the conclusion is
`unable_to_confirm`.
