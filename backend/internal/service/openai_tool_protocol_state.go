package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

// A stored response may carry a native custom call or a function presented to
// the client as a custom call. The next turn's tools do not tell us which.
// Only cache the wire kind and digests; never cache arguments, results or keys.
const openAIToolBindingLimit = 128

type openAIToolProtocolCache interface {
	LoadToolProtocols(context.Context, []string) (map[string]string, error)
	SaveToolProtocols(context.Context, map[string]string, time.Duration) error
}

type openAIToolProtocolMemory struct {
	sync.Mutex
	bindings map[string]toolProtocolBinding
}

type toolProtocolBinding struct {
	value     string
	expiresAt time.Time
}

func toolDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func toolScope(c *gin.Context, account *Account) string {
	owner := responsesOwnerFromContext(c)
	if account == nil || !account.IsOpenAIApiKey() || account.ID <= 0 || owner.userID <= 0 || owner.apiKeyID <= 0 {
		return ""
	}
	return fmt.Sprintf("%d:%d:%d:%d:", getOpenAIGroupIDFromContext(c), owner.userID, owner.apiKeyID, account.ID)
}

func (s *OpenAIGatewayService) saveToolProtocols(ctx context.Context, data map[string]string) {
	if len(data) == 0 {
		return
	}
	ttl := min(s.openAIWSResponseStickyTTL(), time.Hour)
	if cache, ok := s.cache.(openAIToolProtocolCache); ok {
		storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 250*time.Millisecond)
		defer cancel()
		if err := cache.SaveToolProtocols(storeCtx, data, ttl); err != nil {
			logger.L().Warn("openai.tool_protocol_store_failed", zap.Int("calls", len(data)))
		}
		return
	}
	m := &s.toolProtocols
	m.Lock()
	defer m.Unlock()
	if m.bindings == nil {
		m.bindings = make(map[string]toolProtocolBinding)
	}
	expires := time.Now().Add(ttl)
	for k, v := range data {
		ensureBindingCapacity(m.bindings, k, openAIWSStateStoreMaxEntriesPerMap)
		m.bindings[k] = toolProtocolBinding{value: v, expiresAt: expires}
	}
}

func (s *OpenAIGatewayService) loadToolProtocols(ctx context.Context, keys []string) map[string]string {
	if cache, ok := s.cache.(openAIToolProtocolCache); ok {
		readCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		defer cancel()
		data, err := cache.LoadToolProtocols(readCtx, keys)
		if err != nil {
			logger.L().Warn("openai.tool_protocol_lookup_failed", zap.Int("calls", len(keys)))
			return nil
		}
		return data
	}
	m := &s.toolProtocols
	m.Lock()
	defer m.Unlock()
	data := make(map[string]string)
	now := time.Now()
	for _, k := range keys {
		if v, ok := m.bindings[k]; ok {
			if v.expiresAt.After(now) {
				data[k] = v.value
			} else {
				delete(m.bindings, k)
			}
		}
	}
	return data
}

func isToolProtocolEvent(event string) bool {
	switch event {
	case "response.created", "response.output_item.done", "response.completed", "response.done", "response.failed", "response.cancelled", "response.canceled", "response.incomplete":
		return true
	}
	return false
}

// One observer per upstream attempt, invoked before response restoration.
// Its closure owns all mutable state and never accesses Gin from the SSE pump.
func (s *OpenAIGatewayService) toolProtocolObserver(ctx context.Context, c *gin.Context, account *Account, mapping apicompat.ResponsesClientToolMapping) func([]byte) {
	scope := toolScope(c, account)
	if scope == "" {
		return nil
	}
	var parent string
	var pending map[string]string
	add := func(item gjson.Result) bool {
		kind := item.Get("type").String()
		lowered := kind == "function_call" && mapping.CustomTools[strings.TrimSpace(item.Get("name").String())]
		if !lowered && kind != "custom_tool_call" {
			return true
		}
		id := item.Get("call_id").String()
		if id == "" {
			return true
		}
		key := toolDigest(scope + id)
		if pending == nil {
			pending = make(map[string]string)
		}
		if _, exists := pending[key]; !exists && len(pending) >= openAIToolBindingLimit {
			return true
		}
		itemID := item.Get("id").String()
		wire := "custom"
		if lowered {
			wire = "function"
			if strings.HasPrefix(itemID, "fc_") {
				itemID = "ctc_" + strings.TrimPrefix(itemID, "fc_")
				wire = "function-fc"
			}
		}
		value := wire + ":" + toolDigest(itemID)
		if old, exists := pending[key]; exists && old != value {
			// Some terminals omit the item ID already received in output_item.done.
			if itemID == "" && strings.HasPrefix(old, strings.TrimSuffix(wire, "-fc")) {
				return true
			}
			if old != strings.TrimSuffix(wire, "-fc")+":"+toolDigest("") {
				value = "ambiguous"
			}
		}
		pending[key] = value
		return true
	}
	return func(data []byte) {
		raw := openAIWSPayloadStringView(data)
		event := gjson.Get(raw, "type").String()
		switch event {
		case "response.failed", "response.cancelled", "response.canceled", "response.incomplete":
			parent, pending = "", nil
			return
		case "response.created":
			pending = nil
			parent = strings.Clone(gjson.Get(raw, "response.id").String())
			return
		case "response.output_item.done":
			add(gjson.Get(raw, "item"))
			return
		case "response.completed", "response.done":
			if status := gjson.Get(raw, "response.status").String(); (status != "" && status != "completed") || gjson.Get(raw, "response.error").Type != gjson.Null {
				parent, pending = "", nil
				return
			}
			if id := gjson.Get(raw, "response.id").String(); id != "" {
				if parent != "" && parent != id {
					pending = nil
				}
				parent = id
			}
			gjson.Get(raw, "response.output").ForEach(func(_, v gjson.Result) bool { return add(v) })
		case "", "response":
			if status := gjson.Get(raw, "status").String(); gjson.Get(raw, "error").Type != gjson.Null || (status != "" && status != "completed") {
				parent, pending = "", nil
				return
			}
			parent = gjson.Get(raw, "id").String()
			gjson.Get(raw, "output").ForEach(func(_, v gjson.Result) bool { return add(v) })
		default:
			return
		}
		if len(pending) == 0 || parent == "" {
			parent, pending = "", nil
			return
		}
		// Separate parent and item indexes: a call ID may be reused in two
		// concurrent conversations owned by the same downstream key.
		bindings := make(map[string]string, 2*len(pending))
		for callKey, v := range pending {
			kind, itemHash, valid := strings.Cut(v, ":")
			if !valid {
				continue
			}
			bindings[toolDigest("response:"+callKey+":"+parent)] = v
			if itemHash != toolDigest("") {
				bindings[toolDigest("item:"+scope+itemHash)] = kind + ":" + callKey
			}
		}
		s.saveToolProtocols(ctx, bindings)
		parent, pending = "", nil
	}
}

