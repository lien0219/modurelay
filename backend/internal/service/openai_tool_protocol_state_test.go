package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIStoredToolProtocolAcrossHTTPRequests(t *testing.T) {
	const custom = `{"type":"custom_tool_call","name":"exec","call_id":"call_match","id":"ctc_item","input":"pwd"}`
	const fn = `{"type":"function_call","name":"exec","call_id":"call_match","id":"fc_item","arguments":"{\"input\":\"pwd\"}"}`
	const out = `{"type":"custom_tool_call_output","call_id":"call_match","output":"/tmp"}`
	for _, native := range []bool{true, false} {
		for _, ref := range []bool{true, false} {
			for _, stream := range []bool{true, false} {
				for _, tools := range []bool{true, false} {
					t.Run(fmt.Sprintf("native=%t/itemReference=%t/stream=%t/tools=%t", native, ref, stream, tools), func(t *testing.T) {
						initial := `{"model":"gpt-6-sol","store":true,"tools":[{"type":"custom","name":"exec"}],"input":"test"`
						wire, want := fn, "function_call_output"
						if native {
							initial = `{"model":"gpt-6-sol","store":true,"input":[{"type":"additional_tools","id":"at_demo","tools":[{"type":"custom","name":"exec"}]},{"role":"user","content":"test"}]`
							wire, want = custom, "custom_tool_call_output"
						}
						initial += fmt.Sprintf(`,"stream":%t}`, stream)
						response := `{"id":"resp_prev","status":"completed","output":[` + wire + `],"usage":{"input_tokens":4,"output_tokens":2}}`
						first := newOpenAIRejectedFieldTestResponse(200, response)
						if stream {
							first.Header.Set("Content-Type", "text/event-stream")
							first.Body = io.NopCloser(strings.NewReader(`data: {"type":"response.output_item.done","output_index":0,"item":` + wire + "}\n\n" + `data: {"type":"response.completed","response":` + response + "}\n\ndata: [DONE]\n\n"))
						}
						up := &httpUpstreamRecorder{responses: []*http.Response{first, openAICompatSSECompletedResponse("resp_done", "gpt-6-sol")}}
						acc := newOpenAIRejectedFieldTestAccount()
						acc.Extra["openai_passthrough"] = true
						svc := openAIClientToolsTestService(up)
						send := func(body []byte) {
							c := newOpenAIRejectedFieldTestContext(body)
							SetOpenAIHTTPResponseOwner(c, 2, 3)
							_, err := svc.Forward(context.Background(), c, acc, body)
							require.NoError(t, err)
						}
						send([]byte(initial))
						head := `{"model":"gpt-6-sol","stream":true,"store":true`
						if tools {
							head += `,"tools":[{"type":"function","name":"different","parameters":{"type":"object"}}]`
						}
						if ref {
							head += `,"input":[{"type":"item_reference","id":"ctc_item"},`
						} else {
							head += `,"previous_response_id":"resp_prev","input":[`
						}
						send([]byte(head + out + `]}`))
						require.Len(t, up.bodies, 2)
						items := gjson.GetBytes(up.bodies[1], "input").Array()
						require.NotEmpty(t, items)
						last := items[len(items)-1]
						require.Equal(t, want, last.Get("type").String())
						require.Equal(t, "call_match", last.Get("call_id").String())
						require.Equal(t, "/tmp", last.Get("output").String())
						if ref {
							require.Equal(t, gjson.Get(wire, "id").String(), items[0].Get("id").String())
						}
					})
				}
			}
		}
	}
}

func TestStoredToolProtocolIsolation(t *testing.T) {
	svc := openAIClientToolsTestService(nil)
	acc := newOpenAIRejectedFieldTestAccount()
	ctx := context.Background()
	body := []byte(`{"previous_response_id":"resp_parent","input":[{"type":"custom_tool_call_output","call_id":"call_x","output":"private result"}]}`)
	c := newOpenAIRejectedFieldTestContext(body)
	SetOpenAIHTTPResponseOwner(c, 1, 2)
	observe := svc.toolProtocolObserver(ctx, c, acc, apicompat.ResponsesClientToolMapping{CustomTools: map[string]bool{"exec": true}})
	require.NotNil(t, observe)
	observe([]byte(`{"id":"resp_parent","output":[{"type":"function_call","name":"exec","id":"fc_local","call_id":"call_x","arguments":"private args"}]}`))
	for _, tc := range []struct {
		name                      string
		user, key, group, account int64
		parent                    string
	}{
		{"user", 2, 2, 0, acc.ID, "resp_parent"}, {"key", 1, 8, 0, acc.ID, "resp_parent"}, {"account", 1, 2, 0, acc.ID + 1, "resp_parent"}, {"group", 1, 2, 42, acc.ID, "resp_parent"}, {"parent", 1, 2, 0, acc.ID, "resp_other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(strings.Replace(string(body), "resp_parent", tc.parent, 1))
			other := newOpenAIRejectedFieldTestContext(input)
			SetOpenAIHTTPResponseOwner(other, tc.user, tc.key)
			other.Set("api_key", &APIKey{GroupID: &tc.group})
			a := newOpenAIRejectedFieldTestAccount()
			a.ID = tc.account
			got, err := svc.restoreStoredToolProtocol(ctx, other, a, input)
			require.NoError(t, err)
			require.Equal(t, input, got)
		})
	}
	got, err := svc.restoreStoredToolProtocol(ctx, c, acc, body)
	require.NoError(t, err)
	require.Equal(t, "function_call_output", gjson.GetBytes(got, "input.0.type").String())
	for k, v := range svc.toolProtocols.bindings {
		require.NotContains(t, k+v.value, "private")
		require.NotContains(t, k+v.value, "call_x")
		v.expiresAt = time.Now().Add(-time.Second)
		svc.toolProtocols.bindings[k] = v
	}
	got, err = svc.restoreStoredToolProtocol(ctx, c, acc, body)
	require.NoError(t, err)
	require.Equal(t, body, got)
}

func TestToolProtocolObserverCannotCarryFailedOrUnrelatedCalls(t *testing.T) {
	svc := openAIClientToolsTestService(nil)
	acc := newOpenAIRejectedFieldTestAccount()
	ctx := context.Background()
	c := newOpenAIRejectedFieldTestContext(nil)
	SetOpenAIHTTPResponseOwner(c, 1, 2)
	observe := svc.toolProtocolObserver(ctx, c, acc, apicompat.ResponsesClientToolMapping{CustomTools: map[string]bool{"exec": true}})
	observe([]byte(`{"type":"response.created","response":{"id":"resp_old"}}`))
	observe([]byte(`{"type":"response.output_item.done","item":{"type":"function_call","name":"exec","call_id":"call_x","id":"fc_old"}}`))
	observe([]byte(`{"type":"response.failed","response":{"id":"resp_old"}}`))
	observe([]byte(`{"type":"response.created","response":{"id":"resp_new"}}`))
	observe([]byte(`{"type":"response.completed","response":{"id":"resp_new","output":[]}}`))
	require.Empty(t, svc.toolProtocols.bindings)
}
