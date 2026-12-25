package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSanitizeOpenAIResponsesOrphanToolOutputs(t *testing.T) {
	t.Run("named standalone inputs do not legitimize orphan results", func(t *testing.T) {
		named := map[string]any{"type": "function_call_output", "name": "send_message_to_thread", "namespace": "codex_app", "output": "delegation"}
		input := []any{
			named,
			map[string]any{"type": "function_call_output", "output": "missing name and call id"},
			map[string]any{"type": "function_call_output", "name": " ", "output": "blank name"},
			map[string]any{"type": "function_call_output", "name": "send_message_to_thread", "call_id": "missing", "output": "orphan result"},
			map[string]any{"type": "custom_tool_call_output", "name": "apply_patch", "output": "missing call id"},
		}
		reqBody := map[string]any{"input": input}

		require.True(t, sanitizeOpenAIResponsesOrphanToolOutputs(reqBody, input, false))
		require.Equal(t, []any{named}, reqBody["input"])
	})

	t.Run("preserves matches regardless of item order", func(t *testing.T) {
		input := []any{
			map[string]any{"type": "tool_search_output", "call_id": "search_1", "output": "first"},
			map[string]any{"type": "tool_search_call", "id": "search_1", "query": "docs"},
			map[string]any{"type": "custom_tool_call_output", "call_id": "custom_1", "output": "second"},
			map[string]any{"type": "item_reference", "id": "custom_1"},
		}
		reqBody := map[string]any{"input": input}

		require.False(t, sanitizeOpenAIResponsesOrphanToolOutputs(reqBody, input, false))
		require.Equal(t, input, reqBody["input"])
	})

	t.Run("outputs do not legitimize each other", func(t *testing.T) {
		input := []any{
			map[string]any{"type": "function_call_output", "call_id": "missing", "output": "one"},
			map[string]any{"type": "tool_search_output", "call_id": "missing", "output": "two"},
			map[string]any{"type": "custom_tool_call_output", "call_id": "missing", "output": "three"},
			map[string]any{"type": "mcp_tool_call_output", "call_id": "missing", "output": "four"},
		}
		reqBody := map[string]any{"input": input}

		require.True(t, sanitizeOpenAIResponsesOrphanToolOutputs(reqBody, input, false))
		got, ok := reqBody["input"].([]any)
		require.True(t, ok)
		require.Empty(t, got)
	})

	t.Run("preserves all output variants with matching calls", func(t *testing.T) {
		pairs := []struct {
			callType   string
			outputType string
		}{
			{callType: "function_call", outputType: "function_call_output"},
			{callType: "tool_search_call", outputType: "tool_search_output"},
			{callType: "custom_tool_call", outputType: "custom_tool_call_output"},
			{callType: "mcp_tool_call", outputType: "mcp_tool_call_output"},
		}
		input := make([]any, 0, len(pairs)*2)
		for index, pair := range pairs {
			callID := string(rune('a' + index))
			input = append(input,
				map[string]any{"type": pair.callType, "call_id": callID},
				map[string]any{"type": pair.outputType, "call_id": callID, "output": "ok"},
			)
		}
		reqBody := map[string]any{"input": input}

		require.False(t, sanitizeOpenAIResponsesOrphanToolOutputs(reqBody, input, false))
	})

	t.Run("previous response may contain the missing call", func(t *testing.T) {
		input := []any{map[string]any{"type": "function_call_output", "call_id": "remote", "output": "ok"}}
		reqBody := map[string]any{"input": input, "previous_response_id": "resp_1"}

		require.False(t, sanitizeOpenAIResponsesOrphanToolOutputs(reqBody, input, true))
		require.Equal(t, input, reqBody["input"])
	})
}

