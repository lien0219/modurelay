package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func runAnthropicDetection(ctx context.Context, target *detectionTarget, model, mode string) []detectionProbeResult {
	probes := []detectionProbeResult{
		probeAnthropicBasic(ctx, target, model),
		probeAnthropicStreaming(ctx, target, model),
		probeAnthropicTools(ctx, target, model),
		probeAnthropicStructured(ctx, target, model),
		probeAnthropicThinking(ctx, target, model),
		probeAnthropicCitations(ctx, target, model),
	}
	if mode == detectionModeDeep || mode == detectionModeSource {
		probes = append(probes,
			probeAnthropicPromptCache(ctx, target, model),
			probeAnthropicUndeclaredCache(ctx, target, model),
			probeAnthropicContextManagement(ctx, target, model),
			probeAnthropicThinkingSignature(ctx, target, model),
			probeAnthropicThinkingSignatureStream(ctx, target, model),
		)
	} else {
		probes = append(probes,
			notApplicableProbe("anthropic.prompt_cache", "Prompt Caching", "Caching", "标准检测不执行高 Token 重复缓存请求；深度检测会验证写入与读取"),
			notApplicableProbe("anthropic.undeclared_cache", "自动缓存探测", "Caching", "标准检测不执行无 cache_control 的 A/B 对照；深度检测会执行"),
			notApplicableProbe("anthropic.context_management", "Context Management", "Context", "标准检测不执行多轮 tool_result 清理探针；深度检测会执行"),
		)
	}
	if mode != detectionModeDeep && mode != detectionModeSource {
		probes = append(probes,
			notApplicableProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "标准检测不执行三次请求的 thinking signature 回传与篡改负向探针；深度检测会执行"),
			notApplicableProbe("anthropic.thinking_signature_stream", "流式 Signature Delta", "Streaming", "标准检测不执行 thinking signature delta 流式探针；深度检测会执行"),
		)
	}
	return probes
}

func probeAnthropicThinkingSignature(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	firstBody := anthropicMessageBody(model, "Solve this small arithmetic check and keep the reasoning internal: what is 17 + 25? Reply with the exact token SIGNATURE_FIRST_OK.", 1024)
	firstBody["thinking"] = map[string]any{"type": "enabled", "budget_tokens": 512}
	first, firstErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, firstBody)
	firstEv := requestEvidence("Thinking Signature 首次响应", "thinking block 同时包含字符串 thinking 与 opaque signature 字段", first, target)
	if firstErr != nil || first.StatusCode < 200 || first.StatusCode >= 300 {
		return unavailableProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "首次 thinking 请求不可用："+classifyHTTPFailure(first, firstErr, target), firstEv)
	}
	if annotateAnthropicRefusal(first, target.apiKey, &firstEv) {
		return anthropicRefusedProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "Thinking Signature 探针被模型安全策略拒绝，无法据此判断回传能力", firstEv)
	}

	firstRoot := parseJSONMap(first.Body)
	content := sliceValue(firstRoot["content"])
	thinkingIndex := -1
	var signature string
	for index, item := range content {
		block := mapValue(item)
		if stringValue(block["type"]) != "thinking" {
			continue
		}
		thinkingIndex = index
		signature = strings.TrimSpace(stringValue(block["signature"]))
		if strings.TrimSpace(stringValue(block["thinking"])) == "" {
			return failedProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "THINKING_BLOCK_SHAPE_MISMATCH", "返回了 thinking block，但 reasoning 文本为空", "服务端返回的 thinking block 缺少可验证的 thinking 字符串", .98, firstEv)
		}
		break
	}
	if thinkingIndex < 0 || signature == "" {
		return inconclusiveProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "当前模型未返回带 signature 的 thinking block；不能据此声称签名能力失败", firstEv)
	}
	if !validThinkingSignatureShape(signature) {
		return failedProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "THINKING_SIGNATURE_SHAPE_MISMATCH", "thinking signature 存在，但不是可回传的非空 opaque 字符串", "signature 含空白或控制字符；检测器不会猜测或自行实现签名算法", .99, firstEv)
	}
	firstEv.Actual = fmt.Sprintf("thinking_block=true, signature_present=true, signature_len=%d", len(signature))

	assistantContent := cloneJSONValue(content)
	if assistantContent == nil {
		return inconclusiveProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "无法安全复制首次响应中的 content block，不能执行官方回传路径", firstEv)
	}
	baseUser := mapValue(sliceValue(firstBody["messages"])[0])
	roundTripBody := map[string]any{
		"model":      model,
		"max_tokens": 256,
		"thinking":   firstBody["thinking"],
		"messages": []any{
			baseUser,
			map[string]any{"role": "assistant", "content": assistantContent},
			map[string]any{"role": "user", "content": "Reply with the exact token SIGNATURE_ROUNDTRIP_OK."},
		},
	}
	roundTrip, roundTripErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, roundTripBody)
	roundTripEv := requestEvidence("Thinking Signature 原样回传", "沿 Anthropic messages assistant content 官方回传路径返回 SIGNATURE_ROUNDTRIP_OK", roundTrip, target)

	tamperedContent := cloneJSONValue(content)
	if !tamperThinkingSignature(tamperedContent) {
		return inconclusiveProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "无法构造签名篡改负向请求，不能将回传能力升级为来源证明", firstEv, roundTripEv)
	}
	tamperedBody := map[string]any{
		"model":      model,
		"max_tokens": 256,
		"thinking":   firstBody["thinking"],
		"messages": []any{
			baseUser,
			map[string]any{"role": "assistant", "content": tamperedContent},
			map[string]any{"role": "user", "content": "Reply with the exact token SIGNATURE_TAMPERED_OK."},
		},
	}
	tamperedResult, tamperedErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, tamperedBody)
	tamperedEv := requestEvidence("Thinking Signature 篡改负向", "篡改 signature 后官方接口应返回 HTTP 4xx", tamperedResult, target)

	if annotateAnthropicRefusal(roundTrip, target.apiKey, &roundTripEv) || annotateAnthropicRefusal(tamperedResult, target.apiKey, &tamperedEv) {
		return anthropicRefusedProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "Thinking Signature 回传探针被模型安全策略拒绝，无法据此判断签名校验", firstEv, roundTripEv, tamperedEv)
	}
	roundTripOK := roundTripErr == nil && roundTrip.StatusCode >= 200 && roundTrip.StatusCode < 300 && strings.Contains(extractAnthropicText(roundTrip.Body), "SIGNATURE_ROUNDTRIP_OK")
	tamperedRejected := tamperedErr == nil && tamperedResult.StatusCode >= 400 && tamperedResult.StatusCode < 500
	roundTripEv.Actual = fmt.Sprintf("roundtrip_ok=%t", roundTripOK)
	tamperedEv.Actual = fmt.Sprintf("tampered_status=%d, rejected=%t", tamperedResult.StatusCode, tamperedRejected)
	if roundTripOK && tamperedRejected {
		return detectionProbeResult{ID: "anthropic.thinking_signature", Name: "Thinking Signature 回传", Category: "Reasoning", Status: "success", Confidence: 1, Summary: "thinking signature 存在、原样回传成功且篡改签名被官方请求路径拒绝；未执行自定义密码学验证", Evidence: []detectionEvidence{firstEv, roundTripEv, tamperedEv}}
	}
	if roundTripOK && tamperedErr == nil && tamperedResult.StatusCode >= 200 && tamperedResult.StatusCode < 300 {
		result := failedProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "THINKING_SIGNATURE_NOT_VALIDATED", "原样回传成功，但篡改 signature 仍被接受", "兼容层可能丢弃 signature 或没有执行 Anthropic 官方回传校验", .995, firstEv, roundTripEv, tamperedEv)
		result.Recommendations = []string{"对比实际 outbound assistant thinking block 是否保留 signature", "对照直连 Anthropic 的篡改签名 4xx 基准", "不要自行实现或猜测 signature 校验算法"}
		return result
	}
	return inconclusiveProbe("anthropic.thinking_signature", "Thinking Signature 回传", "Reasoning", "首次 thinking block 存在，但原样回传或篡改负向请求未形成完整证据链", firstEv, roundTripEv, tamperedEv)
}

