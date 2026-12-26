package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// A zero claim may commit even if its later best-effort usage log is lost.
// Record it under the reservation row lock, in the same transaction as dedup.
// An identical retry must not move the review clock. Different claims for one
// reservation are ambiguous and must not replace the first event.
func recordHoldReviews(ctx context.Context, tx *sql.Tx, uid int64, cmds []*service.UsageBillingCommand) error {
	type event struct {
		*service.UsageHoldReview
		Key         int64  `json:"key"`
		Account     int64  `json:"account"`
		Request     string `json:"request"`
		Fingerprint string `json:"fingerprint"`
	}
	events := make([]event, 0, len(cmds))
	for _, c := range cmds {
		if c.UserID != uid || c.APIKeyID <= 0 || c.BalanceReservationID != "" || c.DeferredVideoSettlement || c.BalanceCost != 0 || c.SubscriptionCost != 0 || c.ReviewHold.ID == "" {
			return errors.New("invalid hold review event")
		}
		events = append(events, event{c.ReviewHold, c.APIKeyID, c.AccountID, c.RequestID, c.RequestFingerprint})
	}
	data, err := json.Marshal(events)
	if err != nil {
		return err
	}
	var n int
	err = tx.QueryRowContext(ctx, `WITH input AS MATERIALIZED (
        SELECT (v->>'id')::uuid AS id,v AS event FROM jsonb_array_elements($2::jsonb) v
    ), locked AS MATERIALIZED (
        SELECT h.reservation_id,i.event,h.review_event FROM billing_balance_reservations h JOIN input i ON i.id=h.reservation_id
        WHERE h.user_id=$1 AND h.deferred_request_id IS NULL AND (h.hold_origin->>'key' IS NULL OR h.hold_origin->>'key'=i.event->>'key')
        ORDER BY h.reservation_id FOR UPDATE OF h
    ), updated AS (
        UPDATE billing_balance_reservations h SET review_event=l.event || jsonb_build_object('at',clock_timestamp())
        FROM locked l WHERE h.user_id=$1 AND h.reservation_id=l.reservation_id AND l.review_event IS NULL RETURNING h.reservation_id
    ) SELECT (SELECT count(*) FROM updated)+(SELECT count(*) FROM locked WHERE review_event-'at'=event)`, uid, string(data)).Scan(&n)
	if err != nil {
		return err
	}
	if n != len(cmds) {
		return errors.New("hold review identity missing or changed")
	}
	return nil
}

// A late observer must never recreate a settled hold or touch the wallet. It
// can only annotate the matching still-active reservation, at most once.
func (r *userRepository) RecordUnsettledHTTP(ctx context.Context, uid int64, id string, result service.HoldHTTPReturn) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = r.sql.ExecContext(ctx, `UPDATE billing_balance_reservations
      SET hold_origin=jsonb_set(hold_origin,'{terminal}',$3::jsonb || jsonb_build_object('at',clock_timestamp()))
      WHERE user_id=$1 AND reservation_id=$2 AND hold_origin IS NOT NULL AND NOT (hold_origin ? 'terminal')
      AND deferred_request_id IS NULL`, uid, id, string(raw))
	return err
}

// Both the UUID guard (323) and the stable-key guard (329) abort the money
// transaction. Count at the database boundary, including worker retries.
func observeHoldSettlementFailure(err error) {
	var pg *pq.Error
	if errors.As(err, &pg) && (pg.Constraint == "billing_hold_waived_claim" || (pg.Code == "P0001" && pg.Message == "settlement blocked by platform waiver")) {
		service.ObserveBlockedHoldSettlement()
	}
}
