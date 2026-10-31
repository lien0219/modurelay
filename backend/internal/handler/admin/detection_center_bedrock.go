package admin

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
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
	converseBasic, converseBody := probeBedrockConverseBasicWithBody(ctx, target, model)
	probes := []detectionProbeResult{
		basic,
		probeBedrockRuntimeStreaming(ctx, target, model),
		probeBedrockRuntimeTools(ctx, target, model),
		probeBedrockRuntimeUsage(body),
		converseBasic,
		probeBedrockConverseStreaming(ctx, target, model),
		probeBedrockConverseTools(ctx, target, model),
		probeBedrockConverseUsage(converseBody),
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
	text, hasDelta, hasStop, parseErr := parseBedrockRuntimeStream(result.Body)
	if parseErr != nil {
		ev.Actual = target.redactText(parseErr.Error(), 320)
		return failedProbe("bedrock_runtime.streaming", "Bedrock Runtime 流式响应", "Streaming", "EVENTSTREAM_INVALID", "HTTP 2xx，但 Bedrock EventStream 帧或 CRC 校验失败", ev.Actual, 0.995, ev)
	}
	ev.Actual = fmt.Sprintf("content_block_delta=%t, message_stop=%t, text=%q", hasDelta, hasStop, target.redactText(text, 180))
	if !hasDelta || !hasStop || strings.TrimSpace(text) == "" {
		return failedProbe("bedrock_runtime.streaming", "Bedrock Runtime 流式响应", "Streaming", "STREAM_EVENT_MISMATCH", "HTTP 2xx，但 Bedrock EventStream 生命周期不完整", ev.Actual, 0.98, ev)
	}
	return detectionProbeResult{ID: "bedrock_runtime.streaming", Name: "Bedrock Runtime 流式响应", Category: "Streaming", Status: "success", Confidence: 1, Summary: "Bedrock Runtime EventStream 增量、CRC 和终止事件均已验证", Evidence: []detectionEvidence{ev}}
}

func parseBedrockRuntimeStream(body []byte) (text string, hasDelta, hasStop bool, err error) {
	events, err := service.DecodeBedrockEventStreamEvents(body)
	if err != nil {
		return "", false, false, err
	}
	for _, event := range events {
		chunk := extractBedrockRuntimeChunkData(event.Payload)
		if chunk == nil {
			continue
		}
		for _, streamEvent := range parseAnthropicStreamEvents(chunk) {
			typeName := streamEvent.Event
			if typeName == "" {
				typeName = stringValue(streamEvent.Data["type"])
			}
			switch typeName {
			case "content_block_delta":
				delta := mapValue(streamEvent.Data["delta"])
				if delta == nil {
					continue
				}
				switch stringValue(delta["type"]) {
				case "text_delta":
					if value := stringValue(delta["text"]); value != "" {
						text += value
						hasDelta = true
					}
				case "thinking_delta":
					if value := stringValue(delta["thinking"]); value != "" {
						text += value
						hasDelta = true
					}
				}
			case "message_stop":
				hasStop = true
			}
		}
	}
	return text, hasDelta, hasStop, nil
}

func extractBedrockRuntimeChunkData(payload []byte) []byte {
	root := parseJSONMap(payload)
	encoded := stringValue(root["bytes"])
	if encoded == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return decoded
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

func bedrockConverseBody(prompt string) map[string]any {
	return map[string]any{
		"messages": []any{map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"text": prompt}},
		}},
		"inferenceConfig": map[string]any{"maxTokens": 64, "temperature": 0},
	}
}

func extractBedrockConverseText(body []byte) string {
	root := parseJSONMap(body)
	output := mapValue(root["output"])
	message := mapValue(output["message"])
	parts := make([]string, 0, 2)
	for _, item := range sliceValue(message["content"]) {
		if text := stringValue(mapValue(item)["text"]); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}

func probeBedrockConverseBasic(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	result, _ := probeBedrockConverseBasicWithBody(ctx, target, model)
	return result
}

func probeBedrockConverseBasicWithBody(ctx context.Context, target *detectionTarget, model string) (detectionProbeResult, []byte) {
	endpoint, err := bedrockConverseEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), false)
	if err != nil {
		return failedProbe("bedrock_runtime.converse", "Bedrock Converse 基础推理", "Protocol", "BEDROCK_CONVERSE_ENDPOINT_INVALID", "Bedrock Converse 参数不完整", err.Error(), 0.99), nil
	}
	marker := "CONVERSE_OK_" + detectionID("b")
	result, requestErr := target.doJSON(ctx, detectionProtocolBedrockRuntime, http.MethodPost, endpoint, nil, bedrockConverseBody("Reply with this exact token and nothing else: "+marker))
	ev := requestEvidence("Bedrock Runtime Converse 基础请求", "HTTP 2xx 且 output.message.content[].text 可解析", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("bedrock_runtime.converse", "Bedrock Converse 基础推理", "Protocol", "Bedrock Converse 基础推理不可用："+classifyHTTPFailure(result, requestErr, target), ev), nil
	}
	text := extractBedrockConverseText(result.Body)
	if text == "" {
		return failedProbe("bedrock_runtime.converse", "Bedrock Converse 基础推理", "Protocol", "RESPONSE_SHAPE_MISMATCH", "Bedrock Converse 返回 2xx，但没有可解析的 assistant content", "响应不包含 output.message.content[].text", 0.99, ev), result.Body
	}
	ev.Actual = "text=" + target.redactText(text, 320)
	return detectionProbeResult{ID: "bedrock_runtime.converse", Name: "Bedrock Converse 基础推理", Category: "Protocol", Status: "success", Confidence: 1, Summary: "Bedrock Runtime Converse 基础协议已验证", Evidence: []detectionEvidence{ev}}, result.Body
}

