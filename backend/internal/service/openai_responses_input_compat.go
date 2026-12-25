package service

import (
	"maps"
	"slices"
	"strings"
)

const openAIResponsesInputTextMaxChars = 10000000

// Some clients (and legacy role:tool conversion) use function_call_output
// for a custom call. Repair the type before call_id normalization splits
// the pair into ctc_* and fc_* and orphan cleanup drops the real result.
func normalizeCodexCustomToolOutputs(input []any) ([]any, bool) {
	type candidate struct {
		callID      string
		outputIndex int
		items       int
	}
	// Normalized IDs only disqualify collisions. A repair always requires
	// the same explicit, original call_id on exactly one call and one result.
	calls := make(map[string]*candidate)
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if item["type"] != "custom_tool_call" {
			continue
		}
		id, _ := item["call_id"].(string)
		if id != "" && id == strings.TrimSpace(id) {
			calls[normalizeCodexCallIDForItemType("custom_tool_call", id)] = &candidate{callID: id, outputIndex: -1}
		}
	}
	if len(calls) == 0 {
		return input, false
	}
	for i, raw := range input {
		item, _ := raw.(map[string]any)
		typ, _ := item["type"].(string)
		if !isCodexToolCallItemType(typ) {
			continue
		}
		id := firstNonEmptyString(item["call_id"], item["id"])
		call := calls[normalizeCodexCallIDForItemType("custom_tool_call", id)]
		if call == nil {
			continue
		}
		call.items++
		if typ == "function_call_output" && item["call_id"] == call.callID {
			switch item["output"].(type) {
			case string, []any:
				call.outputIndex = i
			}
		}
	}
	var repaired []any
	for _, call := range calls {
		if call.items != 2 || call.outputIndex < 0 {
			continue
		}
		output, ok := input[call.outputIndex].(map[string]any)
		if !ok || output == nil {
			continue
		}
		if repaired == nil {
			repaired = slices.Clone(input)
		}
		result := maps.Clone(output)
		result["type"] = "custom_tool_call_output"
		if id, ok := result["id"].(string); ok && shouldStripOpenAIResponsesInputItemID("custom_tool_call_output", id) {
			delete(result, "id")
		}
		repaired[call.outputIndex] = result
	}
	if repaired == nil {
		return input, false
	}
	return repaired, true
}

// sanitizeOpenAIResponsesOrphanToolOutputs removes tool-output items that have
// no matching call or item reference anywhere in the current input. Named
// function outputs without a call ID are standalone inputs, not orphan results.
func sanitizeOpenAIResponsesOrphanToolOutputs(reqBody map[string]any, input []any, hasPreviousResponseID bool) bool {
	if len(input) == 0 || hasPreviousResponseID {
		return false
	}

	toolCallIDs := make(map[string]struct{}, len(input))
	referenceIDs := make(map[string]struct{}, len(input))
	for _, rawItem := range input {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		itemType := strings.TrimSpace(firstNonEmptyString(item["type"]))
		if itemType == "item_reference" {
			if id := strings.TrimSpace(firstNonEmptyString(item["id"])); id != "" {
				referenceIDs[id] = struct{}{}
			}
			continue
		}
		if !isCodexToolCallContextItemType(itemType) {
			continue
		}
		if id := strings.TrimSpace(firstNonEmptyString(item["call_id"], item["id"])); id != "" {
			toolCallIDs[id] = struct{}{}
		}
	}

	modified := false
	normalized := make([]any, 0, len(input))
	for _, rawItem := range input {
		item, ok := rawItem.(map[string]any)
		if !ok || !isCodexToolCallOutputItemType(strings.TrimSpace(firstNonEmptyString(item["type"]))) {
			normalized = append(normalized, rawItem)
			continue
		}

		callID := strings.TrimSpace(firstNonEmptyString(item["call_id"]))
		// Codex sends externally supplied inputs (such as task delegation) as
		// named function outputs without a preceding function call. Preserve
		// their native type, namespace and output instead of silently dropping
		// the request that started the turn.
		if isStandaloneNamedFunctionCallOutput(
			firstNonEmptyString(item["type"]),
			callID,
			firstNonEmptyString(item["name"]),
		) {
			normalized = append(normalized, rawItem)
			continue
		}
		_, hasToolCall := toolCallIDs[callID]
		_, hasReference := referenceIDs[callID]
		if callID != "" && (hasToolCall || hasReference) {
			normalized = append(normalized, rawItem)
			continue
		}

		modified = true
	}
	if !modified {
		return false
	}
	reqBody["input"] = normalized
	return true
}

func truncateOpenAIResponsesInputText(_ map[string]any) bool {
	// Do not silently rewrite client or tool output. If an upstream enforces a
	// text limit, forwarding the original value preserves its explicit error for
	// the client and the normal Ops error pipeline. This compatibility shim is
	// retained until the two callers can remove the old mutation hook together.
	return false
}

func openAIResponsesInputMayNeedTruncation(_ []byte) bool {
	// See truncateOpenAIResponsesInputText. Returning false also avoids decoding
	// very large bodies solely for a mutation that must not happen.
	return false
}