func TestWebSocketCompatibilityPreservesNamedDelegation(t *testing.T) {
	for _, toolName := range []string{"create_thread", "send_message_to_thread"} {
		for _, withHistory := range []bool{false, true} {
			for _, previousResponseID := range []string{"", "resp_previous"} {
				name := fmt.Sprintf("%s/history=%t/previous=%t", toolName, withHistory, previousResponseID != "")
				t.Run(name, func(t *testing.T) {
					input := []any{}
					if withHistory {
						input = append(input,
							map[string]any{"type": "function_call", "call_id": "fc_history", "name": "lookup", "arguments": "{}"},
							map[string]any{"type": "function_call_output", "call_id": "fc_history", "output": "historical result"},
						)
					}
					input = append(input,
						map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Updated environment context."}}},
						map[string]any{"type": "function_call_output", "name": toolName, "namespace": "codex_app", "output": "<codex_delegation>\n  <source_thread_id>source-task</source_thread_id>\n  <input>Reply with DELEGATION_OK.</input>\n</codex_delegation>"},
					)
					reqBody := map[string]any{"type": "response.create", "model": "gpt-5.5", "input": input}
					if previousResponseID != "" {
						reqBody["previous_response_id"] = previousResponseID
					}
					body, err := json.Marshal(reqBody)
					require.NoError(t, err)
					account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}

					normalized, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, account, false)
					require.NoError(t, err)
					var got map[string]any
					require.NoError(t, json.Unmarshal(normalized, &got))
					require.Equal(t, input, got["input"], "preserve the delegation envelope, native type and history in order")
					require.Equal(t, reqBody["previous_response_id"], got["previous_response_id"])

					again, changed, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(normalized, account, false)
					require.NoError(t, err)
					require.False(t, changed, "normalization must be idempotent")
					require.JSONEq(t, string(normalized), string(again))
				})
			}
		}
	}
}

func TestOpenAIResponsesInputTextIsNeverSilentlyTruncated(t *testing.T) {
	atLimit := strings.Repeat("z", openAIResponsesInputTextMaxChars)
	oversized := strings.Repeat("a", openAIResponsesInputTextMaxChars) + "中"
	input := []any{
		map[string]any{"type": "function_call_output", "call_id": "limit", "output": atLimit},
		map[string]any{"type": "function_call_output", "call_id": "a", "output": oversized},
		map[string]any{"type": "tool_search_output", "call_id": "b", "output": oversized},
		map[string]any{"type": "custom_tool_call_output", "call_id": "c", "output": oversized},
		map[string]any{"type": "mcp_tool_call_output", "call_id": "d", "output": oversized},
		map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "input_text", "text": "short"},
				map[string]any{"type": "input_text", "text": oversized},
			},
		},
	}
	reqBody := map[string]any{"input": input}

	require.False(t, truncateOpenAIResponsesInputText(reqBody))
	first, ok := input[0].(map[string]any)
	require.True(t, ok)
	require.Equal(t, atLimit, first["output"])
	for _, rawItem := range input[1:5] {
		item, ok := rawItem.(map[string]any)
		require.True(t, ok)
		require.Equal(t, oversized, item["output"])
	}
	last, ok := input[5].(map[string]any)
	require.True(t, ok)
	content, ok := last["content"].([]any)
	require.True(t, ok)
	require.Len(t, content, 2)
	shortPart, ok := content[0].(map[string]any)
	require.True(t, ok)
	oversizedPart, ok := content[1].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "short", shortPart["text"])
	require.Equal(t, oversized, oversizedPart["text"])
}

func TestOpenAIResponsesInputNeverRequestsPreemptiveTruncation(t *testing.T) {
	short := []byte(`{"input":[{"type":"function_call_output","output":"ok"}]}`)
	largeUnrelated := []byte(`{"input":"` + strings.Repeat("x", openAIResponsesInputTextMaxChars+1) + `"}`)
	largeOutput := []byte(`{"input":[{"type":"function_call_output","output":"` + strings.Repeat("x", openAIResponsesInputTextMaxChars+1) + `"}]}`)

	require.False(t, openAIResponsesInputMayNeedTruncation(short))
	require.False(t, openAIResponsesInputMayNeedTruncation(largeUnrelated))
	require.False(t, openAIResponsesInputMayNeedTruncation(largeOutput))
}