func probeBedrockConverseStreaming(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	endpoint, err := bedrockConverseEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), true)
	if err != nil {
		return unavailableProbe("bedrock_runtime.converse_stream", "Bedrock ConverseStream 流式响应", "Streaming", err.Error())
	}
	result, requestErr := target.doJSON(ctx, detectionProtocolBedrockRuntime, http.MethodPost, endpoint, http.Header{"Accept": []string{"application/vnd.amazon.eventstream"}}, bedrockConverseBody("Reply exactly: CONVERSE_STREAM_OK"))
	ev := requestEvidence("Bedrock Runtime ConverseStream", "HTTP 2xx 且事件流包含 contentBlockDelta 与 messageStop", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("bedrock_runtime.converse_stream", "Bedrock ConverseStream 流式响应", "Streaming", "Bedrock ConverseStream 不可用："+classifyHTTPFailure(result, requestErr, target), ev)
	}
	text, hasDelta, hasStop, parseErr := parseBedrockConverseStream(result.Body)
	if parseErr != nil {
		ev.Actual = target.redactText(parseErr.Error(), 320)
		return inconclusiveProbe("bedrock_runtime.converse_stream", "Bedrock ConverseStream 流式响应", "Streaming", "HTTP 2xx，但无法验证 AWS EventStream 帧："+ev.Actual, ev)
	}
	ev.Actual = fmt.Sprintf("contentBlockDelta=%t, messageStop=%t, text=%q", hasDelta, hasStop, target.redactText(text, 180))
	if !hasDelta || !hasStop || strings.TrimSpace(text) == "" {
		return failedProbe("bedrock_runtime.converse_stream", "Bedrock ConverseStream 流式响应", "Streaming", "STREAM_EVENT_MISMATCH", "HTTP 2xx，但 ConverseStream 事件生命周期不完整", ev.Actual, 0.98, ev)
	}
	return detectionProbeResult{ID: "bedrock_runtime.converse_stream", Name: "Bedrock ConverseStream 流式响应", Category: "Streaming", Status: "success", Confidence: 0.98, Summary: "Bedrock ConverseStream 增量事件与终止事件已验证", Evidence: []detectionEvidence{ev}}
}

