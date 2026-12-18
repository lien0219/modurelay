package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const drainPollInterval = 100 * time.Millisecond

var (
	errDrainRequested       = errors.New("drain_requested")
	errDrainFileUnavailable = errors.New("drain_file_unavailable")
)

func drainFileCause(path string) error {
	f, err := os.Lstat(path)
	if err == nil {
		if f.Mode().IsRegular() {
			return errDrainRequested
		}
		return errDrainFileUnavailable
	}
	if !errors.Is(err, os.ErrNotExist) {
		return errDrainFileUnavailable
	}
	// A missing marker is normal. Losing its directory is not: the
	// controller can no longer count on stopping this generator.
	if parent, err := os.Stat(filepath.Dir(path)); err != nil || !parent.IsDir() {
		return errDrainFileUnavailable
	}
	return nil
}

// This context controls admissions only. The active HTTP requests keep the
// hard run context and per-request deadline, so their receipts can finish.
func watchDrainFile(parent context.Context, path string) (context.Context, func()) {
	if path == "" {
		return parent, func() {}
	}
	ctx, cancel := context.WithCancelCause(parent)
	if cause := drainFileCause(path); cause != nil {
		cancel(cause)
		return ctx, func() {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(drainPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if cause := drainFileCause(path); cause != nil {
					cancel(cause)
					return
				}
			}
		}
	}()
	return ctx, func() {
		cancel(context.Canceled)
		<-done
	}
}

func drainStopReason(ctx context.Context) string {
	switch cause := context.Cause(ctx); cause {
	case errDrainRequested, errDrainFileUnavailable:
		return cause.Error()
	default:
		return ""
	}
}
