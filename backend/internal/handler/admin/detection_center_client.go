package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

const detectionMaxResponseBytes int64 = 4 << 20

type detectionTarget struct {
	baseURL               string
	apiKey                string
	auth                  detectionAuthConfig
	client                *http.Client
	limiter               *detectionLimiter
	bedrockSigner         *service.BedrockSigner
	bedrockSigningService string
	openAIChatPath        string
	openAIResponsesPath   string
}

type detectionHTTPResult struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Duration   time.Duration
}

func newDetectionTarget(ctx context.Context, rawBaseURL, apiKey string) (*detectionTarget, error) {
	return newDetectionTargetWithAuth(ctx, rawBaseURL, detectionAuthConfig{APIKey: apiKey})
}

func newDetectionTargetWithAuth(ctx context.Context, rawBaseURL string, auth detectionAuthConfig) (*detectionTarget, error) {
	normalizedAuth, err := normalizeDetectionAuthConfig(auth)
	if err != nil {
		return nil, err
	}
	validated, err := urlvalidator.ValidateHTTPSURL(rawBaseURL, urlvalidator.ValidationOptions{AllowPrivate: false})
	if err != nil {
		return nil, fmt.Errorf("base_url must be a public HTTPS endpoint: %w", err)
	}
	u, err := url.Parse(validated)
	if err != nil {
		return nil, errors.New("invalid base_url")
	}
	if u.User != nil {
		return nil, errors.New("base_url must not contain userinfo")
	}
	// Credentials belong in the explicit authentication fields. Do not carry
	// query or fragment material into report URLs or every probe request.
	u.RawQuery = ""
	u.Fragment = ""
	validated = strings.TrimRight(u.String(), "/")
	if _, err := urlvalidator.ResolveAndPinHost(ctx, u.Hostname()); err != nil {
		return nil, fmt.Errorf("base_url host is not allowed: %w", err)
	}

	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:               nil,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     45 * time.Second,
		TLSHandshakeTimeout: 8 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
			return urlvalidator.DialContextWithPinnedIPs(dialCtx, network, address, dialer.DialContext)
		},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   45 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	target := &detectionTarget{
		baseURL: validated,
		apiKey:  normalizedAuth.APIKey,
		auth:    normalizedAuth,
		client:  client,
		limiter: defaultDetectionLimiter,
	}
	if normalizedAuth.AuthType == detectionAuthAWSSigV4 {
		target.bedrockSigner = service.NewBedrockSigner(
			normalizedAuth.AWSAccessKeyID,
			normalizedAuth.AWSSecretAccessKey,
			normalizedAuth.AWSSessionToken,
			normalizedAuth.AWSRegion,
		)
	}
	return target, nil
}

func (t *detectionTarget) redactText(value string, max int) string {
	if t == nil {
		return sanitizeDetectionText(value, "", max)
	}
	return sanitizeDetectionTextWithSecrets(value, max,
		t.apiKey,
		t.auth.APIKey,
		t.auth.AWSAccessKeyID,
		t.auth.AWSSecretAccessKey,
		t.auth.AWSSessionToken,
	)
}

func safeDetectionReportURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "[REDACTED_URL]"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

func (t *detectionTarget) doJSON(ctx context.Context, protocol, method, endpoint string, headers http.Header, payload any) (detectionHTTPResult, error) {
	var body io.Reader
	var signingPayload []byte
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return detectionHTTPResult{}, err
		}
		signingPayload = encoded
		body = bytes.NewReader(encoded)
	}
	return t.do(ctx, protocol, method, endpoint, headers, body, payload != nil, signingPayload)
}