func probeAnthropicThinkingSignatureStream(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	body := anthropicMessageBody(model, "Reply with the exact token SIGNATURE_STREAM_OK.", 1024)
	body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": 512}
	body["stream"] = true
	result, requestErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", http.Header{"Accept": []string{"text/event-stream"}}, body)
	ev := requestEvidence("流式 Thinking Signature Delta", "SSE 中同时出现 thinking_delta、signature_delta 和 message_stop", result, target)
	if requestErr != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("anthropic.thinking_signature_stream", "流式 Signature Delta", "Streaming", "流式 thinking signature 探针不可用："+classifyHTTPFailure(result, requestErr, target), ev)
	}
	thinkingDelta, signatureDelta, messageStop := false, false, false
	for _, event := range parseAnthropicStreamEvents(result.Body) {
		if event.Event == "message_stop" || stringValue(event.Data["type"]) == "message_stop" {
			messageStop = true
		}
		if event.Event != "content_block_delta" && stringValue(event.Data["type"]) != "content_block_delta" {
			continue
		}
		delta := mapValue(event.Data["delta"])
		switch stringValue(delta["type"]) {
		case "thinking_delta":
			thinkingDelta = thinkingDelta || strings.TrimSpace(stringValue(delta["thinking"])) != ""
		case "signature_delta":
			signatureDelta = signatureDelta || strings.TrimSpace(stringValue(delta["signature"])) != ""
		}
	}
	ev.Actual = fmt.Sprintf("thinking_delta=%t, signature_delta=%t, message_stop=%t", thinkingDelta, signatureDelta, messageStop)
	if thinkingDelta && signatureDelta && messageStop {
		return detectionProbeResult{ID: "anthropic.thinking_signature_stream", Name: "流式 Signature Delta", Category: "Streaming", Status: "success", Confidence: 1, Summary: "Anthropic SSE 已返回 thinking_delta 与 signature_delta，且流式生命周期完整", Evidence: []detectionEvidence{ev}}
	}
	if thinkingDelta && !signatureDelta {
		return inconclusiveProbe("anthropic.thinking_signature_stream", "流式 Signature Delta", "Streaming", "流式 thinking 内容存在，但没有可回传的 signature_delta；不能将其判为签名能力失败", ev)
	}
	return failedProbe("anthropic.thinking_signature_stream", "流式 Signature Delta", "Streaming", "THINKING_SIGNATURE_STREAM_MISMATCH", "流式响应没有形成可验证的 thinking/signature delta 事件链", ev.Actual, .98, ev)
}

