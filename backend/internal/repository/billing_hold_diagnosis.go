package repository

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/shopspring/decimal"
)

// Admin-only enrichment. Never join a reservation to a bill by amount/time.
// Probe the indexed identifiers for the selected page, NOT a whole usage table.
// Two candidates of one kind already veto a decision; bound the private snapshot.
// Reused client IDs are vetoes even if a sibling is on a different page.
// Restrict the aggregate to selected wallets and avoid a scan per hold.
const holdOriginFields = `picked_hold.hold_origin,picked_hold.review_event,`
const holdIdentitySQL = `
LEFT JOIN LATERAL modurelay_hold_system_identity(h.user_id,CASE WHEN h.created_at<$2 THEN h.gateway_request_id END) sys ON true
CROSS JOIN LATERAL (SELECT ARRAY['client:'||NULLIF(trim(e.client_request_id),''),'local:'||h.gateway_request_id,h.gateway_request_id,
   'client:'||(h.hold_origin->>'client'),'client:'||sys.client,h.review_event->>'request'] || a.ids AS ids,
   coalesce(h.hold_origin->>'client',nullif(trim(e.client_request_id),''),sys.client) AS cid) keys`

const holdEvidenceSQL = `
LEFT JOIN LATERAL (
 SELECT jsonb_agg(candidate ORDER BY candidate::text) AS facts,
        max((candidate->>'at')::timestamptz) AS latest FROM (
   (SELECT jsonb_build_object('source','usage','uid',l.user_id,'key',l.api_key_id,'req',l.request_id,'at',l.created_at,
      'id',l.id,'model',l.model,'actual',l.actual_cost::text,'total',l.total_cost::text,'rate',l.rate_multiplier::text,
      'empty',l.billing_type=0 AND l.subscription_id IS NULL AND l.input_tokens=0 AND l.output_tokens=0 AND l.cache_read_tokens=0 AND l.cache_creation_tokens=0
         AND l.cache_creation_5m_tokens=0 AND l.cache_creation_1h_tokens=0 AND l.cache_creation_30m_tokens=0 AND l.cache_creation_12h_tokens=0
         AND l.image_input_tokens=0 AND l.image_output_tokens=0 AND l.image_count=0 AND l.video_count=0,
      'upstream',l.upstream_request_id,'account',l.account_id) AS candidate
    FROM usage_logs l WHERE (l.request_id=ANY(keys.ids) OR l.upstream_request_id=ANY(a.ids))
      AND (l.user_id=h.user_id OR l.api_key_id IN (e.api_key_id,(h.hold_origin->>'key')::bigint,sys.api_key)) LIMIT 2)
   UNION ALL
   (SELECT jsonb_build_object('source','live','uid',d.observation_user_id,'key',d.api_key_id,'req',d.request_id,'at',d.created_at,
      'balance',d.balance_cost::text,'subscription',d.subscription_cost::text,'expected',d.expected_usage_cost::text,
      'fp',d.request_fingerprint,'operation',d.observation_operation)
    FROM usage_billing_dedup d WHERE d.request_id=ANY(keys.ids) AND
       (d.observation_user_id IS NULL OR d.observation_user_id=h.user_id OR d.api_key_id IN (e.api_key_id,(h.hold_origin->>'key')::bigint,sys.api_key)) LIMIT 2)
   UNION ALL
   (SELECT jsonb_build_object('source','archive','uid',d.observation_user_id,'key',d.api_key_id,'req',d.request_id,'at',d.created_at,
      'balance',d.balance_cost::text,'subscription',d.subscription_cost::text,'expected',d.expected_usage_cost::text,
      'fp',d.request_fingerprint,'operation',d.observation_operation)
    FROM usage_billing_dedup_archive d WHERE d.request_id=ANY(keys.ids) AND
       (d.observation_user_id IS NULL OR d.observation_user_id=h.user_id OR d.api_key_id IN (e.api_key_id,(h.hold_origin->>'key')::bigint,sys.api_key)) LIMIT 2)
   UNION ALL
   (SELECT jsonb_build_object('source','intent','uid',i.user_id,'key',i.api_key_id,'req',i.request_id,'at',i.created_at,
      'state',i.state,'operation',i.operation,'fp',i.request_fingerprint,'rid',coalesce(nullif(i.payload->>'BalanceReservationID',''),i.payload#>>'{ReviewHold,id}'))
    -- Do not OR the JSON probes with request_id under LIMIT. PostgreSQL can
    -- choose a sequential scan per hold. Fetch indexed IDs independently,
    -- deduplicate identical direct/indirect hits, then read only those rows.
    FROM ops_billing_intents i WHERE i.id=ANY(ARRAY(
       SELECT x.id FROM ops_billing_intents x WHERE NULLIF(x.payload->>'BalanceReservationID','')=h.reservation_id::text
       UNION ALL SELECT x.id FROM ops_billing_intents x WHERE x.payload#>>'{ReviewHold,id}'=h.reservation_id::text
       UNION ALL SELECT x.id FROM ops_billing_intents x WHERE x.request_id=ANY(keys.ids)
         AND (x.user_id=h.user_id OR x.api_key_id IN (e.api_key_id,(h.hold_origin->>'key')::bigint,sys.api_key))
    )) LIMIT 2)
 ) candidates WHERE h.created_at<$2
) bills ON true`

