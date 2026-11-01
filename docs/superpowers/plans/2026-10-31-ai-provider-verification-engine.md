# AI Provider Verification Engine Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extend the ModuRelay admin Detection Center into a redaction-safe, evidence-first provider verification engine with compatible APIs, history, exports, and adversarial tests.

**Architecture:** Keep the existing admin routes as a compatibility adapter over focused provider adapters, a probe registry, an evidence classifier, a report/export service, and a PostgreSQL history repository. Additive request/response fields and routes preserve existing callers and selectors.

**Tech Stack:** Go 1.27, Gin, PostgreSQL, existing AWS SDK v2 signer, Vue 3, TypeScript, Vitest, existing ModuRelay design tokens and i18n.

**Spec:** `docs/superpowers/specs/2026-10-31-ai-provider-verification-engine-design.md`

## Global Constraints

- Work only on `sync-upstream`; preserve the clean worktree and do not modify `main`, `develop`, or `upstream-main`.
- Preserve existing routes, permissions, payload fields, selectors, gateway behavior, and custom homepage/portal modes.
- Never persist or log API keys, bearer tokens, AWS secrets, cookies, raw request bodies, or unredacted upstream responses.
- Source claims are fail-closed: absent server-side authorization evidence returns `unable_to_confirm`.
- `Not Applicable`, `Inconclusive`, `Unavailable`, and `Not Run` remain distinct from `Failed` and `Passed`.
- Use tests first for every production behavior change and run fresh verification before claiming completion.
- UI changes must follow `docs/UI_DESIGN_SYSTEM.md`, `design-system/MASTER.md`, and `.agents/skills/modurelay-console-frosted/SKILL.md`.

---

### Task 1: Freeze the current contract and add engine domain types

**Files:**
- Create: `backend/internal/detection/types.go`
- Create: `backend/internal/detection/registry.go`
- Create: `backend/internal/detection/classifier.go`
- Test: `backend/internal/detection/types_test.go`
- Test: `backend/internal/detection/classifier_test.go`

**Interfaces:**
- Produces `Protocol`, `AuthType`, `ProbeStatus`, `SourceVerificationLevel`, `Evidence`, `ProbeResult`, `VerificationReport`, `RunRequest`, and `ProbeAdapter` types.
- `ClassifySource(SourceSignals) SourceConclusion` is deterministic and never returns `verified_official` without service-side evidence.

- [ ] **Step 1: Write failing tests for source classification and status accounting.**

```go
func TestClassifySourceRequiresServiceEvidence(t *testing.T) {
    got := ClassifySource(SourceSignals{OfficialHost: true, ModelNameMatches: true})
    require.Equal(t, SourceUnableToConfirm, got.Level)
}
```

- [ ] **Step 2: Run `go test ./internal/detection -run TestClassifySourceRequiresServiceEvidence -count=1` and confirm the missing package/function failure.**
- [ ] **Step 3: Implement the domain types and fail-closed classifier.**
- [ ] **Step 4: Run the focused package tests and confirm PASS.**
- [ ] **Step 5: Add deterministic report-summary tests for `NotApplicable`, `Inconclusive`, `Unavailable`, and `Failed`.**
- [ ] **Step 6: Run `go test ./internal/detection -count=1` and `gofmt -w internal/detection`.**

### Task 2: Add bounded request/authentication infrastructure

**Files:**
- Modify: `backend/internal/handler/admin/detection_center_client.go`
- Create: `backend/internal/handler/admin/detection_center_security.go`
- Test: `backend/internal/handler/admin/detection_center_security_test.go`

**Interfaces:**
- `detectionTarget` accepts a normalized `detectionAuthConfig` and optional AWS signer.
- `do` returns redacted request metadata, response headers, request ID, model/usage extraction inputs, and a bounded body.

- [ ] **Step 1: Add failing tests for API-key redaction, redirect rejection, response-size rejection, and context cancellation.**
- [ ] **Step 2: Run the focused tests and verify each fails for the missing behavior.**
- [ ] **Step 3: Implement normalization, a process semaphore, per-run deadlines, body limits, and header redaction.**
- [ ] **Step 4: Add Azure API-key/bearer header handling and AWS SigV4/API-key handling using the existing `service.BedrockSigner`.**
- [ ] **Step 5: Run the focused security tests, `go test ./internal/handler/admin -run Detection -count=1`, and `go vet ./internal/handler/admin`.**

### Task 3: Register adapters for OpenAI, Anthropic, Gemini, Azure, and Bedrock

**Files:**
- Create: `backend/internal/detection/adapters/openai.go`
- Create: `backend/internal/detection/adapters/anthropic.go`
- Create: `backend/internal/detection/adapters/gemini.go`
- Create: `backend/internal/detection/adapters/azure.go`
- Create: `backend/internal/detection/adapters/bedrock.go`
- Modify: `backend/internal/handler/admin/detection_center_client.go`
- Test: `backend/internal/detection/adapters/adapters_test.go`