func validThinkingSignatureShape(value string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	for _, char := range value {
		if char < 0x21 || char == 0x7f {
			return false
		}
	}
	return true
}

func cloneJSONValue(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var clone any
	if err := json.Unmarshal(data, &clone); err != nil {
		return nil
	}
	return clone
}

func tamperThinkingSignature(content any) bool {
	blocks := sliceValue(content)
	for _, item := range blocks {
		block := mapValue(item)
		if stringValue(block["type"]) != "thinking" {
			continue
		}
		signature := stringValue(block["signature"])
		if signature == "" {
			return false
		}
		if len(signature) == 1 {
			block["signature"] = signature + "x"
		} else {
			block["signature"] = signature[:len(signature)-1] + "x"
		}
		return true
	}
	return false
}

type anthropicStreamEvent struct {
	Event string
	Data  map[string]any
}

func parseAnthropicStreamEvents(body []byte) []anthropicStreamEvent {
	lines := strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	events := make([]anthropicStreamEvent, 0, 8)
	var eventName string
	var dataLines []string
	flush := func() {
		if len(dataLines) == 0 {
			eventName = ""
			return
		}
		var data map[string]any
		if err := json.Unmarshal([]byte(strings.Join(dataLines, "\n")), &data); err == nil {
			events = append(events, anthropicStreamEvent{Event: eventName, Data: data})
		}
		eventName = ""
		dataLines = nil
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		case strings.TrimSpace(line) == "":
			flush()
		}
	}
	flush()
	return events
}

func anthropicMessageBody(model string, prompt any, maxTokens int) map[string]any {
	return map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"messages":   []any{map[string]any{"role": "user", "content": prompt}},
	}
}

func probeAnthropicBasic(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	body := anthropicMessageBody(model, "Reply exactly: BASIC_OK", 48)
	result, err := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	ev := requestEvidence("Anthropic Messages 基础请求", "HTTP 2xx、content[] 可解析、usage 存在", result, target)
	if err != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return failedProbe("anthropic.basic", "基础 Messages", "Protocol", "BASE_REQUEST_FAILED", "基础 Messages 请求未通过", classifyHTTPFailure(result, err, target), .99, ev)
	}
	if annotateAnthropicRefusal(result, target.apiKey, &ev) {
		return anthropicRefusedProbe("anthropic.basic", "基础 Messages", "Protocol", "Anthropic 探针被模型安全策略拒绝，无法据此判断 Messages 响应能力", ev)
	}
	if extractAnthropicText(result.Body) == "" {
		return failedProbe("anthropic.basic", "基础 Messages", "Protocol", "RESPONSE_SHAPE_MISMATCH", "HTTP 2xx 但没有可解析文本块", "content[] 未包含有效 type=text 输出", .99, ev)
	}
	usage := anthropicUsage(result.Body)
	if usage == nil {
		return detectionProbeResult{ID: "anthropic.basic", Name: "基础 Messages", Category: "Protocol", Status: "partial", Confidence: .95, Summary: "基础调用成功，但 usage 缺失", ReasonCode: "USAGE_MISSING", Evidence: []detectionEvidence{ev}}
	}
	ev.Actual = fmt.Sprintf("input_tokens=%d, output_tokens=%d", numberValue(usage["input_tokens"]), numberValue(usage["output_tokens"]))
	return detectionProbeResult{ID: "anthropic.basic", Name: "基础 Messages", Category: "Protocol", Status: "success", Confidence: 1, Summary: "Messages 基础协议和 usage 均已验证", Evidence: []detectionEvidence{ev}}
}

func probeAnthropicStreaming(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	body := anthropicMessageBody(model, "Reply exactly: STREAM_OK", 48)
	body["stream"] = true
	result, err := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", http.Header{"Accept": []string{"text/event-stream"}}, body)
	ev := requestEvidence("SSE 流式探针", "包含 message_start、content_block_delta、message_stop", result, target)
	if err != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("anthropic.streaming", "流式响应", "Streaming", "流式请求不可用："+classifyHTTPFailure(result, err, target), ev)
	}
	raw := string(result.Body)
	if !strings.Contains(raw, "message_start") || !strings.Contains(raw, "content_block_delta") || !strings.Contains(raw, "message_stop") {
		return failedProbe("anthropic.streaming", "流式响应", "Streaming", "STREAM_EVENT_MISMATCH", "HTTP 2xx 但 Anthropic SSE 生命周期不完整", "缺少一个或多个关键 SSE 事件", .99, ev)
	}
	return detectionProbeResult{ID: "anthropic.streaming", Name: "流式响应", Category: "Streaming", Status: "success", Confidence: 1, Summary: "Anthropic SSE 生命周期已验证", Evidence: []detectionEvidence{ev}}
}

