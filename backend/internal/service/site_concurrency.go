package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/liveusage"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/google/uuid"
)

const SettingKeySiteConcurrency = "site_concurrency_display"

type cachedSiteConcurrencyConfig struct {
	config  SiteConcurrencyConfig
	expires time.Time
}

const siteConcurrencyMaxBase int64 = 1_000_000_000

type SiteConcurrencyConfig struct {
	Enabled                bool   `json:"enabled"`
	OffPeakMin             int64  `json:"off_peak_min"`
	OffPeakMax             int64  `json:"off_peak_max"`
	PeakMin                int64  `json:"peak_min"`
	PeakMax                int64  `json:"peak_max"`
	PeakStart              string `json:"peak_start"`
	PeakEnd                string `json:"peak_end"`
	RefreshIntervalSeconds int    `json:"refresh_interval_seconds"`
	Timezone               string `json:"timezone,omitempty"`
}

func DefaultSiteConcurrencyConfig() SiteConcurrencyConfig {
	return SiteConcurrencyConfig{PeakStart: "18:00", PeakEnd: "02:00", RefreshIntervalSeconds: 5, Timezone: timezone.Name()}
}
func (c SiteConcurrencyConfig) Validate() error {
	if c.OffPeakMin < 0 || c.PeakMin < 0 || c.OffPeakMax < c.OffPeakMin || c.PeakMax < c.PeakMin || c.OffPeakMax > siteConcurrencyMaxBase || c.PeakMax > siteConcurrencyMaxBase {
		return fmt.Errorf("ranges must be integers between 0 and 1000000000, with minimum <= maximum")
	}
	if c.RefreshIntervalSeconds < 1 || c.RefreshIntervalSeconds > 300 {
		return fmt.Errorf("refresh interval must be between 1 and 300 seconds")
	}
	start, e1 := time.Parse("15:04", c.PeakStart)
	end, e2 := time.Parse("15:04", c.PeakEnd)
	if e1 != nil || e2 != nil || len(c.PeakStart) != 5 || len(c.PeakEnd) != 5 || start.Equal(end) {
		return fmt.Errorf("peak start and end must be distinct HH:MM times")
	}
	return nil
}