// All three review digests include these private facts. Expire uncommitted
// snapshots issued before usage retirement was protected, not audit receipts.
const holdFactsSQL = `jsonb_build_object('retention_version',336,'origin',h.hold_origin,'event',h.review_event,'facts',bills.facts,
 'same',h.same_id,'errors',coalesce(e.matches,0),'clients',sys.clients,'client',sys.client,'key_count',sys.key_count,'system_key',sys.api_key,'paired',sys.paired,
 'wallet_deferred',EXISTS (SELECT 1 FROM billing_balance_reservations wh WHERE wh.user_id=h.user_id AND wh.deferred_request_id IS NOT NULL),
 'retained',EXISTS (SELECT 1 FROM billing_hold_retained_evidence x WHERE x.user_id=h.user_id AND x.reservation_id=h.reservation_id)
    OR modurelay_hold_retired_key(h.user_id,h.created_at,keys.ids,a.ids),
 'reused',modurelay_hold_client_reused(h.user_id,h.gateway_request_id,h.reservation_id,keys.cid),
 'ops_count',jsonb_array_length(` + opsAttemptListSQL + `),
 'bad_attempts',(e.upstream_errors IS NOT NULL AND jsonb_typeof(e.upstream_errors)<>'array') OR EXISTS (
   SELECT 1 FROM jsonb_array_elements(` + opsAttemptListSQL + `) item
   WHERE jsonb_typeof(item)<>'object' OR coalesce(item->>'dropped_earlier_attempts','0')<>'0'),
 'other_job',EXISTS (SELECT 1 FROM billing_usage_settlement_jobs k WHERE k.user_id=h.user_id AND k.request_id=ANY(keys.ids)),
 'old',(bills.latest IS NULL OR bills.latest<now()-interval '24 hours') AND h.created_at<now()-interval '24 hours' AND (e.id IS NULL OR e.created_at<now()-interval '24 hours')
       AND (h.hold_origin->'terminal' IS NULL OR (h.hold_origin#>>'{terminal,at}')::timestamptz<now()-interval '24 hours')
       AND (h.review_event IS NULL OR (h.review_event->>'at')::timestamptz<now()-interval '24 hours'))`

type holdFact struct {
	Source, Req, Model, Actual, Total, Rate, Upstream          string
	Balance, Subscription, Expected, FP, Operation, State, RID string
	UID, Key, Account                                          int64
	Empty                                                      bool
	At                                                         time.Time
}
type holdFacts struct {
	Paired         bool
	Reused         bool
	Retained       bool
	WalletDeferred bool `json:"wallet_deferred"`
	Origin         admissionOrigin
	Event          *struct {
		Key                             int64
		ID, Request, Fingerprint, Cause string
		At                              time.Time
	}
	Facts                 []holdFact
	Same, Errors, Clients int64
	Client                string
	KeyCount              int64 `json:"key_count"`
	SystemKey             int64 `json:"system_key"`
	BadAttempts           bool  `json:"bad_attempts"`
	OpsCount              int   `json:"ops_count"`
	OtherJob              bool  `json:"other_job"`
	Old                   bool
}