func probeBedrockConverseTools(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	endpoint, err := bedrockConverseEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), false)
	if err != nil {
		return unavailableProbe("bedrock_runtime.converse_tools", "Bedrock Converse Tool Use", "Tools", err.Error())
	}
	body := bedrockConverseBody("Use the sum_numbers tool with a=17 and b=25. Do not answer in text.")
	body["toolConfig"] = map[string]any{
		"tools": []any{map[string]any{"toolSpec": map[string]any{
			"name": "sum_numbers", "description": "Add two integers and return their sum.",
			"inputSchema": map[string]any{"json": map[string]any{
				"type": "object", "properties": map[string]any{"a": map[string]any{"type": "integer"}, "b": map[string]any{"type": "integer"}},
				"required": []string{"a", "b"}, "additionalProperties": false,
			}},
		}}},
		"toolChoice": map[string]any{"tool": map[string]any{"name": "sum_numbers"}},
	}
	result, requestErr := target.doJSON(ctx, detectionProtocolBedrockRuntime, http.MethodPost, endpoint, nil, body)
	ev := requestEvidence("Bedrock Converse Tool Use", "HTTP 2xx 且 output.message.content[].toolUse 包含 sum_numbers", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("bedrock_runtime.converse_tools", "Bedrock Converse Tool Use", "Tools", "当前模型或 Converse 接口未完成 Tool Use："+classifyHTTPFailure(result, requestErr, target), ev)
	}
	root := parseJSONMap(result.Body)
	message := mapValue(mapValue(root["output"])["message"])
	stopReason := strings.ToLower(stringValue(root["stopReason"]))
	for _, item := range sliceValue(message["content"]) {
		toolUse := mapValue(mapValue(item)["toolUse"])
		if stringValue(toolUse["name"]) != "sum_numbers" {
			continue
		}
		input := mapValue(toolUse["input"])
		if !detectionIntegerEquals(input["a"], 17) || !detectionIntegerEquals(input["b"], 25) {
			return failedProbe("bedrock_runtime.converse_tools", "Bedrock Converse Tool Use", "Tools", "TOOL_ARGUMENT_MISMATCH", "Converse 返回了目标工具，但参数不符合探针要求", fmt.Sprintf("a=%v,b=%v", input["a"], input["b"]), 0.99, ev)
		}
		if stopReason != "tool_use" {
			return detectionProbeResult{ID: "bedrock_runtime.converse_tools", Name: "Bedrock Converse Tool Use", Category: "Tools", Status: "partial", Confidence: 0.9, Summary: "检测到工具调用结构，但 stopReason 未声明 tool_use", ReasonCode: "TOOL_TERMINATION_MISMATCH", Evidence: []detectionEvidence{ev}}
		}
		ev.Actual = "toolUse.name=sum_numbers, stopReason=tool_use"
		return detectionProbeResult{ID: "bedrock_runtime.converse_tools", Name: "Bedrock Converse Tool Use", Category: "Tools", Status: "success", Confidence: 1, Summary: "Bedrock Converse Tool Use 结构和参数已验证", Evidence: []detectionEvidence{ev}}
	}
	return failedProbe("bedrock_runtime.converse_tools", "Bedrock Converse Tool Use", "Tools", "TOOL_BLOCK_MISSING", "HTTP 2xx，但未发现目标 toolUse 内容块", "没有检测到 sum_numbers toolUse", 0.99, ev)
}

func probeBedrockConverseUsage(body []byte) detectionProbeResult {
	root := parseJSONMap(body)
	usage := mapValue(root["usage"])
	if usage == nil {
		return failedProbe("bedrock_runtime.converse_usage", "Bedrock Converse Usage", "Usage", "USAGE_MISSING", "Bedrock Converse 请求成功，但 usage 缺失", "无法核对 inputTokens/outputTokens", 0.96)
	}
	if numberValue(usage["inputTokens"]) <= 0 || numberValue(usage["outputTokens"]) <= 0 {
		return failedProbe("bedrock_runtime.converse_usage", "Bedrock Converse Usage", "Usage", "USAGE_INCOMPLETE", "Bedrock Converse usage 返回不完整", "inputTokens 或 outputTokens 缺失", 0.96)
	}
	return detectionProbeResult{ID: "bedrock_runtime.converse_usage", Name: "Bedrock Converse Usage", Category: "Usage", Status: "success", Confidence: 0.99, Summary: fmt.Sprintf("usage 已返回，字段：%s", strings.Join(sortedKeys(usage), ", "))}
}

func parseBedrockConverseStream(body []byte) (text string, hasDelta, hasStop bool, err error) {
	var consume func([]byte) error
	consume = func(payload []byte) error {
		root := parseJSONMap(payload)
		if root == nil {
			return fmt.Errorf("invalid ConverseStream event JSON")
		}
		if encoded := stringValue(root["bytes"]); encoded != "" {
			decoded, decodeErr := base64.StdEncoding.DecodeString(encoded)
			if decodeErr != nil {
				return fmt.Errorf("invalid ConverseStream bytes payload: %w", decodeErr)
			}
			return consume(decoded)
		}
		if delta := mapValue(mapValue(root["contentBlockDelta"])["delta"]); delta != nil {
			if value := stringValue(delta["text"]); value != "" {
				text += value
			}
			hasDelta = true
		}
		if root["messageStop"] != nil {
			hasStop = true
		}
		return nil
	}

	trimmed := strings.TrimSpace(string(body))
	if strings.Contains(trimmed, "event:") || strings.Contains(trimmed, "data:") {
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			if err := consume([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:")))); err != nil {
				return "", false, false, err
			}
		}
		return text, hasDelta, hasStop, nil
	}

	events, decodeErr := service.DecodeBedrockEventStreamEvents(body)
	if decodeErr != nil {
		return "", false, false, decodeErr
	}
	for _, event := range events {
		if err := consume(event.Payload); err != nil {
			return "", false, false, err
		}
	}
	return text, hasDelta, hasStop, nil
}
