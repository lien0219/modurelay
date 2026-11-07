package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBillingObservationRetryIsBoundedAndJittered(t *testing.T) {
	for _, failures := range []int64{1, 2, 3, 6, 1000} {
		for range 30 {
			delay := billingObservationRetryDelay(failures)
			require.GreaterOrEqual(t, delay, 250*time.Millisecond)
			require.LessOrEqual(t, delay, 30*time.Second)
		}
	}
	require.Less(t, billingObservationRetryDelay(1), 2*time.Second)
}