// IsPeak consumes a time already converted to the configured system timezone.
func (c SiteConcurrencyConfig) IsPeak(now time.Time) bool {
	clock := now.Format("15:04")
	if c.PeakStart < c.PeakEnd {
		return clock >= c.PeakStart && clock < c.PeakEnd
	}
	return clock >= c.PeakStart || clock < c.PeakEnd
}
func (c SiteConcurrencyConfig) bounds(now time.Time) (int64, int64) {
	if c.IsPeak(now) {
		return c.PeakMin, c.PeakMax
	}
	return c.OffPeakMin, c.OffPeakMax
}
func absSiteDifference(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

// The target changes by time bucket, never by viewer/request count. Only the
// display base is smoothed. The measured actual concurrency is never smoothed.
func siteConcurrencyNextBase(c SiteConcurrencyConfig, now time.Time, previous *int64) int64 {
	lo, hi := c.bounds(now)
	// An explicit all-zero configuration switches directly to measured-only mode.
	if c.OffPeakMin == 0 && c.OffPeakMax == 0 && c.PeakMin == 0 && c.PeakMax == 0 {
		return 0
	}
	if previous == nil {
		return lo + (hi-lo)/2
	}
	seed := fmt.Sprintf("%d:%d:%d", lo, hi, now.Unix()/int64(max(30, c.RefreshIntervalSeconds*6)))
	hash := sha256.Sum256([]byte(seed))
	target := lo + int64(binary.BigEndian.Uint64(hash[:8])%uint64(hi-lo+1))
	step := int64(1)
	if v := (hi - lo) / 20; v > step {
		step = v
	}
	if v := absSiteDifference(*previous, target) / 5; v > step {
		step = v
	}
	if target > *previous {
		if *previous+step > target {
			return target
		}
		return *previous + step
	}
	if *previous-step < target {
		return target
	}
	return *previous - step
}

// Implemented by Redis. No per-request Redis writes occur in the gateway.
type SiteConcurrencyCache interface {
	Publish(context.Context, string, int64) error
	Remove(context.Context, string) error
	Actual(context.Context) (int64, error)
	Load(context.Context) (string, error)
	CompareAndSwap(context.Context, string, string) (bool, error)
}

type SiteConcurrencySnapshot struct {
	Enabled                bool   `json:"enabled"`
	Value                  *int64 `json:"value"`
	Available              bool   `json:"available"`
	UpdatedAt              string `json:"updated_at,omitempty"`
	RefreshIntervalSeconds int    `json:"refresh_interval_seconds"`
}
type siteConcurrencyState struct {
	Config    string    `json:"config"`
	Base      int64     `json:"base"`
	Actual    int64     `json:"actual"`
	UpdatedAt time.Time `json:"updated_at"`
}
type SiteConcurrencyPreviewRequest struct {
	Config       SiteConcurrencyConfig `json:"config"`
	PreviousBase *int64                `json:"previous_base,omitempty"`
	PreviousAt   string                `json:"previous_at,omitempty"`
}
type SiteConcurrencyPreview struct {
	Base                   int64  `json:"base"`
	Actual                 *int64 `json:"actual"`
	Value                  *int64 `json:"value"`
	Peak                   bool   `json:"peak"`
	Available              bool   `json:"available"`
	UpdatedAt              string `json:"updated_at"`
	Timezone               string `json:"timezone"`
	RefreshIntervalSeconds int    `json:"refresh_interval_seconds"`
}

type SiteConcurrencyRuntime struct {
	cache     SiteConcurrencyCache
	counter   liveusage.Counter
	instance  string
	startOnce sync.Once
	stopOnce  sync.Once
	cancel    context.CancelFunc
	done      chan struct{}
}

func NewSiteConcurrencyRuntime(cache SiteConcurrencyCache) *SiteConcurrencyRuntime {
	return &SiteConcurrencyRuntime{cache: cache, instance: uuid.NewString()}
}
func (r *SiteConcurrencyRuntime) Start() {
	if r == nil || r.cache == nil {
		return
	}
	r.startOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		r.cancel = cancel
		r.done = make(chan struct{})
		// Register before serving snapshots; publish failures do not block inference.
		r.publish(ctx)
		go func() {
			defer close(r.done)
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					r.publish(ctx)
				}
			}
		}()
	})
}
func (r *SiteConcurrencyRuntime) publish(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_ = r.cache.Publish(ctx, r.instance, r.counter.Count())
}
func (r *SiteConcurrencyRuntime) Stop() {
	if r == nil {
		return
	}
	r.stopOnce.Do(func() {
		if r.cancel == nil {
			return
		}
		r.cancel()
		<-r.done
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = r.cache.Remove(ctx, r.instance)
	})
}

func (r *SiteConcurrencyRuntime) Snapshot(ctx context.Context, c SiteConcurrencyConfig) (SiteConcurrencySnapshot, error) {
	out := SiteConcurrencySnapshot{Enabled: c.Enabled, RefreshIntervalSeconds: c.RefreshIntervalSeconds}
	if err := c.Validate(); err != nil {
		return out, err
	}
	if !c.Enabled {
		return out, nil
	}
	if r == nil || r.cache == nil {
		return out, fmt.Errorf("site concurrency runtime unavailable")
	}
	c.Timezone = timezone.Name()
	signature, _ := json.Marshal(c)
	for attempt := 0; attempt < 4; attempt++ {
		raw, err := r.cache.Load(ctx)
		if err != nil {
			return out, err
		}
		now := time.Now()
		var old siteConcurrencyState
		valid := raw != "" && json.Unmarshal([]byte(raw), &old) == nil && old.Base >= 0 && old.Base <= siteConcurrencyMaxBase && old.Actual >= 0
		fresh := valid && old.Config == string(signature) && now.Sub(old.UpdatedAt) >= 0 && now.Sub(old.UpdatedAt) < time.Duration(c.RefreshIntervalSeconds)*time.Second
		if fresh {
			total := old.Base + old.Actual
			out.Value = &total
			out.Available = true
			out.UpdatedAt = old.UpdatedAt.Format(time.RFC3339Nano)
			return out, nil
		}
		var previous *int64
		if valid && now.Sub(old.UpdatedAt) >= 0 && now.Sub(old.UpdatedAt) < time.Hour {
			previous = &old.Base
		}
		actual, err := r.cache.Actual(ctx)
		if err != nil {
			return out, err
		}
		if actual < 0 {
			return out, fmt.Errorf("invalid actual concurrency")
		}
		next := siteConcurrencyState{Config: string(signature), Base: siteConcurrencyNextBase(c, now.In(timezone.Location()), previous), Actual: actual, UpdatedAt: now.UTC()}
		encoded, _ := json.Marshal(next)
		swapped, err := r.cache.CompareAndSwap(ctx, raw, string(encoded))
		if err != nil {
			return out, err
		}
		if swapped {
			total := next.Base + actual
			out.Value = &total
			out.Available = true
			out.UpdatedAt = next.UpdatedAt.Format(time.RFC3339Nano)
			return out, nil
		}
	}
	return out, fmt.Errorf("site concurrency snapshot is busy")
}