// Negative/unknown/NaN and missing amounts must never count as zero evidence.
func zeroHoldAmounts(values ...string) bool {
	for _, v := range values {
		d, err := decimal.NewFromString(v)
		if err != nil || !d.IsZero() {
			return false
		}
	}
	return true
}

func (f holdFacts) classify(r *holdReviewRecord, d *service.HoldDiagnosis, client string) string {
	var usage, claim, intent *holdFact
	var request string
	for i := range f.Facts {
		v := &f.Facts[i]
		// A UUID-only intent is a strong veto, not an inferred key binding.
		if v.Source == "intent" && v.RID == r.ReservationID && v.UID == r.UserID && r.APIKeyID == 0 && len(f.Facts) == 1 {
			d.IntentState = v.State
			switch v.State {
			case "failed":
				return "billing_failed"
			case "pending":
				return "billing_pending"
			}
			return "billing_incomplete"
		}
		if v.UID != r.UserID || v.Key != r.APIKeyID || v.Key <= 0 || v.Req == "" || (request != "" && request != v.Req) || v.At.Before(*r.CreatedAt) {
			return "billing_conflict"
		}
		request = v.Req
		switch v.Source {
		case "usage":
			if usage != nil {
				return "billing_conflict"
			}
			usage = v
		case "live", "archive":
			if claim != nil {
				return "billing_conflict"
			}
			claim = v
		case "intent":
			if intent != nil || (v.RID != "" && v.RID != r.ReservationID) {
				return "billing_conflict"
			}
			intent = v
		default:
			return "billing_conflict"
		}
	}
	if usage != nil {
		d.Model = usage.Model
		d.UsageCost = usage.Actual
	}
	if intent != nil {
		d.IntentState = intent.State
	}
	if claim != nil {
		d.BalanceCost = claim.Balance
		d.SubscriptionCost = claim.Subscription
	}
	if intent != nil && claim != nil && (claim.FP != intent.FP || intent.Operation != "usage" || claim.Operation != "usage") {
		return "billing_conflict"
	}
	if claim != nil {
		if delta, err := decimal.NewFromString(claim.Balance); err == nil && delta.IsPositive() {
			return "balance_charged"
		}
		if delta, err := decimal.NewFromString(claim.Subscription); err == nil && delta.IsPositive() {
			return "subscription_charged"
		}
	}
	if intent != nil && intent.State != "committed" {
		if intent.State == "failed" {
			return "billing_failed"
		}
		return "billing_pending"
	}
	if f.Event != nil {
		if f.Event.Cause == "pricing_missing" {
			return "pricing_missing"
		}
		if f.Event.Cause != "zero_usage" {
			return "usage_without_charge"
		}
	}
	if usage != nil && (!usage.Empty || !zeroHoldAmounts(usage.Total, usage.Actual)) {
		return "usage_without_charge"
	}
	if usage == nil || claim == nil || intent == nil || claim.FP == "" || !zeroHoldAmounts(claim.Expected, claim.Balance, claim.Subscription) {
		return "billing_incomplete"
	}
	rate, err := decimal.NewFromString(usage.Rate)
	if err != nil || !rate.IsPositive() {
		return "rate_review"
	}
	if f.Event != nil {
		if f.Event.ID != r.ReservationID || (client != "" && request != "client:"+client) || f.Event.Key != r.APIKeyID || f.Event.Request != request || f.Event.Fingerprint != claim.FP || f.Event.At.Before(*r.CreatedAt) {
			return "billing_conflict"
		}
	} else if client == "" || request != "client:"+client {
		return "billing_conflict"
	}
	if usage.Upstream != "" && !r.hasAttempt(usage.Account, usage.Upstream) {
		return "unlinked_attempt"
	}
	return "zero_usage"
}

type holdReviewAttempt struct {
	Account string `json:"account_id"`
	ID      string `json:"request_id"`
	Status  string `json:"status"`
}

func (a holdReviewAttempt) attributableFailure() bool {
	account, accountErr := strconv.ParseInt(a.Account, 10, 64)
	status, statusErr := strconv.Atoi(a.Status)
	return accountErr == nil && account > 0 && strings.TrimSpace(a.ID) != "" && len(a.ID) <= 255 && statusErr == nil && status >= 400 && status <= 599
}

