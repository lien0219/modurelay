//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func cleanGeminiRequestMap(t *testing.T, body string) map[string]any {
	t.Helper()
	out, err := cleanGeminiRequest([]byte(body))
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(out, &payload))
	return payload
}

func TestCleanGeminiRequest_ResponseJsonSchemaBecomesResponseSchema(t *testing.T) {
	payload := cleanGeminiRequestMap(t, `{
		"contents": [{"role": "user", "parts": [{"text": "hi"}]}],
		"generationConfig": {
			"responseMimeType": "application/json",
			"responseJsonSchema": {
				"$schema": "https://json-schema.org/draft/2020-12/schema",
				"type": "object",
				"additionalProperties": false,
				"properties": {
					"title": {"type": "string", "maxLength": 40},
					"mood": {"type": "string", "enum": ["vui", "buồn"]},
					"beats": {"type": "array", "minItems": 3, "items": {"type": "string"}}
				},
				"required": ["title", "mood", "beats"]
			}
		}
	}`)

	config := payload["generationConfig"].(map[string]any)
	require.NotContains(t, config, "responseJsonSchema")
	require.Equal(t, "application/json", config["responseMimeType"])

	schema := config["responseSchema"].(map[string]any)
	require.NotContains(t, schema, "$schema")
	require.NotContains(t, schema, "additionalProperties")
	require.Equal(t, "object", schema["type"])
	require.ElementsMatch(t, []any{"title", "mood", "beats"}, schema["required"])

	props := schema["properties"].(map[string]any)
	require.Equal(t, []any{"vui", "buồn"}, props["mood"].(map[string]any)["enum"])
	// Antigravity 不支持的约束迁移到 description，模型仍能看到。
	require.Contains(t, props["beats"].(map[string]any)["description"], "minItems: 3")
	require.NotContains(t, props["title"].(map[string]any), "maxLength")
}

func TestCleanGeminiRequest_SnakeCaseResponseJsonSchema(t *testing.T) {
	payload := cleanGeminiRequestMap(t, `{"generation_config": {"response_json_schema": {"type": "object", "properties": {"a": {"type": "string"}}}}}`)
	config := payload["generation_config"].(map[string]any)
	require.NotContains(t, config, "response_json_schema")
	require.Equal(t, "object", config["responseSchema"].(map[string]any)["type"])
}

func TestCleanGeminiRequest_ExistingResponseSchemaWins(t *testing.T) {
	payload := cleanGeminiRequestMap(t, `{"generationConfig": {
		"responseSchema": {"type": "STRING"},
		"responseJsonSchema": {"type": "object", "properties": {"a": {"type": "string"}}}
	}}`)
	config := payload["generationConfig"].(map[string]any)
	require.NotContains(t, config, "responseJsonSchema")
	require.Equal(t, map[string]any{"type": "STRING"}, config["responseSchema"])
}

func TestCleanGeminiRequest_NoSchemaLeavesBodyUntouched(t *testing.T) {
	body := `{"generationConfig": {"temperature": 0.5}}`
	out, err := cleanGeminiRequest([]byte(body))
	require.NoError(t, err)
	require.Equal(t, body, string(out))
}

func TestCleanGeminiRequest_RejectsDeepSchemaBeforeCleaning(t *testing.T) {
	schema := strings.Repeat(`{"type":"array","items":`, 256) + `{"type":"string"}` + strings.Repeat(`}`, 256)
	body := []byte(`{"generationConfig":{"responseJsonSchema":` + schema + `}}`)

	out, err := cleanGeminiRequest(body)
	require.Error(t, err, "deep schemas must be rejected before the recursive cleaner runs")
	var validationErr *antigravity.JSONSchemaValidationError
	require.ErrorAs(t, err, &validationErr)
	require.Nil(t, out)
}

func TestCleanGeminiRequest_RejectsRecursiveSelectedSchemas(t *testing.T) {
	recursive := `{"$defs":{"Node":{"type":"object","properties":{"child":{"$ref":"#/$defs/Node"}}}},"$ref":"#/$defs/Node"}`
	mutual := `{"definitions":{"A":{"items":{"$ref":"#/definitions/B"}},"B":{"items":{"$ref":"#/definitions/A"}}},"$ref":"#/definitions/A"}`
	for _, body := range []string{
		`{"generationConfig":{"responseJsonSchema":` + recursive + `}}`,
		`{"generation_config":{"response_json_schema":` + mutual + `}}`,
		`{"tools":[{"functionDeclarations":[{"name":"tree","parameters":` + recursive + `}]}]}`,
		`{"tools":[{"function_declarations":[{"name":"tree","parameters":` + mutual + `}]}]}`,
	} {
		out, err := cleanGeminiRequest([]byte(body))
		var validationErr *antigravity.JSONSchemaValidationError
		require.ErrorAs(t, err, &validationErr)
		require.Nil(t, out, "rejected schemas must not be partially forwarded")
	}
}