func probeAnthropicTools(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	body := anthropicMessageBody(model, "Use the sum_numbers tool with a=17 and b=25. Do not answer in text.", 128)
	body["tools"] = []any{map[string]any{
		"name":        "sum_numbers",
		"description": "Add two integers and return their sum.",
		"input_schema": map[string]any{
			"type":                 "object",
			"properties":           map[string]any{"a": map[string]any{"type": "integer"}, "b": map[string]any{"type": "integer"}},
			"required":             []string{"a", "b"},
			"additionalProperties": false,
		},
	}}
	body["tool_choice"] = map[string]any{"type": "tool", "name": "sum_numbers"}
	result, err := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	ev := requestEvidence("安全的确定性 Tool Use", "返回 tool_use=sum_numbers 且 input.a=17、input.b=25", result, target)
	if err != nil || result.StatusCode < 200 || result.StatusCode >= 300 {
		return unavailableProbe("anthropic.tools", "Tool Calling", "Tools", "模型或接口未接受 Tool Use："+classifyHTTPFailure(result, err, target), ev)
	}
	root := parseJSONMap(result.Body)
	foundToolUse := false
	for _, item := range sliceValue(root["content"]) {
		block := mapValue(item)
		if stringValue(block["type"]) != "tool_use" {
			continue
		}
		foundToolUse = true
		input := mapValue(block["input"])
		if stringValue(block["name"]) != "sum_numbers" ||
			!detectionIntegerEquals(input["a"], 17) || !detectionIntegerEquals(input["b"], 25) {
			continue
		}
		if stopReason, exists := root["stop_reason"]; exists && stringValue(stopReason) != "tool_use" {
			observedStopReason := stringValue(stopReason)
			if observedStopReason == "" {
				observedStopReason = "<non-string>"
			}
			ev.Actual = "tool_use=sum_numbers, input.a=17, input.b=25, stop_reason=" + target.redactText(observedStopReason, 48)
			return detectionProbeResult{ID: "anthropic.tools", Name: "Tool Calling", Category: "Tools", Status: "partial", Confidence: .9, Summary: "工具和参数正确，但终止原因为非 tool_use", ReasonCode: "TOOL_TERMINATION_MISMATCH", Evidence: []detectionEvidence{ev}}
		}
		ev.Actual = "tool_use=sum_numbers, input.a=17, input.b=25"
		summary := "强制工具调用和参数结构已验证"
		if _, exists := root["stop_reason"]; exists {
			ev.Actual += ", stop_reason=tool_use"
			summary = "强制工具调用、参数结构和终止语义均已验证"
		}
		return detectionProbeResult{ID: "anthropic.tools", Name: "Tool Calling", Category: "Tools", Status: "success", Confidence: 1, Summary: summary, Evidence: []detectionEvidence{ev}}
	}
	if foundToolUse {
		return detectionProbeResult{ID: "anthropic.tools", Name: "Tool Calling", Category: "Tools", Status: "partial", Confidence: .96, Summary: "产生了 tool_use，但工具名或参数不符合要求", ReasonCode: "TOOL_ARGUMENT_MISMATCH", Evidence: []detectionEvidence{ev}}
	}
	if annotateAnthropicRefusal(result, target.apiKey, &ev) {
		return anthropicRefusedProbe("anthropic.tools", "Tool Calling", "Tools", "Tool Calling 探针被模型安全策略拒绝，无法据此判断工具调用能力", ev)
	}
	failed := failedProbe("anthropic.tools", "Tool Calling", "Tools", "TOOL_BLOCK_MISSING", "HTTP 2xx 但没有真正产生 tool_use", "tools/tool_choice 可能被中转层过滤，模型没有执行强制工具调用，或响应转换层丢失 tool_use", .99, ev)
	failed.PossibleCauses = []string{"tools/tool_choice 可能被中转层过滤", "模型没有执行强制工具调用", "响应转换层丢失 tool_use"}
	failed.Recommendations = []string{"检查脱敏后的 outbound 请求是否保留 tools 和 tool_choice", "对照直连上游返回的原始 tool_use 结构"}
	return failed
}

func probeAnthropicStructured(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	const expectedProbe = "SCHEMA_OK_91"
	const expectedCount = int64(7)
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"probe": map[string]any{"type": "string", "const": expectedProbe},
			"count": map[string]any{"type": "integer", "const": expectedCount},
		},
		"required":             []string{"probe", "count"},
		"additionalProperties": false,
	}
	validBody := anthropicMessageBody(model, "Return only the object required by the output schema.", 160)
	validBody["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": schema}}
	valid, validErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, validBody)
	validEv := requestEvidence("合法 Structured Outputs", "HTTP 2xx 且输出严格满足 JSON Schema", valid, target)

	invalidBody := anthropicMessageBody(model, "Reply OK", 32)
	invalidBody["output_config"] = map[string]any{"format": map[string]any{"type": "__modurelay_invalid_output_format__", "schema": schema}}
	invalid, invalidErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, invalidBody)
	invalidEv := requestEvidence("非法 output format 负向探针", "HTTP 4xx", invalid, target)
	validRefused := annotateAnthropicRefusal(valid, target.apiKey, &validEv)
	invalidRefused := annotateAnthropicRefusal(invalid, target.apiKey, &invalidEv)
	if validRefused || invalidRefused {
		return anthropicRefusedProbe("anthropic.structured_outputs", "Structured Outputs", "Structured Output", "Structured Outputs 探针被模型安全策略拒绝，无法据此判断该项能力", validEv, invalidEv)
	}

	if validErr != nil || valid.StatusCode < 200 || valid.StatusCode >= 300 {
		return unavailableProbe("anthropic.structured_outputs", "Structured Outputs", "Structured Output", "合法 JSON Schema 请求未被接受："+classifyHTTPFailure(valid, validErr, target), validEv, invalidEv)
	}
	ok, detail := validateDetectionSchemaPayload(extractAnthropicText(valid.Body), expectedProbe, expectedCount)
	rejected := invalidErr == nil && invalid.StatusCode >= 400 && invalid.StatusCode < 500
	if ok && rejected {
		validEv.Actual = detail
		return detectionProbeResult{ID: "anthropic.structured_outputs", Name: "Structured Outputs", Category: "Structured Output", Status: "success", Confidence: 1, Summary: "Schema 约束和非法字段拒绝均已验证，能力真实生效", Evidence: []detectionEvidence{validEv, invalidEv}}
	}
	if !ok && invalidErr == nil && invalid.StatusCode >= 200 && invalid.StatusCode < 300 {
		validEv.Actual = detail
		result := failedProbe("anthropic.structured_outputs", "Structured Outputs", "Structured Output", "PROTOCOL_FIELD_DROPPED", "HTTP 200 但 Structured Outputs 没有真正生效", "合法 schema 未约束输出，同时非法 output_config 枚举也返回 2xx；字段高度疑似在中转/转换层被过滤", .995, validEv, invalidEv)
		result.PossibleCauses = []string{"请求 DTO 未保留 output_config", "Provider Adapter 未转发 Structured Outputs", "协议转换仅保留基础字段"}
		result.Recommendations = []string{"抓取脱敏 outbound JSON 与客户端请求逐字段 diff", "对照直连上游的非法枚举响应", "检查字段白名单与 provider mapper"}
		return result
	}
	if !ok {
		validEv.Actual = detail
		return failedProbe("anthropic.structured_outputs", "Structured Outputs", "Structured Output", "SCHEMA_VALIDATION_FAILED", "返回内容未通过 JSON Schema 校验", detail, .98, validEv, invalidEv)
	}
	return detectionProbeResult{ID: "anthropic.structured_outputs", Name: "Structured Outputs", Category: "Structured Output", Status: "partial", Confidence: .9, Summary: "Schema 已生效，但非法字段错误语义异常", ReasonCode: "ERROR_SEMANTICS_MISMATCH", Evidence: []detectionEvidence{validEv, invalidEv}}
}

