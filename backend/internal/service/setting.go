package service

import "time"

// SettingKeyFastFirstTokenDisplayEnabled controls displayed first-token timing
// for new requests. It does not change the original first_token_ms metric.
const SettingKeyFastFirstTokenDisplayEnabled = "fast_first_token_display_enabled"

type Setting struct {
	ID        int64
	Key       string
	Value     string
	UpdatedAt time.Time
}
