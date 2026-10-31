package admin

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

func runBedrockDetection(ctx context.Context, target *detectionTarget, model, mode string, protocol string) []detectionProbeResult {
	if protocol == detectionProtocolBedrockMantle {
		probes := runOpenAIDetection(ctx, target, model, mode)
		for i := range probes {
			probes[i].Category = "Bedrock Mantle / " + probes[i].Category
		}
		return probes
	}

	basic, body := probeBedrockRuntimeBasic(ctx, target, model)
	probes := []detectionProbeResult{
		basic,
		probeBedrockRuntimeStreaming(ctx, target, model),
		probeBedrockRuntimeTools(ctx, target, model),
		probeBedrockRuntimeUsage(body),
		notApplicableProbe("bedrock_runtime.context_management", "Context Management", "Context", "Bedrock Runtime 不提供 Anthropic Context Management 原生契约"),
		notApplicableProbe("bedrock_runtime.citations", "Citations", "Citations", "Bedrock Runtime 不能仅凭兼容响应证明 Anthropic Citations 来源"),
	}
	return probes
}

func bedrockRuntimeBody(prompt string) map[string]any {
	return map[string]any{
		"anthropic_version": "bedrock-2023-05-31",
		"max_tokens":        64,
		"messages": []any{map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"type": "text", "text": prompt}},
		}},
	}
}

func probeBedrockRuntimeBasic(ctx context.Context, target *detectionTarget, model string) (detectionProbeResult, []byte) {
	endpoint, err := bedrockEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), false, detectionProtocolBedrockRuntime)
	if err != nil {
		return failedProbe("bedrock_runtime.basic", "Bedrock Runtime 基础推理", "Protocol", "BEDROCK_ENDPOINT_INVALID", "Bedrock Runtime 参数不完整", err.Error(), 0.99), nil
	}
	marker := "BEDROCK_BASIC_OK_" + detectionID("b")
	result, requestErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, endpoint, nil, bedrockRuntimeBody("Reply with this exact token and nothing else: "+marker))
	ev := requestEvidence("Bedrock Runtime InvokeModel 基础请求", "HTTP 2xx 且 Anthropic content[] 可解析", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return failedProbe("bedrock_runtime.basic", "Bedrock Runtime 基础推理", "Protocol", "BASE_REQUEST_FAILED", "Bedrock Runtime 基础推理未通过", classifyHTTPFailure(result, requestErr, target), 0.99, ev), nil
	}
	if extractAnthropicText(result.Body) == "" {
		return failedProbe("bedrock_runtime.basic", "Bedrock Runtime 基础推理", "Protocol", "RESPONSE_SHAPE_MISMATCH", "Bedrock Runtime 返回 2xx，但没有可解析的 Claude 内容", "响应不包含 content[].text", 0.99, ev), result.Body
	}
	return detectionProbeResult{ID: "bedrock_runtime.basic", Name: "Bedrock Runtime 基础推理", Category: "Protocol", Status: "success", Confidence: 1, Summary: "Bedrock Runtime InvokeModel 基础协议已验证", Evidence: []detectionEvidence{ev}}, result.Body
}

func probeBedrockRuntimeStreaming(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	endpoint, err := bedrockEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), true, detectionProtocolBedrockRuntime)
	if err != nil {
		return unavailableProbe("bedrock_runtime.streaming", "Bedrock Runtime 流式响应", "Streaming", err.Error())
	}
	body := bedrockRuntimeBody("Reply exactly: BEDROCK_STREAM_OK")
	result, requestErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, endpoint, http.Header{"Accept": []string{"application/vnd.amazon.eventstream"}}, body)
	ev := requestEvidence("Bedrock Runtime InvokeModelWithResponseStream", "HTTP 2xx 且 event-stream 包含增量内容与终止事件", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("bedrock_runtime.streaming", "Bedrock Runtime 流式响应", "Streaming", "Bedrock Runtime 流式接口不可用："+classifyHTTPFailure(result, requestErr, target), ev)
	}
	raw := string(result.Body)
	if !strings.Contains(raw, "delta") && !strings.Contains(raw, "contentBlockDelta") {
		ev.Actual = fmt.Sprintf("content_type=%q, 增量标记缺失", result.Header.Get("Content-Type"))
		return inconclusiveProbe("bedrock_runtime.streaming", "Bedrock Runtime 流式响应", "Streaming", "HTTP 2xx，但当前客户端未能解析 Bedrock event-stream 增量帧", ev)
	}
	return detectionProbeResult{ID: "bedrock_runtime.streaming", Name: "Bedrock Runtime 流式响应", Category: "Streaming", Status: "success", Confidence: 0.95, Summary: "Bedrock Runtime 流式响应包含可识别的增量事件", Evidence: []detectionEvidence{ev}}
}

func probeBedrockRuntimeTools(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	endpoint, err := bedrockEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), false, detectionProtocolBedrockRuntime)
	if err != nil {
		return unavailableProbe("bedrock_runtime.tools", "Bedrock Runtime Tool Use", "Tools", err.Error())
	}
	body := bedrockRuntimeBody("Use the sum_numbers tool with a=17 and b=25. Do not answer in text.")
	body["tools"] = []any{map[string]any{
		"type":         "custom",
		"name":         "sum_numbers",
		"description":  "Add two integers and return their sum.",
		"input_schema": map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "integer"}, "b": map[string]any{"type": "integer"}}, "required": []string{"a", "b"}},
	}}
	result, requestErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, endpoint, nil, body)
	ev := requestEvidence("Bedrock Runtime Tool Use", "HTTP 2xx 且返回 tool_use 内容块", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("bedrock_runtime.tools", "Bedrock Runtime Tool Use", "Tools", "当前模型或 Runtime 接口未完成 Tool Use："+classifyHTTPFailure(result, requestErr, target), ev)
	}
	root := parseJSONMap(result.Body)
	for _, item := range sliceValue(root["content"]) {
		block := mapValue(item)
		if stringValue(block["type"]) == "tool_use" && stringValue(block["name"]) == "sum_numbers" {
			return detectionProbeResult{ID: "bedrock_runtime.tools", Name: "Bedrock Runtime Tool Use", Category: "Tools", Status: "success", Confidence: 0.99, Summary: "Bedrock Runtime Tool Use 结构已验证", Evidence: []detectionEvidence{ev}}
		}
	}
	return failedProbe("bedrock_runtime.tools", "Bedrock Runtime Tool Use", "Tools", "TOOL_BLOCK_MISSING", "HTTP 2xx，但未发现目标 tool_use 内容块", "没有检测到 sum_numbers tool_use", 0.98, ev)
}

func probeBedrockRuntimeUsage(body []byte) detectionProbeResult {
	usage := anthropicUsage(body)
	if usage == nil {
		return failedProbe("bedrock_runtime.usage", "Bedrock Runtime Usage", "Usage", "USAGE_MISSING", "Bedrock Runtime 请求成功，但 usage 缺失", "无法核对输入/输出 token", 0.96)
	}
	return detectionProbeResult{ID: "bedrock_runtime.usage", Name: "Bedrock Runtime Usage", Category: "Usage", Status: "success", Confidence: 0.99, Summary: fmt.Sprintf("usage 已返回，字段：%s", strings.Join(sortedKeys(usage), ", "))}
}
