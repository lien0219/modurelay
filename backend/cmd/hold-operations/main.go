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
	_ "github.com/lib/pq"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	op := flag.String("operation", "", "statement (CSV on stdin), reconcile, late (read-only) or archive")
	account := flag.Int64("account-id", 0, "exact upstream account ID for statement")
	cutoff := flag.String("before", "", "exclusive RFC3339 archive cutoff, minimum retention 90 days")
	apply := flag.Bool("apply", false, "commit changes; default validates only")
	flag.Parse()
	var valid bool
	switch *op {
	case "statement":
		valid = *account > 0 && *cutoff == ""
	case "archive":
		valid = *account == 0 && *cutoff != ""
	case "reconcile", "late":
		valid = !*apply && *account == 0 && *cutoff == ""
	}
	if flag.NArg() != 0 || !valid {
		return errors.New("specify -operation statement -account-id N, -operation reconcile, -operation late, or -operation archive -before RFC3339")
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