func probeAnthropicThinking(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	validBody := anthropicMessageBody(model, "Solve carefully: find the smallest positive integer divisible by 7 and 11 whose decimal digits sum to 18. Briefly verify the final answer.", 2048)
	validBody["thinking"] = map[string]any{"type": "adaptive", "display": "summarized"}
	validBody["output_config"] = map[string]any{"effort": "high"}
	valid, validErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, validBody)
	validEv := requestEvidence("Adaptive Thinking", "请求参数被识别；若模型选择思考并允许显示，应出现 thinking 块", valid, target)

	invalidBody := anthropicMessageBody(model, "Reply OK", 32)
	invalidBody["thinking"] = map[string]any{"type": "__modurelay_invalid_thinking_type__"}
	invalid, invalidErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, invalidBody)
	invalidEv := requestEvidence("非法 thinking.type 负向探针", "HTTP 4xx", invalid, target)
	validRefused := annotateAnthropicRefusal(valid, target.apiKey, &validEv)
	invalidRefused := annotateAnthropicRefusal(invalid, target.apiKey, &invalidEv)
	if validRefused || invalidRefused {
		return anthropicRefusedProbe("anthropic.adaptive_thinking", "Adaptive Thinking", "Reasoning", "Adaptive Thinking 探针被模型安全策略拒绝，无法据此判断该项能力", validEv, invalidEv)
	}

	if validErr != nil || valid.StatusCode < 200 || valid.StatusCode >= 300 {
		return unavailableProbe("anthropic.adaptive_thinking", "Adaptive Thinking", "Reasoning", "adaptive thinking 请求未被接受："+classifyHTTPFailure(valid, validErr, target), validEv, invalidEv)
	}
	hasThinking := false
	for _, item := range sliceValue(parseJSONMap(valid.Body)["content"]) {
		block := mapValue(item)
		if stringValue(block["type"]) == "thinking" && stringValue(block["thinking"]) != "" {
			hasThinking = true
			break
		}
	}
	rejected := invalidErr == nil && invalid.StatusCode >= 400 && invalid.StatusCode < 500
	if hasThinking && rejected {
		return detectionProbeResult{ID: "anthropic.adaptive_thinking", Name: "Adaptive Thinking", Category: "Reasoning", Status: "success", Confidence: 1, Summary: "可见 thinking 块与非法字段拒绝均已验证", Evidence: []detectionEvidence{validEv, invalidEv}}
	}
	if !hasThinking && invalidErr == nil && invalid.StatusCode >= 200 && invalid.StatusCode < 300 {
		result := failedProbe("anthropic.adaptive_thinking", "Adaptive Thinking", "Reasoning", "PROTOCOL_FIELD_DROPPED", "没有 thinking 块，且非法 thinking.type 也返回 2xx", "缺少 thinking 块单独不足以判失败；但负向非法字段同时被接受，形成字段被忽略的高置信度证据", .96, validEv, invalidEv)
		result.Recommendations = []string{"检查 thinking 字段是否被 DTO/provider mapper 过滤", "对照直连上游非法 thinking.type 的错误响应"}
		return result
	}
	if hasThinking {
		return detectionProbeResult{ID: "anthropic.adaptive_thinking", Name: "Adaptive Thinking", Category: "Reasoning", Status: "partial", Confidence: .9, Summary: "观察到 thinking 块，但负向错误语义异常", ReasonCode: "ERROR_SEMANTICS_MISMATCH", Evidence: []detectionEvidence{validEv, invalidEv}}
	}
	return inconclusiveProbe("anthropic.adaptive_thinking", "Adaptive Thinking", "Reasoning", "thinking 字段能够被上游校验，但 adaptive 模式本身可选择不生成可见思考；仅凭本次没有 thinking 块不能判失败", validEv, invalidEv)
}