func (t *detectionTarget) do(ctx context.Context, protocol, method, endpoint string, headers http.Header, body io.Reader, hasJSONBody bool, signingPayload []byte) (detectionHTTPResult, error) {
	targetURL, err := joinDetectionEndpoint(t.baseURL, endpoint)
	if err != nil {
		return detectionHTTPResult{}, err
	}
	u, err := url.Parse(targetURL)
	if err != nil {
		return detectionHTTPResult{}, err
	}
	pinnedCtx, err := urlvalidator.ResolveAndPinHost(ctx, u.Hostname())
	if err != nil {
		return detectionHTTPResult{}, fmt.Errorf("target host rejected by SSRF policy: %w", err)
	}
	limiter := t.limiter
	if limiter == nil {
		limiter = defaultDetectionLimiter
	}
	release, err := limiter.acquire(ctx)
	if err != nil {
		return detectionHTTPResult{}, err
	}
	defer release()
	req, err := http.NewRequestWithContext(pinnedCtx, method, targetURL, body)
	if err != nil {
		return detectionHTTPResult{}, err
	}
	if t.auth.AuthType == "" {
		t.auth = detectionAuthConfig{APIKey: t.apiKey, AuthType: detectionAuthAPIKey}
	}
	applyDetectionAuthConfig(req.Header, protocol, t.auth)
	if hasJSONBody {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ModuRelay-DetectionCenter/1.0")
	for key, values := range headers {
		req.Header.Del(key)
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	if t.bedrockSigner != nil {
		serviceName := strings.TrimSpace(t.bedrockSigningService)
		if serviceName == "" {
			if protocol == detectionProtocolBedrockMantle {
				serviceName = "bedrock-mantle"
			} else {
				serviceName = "bedrock"
			}
		}
		if err := t.bedrockSigner.SignRequestForService(pinnedCtx, req, signingPayload, serviceName); err != nil {
			return detectionHTTPResult{}, fmt.Errorf("unable to sign Bedrock request: %w", err)
		}
	}

	started := time.Now()
	// The URL is restricted to public HTTPS, resolved/pinned immediately above, and redirects are disabled.
	//nolint:gosec // G704: outbound target is guarded by urlvalidator plus pinned-IP dialing against DNS rebinding.
	resp, err := t.client.Do(req)
	duration := time.Since(started)
	if err != nil {
		return detectionHTTPResult{Duration: duration}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readDetectionBody(resp.Body, detectionMaxResponseBytes)
	if err != nil {
		return detectionHTTPResult{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Duration: duration}, err
	}
	if int64(len(data)) > detectionMaxResponseBytes {
		return detectionHTTPResult{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Duration: duration}, errors.New("upstream response exceeds 4 MiB safety limit")
	}
	return detectionHTTPResult{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Body:       data,
		Duration:   duration,
	}, nil
}

func (t *detectionTarget) openAIChatEndpoint() string {
	if t != nil && t.openAIChatPath != "" {
		return t.openAIChatPath
	}
	return "/v1/chat/completions"
}

func (t *detectionTarget) openAIResponsesEndpoint() string {
	if t != nil && t.openAIResponsesPath != "" {
		return t.openAIResponsesPath
	}
	return "/v1/responses"
}

func applyDetectionAuth(headers http.Header, protocol, apiKey string) {
	applyDetectionAuthConfig(headers, protocol, detectionAuthConfig{APIKey: apiKey, AuthType: detectionAuthAPIKey})
}

func applyDetectionAuthConfig(headers http.Header, protocol string, auth detectionAuthConfig) {
	if auth.AuthType == detectionAuthAWSSigV4 {
		return
	}
	if auth.AuthType == detectionAuthAzureKey {
		headers.Set("api-key", auth.APIKey)
		return
	}
	if auth.AuthType == detectionAuthAzureToken || auth.AuthType == detectionAuthBearer {
		headers.Set("Authorization", "Bearer "+auth.APIKey)
		return
	}
	if auth.AuthType == detectionAuthBedrockKey {
		headers.Set("x-api-key", auth.APIKey)
		return
	}
	switch protocol {
	case detectionProtocolAnthropic:
		headers.Set("X-Api-Key", auth.APIKey)
		headers.Set("Anthropic-Version", "2023-06-01")
	case detectionProtocolGemini:
		headers.Set("X-Goog-Api-Key", auth.APIKey)
	default:
		headers.Set("Authorization", "Bearer "+auth.APIKey)
	}
}

func joinDetectionEndpoint(baseRaw, endpointRaw string) (string, error) {
	base, err := url.Parse(strings.TrimSpace(baseRaw))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", errors.New("invalid base_url")
	}
	endpoint, err := url.Parse(strings.TrimSpace(endpointRaw))
	if err != nil {
		return "", errors.New("invalid endpoint")
	}
	basePath := strings.TrimRight(base.Path, "/")
	epPath := "/" + strings.TrimLeft(endpoint.Path, "/")
	if strings.HasSuffix(basePath, "/v1") && (epPath == "/v1" || strings.HasPrefix(epPath, "/v1/")) {
		epPath = strings.TrimPrefix(epPath, "/v1")
		if epPath == "" {
			epPath = "/"
		}
	}
	if strings.HasSuffix(basePath, "/v1beta") && (epPath == "/v1beta" || strings.HasPrefix(epPath, "/v1beta/")) {
		epPath = strings.TrimPrefix(epPath, "/v1beta")
		if epPath == "" {
			epPath = "/"
		}
	}
	if strings.HasSuffix(basePath, "/openai/v1") && (epPath == "/openai/v1" || strings.HasPrefix(epPath, "/openai/v1/")) {
		epPath = strings.TrimPrefix(epPath, "/openai/v1")
		if epPath == "" {
			epPath = "/"
		}
	}
	joined := path.Clean(basePath + "/" + strings.TrimLeft(epPath, "/"))
	if joined == "." {
		joined = "/"
	}
	if !strings.HasPrefix(joined, "/") {
		joined = "/" + joined
	}
	base.Path = joined
	base.RawPath = ""
	base.RawQuery = endpoint.RawQuery
	base.Fragment = ""
	return base.String(), nil
}

func discoverDetectionModels(ctx context.Context, target *detectionTarget, requestedProtocol string) detectionDiscoveryResponse {
	protocols := []string{detectionProtocolOpenAI, detectionProtocolAnthropic, detectionProtocolGemini}
	if requestedProtocol != detectionProtocolAuto {
		protocols = []string{requestedProtocol}
	} else if target != nil && (target.auth.AuthType == detectionAuthAzureKey || target.auth.AuthType == detectionAuthAzureToken) {
		protocols = append(protocols, detectionProtocolAzureOpenAI)
	} else if target != nil && (target.auth.AuthType == detectionAuthAWSSigV4 || target.auth.AuthType == detectionAuthBedrockKey) {
		protocols = append(protocols, detectionProtocolBedrockRuntime, detectionProtocolBedrockMantle)
	}
	allModels := make([]detectedModel, 0, 64)
	attempts := make([]detectionAttempt, 0, len(protocols))
	working := make([]string, 0, len(protocols))
	for _, protocol := range protocols {
		models, attempt := discoverDetectionModelsForProtocol(ctx, target, protocol)
		attempts = append(attempts, attempt)
		if attempt.Status == "success" {
			working = append(working, protocol)
			allModels = append(allModels, models...)
		}
	}
	working = uniqueSortedStrings(working)
	suggested := detectionProtocolAuto
	if len(working) == 1 {
		suggested = working[0]
	}
	return detectionDiscoveryResponse{
		SuggestedProtocol: suggested,
		Protocols:         working,
		Models:            mergeDetectedModels(allModels),
		Attempts:          attempts,
	}
}

func discoverDetectionModelsForProtocol(ctx context.Context, target *detectionTarget, protocol string) ([]detectedModel, detectionAttempt) {
	endpoint := "/v1/models"
	switch protocol {
	case detectionProtocolAnthropic:
		endpoint = "/v1/models?limit=1000"
	case detectionProtocolGemini:
		endpoint = "/v1beta/models?pageSize=1000"
	case detectionProtocolAzureOpenAI:
		if target != nil && target.auth.AzureAPIVersion != "" && !strings.EqualFold(target.auth.AzureAPIVersion, "v1") {
			endpoint = "/openai/models?api-version=" + url.QueryEscape(target.auth.AzureAPIVersion)
		} else {
			endpoint = "/openai/v1/models"
		}
	case detectionProtocolBedrockRuntime, detectionProtocolBedrockMantle:
		attempt := detectionAttempt{Protocol: protocol, Status: "unavailable", Message: "Bedrock model discovery requires an AWS account-side catalog call; select a model ID explicitly"}
		return nil, attempt
	}
	result, err := target.doJSON(ctx, protocol, http.MethodGet, endpoint, nil, nil)
	attempt := detectionAttempt{Protocol: protocol, LatencyMS: result.Duration.Milliseconds()}
	if err != nil {
		attempt.Status = "failed"
		attempt.Message = target.redactText(err.Error(), 320)
		return nil, attempt
	}
	attempt.HTTPStatus = result.StatusCode
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		attempt.Status = statusFromHTTP(result.StatusCode)
		attempt.Message = "模型列表请求未成功：" + target.redactText(string(result.Body), 260)
		return nil, attempt
	}
	models, err := parseDetectionModelList(protocol, result.Body)
	if err != nil || len(models) == 0 {
		attempt.Status = "failed"
		if err != nil {
			attempt.Message = "模型列表响应无法识别：" + target.redactText(err.Error(), 260)
		} else {
			attempt.Message = "模型列表响应成功，但没有识别到可选模型"
		}
		return nil, attempt
	}
	attempt.Status = "success"
	attempt.Message = fmt.Sprintf("识别到 %d 个模型", len(models))
	return models, attempt
}

func parseDetectionModelList(protocol string, body []byte) ([]detectedModel, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	models := make([]detectedModel, 0, 32)
	if protocol == detectionProtocolGemini {
		items, _ := root["models"].([]any)
		for _, item := range items {
			obj, _ := item.(map[string]any)
			id := strings.TrimPrefix(stringValue(obj["name"]), "models/")
			if id == "" {
				continue
			}
			capabilities := map[string]any{}
			if methods, ok := obj["supportedGenerationMethods"].([]any); ok {
				capabilities["supported_generation_methods"] = methods
			}
			models = append(models, detectedModel{
				ID:           id,
				Name:         detectionFirstNonEmpty(stringValue(obj["displayName"]), id),
				Provider:     "Google Gemini compatible",
				Protocols:    []string{protocol},
				Capabilities: capabilities,
			})
		}
		return models, nil
	}
	items, _ := root["data"].([]any)
	for _, item := range items {
		obj, _ := item.(map[string]any)
		id := stringValue(obj["id"])
		if id == "" {
			continue
		}
		name := id
		provider := stringValue(obj["owned_by"])
		capabilities := map[string]any{}
		if protocol == detectionProtocolAnthropic {
			name = detectionFirstNonEmpty(stringValue(obj["display_name"]), id)
			provider = "Anthropic compatible"
			if caps, ok := obj["capabilities"].(map[string]any); ok {
				capabilities = caps
			}
		}
		models = append(models, detectedModel{ID: id, Name: name, Provider: provider, Protocols: []string{protocol}, Capabilities: capabilities})
	}
	return models, nil
}

func detectProtocolForModel(ctx context.Context, target *detectionTarget, model string) (string, detectionProbeResult) {
	order := []string{detectionProtocolOpenAI, detectionProtocolAnthropic, detectionProtocolGemini}
	if target != nil && (target.auth.AuthType == detectionAuthAWSSigV4 || target.auth.AuthType == detectionAuthBedrockKey) {
		// Bedrock Runtime and Mantle are both valid AWS targets. Prefer the
		// endpoint family suggested by the host, then fall back to the other
		// family before trying generic compatibility protocols.
		if strings.Contains(strings.ToLower(target.baseURL), "mantle") || strings.Contains(strings.ToLower(target.baseURL), ".api.aws") {
			order = []string{detectionProtocolBedrockMantle, detectionProtocolBedrockRuntime, detectionProtocolOpenAI, detectionProtocolAnthropic, detectionProtocolGemini}
		} else {
			order = []string{detectionProtocolBedrockRuntime, detectionProtocolBedrockMantle, detectionProtocolOpenAI, detectionProtocolAnthropic, detectionProtocolGemini}
		}
	}
	lower := strings.ToLower(model)
	if target == nil || (target.auth.AuthType != detectionAuthAWSSigV4 && target.auth.AuthType != detectionAuthBedrockKey) {
		if strings.Contains(lower, "claude") {
			order = []string{detectionProtocolAnthropic, detectionProtocolOpenAI, detectionProtocolGemini}
		} else if strings.Contains(lower, "gemini") {
			order = []string{detectionProtocolGemini, detectionProtocolOpenAI, detectionProtocolAnthropic}
		}
	}
	evidence := make([]detectionEvidence, 0, len(order))
	for _, protocol := range order {
		ok, ev := protocolSmoke(ctx, target, protocol, model)
		evidence = append(evidence, ev)
		if ok {
			return protocol, detectionProbeResult{
				ID:         "protocol.auto_detect",
				Name:       "协议自动识别",
				Category:   "Protocol",
				Status:     "success",
				Confidence: 0.98,
				Summary:    "已通过真实推理请求识别为 " + protocol + " 协议",
				Evidence:   evidence,
			}
		}
	}
	return "", detectionProbeResult{
		ID:              "protocol.auto_detect",
		Name:            "协议自动识别",
		Category:        "Protocol",
		Status:          "failed",
		Confidence:      0.95,
		Summary:         "已尝试可用的 OpenAI、Anthropic、Gemini 和 Bedrock 协议路径，但没有得到可验证的模型响应",
		FailureReason:   "URL、Key、模型与协议组合无法完成最小推理请求",
		ReasonCode:      "PROTOCOL_NOT_DETECTED",
		Recommendations: []string{"确认 Base URL 是否包含正确的 API 前缀", "确认该 Key 对所选模型有推理权限", "可手动指定协议后重新检测"},
		Evidence:        evidence,
	}
}

func protocolSmoke(ctx context.Context, target *detectionTarget, protocol, model string) (bool, detectionEvidence) {
	var result detectionHTTPResult
	var err error
	switch protocol {
	case detectionProtocolAnthropic:
		result, err = target.doJSON(ctx, protocol, http.MethodPost, "/v1/messages", nil, map[string]any{
			"model": model, "max_tokens": 24,
			"messages": []any{map[string]any{"role": "user", "content": "Reply exactly: PROTOCOL_OK"}},
		})
	case detectionProtocolGemini:
		endpoint := "/v1beta/models/" + url.PathEscape(strings.TrimPrefix(model, "models/")) + ":generateContent"
		result, err = target.doJSON(ctx, protocol, http.MethodPost, endpoint, nil, map[string]any{
			"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "Reply exactly: PROTOCOL_OK"}}}},
		})
	case detectionProtocolBedrockRuntime:
		endpoint, endpointErr := bedrockEndpoint(target.auth.AWSRegion, detectionFirstNonEmpty(target.auth.BedrockModelID, model), false, detectionProtocolBedrockRuntime)
		if endpointErr != nil {
			err = endpointErr
			break
		}
		result, err = target.doJSON(ctx, protocol, http.MethodPost, endpoint, nil, bedrockRuntimeBody("Reply exactly: PROTOCOL_OK"))
	case detectionProtocolBedrockMantle:
		result, err = target.doJSON(ctx, protocol, http.MethodPost, target.openAIChatEndpoint(), nil, map[string]any{
			"model": model, "messages": []any{map[string]any{"role": "user", "content": "Reply exactly: PROTOCOL_OK"}}, "max_tokens": 24,
		})
	default:
		result, err = target.doJSON(ctx, protocol, http.MethodPost, "/v1/chat/completions", nil, map[string]any{
			"model": model, "messages": []any{map[string]any{"role": "user", "content": "Reply exactly: PROTOCOL_OK"}}, "max_tokens": 24,
		})
	}
	ev := detectionEvidence{Kind: "protocol_probe", Label: protocol + " 最小推理", Expected: "HTTP 2xx 且包含模型输出", HTTPStatus: result.StatusCode, DurationMS: result.Duration.Milliseconds()}
	if err != nil {
		ev.Actual = target.redactText(err.Error(), 240)
		return false, ev
	}
	ev.ResponseExcerpt = target.redactText(string(result.Body), 400)
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		ev.Actual = fmt.Sprintf("HTTP %d", result.StatusCode)
		return false, ev
	}
	text := extractProtocolText(protocol, result.Body)
	if strings.TrimSpace(text) == "" {
		ev.Actual = "HTTP 2xx，但未识别到文本输出"
		return false, ev
	}
	ev.Actual = "HTTP 2xx 且响应结构可解析"
	return true, ev
}