func TestCleanGeminiRequest_SupersededRecursiveSchemasAreIgnored(t *testing.T) {
	recursive := `{"$defs":{"Node":{"$ref":"#/$defs/Node"}},"$ref":"#/$defs/Node"}`
	for _, explicit := range []string{`"responseSchema":{"type":"STRING"}`, `"response_schema":null`} {
		cleanGeminiRequestMap(t, `{"generationConfig":{`+explicit+`,"responseJsonSchema":`+recursive+`}}`)
	}
	payload := cleanGeminiRequestMap(t, `{"generationConfig":{"responseJsonSchema":{"type":"string"},"response_json_schema":`+recursive+`}}`)
	require.Equal(t, map[string]any{"type": "string"}, payload["generationConfig"].(map[string]any)["responseSchema"])
	cleanGeminiRequestMap(t, `{"tools":[{"functionDeclarations":[],"function_declarations":[{"parameters":`+recursive+`}]}]}`)
}

func TestValidateGeminiRequestSchemas_DoesNotMutateBeforeRejecting(t *testing.T) {
	body := `{"tools":[{"functionDeclarations":[{"parameters":{"type":"object","unused":"[undefined]","properties":{"x":{"type":"string"}}}}]}],"generationConfig":{"responseJsonSchema":{"$defs":{"A":{"$ref":"#/$defs/A"}},"$ref":"#/$defs/A"}}}`
	var payload map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &payload))
	require.Error(t, validateGeminiRequestSchemas(payload))
	unchanged, err := json.Marshal(payload)
	require.NoError(t, err)
	require.JSONEq(t, body, string(unchanged))
}

func TestAntigravityGateway_UnsafeSchemaReturns400WithoutUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recursive := `{"$defs":{"Node":{"type":"object","properties":{"child":{"$ref":"#/$defs/Node"}}}},"$ref":"#/$defs/Node"}`
	for _, protocol := range []string{"native", "compat"} {
		t.Run(protocol, func(t *testing.T) {
			upstream := &queuedHTTPUpstreamStub{}
			svc := &AntigravityGatewayService{
				settingService: NewSettingService(&antigravitySettingRepoStub{}, &config.Config{}),
				tokenProvider:  &AntigravityTokenProvider{},
				httpUpstream:   upstream,
			}
			account := &Account{
				ID: 101, Name: "schema-rejection", Platform: PlatformAntigravity,
				Type: AccountTypeOAuth, Status: StatusActive, Concurrency: 1,
				Credentials: map[string]any{
					"access_token": "offline-token", "project_id": "offline-project",
					"model_mapping": map[string]any{"gemini-2.5-flash": "gemini-2.5-flash"},
				},
			}
			body := []byte(`{"contents":[{"role":"user","parts":[{"text":"tree"}]}],"generationConfig":{"responseJsonSchema":` + recursive + `}}`)
			if protocol == "compat" {
				// Compatibility conversion removes $refs before this cleaner, but keeps nested items.
				deep := `{"type":"object","properties":{"tree":` + strings.Repeat(`{"type":"array","items":`, 256) + `{"type":"string"}` + strings.Repeat(`}`, 256) + `}}`
				body = []byte(`{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"tree"}],"tools":[{"type":"function","function":{"name":"tree","parameters":` + deep + `}}]}`)
			}
			writer := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(writer)
			c.Request = httptest.NewRequest(http.MethodPost, "/schema-test", bytes.NewReader(body))
			var err error
			if protocol == "native" {
				_, err = svc.ForwardGemini(context.Background(), c, account, "gemini-2.5-flash", "generateContent", false, body, false)
			} else {
				_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil)
			}
			require.Error(t, err)
			require.Equal(t, http.StatusBadRequest, writer.Code, writer.Body.String())
			require.Zero(t, upstream.callCount, "invalid schemas must never reach the provider")
			var response map[string]any
			require.NoError(t, json.Unmarshal(writer.Body.Bytes(), &response))
			errorBody := response["error"].(map[string]any)
			if protocol == "native" {
				require.Equal(t, "INVALID_ARGUMENT", errorBody["status"])
			} else {
				require.Equal(t, "invalid_request_error", errorBody["type"])
			}
		})
	}
}

func TestBuildAntigravityCompatGeminiBody_PropagatesSchemaValidationError(t *testing.T) {
	deep := `{"type":"object","properties":{"tree":` + strings.Repeat(`{"type":"array","items":`, 256) + `{"type":"string"}` + strings.Repeat(`}`, 256) + `}}`
	claudeBody := []byte(`{"messages":[{"role":"user","content":"tree"}],"tools":[{"name":"tree","input_schema":` + deep + `}]}`)
	svc := &AntigravityGatewayService{}
	out, err := svc.buildAntigravityCompatGeminiBody(context.Background(), claudeBody, nil, "offline-project", "gemini-2.5-flash")
	var validationErr *antigravity.JSONSchemaValidationError
	require.ErrorAs(t, err, &validationErr)
	require.Nil(t, out)
}