func (r *SiteConcurrencyRuntime) Preview(ctx context.Context, req SiteConcurrencyPreviewRequest) (SiteConcurrencyPreview, error) {
	c := req.Config
	if err := c.Validate(); err != nil {
		return SiteConcurrencyPreview{}, err
	}
	now := time.Now()
	var previous *int64
	if req.PreviousBase != nil && *req.PreviousBase >= 0 && *req.PreviousBase <= siteConcurrencyMaxBase {
		if t, err := time.Parse(time.RFC3339Nano, req.PreviousAt); err == nil && !t.After(now) && now.Sub(t) < time.Hour {
			previous = req.PreviousBase
		}
	}
	local := now.In(timezone.Location())
	out := SiteConcurrencyPreview{Base: siteConcurrencyNextBase(c, local, previous), Peak: c.IsPeak(local), UpdatedAt: now.UTC().Format(time.RFC3339Nano), Timezone: timezone.Name(), RefreshIntervalSeconds: c.RefreshIntervalSeconds}
	if r == nil || r.cache == nil {
		return out, nil
	}
	actual, err := r.cache.Actual(ctx)
	if err != nil || actual < 0 {
		return out, nil
	}
	out.Actual = &actual
	total := out.Base + actual
	out.Value = &total
	out.Available = true
	return out, nil
}

func (s *SettingService) GetSiteConcurrencyConfig(ctx context.Context) (SiteConcurrencyConfig, error) {
	c := DefaultSiteConcurrencyConfig()
	if s == nil || s.settingRepo == nil {
		return c, fmt.Errorf("setting repository unavailable")
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeySiteConcurrency)
	if errors.Is(err, ErrSettingNotFound) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal([]byte(raw), &c); err != nil {
		return c, err
	}
	c.Timezone = timezone.Name()
	return c, c.Validate()
}
func (s *SettingService) SetSiteConcurrencyConfig(ctx context.Context, c SiteConcurrencyConfig) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if s == nil || s.settingRepo == nil {
		return fmt.Errorf("setting repository unavailable")
	}
	c.Timezone = ""
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	s.siteConcurrencyConfigMu.Lock()
	defer s.siteConcurrencyConfigMu.Unlock()
	if err := s.settingRepo.Set(ctx, SettingKeySiteConcurrency, string(raw)); err != nil {
		return err
	}
	s.siteConcurrencyConfig = nil
	return nil
}
func (s *SettingService) SiteConcurrencyCounter() *liveusage.Counter {
	if s == nil || s.siteConcurrency == nil {
		return nil
	}
	return &s.siteConcurrency.counter
}
func (s *SettingService) StopSiteConcurrency() {
	if s != nil {
		s.siteConcurrency.Stop()
	}
}
func (s *SettingService) GetSiteConcurrencySnapshot(ctx context.Context) (SiteConcurrencySnapshot, error) {
	c, err := s.runtimeSiteConcurrencyConfig(ctx)
	if err != nil {
		return SiteConcurrencySnapshot{}, err
	}
	return s.siteConcurrency.Snapshot(ctx, c)
}
func (s *SettingService) PreviewSiteConcurrency(ctx context.Context, req SiteConcurrencyPreviewRequest) (SiteConcurrencyPreview, error) {
	if s == nil {
		return SiteConcurrencyPreview{}, fmt.Errorf("setting service unavailable")
	}
	return s.siteConcurrency.Preview(ctx, req)
}

func (s *SettingService) runtimeSiteConcurrencyConfig(ctx context.Context) (SiteConcurrencyConfig, error) {
	if s == nil {
		return SiteConcurrencyConfig{}, fmt.Errorf("setting service unavailable")
	}
	s.siteConcurrencyConfigMu.Lock()
	defer s.siteConcurrencyConfigMu.Unlock()
	if cached := s.siteConcurrencyConfig; cached != nil && time.Now().Before(cached.expires) {
		return cached.config, nil
	}
	c, err := s.GetSiteConcurrencyConfig(ctx)
	if err != nil {
		return c, err
	}
	s.siteConcurrencyConfig = &cachedSiteConcurrencyConfig{config: c, expires: time.Now().Add(time.Second)}
	return c, nil
}