func runProtocolDetection(ctx context.Context, target *detectionTarget, protocol, model, mode string) []detectionProbeResult {
	switch protocol {
	case detectionProtocolAnthropic:
		return runAnthropicDetection(ctx, target, model, mode)
	case detectionProtocolGemini:
		return runGeminiDetection(ctx, target, model, mode)
	case detectionProtocolAzureOpenAI:
		return runAzureDetection(ctx, target, model, mode)
	case detectionProtocolBedrockRuntime, detectionProtocolBedrockMantle:
		return runBedrockDetection(ctx, target, model, mode, protocol)
	case detectionProtocolAnthropicCompat:
		return runAnthropicDetection(ctx, target, model, mode)
	case detectionProtocolOpenAICompat:
		return runOpenAIDetection(ctx, target, model, mode)
	default:
		return runOpenAIDetection(ctx, target, model, mode)
	}
}

func detectionID(prefix string) string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}

func detectionExcerpt(body []byte, apiKey string, max int) string {
	return sanitizeDetectionText(string(body), apiKey, max)
}

func sanitizeDetectionText(value, apiKey string, max int) string {
	return sanitizeDetectionTextWithSecrets(value, max, apiKey)
}

func sanitizeDetectionTextWithSecrets(value string, max int, secrets ...string) string {
	for _, secret := range secrets {
		secret = strings.TrimSpace(secret)
		if secret == "" {
			continue
		}
		value = strings.ReplaceAll(value, secret, "[REDACTED]")
		value = strings.ReplaceAll(value, "Bearer "+secret, "Bearer [REDACTED]")
	}
	value = strings.TrimSpace(value)
	if max > 0 && len(value) > max {
		value = value[:max] + "…"
	}
	return value
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func detectionFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func extractProtocolText(protocol string, body []byte) string {
	switch protocol {
	case detectionProtocolAnthropic, detectionProtocolBedrockRuntime:
		return extractAnthropicText(body)
	case detectionProtocolGemini:
		return extractGeminiText(body)
	default:
		return extractOpenAIText(body)
	}
}

func parseJSONMap(body []byte) map[string]any {
	var root map[string]any
	if json.Unmarshal(body, &root) != nil {
		return nil
	}
	return root
}

func numberValue(value any) int64 {
	switch v := value.(type) {
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case json.Number:
		n, _ := v.Int64()
		return n
	default:
		return 0
	}
}

func mapValue(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func sliceValue(value any) []any {
	s, _ := value.([]any)
	return s
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
