package main

import (
	"math"
	"time"
)

// A fixed histogram uses under 176 KiB per measurement, independent of requests.
// Every nonzero bucket spans at most 0.1%; compare uses bounds, not a false exact P99.
const histogramRatio = 1.001

// Covers 0.01 ms through more than nine hours, beyond the one-hour request cap.
const histogramBuckets = 22000

type Histogram struct {
	Bins  []uint64 `json:"bins"`
	Count uint64   `json:"count"`
	SumMS float64  `json:"sum_ms"`
	MaxMS float64  `json:"max_ms"`
}

type Quantile struct {
	LowerMS float64 `json:"lower_ms"`
	UpperMS float64 `json:"upper_ms"`
}

type Distribution struct {
	Count  uint64   `json:"count"`
	MeanMS float64  `json:"mean_ms"`
	P50    Quantile `json:"p50"`
	P95    Quantile `json:"p95"`
	P99    Quantile `json:"p99"`
	MaxMS  float64  `json:"max_ms"`
}

func newHistogram() Histogram { return Histogram{Bins: make([]uint64, histogramBuckets)} }

func (h *Histogram) observe(d time.Duration) {
	ms := math.Max(float64(d)/float64(time.Millisecond), 0)
	i := 0
	if ms >= 0.01 {
		i = int(math.Floor(math.Log(ms/0.01)/math.Log(histogramRatio))) + 1
	}
	if i >= len(h.Bins) {
		i = len(h.Bins) - 1
	}
	h.Bins[i]++
	h.Count++
	h.SumMS += ms
	h.MaxMS = math.Max(h.MaxMS, ms)
}

func (h Histogram) quantile(q float64) Quantile {
	if h.Count == 0 {
		return Quantile{}
	}
	wanted := uint64(math.Ceil(float64(h.Count) * q))
	var count uint64
	for i, n := range h.Bins {
		count += n
		if count >= wanted {
			if i == 0 {
				return Quantile{0, 0.01}
			}
			lo := 0.01 * math.Pow(histogramRatio, float64(i-1))
			hi := 0.01 * math.Pow(histogramRatio, float64(i))
			if i == len(h.Bins)-1 {
				hi = math.Max(hi, h.MaxMS)
			}
			return Quantile{lo, hi}
		}
	}
	return Quantile{}
}

func (h Histogram) distribution() Distribution {
	d := Distribution{Count: h.Count, P50: h.quantile(.50), P95: h.quantile(.95), P99: h.quantile(.99), MaxMS: h.MaxMS}
	if h.Count > 0 {
		d.MeanMS = h.SumMS / float64(h.Count)
	}
	return d
}

func (h *Histogram) merge(other Histogram) {
	for i, n := range other.Bins {
		h.Bins[i] += n
	}
	h.Count += other.Count
	h.SumMS += other.SumMS
	h.MaxMS = math.Max(h.MaxMS, other.MaxMS)
}
