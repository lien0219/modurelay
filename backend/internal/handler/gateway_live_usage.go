package handler

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	"github.com/gin-gonic/gin"
)

// Scope only synchronous inference requests. Async submissions, polling,
// resource management and discovery do not represent an active generation.
// Live/WebRTC and Grok realtime use independent session protocols and are not
// scoped here: their controller/observer sockets are not individual requests.
func scopeGatewayLiveUsage(c *gin.Context, counter *liveusage.Counter) func() {
	path := strings.TrimRight(c.Request.URL.Path, "/")
	if c.Request.Method == http.MethodGet && strings.HasSuffix(path, "/responses") {
		ctx, finish := liveusage.WithSession(c.Request.Context(), counter)
		c.Request = c.Request.WithContext(ctx)
		return finish
	}
	if c.Request.Method == http.MethodPost && isLiveUsageInferencePath(path) {
		ctx, finish := liveusage.WithRequest(c.Request.Context(), counter)
		c.Request = c.Request.WithContext(ctx)
		return finish
	}
	return func() {}
}

func isLiveUsageInferencePath(path string) bool {
	for _, suffix := range []string{
		"/messages", "/systemone", "/responses", "/responses/compact", "/chat/completions",
		"/embeddings", "/images/generations", "/images/edits",
		"/tts", "/stt", "/alpha/search", "/web_search", "/x_search",
		":generateContent", ":streamGenerateContent", ":embedContent", ":batchEmbedContents",
	} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}