// Compare the complete ordered Ops history, not just membership of an ID.
// The projection can append a direct billing event, which is not an Ops retry.
func (r *holdReviewRecord) terminalVeto(terminal *service.HoldHTTPReturn, opsCount int) string {
	if r.Status != terminal.Status || len(terminal.Attempts) != opsCount {
		return "attempt_conflict"
	}
	var attempts []holdReviewAttempt
	if json.Unmarshal(r.Attempts, &attempts) != nil || len(attempts) < opsCount {
		return "incomplete_history"
	}
	reason := ""
	for i, observed := range terminal.Attempts {
		a := attempts[i]
		if a.Account != strconv.FormatInt(observed.AccountID, 10) || a.ID != observed.UpstreamID || a.Status != strconv.Itoa(observed.Status) || (observed.Status > 0 && observed.Status < 400) {
			return "attempt_conflict"
		}
		// Both sources can agree on a failure but lack the provider ID.
		// This is not a contradictory outcome and still cannot grant release.
		if !a.attributableFailure() {
			reason = "incomplete_history"
		}
	}
	return reason
}

func (r *holdReviewRecord) hasAttempt(account int64, id string) bool {
	var attempts []holdReviewAttempt
	if json.Unmarshal(r.Attempts, &attempts) != nil {
		return false
	}
	for _, v := range attempts {
		if v.Account == strconv.FormatInt(account, 10) && v.ID == id {
			return true
		}
	}
	return false
}

