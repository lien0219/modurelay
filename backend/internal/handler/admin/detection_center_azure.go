package admin

import "context"

// runAzureDetection reuses the OpenAI capability probes after the endpoint
// path has been normalized by the Azure adapter. The probe IDs remain
// capability-based so existing clients can continue to group them.
func runAzureDetection(ctx context.Context, target *detectionTarget, model, mode string) []detectionProbeResult {
	probes := runOpenAIDetection(ctx, target, model, mode)
	for i := range probes {
		probes[i].Category = "Azure OpenAI / " + probes[i].Category
	}
	return probes
}
