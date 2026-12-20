package service

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDurableBalanceAdmissionTimingUsesCumulativeBuckets(t *testing.T) {
	var hist durableBalanceTiming
	hist.observe(750 * time.Microsecond)
	hist.observe(5 * time.Millisecond)
	hist.observe(3 * time.Second)
	var out strings.Builder
	hist.write(&out, "wallet_latency", "pg_commit")
	require.Contains(t, out.String(), `wallet_latency_bucket{phase="pg_commit",le="0.001"} 1`+"\n")
	require.Contains(t, out.String(), `wallet_latency_bucket{phase="pg_commit",le="0.005"} 2`+"\n")
	require.Contains(t, out.String(), `wallet_latency_bucket{phase="pg_commit",le="2"} 2`+"\n")
	require.Contains(t, out.String(), `wallet_latency_bucket{phase="pg_commit",le="+Inf"} 3`+"\n")
	require.Contains(t, out.String(), `wallet_latency_count{phase="pg_commit"} 3`+"\n")
	require.Contains(t, out.String(), `wallet_latency_sum{phase="pg_commit"} 3.00575`+"\n")
}
