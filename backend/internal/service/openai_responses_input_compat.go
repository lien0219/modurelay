package service

import (
	"bytes"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

const openAIResponsesInputTextMaxChars = 10000000

// A replay can contain a generic result for a custom call, or reference its
// item ID instead of call_id. Only repair a unique pair using explicit IDs;
// never join by prefix, by name or by the position of parallel calls.
func normalizeCodexCustomToolOutputs(input []any) ([]any, bool) {
	type candidate struct {
		id             string
		outputs, index int
	}
	calls := make(map[string]*candidate)
	aliases := make(map[string]*candidate)
	owners := make(map[string]int)
	canonical := make(map[string]int)
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		typ := firstNonEmptyString(item["type"])
		if !isCodexToolCallContextItemType(typ) {
			continue
		}
		id := firstNonEmptyString(item["call_id"])
		alias := firstNonEmptyString(item["id"])
		if id != "" {
			owners[id]++
		}
		if alias != "" && alias != id {
			owners[alias]++
		}
		if typ == "custom_tool_call" && id != "" && item["call_id"] == id {
			canonical[normalizeCodexCallIDForItemType("custom_tool_call", id)]++
			c := &candidate{id: id, index: -1}
			calls[id] = c
			if alias != "" {
				aliases[alias] = c
			}
		}
	}
	if len(calls) == 0 {
		return input, false
	}
	for i, raw := range input {
		item, _ := raw.(map[string]any)
		typ := firstNonEmptyString(item["type"])
		legacy := item["role"] == "tool" && (typ == "message" || typ == "")
		if !legacy && !isCodexToolCallOutputItemType(typ) {
			continue
		}
		id, _ := item["call_id"].(string)
		if legacy {
			id = firstNonEmptyString(id, item["tool_call_id"])
		}
		if id == "" || owners[id] != 1 {
			continue
		}
		c := calls[id]
		if c == nil {
			c = aliases[id]
		}
		if c == nil || owners[c.id] != 1 {
			continue
		}
		c.outputs++
		if legacy && (item["content"] != nil || item["output"] != nil) ||
			typ == "custom_tool_call_output" && id != c.id && item["output"] != nil {
			c.index = i
		} else if typ == "function_call_output" {
			switch item["output"].(type) {
			case string, []any:
				c.index = i
			}
		}
	}
	// Prefix collisions are safe only when each original ID has a unique
	// result. Never assign a lone generic output to one of several aliases.
	for _, c := range calls {
		if c.outputs == 1 {
			canonical[normalizeCodexCallIDForItemType("custom_tool_call", c.id)]--
		}
	}
	var repaired []any
	for _, c := range calls {
		if c.outputs != 1 || c.index < 0 {
			continue
		}
		output, ok := input[c.index].(map[string]any)
		if !ok {
			continue
		}
		if output["type"] == "function_call_output" && canonical[normalizeCodexCallIDForItemType("custom_tool_call", c.id)] != 0 {
			continue
		}
		result := maps.Clone(output)
		if result["role"] == "tool" {
			if result["content"] != nil {
				result["output"] = result["content"]
			}
			delete(result, "role")
			delete(result, "content")
			delete(result, "tool_call_id")
		}
		setCustomResultType(result)
		result["call_id"] = c.id
		if repaired == nil {
			repaired = slices.Clone(input)
		}
		repaired[c.index] = result
	}
	if repaired == nil {
		return input, false
	}
	return repaired, true
}

func setCustomResultType(item map[string]any) {
	item["type"] = "custom_tool_call_output"
	if id, ok := item["id"].(string); ok && shouldStripOpenAIResponsesInputItemID("custom_tool_call_output", id) {
		delete(item, "id")
	}
}

// Distinct raw call IDs can collapse into the same Codex namespace (e.g.
// call_x and ctc_x). Reserve native IDs and deterministically disambiguate
// only actual collisions. Both halves and legacy references use this map.
func codexCustomIDOverrides(input []any, preserve bool) map[string]string {
	buckets := make(map[string]string)
	var overrides map[string]string
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if item["type"] != "custom_tool_call" {
			continue
		}
		id := firstNonEmptyString(item["call_id"], item["id"])
		if id == "" {
			continue
		}
		key := normalizeCodexFilterCallID("custom_tool_call", id, preserve)
		other := buckets[key]
		if other == "" || other == id {
			buckets[key] = id
			continue
		}
		if overrides == nil {
			overrides = make(map[string]string)
		}
		for _, rawID := range []string{other, id} {
			if rawID != key {
				overrides[rawID] = compactCodexCallIDForItemType("custom_tool_call", "collision:"+rawID)
			}
		}
	}
	return overrides
}

// Check only a completed client-side batch. A bare call at the live edge can
// still be pending; a parent/reference may resolve context not present here.
func incompleteCustomHistory(body []byte) bool {
	if !bytes.Contains(body, []byte(`"custom_tool_call"`)) && !JSONMayEscapePlainASCII(body) {
		return false
	}
	root := parseRawJSONView(body)
	if root.Get("previous_response_id").String() != "" || root.Get("conversation").Exists() {
		return false
	}
	var calls, outputs map[string]int
	lastUser, lastResult, index := -1, -1, 0
	external, duplicate := false, false
	root.Get("input").ForEach(func(_, item gjson.Result) bool {
		index++
		if item.Get("role").String() == "user" {
			lastUser = index
		}
		switch item.Get("type").String() {
		case "item_reference":
			external = true
			return false
		case "custom_tool_call":
			if item.Get("execution").String() == "server" || item.Get("status").String() == "in_progress" {
				return true
			}
			if id := item.Get("call_id").String(); id != "" {
				if calls == nil {
					calls = make(map[string]int)
				}
				if calls[id] != 0 {
					duplicate = true
				}
				calls[id] = index
			}
		case "custom_tool_call_output":
			if id := item.Get("call_id").String(); id != "" {
				if outputs == nil {
					outputs = make(map[string]int)
				}
				outputs[id]++
				lastResult = index
			}
		}
		return true
	})
	if external || len(calls) == 0 {
		return false
	}
	if duplicate {
		return true
	}
	for id, pos := range calls {
		if outputs[id] > 1 || outputs[id] == 0 && (lastUser > pos || lastResult > pos) {
			return true
		}
	}
	return false
}

const incompleteCustomHistoryMessage = "custom tool history is incomplete or ambiguous; resend the full history with one matching result per call"

func checkOpenAICustomHistory(c *gin.Context, body []byte) error {
	if !incompleteCustomHistory(body) {
		return nil
	}
	logger.L().Warn("openai.tool_pairing_rejected", zap.String("path", "http"), zap.String("reason", "incomplete_custom_history"))
	committed := StopOpenAICompactSSEKeepaliveCommitted(c) || (c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream"))
	MarkResponseCommitted(c)
	if committed {
		writeOpenAICompactSSERequestScopedFailureEvent(c, http.StatusBadRequest, "invalid_request_error", "invalid_request_error", incompleteCustomHistoryMessage)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"type": "invalid_request_error", "param": "input", "message": incompleteCustomHistoryMessage}})
	}
	return errors.New(incompleteCustomHistoryMessage)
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
		// An item_reference points at item.id, which need not equal call_id.
		// The referenced call may only exist upstream.
		if callID != "" && (hasToolCall || hasReference || len(referenceIDs) > 0 && item["type"] == "custom_tool_call_output") {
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
