// Command balance-holds inspects one wallet. It does not start the server,
// run migrations, invoke a provider, or replay usage. See deploy/billing-holds.md.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var proof repository.BalanceHoldProof
	flag.Int64Var(&proof.UserID, "user-id", 0, "required single user ID")
	before := flag.String("before", "", "required RFC3339 cutoff (exclusive); age alone never authorizes a release")
	apply := flag.Bool("apply", false, "release ONE independently reviewed hold (default: read only)")
	drained := flag.Bool("confirm-drained", false, "confirm all producers, requests and settlement for the wallet have stopped")
	id := flag.String("reservation-id", "", "exact reviewed hold UUID")
	flag.StringVar(&proof.Snapshot, "snapshot", "", "review_snapshot from the current read-only report")
	flag.StringVar(&proof.GatewayRequestID, "gateway-request-id", "", "exact gateway request ID")
	flag.StringVar(&proof.AmountUSD, "amount-usd", "", "exact 8-decimal amount from report")
	flag.Int64Var(&proof.ErrorID, "error-id", 0, "matching Ops error ID")
	flag.StringVar(&proof.Reviewer, "reviewer", "", "operator identifier")
	flag.StringVar(&proof.Kind, "evidence-kind", "", "confirmed_not_sent or provider_confirmed_unbilled")
	flag.StringVar(&proof.Reference, "evidence-ref", "", "unique external approval covering every attempt; never supply a token or raw log")
	flag.Parse()
	cutoff, err := time.Parse(time.RFC3339, *before)
	if err != nil || proof.UserID <= 0 || flag.NArg() != 0 {
		return errors.New("require -user-id and -before RFC3339; no positional arguments")
	}
	proof.Before = cutoff
	if *apply {
		if !*drained {
			return errors.New("manual recovery requires -confirm-drained")
		}
		proof.ReservationID, err = uuid.Parse(*id)
		if err != nil {
			return errors.New("require a single -reservation-id")
		}
	}
	dsn := os.Getenv("MODURELAY_HOLD_REVIEW_DSN")
	if dsn == "" {
		return errors.New("set MODURELAY_HOLD_REVIEW_DSN explicitly")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		return errors.New("cannot connect to review database")
	}
	if !*apply {
		report, err := repository.InspectBalanceHolds(ctx, db, proof.UserID, cutoff)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if err = repository.ReleaseReviewedBalanceHold(ctx, db, proof); err != nil {
		return fmt.Errorf("release not confirmed; check audit before retrying: %w", err)
	}
	fmt.Printf("released user_id=%d reservation_id=%s amount_usd=%s\n", proof.UserID, proof.ReservationID, proof.AmountUSD)
	return nil
}
