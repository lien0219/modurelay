// Command hold-operations accepts normalized provider statements on stdin or
// exports a reconciliation report or archives one bounded chunk. None of
// these commands can release active funds.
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
	op := flag.String("operation", "", "statement, reconcile, late, archive, status, pause, resume, recovery-status, recovery-pause or recovery-resume")
	uid := flag.Int64("user-id", 0, "one wallet for maintenance status, pause or resume")
	lease := flag.String("lease", "", "exact active operation UUID for resume or recovery-resume")
	account := flag.Int64("account-id", 0, "exact upstream account ID for statement")
	cutoff := flag.String("before", "", "exclusive RFC3339 archive cutoff, minimum retention 90 days")
	apply := flag.Bool("apply", false, "commit changes; default validates only")
	flag.Parse()
	var valid bool
	var leaseID uuid.UUID
	maintenance := *op == "pause" || *op == "resume" || *op == "status"
	recovery := *op == "recovery-pause" || *op == "recovery-resume" || *op == "recovery-status"
	if !maintenance && (*uid != 0 || (!recovery && *lease != "")) {
		return errors.New("wallet options only valid in maintenance mode")
	}
	switch *op {
	case "status", "pause", "resume", "recovery-status", "recovery-pause", "recovery-resume":
		valid = (*uid > 0 || recovery) && *account == 0 && *cutoff == "" && ((*op != "status" && *op != "recovery-status") || !*apply)
		if *op == "resume" || *op == "recovery-resume" {
			var err error
			leaseID, err = uuid.Parse(*lease)
			valid = valid && err == nil && leaseID != uuid.Nil && leaseID.String() == *lease
		} else {
			valid = valid && *lease == ""
		}
		if (*op == "pause" || *op == "recovery-pause") && *apply {
			leaseID = uuid.New()
		}
	case "statement":
		valid = *account > 0 && *cutoff == ""
	case "archive":
		valid = *account == 0 && *cutoff != ""
	case "reconcile", "late":
		valid = !*apply && *account == 0 && *cutoff == ""
	}
	if flag.NArg() != 0 || !valid {
		return errors.New("specify -operation recovery-status|recovery-pause|recovery-resume or status|pause|resume -user-id N (resume requires -lease UUID), -operation statement -account-id N, -operation reconcile, -operation late, or -operation archive -before RFC3339")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var db *sql.DB
	if *op != "statement" || *apply {
		dsn := os.Getenv("MODURELAY_HOLD_OPERATIONS_DSN")
		if dsn == "" {
			return errors.New("set MODURELAY_HOLD_OPERATIONS_DSN for this operation")
		}
		var err error
		db, err = sql.Open("postgres", dsn)
		if err != nil {
			return errors.New("invalid operations database configuration")
		}
		defer func() { _ = db.Close() }()
		db.SetMaxOpenConns(1)
		if err = db.PingContext(ctx); err != nil {
			return errors.New("cannot connect to operations database")
		}
	}
	if recovery {
		action := *op
		if !*apply {
			action = "recovery-status"
			leaseID = uuid.Nil
		}
		result, err := repository.HoldRecoveryControl(ctx, db, action, leaseID)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"applied": *apply, "status": result})
	}
	if maintenance {
		action := *op
		if !*apply {
			action = "status"
			leaseID = uuid.Nil
		}
		result, err := repository.HoldMaintenance(ctx, db, *uid, action, leaseID)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"applied": *apply, "status": result})
	}
	if *op == "late" {
		return repository.ReconcileReleasedHolds(ctx, db, os.Stdout)
	}
	if *op == "reconcile" {
		return repository.ReconcileHoldStatements(ctx, db, os.Stdout)
	}
	if *op == "statement" {
		n, err := repository.ImportHoldStatement(ctx, db, *account, os.Stdin, *apply)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"applied": *apply, "account_id": *account, "records": n})
	}
	before, err := time.Parse(time.RFC3339, *cutoff)
	if err != nil {
		return errors.New("invalid archive cutoff")
	}
	result, err := repository.ArchiveHoldHistory(ctx, db, before, *apply)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"applied": *apply, "chunk": result})
}