func TestOpenAIGatewayService_OAuthDropsOrphanAfterDroppingPreviousResponse(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","stream":false,"previous_response_id":"resp_missing","input":[{"type":"function_call_output","call_id":"call_missing","output":"keep this result"}]}`)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"id":"resp_ok","output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIOAuthNamespaceTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.bodies, 1)
	require.False(t, gjson.GetBytes(upstream.bodies[0], "previous_response_id").Exists())
	require.Empty(t, gjson.GetBytes(upstream.bodies[0], "input").Array())
}

func TestOpenAIGatewayService_PreservesOversizedToolOutputForUpstream(t *testing.T) {
	oversized := strings.Repeat("x", openAIResponsesInputTextMaxChars) + "中"
	body := []byte(`{"model":"gpt-5.5","stream":false,"input":[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"` + oversized + `"}]}`)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		newOpenAIRejectedFieldTestResponse(http.StatusOK, `{"id":"resp_ok","output":[],"usage":{"input_tokens":1,"output_tokens":1,"input_tokens_details":{"cached_tokens":0}}}`),
	}}

	result, err := newOpenAIRejectedFieldTestService(upstream).Forward(
		context.Background(),
		newOpenAIRejectedFieldTestContext(body),
		newOpenAIRejectedFieldTestAccount(),
		body,
	)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.bodies, 1)
	require.Equal(t, oversized, gjson.GetBytes(upstream.bodies[0], "input.1.output").String())
}