// Resolve only output-only deltas. Inline pairs are handled as one unit by
// the declaration adapter. A cache miss is not evidence of a conversion.
func (s *OpenAIGatewayService) restoreStoredToolProtocol(ctx context.Context, c *gin.Context, account *Account, body []byte) ([]byte, error) {
	if account == nil || !account.IsOpenAIApiKey() {
		return body, nil
	}
	view := parseRawJSONView(body)
	parent := view.Get("previous_response_id").String()
	if parent == "" && !strings.Contains(view.Raw, "item_reference") && !JSONMayEscapePlainASCII(body) {
		return body, nil
	}
	scope := toolScope(c, account)
	if scope == "" || !openAIWSRawPayloadHasToolCallOutput(body) {
		return body, nil
	}
	var req map[string]any
	if err := decodeOpenAIJSONUseNumber(body, &req); err != nil {
		return nil, err
	}
	items, ok := req["input"].([]any)
	if !ok {
		items = []any{req["input"]}
	}
	local := make(map[string]bool)
	refs := make(map[string]map[string]any)
	results := make(map[string]map[string]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		typ, _ := item["type"].(string)
		id, _ := item["call_id"].(string)
		switch {
		case typ == "item_reference":
			if ref := firstNonEmptyString(item["id"]); ref != "" {
				refs[toolDigest(ref)] = item
			}
		case id == "":
			continue
		case isCodexToolCallContextItemType(typ):
			local[id] = true
		case typ == "custom_tool_call_output" || typ == "function_call_output":
			if _, exists := results[id]; exists {
				local[id] = true
			}
			results[id] = item
		}
	}
	if len(results) == 0 || len(results) > openAIToolBindingLimit || parent == "" && len(refs) == 0 {
		return body, nil
	}
	keys := make([]string, 0, len(results))
	byCall := make(map[string]map[string]any, len(results))
	for id, result := range results {
		if local[id] {
			continue
		}
		key := toolDigest(scope + id)
		byCall[key] = result
		if parent != "" {
			keys = append(keys, toolDigest("response:"+key+":"+parent))
		}
	}
	if len(byCall) == 0 {
		return body, nil
	}
	if parent == "" {
		if len(refs) > openAIToolBindingLimit {
			return body, nil
		}
		for id := range refs {
			keys = append(keys, toolDigest("item:"+scope+id))
		}
	}
	bindings := s.loadToolProtocols(ctx, keys)
	decisions := make(map[string]string)
	if parent != "" {
		for key := range byCall {
			decisions[key] = bindings[toolDigest("response:"+key+":"+parent)]
		}
	} else {
		for id := range refs {
			kind, call, ok := strings.Cut(bindings[toolDigest("item:"+scope+id)], ":")
			if !ok {
				continue
			}
			if _, exists := decisions[call]; exists {
				decisions[call] = ""
			} else {
				decisions[call] = kind + ":" + id
			}
		}
	}
	changed := false
	for key, result := range byCall {
		kind, refID, found := strings.Cut(decisions[key], ":")
		if !found {
			continue
		}
		ref := refs[refID]
		switch kind {
		case "function", "function-fc":
			if result["type"] == "custom_tool_call_output" {
				apicompat.LowerResponsesCustomOutput(result)
				changed = true
			}
			if ref != nil && kind == "function-fc" {
				ref["id"] = "fc_" + strings.TrimPrefix(firstNonEmptyString(ref["id"]), "ctc_")
				changed = true
			}
		case "custom":
			if result["type"] == "function_call_output" {
				setCustomResultType(result)
				changed = true
			}
		}
	}
	if !changed {
		return body, nil
	}
	return marshalOpenAIUpstreamJSON(req)
}
