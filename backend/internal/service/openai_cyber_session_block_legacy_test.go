package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// These v3 hashes were calculated independently from the pre-index storage
// format, so changes to prefix hashing cannot silently rewrite old bans.
const (
	legacyCyberContextKey   = "a31ea034c06d2beddf38bf99625e7f7167875000a75ef4fce17e2edc73213dd2"
	legacyCyberPrefix128Key = "bd63f725e733d3deeac3ef1e4f87c394929dbf4ea39106838e5c9f0e7bba37c4"
	legacyCyberPrefix257Key = "8a123a04597de583e8c2b32cfe0e050f06bc3f27cef9c3f6537e964add9ce3e7"
)

func newLegacyCyberBlockTestService(lengths []int, blocked map[string]bool) (*OpenAIGatewayService, *fakeCyberBlockStore) {
	combo := &comboCacheAndStore{store: fakeCyberBlockStore{
		blocked: blocked,
		scopes:  map[string]bool{CyberSessionScopeKey(9, "203.0.113.20", "Codex CLI 1.2.3"): true},
		lengths: map[int64][]int{9: lengths},
	}}
	svc := &OpenAIGatewayService{
		cache: combo,
		settingService: &SettingService{settingRepo: &fakeSettingRepo{vals: map[string]string{
			SettingKeyCyberSessionBlockEnabled:    "true",
			SettingKeyCyberSessionBlockTTLSeconds: "60",
		}}},
	}
	return svc, &combo.store
}

func TestFindCyberSessionBlockedForRequestLegacyTranscripts(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"setup"},{"role":"assistant","content":"ready"},{"role":"user","content":"different trigger"},{"role":"assistant","content":"blocked"},{"role":"user","content":"continue"}]}`)
	for _, tc := range []struct {
		name       string
		lengths    []int
		blocked    bool
		inactive   bool
		want       string
		batchSizes []int
	}{
		{name: "legacy without index", lengths: []int{0}, blocked: true, want: legacyCyberContextKey, batchSizes: []int{5}},
		{name: "mixed legacy and indexed misses", lengths: []int{0, 1, 5}, blocked: true, want: legacyCyberContextKey, batchSizes: []int{2, 5}},
		{name: "indexed match skips legacy walk", lengths: []int{0, 2}, blocked: true, want: legacyCyberContextKey, batchSizes: []int{1}},
		{name: "modern scope skips legacy walk", lengths: []int{1, 5}, blocked: true, batchSizes: []int{2}},
		{name: "inactive scope skips transcript reads", lengths: []int{0}, blocked: true, inactive: true},
		{name: "expired exact block stays expired", lengths: []int{0}, batchSizes: []int{5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newLegacyCyberBlockTestService(tc.lengths, map[string]bool{legacyCyberContextKey: tc.blocked})
			if tc.inactive {
				store.scopes = nil
			}
			c, _ := newCyberBlockTestCtx(nil, string(body))
			require.Equal(t, tc.want, svc.FindCyberSessionBlockedForRequest(context.Background(), 9, c, body, "203.0.113.20", "Codex CLI 1.2.3"))
			var sizes []int
			for _, keys := range store.findKeys {
				sizes = append(sizes, len(keys))
			}
			require.Equal(t, tc.batchSizes, sizes)
		})
	}
}

func TestFindCyberSessionBlockedForRequestLegacyTranscriptsLongHistories(t *testing.T) {
	items := make([]string, 1000)
	for i := range items {
		items[i] = "message-" + strconv.Itoa(i)
	}
	body, err := json.Marshal(map[string]any{"input": items})
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		blocked map[string]bool
		want    string
		batches int
	}{
		{name: "unrelated long history passes", blocked: map[string]bool{legacyCyberContextKey: true}, batches: 8},
		{name: "padded legacy prefix beyond old limit blocks", blocked: map[string]bool{legacyCyberPrefix257Key: true}, want: legacyCyberPrefix257Key, batches: 3},
		{name: "earliest match stops at batch boundary", blocked: map[string]bool{legacyCyberPrefix128Key: true, legacyCyberPrefix257Key: true}, want: legacyCyberPrefix128Key, batches: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := newLegacyCyberBlockTestService([]int{0}, tc.blocked)
			c, _ := newCyberBlockTestCtx(nil, string(body))
			require.Equal(t, tc.want, svc.FindCyberSessionBlockedForRequest(context.Background(), 9, c, body, "203.0.113.20", "Codex CLI 1.2.3"))
			require.Len(t, store.findKeys, tc.batches)
			for _, keys := range store.findKeys {
				require.NotEmpty(t, keys)
				require.LessOrEqual(t, len(keys), 128, "legacy lookups must bound each Redis batch")
			}
		})
	}
}

func TestFindCyberSessionBlockedForRequestLegacyTranscriptReadFailure(t *testing.T) {
	items := make([]string, 1000)
	for i := range items {
		items[i] = "message-" + strconv.Itoa(i)
	}
	body, err := json.Marshal(map[string]any{"input": items})
	require.NoError(t, err)
	svc, store := newLegacyCyberBlockTestService([]int{0}, map[string]bool{legacyCyberPrefix257Key: true})
	store.findErr = errors.New("redis unavailable")
	c, _ := newCyberBlockTestCtx(nil, string(body))
	require.Empty(t, svc.FindCyberSessionBlockedForRequest(context.Background(), 9, c, body, "203.0.113.20", "Codex CLI 1.2.3"))
	require.Len(t, store.findKeys, 1, "a failed legacy batch must stop further Redis work")
}
