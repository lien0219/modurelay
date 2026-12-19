package handler

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIWSBillingTurnStateTransfersOwnershipOnce(t *testing.T) {
	var state openAIWSBillingTurnState[string]
	state.store(1, "first-hold")
	state.store(2, "second-hold")

	start := make(chan struct{})
	var wg sync.WaitGroup
	taken := make(chan string, 1)
	wg.Go(func() {
		<-start
		value, ok := state.take(1)
		if ok {
			taken <- value
		}
	})
	close(start)
	detached := state.detach()
	wg.Wait()
	close(taken)
	value, found := <-taken
	if found {
		require.Equal(t, "first-hold", value)
		require.NotContains(t, detached, 1)
	} else {
		require.Equal(t, "first-hold", detached[1])
	}
	require.Equal(t, "second-hold", detached[2])
	require.Empty(t, state.detach())
	state.store(1, "new-attempt-hold")
	value, found = state.take(1)
	require.True(t, found)
	require.Equal(t, "new-attempt-hold", value)
}