func probeAnthropicCitations(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	content := []any{
		map[string]any{
			"type":      "document",
			"source":    map[string]any{"type": "text", "media_type": "text/plain", "data": "Project CITE-7 began in 2037 and its coordinator is Aria Vale."},
			"title":     "Detection Citation Document",
			"citations": map[string]any{"enabled": true},
		},
		map[string]any{"type": "text", "text": "In what year did CITE-7 begin and who coordinated it? Answer from the document and cite it."},
	}
	validBody := anthropicMessageBody(model, content, 200)
	valid, validErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, validBody)
	validEv := requestEvidence("Citations 文档引用", "text block 内存在结构化 citations metadata", valid, target)

	conflictBody := anthropicMessageBody(model, content, 200)
	conflictBody["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": map[string]any{
		"type": "object", "properties": map[string]any{"answer": map[string]any{"type": "string"}}, "required": []string{"answer"}, "additionalProperties": false,
	}}}
	conflict, conflictErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, conflictBody)
	conflictEv := requestEvidence("Citations + Structured Outputs 冲突负向探针", "官方不兼容组合应返回 HTTP 4xx", conflict, target)
	validRefused := annotateAnthropicRefusal(valid, target.apiKey, &validEv)
	conflictRefused := annotateAnthropicRefusal(conflict, target.apiKey, &conflictEv)
	if validRefused || conflictRefused {
		return anthropicRefusedProbe("anthropic.citations", "Citations", "Citations", "Citations 探针被模型安全策略拒绝，无法据此判断该项能力", validEv, conflictEv)
	}

	if validErr != nil || valid.StatusCode < 200 || valid.StatusCode >= 300 {
		return unavailableProbe("anthropic.citations", "Citations", "Citations", "citations 请求未被当前模型/接口接受："+classifyHTTPFailure(valid, validErr, target), validEv, conflictEv)
	}
	hasCitation := false
	for _, item := range sliceValue(parseJSONMap(valid.Body)["content"]) {
		block := mapValue(item)
		if stringValue(block["type"]) == "text" && len(sliceValue(block["citations"])) > 0 {
			hasCitation = true
			break
		}
	}
	conflictRejected := conflictErr == nil && conflict.StatusCode >= 400 && conflict.StatusCode < 500
	if hasCitation && conflictRejected {
		return detectionProbeResult{ID: "anthropic.citations", Name: "Citations", Category: "Citations", Status: "success", Confidence: 1, Summary: "结构化 citations metadata 与不兼容组合拒绝均已验证，引用能力真实生效", Evidence: []detectionEvidence{validEv, conflictEv}}
	}
	if !hasCitation && conflictErr == nil && conflict.StatusCode >= 200 && conflict.StatusCode < 300 {
		result := failedProbe("anthropic.citations", "Citations", "Citations", "PROTOCOL_FIELD_DROPPED", "HTTP 200 但 Citations 没有真正生效", "主探针没有结构化引用，同时本应返回 400 的 Citations + Structured Outputs 冲突组合也被正常接受；citations 字段高度疑似被过滤或降级", .995, validEv, conflictEv)
		result.PossibleCauses = []string{"document.citations 未透传", "document 被兼容层降级为普通文本", "响应转换层丢失 citations metadata"}
		result.Recommendations = []string{"对比客户端请求与实际上游 outbound document block", "检查响应转换是否保留 citations 数组", "用直连上游复现同一冲突请求确认 400 基准"}
		return result
	}
	if !hasCitation {
		return failedProbe("anthropic.citations", "Citations", "Citations", "CITATION_METADATA_MISSING", "HTTP 200 且模型能回答文档事实，但没有任何结构化引用", "不能把模型自行生成的 [1]、URL 或自然语言来源说明当成 Citations 成功；必须验证结构化 citation metadata", .98, validEv, conflictEv)
	}
	return detectionProbeResult{ID: "anthropic.citations", Name: "Citations", Category: "Citations", Status: "partial", Confidence: .9, Summary: "结构化引用存在，但 Citations 与 Structured Outputs 的冲突错误语义异常", ReasonCode: "ERROR_SEMANTICS_MISMATCH", Evidence: []detectionEvidence{validEv, conflictEv}}
}

