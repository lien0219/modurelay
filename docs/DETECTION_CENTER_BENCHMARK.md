# Detection Center benchmark report

This report records the deterministic labelled fixture set in
[`backend/internal/detection/benchmarks/cases.json`](../backend/internal/detection/benchmarks/cases.json).
It is a regression baseline for source claims and adversarial protocol
behaviour. The fixtures are synthetic and do not replace live provider tests.

## 2026-11-01 baseline

| Metric | Result |
| --- | ---: |
| Labelled cases | 12 |
| Decided cases | 11 |
| Abstained cases | 1 |
| Precision | 100.00% |
| Recall | 75.00% |
| False positive rate | 0.00% |
| False negative rate | 25.00% |
| Coverage | 91.67% |
| Abstention rate | 8.33% |

The one abstained positive case is counted as a recall miss by the benchmark
policy. This is deliberate: a source claim without authoritative service-side
evidence must remain `unable_to_confirm`, even when that lowers recall.

The baseline does **not** meet the requested 99% accuracy target. No claim is
made about production accuracy until the same labelled cases are backed by
real OpenAI, Anthropic, Azure, Gemini, and AWS credentials plus independent
provider-side evidence. Live credentials were not available for this run, so
those acceptance items remain `NOT RUN`.

Run the benchmark package with:

```powershell
Set-Location backend
go test ./internal/detection/benchmarks -count=1
```