// The ordinary proof/waiver flows never accept this snapshot. In particular,
// missing Ops and a local zero do NOT prove that a provider did not bill.
func (r *holdReviewRecord) diagnose(raw []byte, blocked, managed, failed bool, upstream int, phase string) error {
	var f holdFacts
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	// Pre-migration CLI output has no trusted enrichment.
	if f.Same == 0 || r.CreatedAt == nil {
		return nil
	}
	d := &service.HoldDiagnosis{Model: f.Origin.Model, Route: f.Origin.Route, UpstreamStatus: upstream}
	r.Diagnosis = d
	if f.Origin.Key > 0 {
		d.Source = "admission"
	} else if r.ErrorID > 0 {
		d.Source = "ops_log"
	} else if f.Clients > 0 {
		d.Source = "system_log"
	}
	switch r.Disposition {
	case "ambiguous_request", "billing_evidence", "local_review", "upstream_review", "unsupported", "incomplete_history":
	default:
		return nil // primary veto (including recent, job and deferred)
	}
	if managed {
		r.Disposition = "recovery_managed"
		return nil
	}
	if f.OtherJob {
		r.Disposition = "settlement_job"
		return nil
	}
	client := strings.TrimSpace(r.clientID)
	invalid := func(reason string) error { r.Disposition = "ambiguous_request"; d.Reason = reason; return nil }
	switch {
	case f.Retained:
		return invalid("retained_evidence")
	case f.BadAttempts:
		// Do not fall back to ordinary failed-request waivers when an
		// earlier attempt was dropped, or the history was not an array.
		return invalid("incomplete_history")
	case r.GatewayRequestID == "":
		return invalid("gateway_missing")
	case f.Same != 1:
		return invalid("gateway_duplicate")
	case f.Errors > 1:
		return invalid("ops_duplicate")
	case f.Errors == 1 && r.APIKeyID <= 0:
		return invalid("key_missing")
	case f.Errors == 1 && r.Disposition == "ambiguous_request":
		return invalid("ops_time")
	case f.Reused || f.Clients > 1 || f.KeyCount > 1:
		return invalid("correlation_conflict")
	}
	for _, cid := range []string{f.Origin.Client, f.Client} {
		if cid != "" {
			if client != "" && client != cid {
				return invalid("correlation_conflict")
			}
			client = cid
		}
	}
	for _, key := range []int64{f.Origin.Key, f.SystemKey} {
		if key > 0 {
			if r.APIKeyID > 0 && r.APIKeyID != key {
				return invalid("correlation_conflict")
			}
			r.APIKeyID = key
		}
	}
	// Only preserve established billing identities. Gateway IDs can be chosen
	// by the caller; never block future debits by gateway ID, time or amount.
	if r.APIKeyID > 0 && client != "" && ((f.Origin.Key == r.APIKeyID && f.Origin.Client == client) || strings.TrimSpace(r.clientID) == client || (f.Paired && f.SystemKey == r.APIKeyID)) {
		r.SettlementKey = "client:" + client
	}
	if terminal := f.Origin.Terminal; terminal != nil {
		d.WireStatus = terminal.Status
		if terminal.Incomplete {
			return invalid("incomplete_history")
		}
		if terminal.HandedOff && f.Event == nil && len(f.Facts) == 0 {
			return invalid("handoff_unknown")
		}
		if r.ErrorID != 0 {
			if reason := r.terminalVeto(terminal, f.OpsCount); reason != "" {
				return invalid(reason)
			}
		}
	}
	if r.ErrorID == 0 {
		d.Reason = "missing_ops"
		if client != "" {
			d.Reason = "trace_only"
		}
	}
	if f.Origin.TrackedHTTP && f.Origin.Terminal == nil && f.Event == nil && len(f.Facts) == 0 && f.Errors == 0 {
		return invalid("handoff_unknown")
	}
	// A weak system-log association can veto, but can never authorize a
	// non-consumption review. Do not silently discard older or duplicate bills.
	if len(f.Facts) > 0 || f.Event != nil || r.Disposition == "billing_evidence" {
		r.Disposition = "billing_evidence"
		d.Reason = f.classify(r, d, client)
		if d.Reason != "zero_usage" {
			return nil
		}
	}
	// As in the recovery guard, a partial system trace may veto a release
	// but must not supply a client/key pair assembled from separate records.
	// Preserve a stronger billing diagnosis above if a posting was found.
	if f.Errors == 0 && f.Origin.Key <= 0 && (f.Clients > 0 || f.KeyCount > 0) && !f.Paired {
		d.Barrier = "incomplete_history"
		return nil
	}
	if r.ConflictReason != "" || (r.ProviderCheck != "" && r.ProviderCheck != "provider_unbilled") {
		return nil
	}
	if r.Disposition == "unsupported" || f.Origin.Route == "websocket" || f.Origin.Route == "fixed_charge" {
		return nil
	}
	route := r.Path
	if r.ErrorID == 0 {
		route = f.Origin.Route
	}
	if (r.ErrorID != 0 || route != "") && route != "/v1/responses" && route != "/v1/chat/completions" && route != "/v1/messages" {
		return nil
	}
	// Wire 200 alone is never a failure. Only a recorded, attributable
	// upstream failure can be escalated for an explicit platform loss.
	wireFailure := false
	if r.Status == 200 && upstream >= 500 && upstream <= 599 && phase == "upstream" {
		var attempts []holdReviewAttempt
		if err := json.Unmarshal(r.Attempts, &attempts); err != nil {
			return err
		}
		wireFailure = len(attempts) > 0 && attempts[len(attempts)-1].Status == strconv.Itoa(upstream)
		for _, v := range attempts {
			if !v.attributableFailure() {
				wireFailure = false
			}
		}
	}
	if terminal := f.Origin.Terminal; terminal != nil && f.Errors == 0 {
		// Failed attempts may precede a successful retry or partial delivery.
		// Without an independent Ops failure, a wire success is never an
		// orphan, even if every earlier failure carried a valid request ID.
		if terminal.Status < 400 || terminal.Status > 599 {
			d.Barrier = "handoff_unknown"
			return nil
		}
		for _, a := range terminal.Attempts {
			if a.Status < 400 || a.Status > 599 || a.AccountID <= 0 || strings.TrimSpace(a.UpstreamID) == "" || len(a.UpstreamID) > 255 {
				return invalid("incomplete_history")
			}
		}
	}
	kind := ""
	switch {
	case d.Reason == "zero_usage" && (failed || wireFailure || (f.Errors == 0 && f.Event != nil)):
		kind = "zero_usage"
	case f.Errors == 0 && r.Disposition == "ambiguous_request":
		kind = "orphan"
	case wireFailure && r.Disposition == "incomplete_history":
		kind = "upstream_uncertain"
		d.Reason = kind
	default:
		return nil
	}
	if !f.Old {
		d.Barrier = "exception_young"
		return nil
	}
	if blocked || f.WalletDeferred {
		d.Barrier = "wallet_busy"
		return nil
	}
	r.ExceptionKind = kind
	var err error
	r.ExceptionSnapshot, err = reviewDigest([]any{"exception_v1", r.HoldBatchRow, r.clientID, r.loggedAt, phase, string(raw)})
	return err
}