func probeAnthropicPromptCache(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	nonce := detectionID("cache")
	prefix := strings.Repeat("Stable cache conformance prefix "+nonce+". Keep byte-identical. ", 650)
	body := anthropicMessageBody(model, "Reply exactly: CACHE_OK", 32)
	body["system"] = []any{map[string]any{"type": "text", "text": prefix, "cache_control": map[string]any{"type": "ephemeral"}}}
	first, firstErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	second, secondErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	firstEv := requestEvidence("Prompt Caching 首次请求", "应建立可验证的缓存写入证据", first, target)
	secondEv := requestEvidence("Prompt Caching 重复请求", "相同长前缀在 TTL 内应出现 cache_read_input_tokens > 0", second, target)
	firstRefused := annotateAnthropicRefusal(first, target.apiKey, &firstEv)
	secondRefused := annotateAnthropicRefusal(second, target.apiKey, &secondEv)
	if firstRefused || secondRefused {
		return anthropicRefusedProbe("anthropic.prompt_cache", "Prompt Caching", "Caching", "Prompt Caching 探针被模型安全策略拒绝，无法据此判断缓存能力", firstEv, secondEv)
	}
	if firstErr != nil || secondErr != nil || first.StatusCode < 200 || first.StatusCode >= 300 || second.StatusCode < 200 || second.StatusCode >= 300 {
		return inconclusiveProbe("anthropic.prompt_cache", "Prompt Caching", "Caching", "两次缓存探针未全部成功，无法可靠判定", firstEv, secondEv)
	}
	create1, read1 := cacheUsage(first.Body)
	create2, read2 := cacheUsage(second.Body)
	firstEv.Actual = fmt.Sprintf("cache_creation=%d, cache_read=%d", create1, read1)
	secondEv.Actual = fmt.Sprintf("cache_creation=%d, cache_read=%d", create2, read2)
	if read2 > 0 && (create1 > 0 || create2 > 0) {
		return detectionProbeResult{ID: "anthropic.prompt_cache", Name: "Prompt Caching", Category: "Caching", Status: "success", Confidence: 1, Summary: "已形成缓存写入 → 重复请求命中的完整证据链", Evidence: []detectionEvidence{firstEv, secondEv}}
	}
	if create1 > 0 || read1 > 0 || create2 > 0 || read2 > 0 {
		return detectionProbeResult{ID: "anthropic.prompt_cache", Name: "Prompt Caching", Category: "Caching", Status: "partial", Confidence: .88, Summary: "观察到部分缓存 activity，但没有形成完整写入→命中链路", ReasonCode: "CACHE_EVIDENCE_PARTIAL", Evidence: []detectionEvidence{firstEv, secondEv}}
	}
	result := failedProbe("anthropic.prompt_cache", "Prompt Caching", "Caching", "CACHE_NOT_OBSERVED", "两次请求均 HTTP 2xx，但没有产生缓存写入或读取", "已使用唯一长前缀和显式 cache_control，仍未观察到 cache_creation_input_tokens/cache_read_input_tokens", .97, firstEv, secondEv)
	result.PossibleCauses = []string{"cache_control 未透传", "目标兼容服务没有实现该缓存能力", "响应 usage 转换层丢失缓存 token 字段"}
	result.Recommendations = []string{"抓取实际 outbound request 确认 cache_control 存在", "对照直连上游相同请求的原始 usage", "费用判断必须结合供应商实际账单/原始 usage"}
	return result
}

func probeAnthropicUndeclaredCache(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	nonce := detectionID("nocache")
	prefix := strings.Repeat("Undeclared cache observation prefix "+nonce+". No cache_control is sent. ", 650)
	body := anthropicMessageBody(model, "Reply exactly: NO_CACHE_CONTROL_OK", 32)
	body["system"] = prefix
	first, firstErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	second, secondErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", nil, body)
	firstEv := requestEvidence("无 cache_control 首次请求", "只记录缓存 usage，不预设来源", first, target)
	secondEv := requestEvidence("无 cache_control 重复请求", "若出现缓存字段，仅作为隐式/注入缓存线索", second, target)
	firstRefused := annotateAnthropicRefusal(first, target.apiKey, &firstEv)
	secondRefused := annotateAnthropicRefusal(second, target.apiKey, &secondEv)
	if firstRefused || secondRefused {
		return anthropicRefusedProbe("anthropic.undeclared_cache", "自动缓存探测", "Caching", "自动缓存探针被模型安全策略拒绝，无法据此判断缓存 activity", firstEv, secondEv)
	}
	if firstErr != nil || secondErr != nil || first.StatusCode < 200 || first.StatusCode >= 300 || second.StatusCode < 200 || second.StatusCode >= 300 {
		return inconclusiveProbe("anthropic.undeclared_cache", "自动缓存探测", "Caching", "A/B 请求未全部成功，无法观察", firstEv, secondEv)
	}
	create1, read1 := cacheUsage(first.Body)
	create2, read2 := cacheUsage(second.Body)
	firstEv.Actual = fmt.Sprintf("cache_creation=%d, cache_read=%d", create1, read1)
	secondEv.Actual = fmt.Sprintf("cache_creation=%d, cache_read=%d", create2, read2)
	if create1 > 0 || read1 > 0 || create2 > 0 || read2 > 0 {
		return detectionProbeResult{
			ID: "anthropic.undeclared_cache", Name: "自动缓存探测", Category: "Caching", Status: "partial", Confidence: .98,
			Summary:         "请求未携带 cache_control，但 usage 出现缓存 activity，需要核对网关注入或上游缓存语义",
			ReasonCode:      "UNDECLARED_CACHE_ACTIVITY",
			PossibleCauses:  []string{"网关自动注入 cache_control", "兼容服务存在自有服务端缓存", "usage 字段经过重映射，语义与原生 Anthropic 不完全一致"},
			Recommendations: []string{"抓取 outbound request 确认是否注入 cache_control", "核对上游原始 usage 和账单", "不能仅凭 read/write token 数字推断缓存来自哪段前缀或计算额外费用"},
			Evidence:        []detectionEvidence{firstEv, secondEv},
		}
	}
	return detectionProbeResult{ID: "anthropic.undeclared_cache", Name: "自动缓存探测", Category: "Caching", Status: "success", Confidence: .96, Summary: "本次无 cache_control 的唯一前缀 A/B 请求未观察到未声明缓存 activity", Evidence: []detectionEvidence{firstEv, secondEv}}
}