**Interfaces:**
- Each adapter implements model discovery, basic inference, streaming, tools, structured output, usage, and negative-error probes where applicable.
- Azure supports deployment and v1 endpoint forms; Bedrock separates Runtime `InvokeModel`/`Converse` from Mantle and records capability gaps as `NotApplicable`.

- [ ] **Step 1: Write `httptest` fixtures for official-shape success, compatible proxy success, model replacement, filtered fields, fake usage, fake request IDs, and truncated streams.**
- [ ] **Step 2: Run adapter tests and confirm they fail because the registry has no adapters.**
- [ ] **Step 3: Implement the registry and adapters by wrapping existing OpenAI/Anthropic/Gemini probe logic instead of duplicating parsers.**
- [ ] **Step 4: Implement Bedrock SigV4 request construction and API-key mode with a test signer; do not expose credentials in evidence.**
- [ ] **Step 5: Implement Azure URL/deployment normalization and API-version validation without rejecting supported version variants.**
- [ ] **Step 6: Run adapter tests, existing Anthropic tests, and `go test ./internal/handler/admin -run 'Detection|Anthropic' -count=1`.**

### Task 4: Expand evidence collection and anti-spoof classification

**Files:**
- Modify: `backend/internal/detection/types.go`
- Modify: `backend/internal/detection/classifier.go`
- Create: `backend/internal/detection/evidence.go`
- Create: `backend/internal/detection/anti_spoof.go`
- Test: `backend/internal/detection/anti_spoof_test.go`

**Interfaces:**
- `CollectEvidence` records model-list presence, authorization, real inference, returned model, usage, rate limit, request ID, stream lifecycle, and error semantics separately.
- `AnalyzeConsistency([]Evidence) ConsistencyFinding` returns contradiction and counter-evidence without converting uncertainty to failure.

- [ ] **Step 1: Add failing tests for model replacement, mismatched returned model, silently dropped fields, fake usage, and stream/non-stream disagreement.**
- [ ] **Step 2: Run the tests to verify expected failures.**
- [ ] **Step 3: Implement structured extraction and anti-spoof checks with redaction at collection boundaries.**
- [ ] **Step 4: Add Anthropic thinking signature presence/official round-trip capability markers; return `NotApplicable` when the official continuation path is unavailable.**
- [ ] **Step 5: Run the focused anti-spoof and adapter test suites.**

### Task 5: Replace the handler internals while preserving the public API

**Files:**
- Modify: `backend/internal/handler/admin/detection_center_handler.go`
- Modify: `backend/internal/handler/admin/detection_center_probe_helpers.go`
- Modify: `backend/internal/server/routes/admin.go`
- Modify: `backend/internal/handler/handler.go`
- Modify: `backend/internal/handler/wire.go`
- Modify: `backend/cmd/server/wire_gen.go`
- Test: `backend/internal/handler/admin/detection_center_handler_test.go`

**Interfaces:**
- Existing `Discover` and `Run` accept all existing fields and additive optional fields.
- New handler methods expose history, compare, and export operations.

- [ ] **Step 1: Add handler tests for legacy payload compatibility, auto protocol selection, unsupported capability `NotApplicable`, cancellation, and no-secret report serialization.**
- [ ] **Step 2: Run the handler tests and confirm failures for the new fields/endpoints.**
- [ ] **Step 3: Inject a single `DetectionCenterHandler` through `AdminHandlers`/Wire while retaining a safe constructor for route tests.**
- [ ] **Step 4: Delegate discovery/run to the registry and map domain results back to the current JSON names.**
- [ ] **Step 5: Add route registration and admin audit-log allowlist entries for history/compare/export.**
- [ ] **Step 6: Regenerate Wire, run `go test ./internal/handler/admin ./internal/server/routes -count=1`, and run `go vet ./...`.**

### Task 6: Add redacted report generation and four export formats

**Files:**
- Create: `backend/internal/detection/report.go`
- Create: `backend/internal/detection/export.go`
- Test: `backend/internal/detection/report_test.go`
- Test: `backend/internal/detection/export_test.go`

**Interfaces:**
- `BuildReport(RunRequest, []ProbeResult, []Evidence) VerificationReport` computes the rule version, source level, summary, cost estimate, and SHA-256.
- `ExportReport(report, format) (contentType string, filename string, body []byte, err error)` supports `json`, `csv`, `md`, and `pdf`.

- [ ] **Step 1: Write failing tests asserting credentials never occur in JSON/CSV/Markdown/PDF and that the digest is stable.**
- [ ] **Step 2: Run the export tests and verify they fail before the exporter exists.**
- [ ] **Step 3: Implement canonical JSON, CSV escaping with UTF-8 BOM, Markdown evidence tables, and a minimal valid PDF writer.**
- [ ] **Step 4: Add report integrity verification and safe base-URL redaction.**
- [ ] **Step 5: Run export tests, including PDF header/xref checks, and `go test ./internal/detection -count=1`.**