func TestOpenAIGatewayService_CodexCustomCallWithGenericOutput(t *testing.T) {
	for _, tc := range []struct {
		name        string
		passthrough bool
		output      string
		wantID      string
	}{
		{"oauth", false, `{"type":"function_call_output","call_id":"call_patch","output":"patch failed"}`, "ctc_patch"},
		{"legacy tool message", false, `{"role":"tool","tool_call_id":"call_patch","content":"patch failed"}`, "ctc_patch"},
		{"oauth passthrough", true, `{"type":"function_call_output","call_id":"call_patch","output":"patch failed"}`, "call_patch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(`{"model":"gpt-6-sol","stream":true,"instructions":"test","input":[
				{"type":"custom_tool_call","id":"ctc_item","call_id":"call_patch","name":"apply_patch","input":"patch"},
				{"type":"function_call","call_id":"call_other","name":"lookup","arguments":"{}"},
				{"type":"function_call_output","call_id":"call_other","output":"other result"},
				` + tc.output + `
			]}`)
			account := newOpenAIOAuthNamespaceTestAccount()
			account.Extra = map[string]any{"openai_passthrough": tc.passthrough}
			upstream := &httpUpstreamRecorder{resp: openAICompatSSECompletedResponse("resp_pair", "gpt-6-sol")}
			c := newOpenAIRejectedFieldTestContext(body)
			c.Request.Header.Set("User-Agent", "Codex Desktop/0.174.0-alpha.17")
			_, err := newOpenAIRejectedFieldTestService(upstream).Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			require.Len(t, upstream.bodies, 1)
			items := gjson.GetBytes(upstream.lastBody, "input").Array()
			require.Len(t, items, 4)
			require.Equal(t, tc.wantID, items[0].Get("call_id").String())
			require.Equal(t, "function_call_output", items[2].Get("type").String())
			require.Equal(t, items[1].Get("call_id").String(), items[2].Get("call_id").String())
			require.Equal(t, "custom_tool_call_output", items[3].Get("type").String())
			require.Equal(t, tc.wantID, items[3].Get("call_id").String())
			require.Equal(t, "patch failed", items[3].Get("output").String())
		})
	}
}

func TestWebSocketCompatibilityCustomCallWithGenericOutput(t *testing.T) {
	body := []byte(`{"type":"response.create","model":"gpt-6-sol","input":[
		{"type":"custom_tool_call","name":"apply_patch","call_id":"call_patch","input":"patch"},
		{"type":"function_call_output","id":"item_wrong","call_id":"call_patch","output":[{"type":"input_text","text":"failed"}],"status":"completed"}
	]}`)
	account := newOpenAIOAuthNamespaceTestAccount()
	normalized, changed, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, account, false)
	require.NoError(t, err)
	require.True(t, changed)
	result := gjson.GetBytes(normalized, "input.1")
	require.Equal(t, "custom_tool_call_output", result.Get("type").String())
	require.Equal(t, "call_patch", result.Get("call_id").String())
	require.Equal(t, "completed", result.Get("status").String())
	require.False(t, result.Get("id").Exists())
	require.JSONEq(t, gjson.GetBytes(body, "input.1.output").Raw, result.Get("output").Raw)
	for name, test := range map[string]struct {
		body    []byte
		account *Account
	}{
		"idempotent":        {normalized, account},
		"API key":           {body, newOpenAIRejectedFieldTestAccount()},
		"previous response": {[]byte(strings.Replace(string(body), `"input":`, `"previous_response_id":"resp_1","input":`, 1)), account},
	} {
		t.Run(name, func(t *testing.T) {
			got, changed, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(test.body, test.account, false)
			require.NoError(t, err)
			require.False(t, changed)
			require.Equal(t, test.body, got)
		})
	}
}

func TestNormalizeCodexCustomToolOutputsRequiresUnambiguousPair(t *testing.T) {
	call := map[string]any{"type": "custom_tool_call", "call_id": "call_patch", "name": "apply_patch"}
	generic := map[string]any{"type": "function_call_output", "call_id": "call_patch", "output": "error"}
	native := map[string]any{"type": "custom_tool_call_output", "call_id": "call_patch", "output": "done"}
	for name, input := range map[string][]any{
		"missing result":                {call},
		"missing output field":          {call, map[string]any{"type": "function_call_output", "call_id": "call_patch"}},
		"already paired":                {call, native},
		"unrelated ID":                  {call, map[string]any{"type": "function_call_output", "call_id": "call_other", "output": "other"}},
		"matching suffix only":          {call, map[string]any{"type": "function_call_output", "call_id": "fc_patch", "output": "other"}},
		"item ID only":                  {map[string]any{"type": "custom_tool_call", "id": "call_patch"}, generic},
		"reference only":                {map[string]any{"type": "item_reference", "id": "call_patch"}, generic},
		"named delegation":              {call, map[string]any{"type": "function_call_output", "id": "call_patch", "name": "create_thread", "output": "task"}},
		"duplicate calls":               {call, call, generic},
		"duplicate results":             {call, generic, generic},
		"native result already present": {call, native, generic},
		"conflicting function":          {call, map[string]any{"type": "function_call", "call_id": "call_patch"}, generic},
		"conflicting normalized ID":     {call, map[string]any{"type": "custom_tool_call", "call_id": "ctc_patch"}, generic},
	} {
		t.Run(name, func(t *testing.T) {
			before, err := json.Marshal(input)
			require.NoError(t, err)
			got, changed := normalizeCodexCustomToolOutputs(input)
			require.False(t, changed)
			after, err := json.Marshal(got)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

func TestCodexCustomOutputRepairPreservesInputAndReference(t *testing.T) {
	id := "call_" + strings.Repeat("x", 90)
	output := map[string]any{"type": "function_call_output", "id": "fc_valid", "call_id": id, "output": ""}
	input := []any{
		map[string]any{"type": "custom_tool_call", "call_id": id, "name": "apply_patch"},
		output,
		map[string]any{"type": "item_reference", "id": id},
	}
	body := map[string]any{"model": "gpt-6-sol", "input": input}
	result := applyCodexOAuthTransform(body, true, false)
	require.NoError(t, result.Error)
	items, ok := body["input"].([]any)
	require.True(t, ok)
	require.Len(t, items, 3)
	call, ok := items[0].(map[string]any)
	require.True(t, ok)
	callID, ok := call["call_id"].(string)
	require.True(t, ok)
	require.Len(t, callID, codexCallIDMaxLength)
	require.True(t, strings.HasPrefix(callID, "ctc_"))
	require.Equal(t, map[string]any{"type": "custom_tool_call_output", "id": "fc_valid", "call_id": callID, "output": ""}, items[1])
	reference, ok := items[2].(map[string]any)
	require.True(t, ok)
	require.Equal(t, callID, reference["id"])
	require.Equal(t, "function_call_output", output["type"])
	require.Equal(t, output, input[1])
}