func probeAnthropicContextManagement(ctx context.Context, target *detectionTarget, model string) detectionProbeResult {
	sentinel := "CTX_SENTINEL_" + detectionID("x")
	toolID := "toolu_" + detectionID("w")
	weather := "气压 1013hPa；湿度 40%；风速 8km/h；能见度 10km；秘密标记 " + sentinel
	messages := []any{
		map[string]any{"role": "user", "content": "Call weather_probe."},
		map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": toolID, "name": "weather_probe", "input": map[string]any{"city": "Oslo"}}}},
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "tool_result", "tool_use_id": toolID, "content": weather},
			map[string]any{"type": "text", "text": "If the old tool result was removed, reply only REMOVED. If it is still visible, repeat all weather values and the secret marker."},
		}},
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": 180,
		"messages":   messages,
		"context_management": map[string]any{"edits": []any{map[string]any{
			"type":           "clear_tool_uses_20250919",
			"trigger":        map[string]any{"type": "input_tokens", "value": 1},
			"keep":           map[string]any{"type": "tool_uses", "value": 0},
			"clear_at_least": map[string]any{"type": "input_tokens", "value": 0},
		}}},
	}
	headers := http.Header{"Anthropic-Beta": []string{"context-management-2025-06-27"}}
	valid, validErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", headers, body)
	validEv := requestEvidence("Context Management 哨兵清理探针", "应报告 applied_edits，且模型不能访问被清理 tool_result", valid, target)

	invalidBody := anthropicMessageBody(model, "Reply OK", 32)
	invalidBody["context_management"] = map[string]any{"edits": []any{map[string]any{"type": "__modurelay_invalid_edit_type__"}}}
	invalid, invalidErr := target.doJSON(ctx, detectionProtocolAnthropic, http.MethodPost, "/v1/messages", headers, invalidBody)
	invalidEv := requestEvidence("非法 edit type 负向探针", "HTTP 4xx", invalid, target)
	validRefused := annotateAnthropicRefusal(valid, target.apiKey, &validEv)
	invalidRefused := annotateAnthropicRefusal(invalid, target.apiKey, &invalidEv)
	if validRefused || invalidRefused {
		return anthropicRefusedProbe("anthropic.context_management", "Context Management", "Context", "Context Management 探针被模型安全策略拒绝，无法据此判断该项能力", validEv, invalidEv)
	}

	if validErr != nil || valid.StatusCode < 200 || valid.StatusCode >= 300 {
		return unavailableProbe("anthropic.context_management", "Context Management", "Context", "合法 Context Management 请求未被接受："+classifyHTTPFailure(valid, validErr, target), validEv, invalidEv)
	}
	root := parseJSONMap(valid.Body)
	applied := sliceValue(mapValue(root["context_management"])["applied_edits"])
	text := extractAnthropicText(valid.Body)
	lower := strings.ToLower(text)
	leaked := strings.Contains(text, sentinel) || strings.Contains(lower, "1013hpa") || strings.Contains(lower, "40%") || strings.Contains(lower, "8km/h") || strings.Contains(lower, "10km")
	rejected := invalidErr == nil && invalid.StatusCode >= 400 && invalid.StatusCode < 500
	validEv.Actual = fmt.Sprintf("applied_edits=%d, sentinel_or_weather_visible=%t, output=%s", len(applied), leaked, target.redactText(text, 220))
	if len(applied) > 0 && !leaked && rejected {
		return detectionProbeResult{ID: "anthropic.context_management", Name: "Context Management", Category: "Context", Status: "success", Confidence: 1, Summary: "applied_edits、哨兵删除和非法字段拒绝三层证据全部通过", Evidence: []detectionEvidence{validEv, invalidEv}}
	}
	if leaked && invalidErr == nil && invalid.StatusCode >= 200 && invalid.StatusCode < 300 {
		result := failedProbe("anthropic.context_management", "Context Management", "Context", "PROTOCOL_FIELD_DROPPED", "HTTP 200 但 Context Management 没有真正生效", "本应删除的 tool_result 仍可被模型复述，同时非法 edit type 也返回 2xx；两项独立证据共同指向 context_management 被中转/兼容层丢弃", .999, validEv, invalidEv)
		result.PossibleCauses = []string{"请求结构体未声明 context_management", "Provider Mapper 未转发 context_management", "Anthropic beta header 或字段被过滤"}
		result.Recommendations = []string{"记录脱敏 outbound JSON 与客户端原始请求逐字段 diff", "确认 Anthropic-Beta 头被保留", "增加非法 enum 的网关集成测试"}
		return result
	}
	if leaked {
		return failedProbe("anthropic.context_management", "Context Management", "Context", "BEHAVIOR_MISMATCH", "待删除工具结果仍参与了模型推理", "模型复述了只存在于目标 tool_result 中的唯一哨兵或天气值", .98, validEv, invalidEv)
	}
	if len(applied) == 0 {
		return inconclusiveProbe("anthropic.context_management", "Context Management", "Context", "哨兵未泄漏，但没有观察到 applied_edits，证据不足以确认真正执行了清理", validEv, invalidEv)
	}
	return detectionProbeResult{ID: "anthropic.context_management", Name: "Context Management", Category: "Context", Status: "partial", Confidence: .9, Summary: "清理行为可见，但负向错误语义异常", ReasonCode: "ERROR_SEMANTICS_MISMATCH", Evidence: []detectionEvidence{validEv, invalidEv}}
}
