package service

import (
	"context"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/tidwall/gjson"
)

// doAnthropicInference is the boundary for each Messages HTTP attempt, including
// compatibility conversions, account switches and in-service retries. Never
// clear the general dispatch bit: other providers or billing may own it.
func (s *GatewayService) doAnthropicInference(ctx context.Context, req *http.Request, proxyURL string, account *Account, profile *tlsfingerprint.Profile) (*http.Response, error) {
	hold := InflightReservationFromContext(ctx)
	if hold.IsDurableBalance() {
		hold.unknownAttempts.Add(1) // before I/O, even on panic or transport error
	}
	resp, err := s.httpUpstream.DoWithTLS(req, proxyURL, account.ID, account.Concurrency, profile)
	if !hold.IsDurableBalance() || err != nil || resp == nil || resp.Body == nil ||
		(resp.StatusCode != http.StatusServiceUnavailable && resp.StatusCode != 529) ||
		account.Platform != PlatformAnthropic || account.ID <= 0 || s.cfg == nil ||
		!s.trustsAnthropicRejection(req, account.ID) {
		return resp, err
	}
	media, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	requestID := strings.TrimSpace(resp.Header.Get("Request-Id"))
	if requestID == "" {
		requestID = strings.TrimSpace(resp.Header.Get("X-Request-Id"))
	}
	if parseErr != nil || media != "application/json" || requestID == "" ||
		resp.ContentLength > maxRejectionBytes || (resp.Request != nil && resp.Request.Response != nil) {
		return resp, err
	}
	// Observe the original body only, never a gateway-generated error, a log
	// excerpt, or a reread of buffered bytes. No additional reads or drains.
	resp.Body = &overloadEvidenceBody{
		ReadCloser: resp.Body, hold: hold, length: resp.ContentLength, accountID: account.ID,
		status: resp.StatusCode, requestID: requestID,
	}
	return resp, err
}

// Match the final target, never user-supplied model/group names, a host suffix
// or the configured base URL. A reverse proxy may serve unrelated providers.
func (s *GatewayService) trustsAnthropicRejection(req *http.Request, accountID int64) bool {
	policy := s.cfg.Billing.InflightReservation
	if slices.Contains(policy.TrustedAnthropicOverloadAccountIDs, accountID) {
		return true
	}
	if req == nil || req.URL == nil || req.Method != http.MethodPost || req.URL.Scheme != "https" || req.URL.User != nil || (req.Host != "" && req.Host != req.URL.Host) {
		return false
	}
	// Classic messages adds this fixed transport flag. Do not strip any
	// routing parameters, including proxy selection or a second beta key.
	target := *req.URL
	if target.RawQuery == "beta=true" {
		target.RawQuery = ""
	}
	return len(policy.TrustedAnthropicOverloadEndpoints) > 0 && slices.Contains(policy.TrustedAnthropicOverloadEndpoints, target.String())
}

const maxRejectionBytes = 8192

type overloadEvidenceBody struct {
	io.ReadCloser
	hold              *InflightReservation
	requestID         string
	length, accountID int64
	status            int
	data              []byte
}

func (b *overloadEvidenceBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.hold == nil {
		return n, err
	}
	if len(b.data)+n > maxRejectionBytes || (err != nil && err != io.EOF) {
		b.hold = nil
		return n, err
	}
	b.data = append(b.data, p[:n]...)
	if err == io.EOF {
		h := b.hold
		b.hold = nil // repeated EOF cannot confirm another attempt
		if (b.length <= 0 || b.length == int64(len(b.data))) && isAnthropicOverloadRejection(b.data, b.requestID) {
			// Publish the correlation before retiring this unknown attempt.
			// Oversize or unrepresentable IDs cannot establish a safe release.
			if len(b.requestID) > 255 || !utf8.ValidString(b.requestID) || strings.ContainsRune(b.requestID, 0) {
				return n, err
			}
			h.proofMu.Lock()
			h.proofKeys.Attempts = append(h.proofKeys.Attempts, HoldProofAttempt{AccountID: b.accountID, RequestID: b.requestID})
			h.proofMu.Unlock()
			h.confirmedRejections.Add(1)
			h.unknownAttempts.Add(-1)
			logger.LegacyPrintf("service.billing_cache", "confirmed non-billable overload (reservation_id=%s account_id=%d status=%d)", h.requestID, b.accountID, b.status)
		}
	}
	return n, err
}

// A strict allowlist rejects duplicate keys, usage (even zero), generated
// content, nested causes, unknown extensions, malformed or partial data.
func isAnthropicOverloadRejection(body []byte, requestID string) bool {
	if !utf8.Valid(body) || !gjson.ValidBytes(body) {
		return false
	}
	root := gjson.ParseBytes(body)
	detail := root.Get("error")
	if !root.IsObject() || !detail.IsObject() || root.Get("type").Str != "error" || detail.Get("type").Str != "overloaded_error" || strings.TrimSpace(detail.Get("message").Str) == "" {
		return false
	}
	fields := 2
	if id := root.Get("request_id"); id.Exists() {
		if id.Str == "" || id.Str != requestID {
			return false
		}
		fields++
	}
	return overloadFieldCount(root) == fields && overloadFieldCount(detail) == 2
}

func overloadFieldCount(obj gjson.Result) int {
	n := 0
	obj.ForEach(func(_, _ gjson.Result) bool { n++; return true })
	return n
}