### Task 7: Persist history and comparison reports

**Files:**
- Create: `backend/migrations/283_provider_verification_reports.sql`
- Create: `backend/internal/repository/provider_verification_report_repo.go`
- Create: `backend/internal/repository/provider_verification_report_repo_test.go`
- Create: `backend/internal/handler/admin/detection_center_history_test.go`
- Modify: `backend/internal/handler/admin/detection_center_handler.go`

**Interfaces:**
- Repository methods: `Save`, `Get`, `List(ctx, limit, before)`, and `Compare(ctx, ids)` operate on redacted reports only.
- History responses include report ID, time, protocol, model, mode, source level, summary, and digest.

- [ ] **Step 1: Write migration/repository tests for insert, list bounds, digest uniqueness, and comparison ordering.**
- [ ] **Step 2: Run unit tests and isolated PostgreSQL integration tests to verify the missing table/repository failures.**
- [ ] **Step 3: Add migration 283 and implement repository queries with bounded limits and tenant/admin actor scope.**
- [ ] **Step 4: Wire the repository into the handler and expose history/compare endpoints.**
- [ ] **Step 5: Run migration replay and repository tests against isolated PostgreSQL; do not use the development database.**

### Task 8: Extend the Vue Detection Center

**Files:**
- Modify: `frontend/src/api/admin/detectionCenter.ts`
- Modify: `frontend/src/views/admin/DetectionCenterView.vue`
- Modify: `frontend/src/i18n/locales/en/admin/detectionCenter.ts`
- Modify: `frontend/src/i18n/locales/zh/admin/detectionCenter.ts`
- Test: `frontend/src/views/admin/__tests__/DetectionCenterView.spec.ts`
- Test: `frontend/src/api/__tests__/admin.detectionCenter.spec.ts`

**Interfaces:**
- API types mirror additive backend fields and export/history methods.
- Existing `.config-actions`, summary, capability-row, and detail selectors remain available.

- [ ] **Step 1: Add failing Vitest cases for auth mode fields, cost estimate, live status, source conclusion, history, compare, and four export buttons.**
- [ ] **Step 2: Run the focused Vitest file and confirm the new assertions fail.**
- [ ] **Step 3: Implement the additive controls and live region using existing semantic tokens and i18n.**
- [ ] **Step 4: Add responsive evidence/history overflow handling, keyboard labels, and explicit status text independent of color.**
- [ ] **Step 5: Run focused Vitest, `pnpm typecheck`, `pnpm eslint`, and `pnpm build` from `frontend/`.**

### Task 9: Add labelled benchmark and adversarial acceptance fixtures

**Files:**
- Create: `backend/internal/detection/benchmarks/cases.json`
- Create: `backend/internal/detection/benchmarks/metrics.go`
- Create: `backend/internal/detection/benchmarks/metrics_test.go`
- Create: `docs/acceptance/provider-verification-benchmark.md`

**Interfaces:**
- `ComputeMetrics(cases []Case) Metrics` returns precision, recall, false-positive rate, false-negative rate, coverage, and abstention rate by claim type.

- [ ] **Step 1: Add labelled fixture cases for official direct, Azure, Bedrock, compatible proxy, model replacement, dropped fields, fake 200, fake request IDs, route mismatch, incomplete streams, cache spoofing, and partial success.**
- [ ] **Step 2: Write failing metric tests for exact denominators and abstention handling.**
- [ ] **Step 3: Implement metric aggregation and generate the Markdown baseline report.**
- [ ] **Step 4: Run the benchmark tests and record the measured values; if the target is not met, record the gap instead of changing thresholds.**

### Task 10: Documentation and final verification

**Files:**
- Create: `docs/DETECTION_CENTER.md`
- Modify: `README_CN.md` only if the existing admin feature list requires a factual link
- Test: `backend/internal/server/routes/detection_center_routes_test.go`

- [ ] **Step 1: Document supported protocols, credential handling, source-verification levels, cost limits, exports, and real-provider test boundaries.**
- [ ] **Step 2: Run backend format, unit tests, integration tests, Race, Vet, and pinned golangci-lint where installed.**
- [ ] **Step 3: Run frontend typecheck, lint, focused Vitest, full Vitest, and production build.**
- [ ] **Step 4: Run mock anti-spoof tests, export tests, security regression tests, and `git diff --check`.**
- [ ] **Step 5: Run Docker PostgreSQL/Redis integration validation in isolated services if available; label external provider and unavailable CI checks precisely.**
- [ ] **Step 6: Review the final diff, status, changed files, commits, and PASS/FAIL/BLOCKED/NOT RUN evidence before reporting.**
