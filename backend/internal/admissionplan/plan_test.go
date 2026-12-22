package admissionplan

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func sample() Input {
	return Input{Total: 4800, Hot: 2200, Replicas: 1, Instance: 4800, OrdinaryUser: 1000, Site: 168000, WriterBudget: 97, WriterPerReplica: 82, BodyMiB: 4096, HotQuota: 2200}
}

func TestCurrentAndRebalancedLanesAreDifferent(t *testing.T) {
	i := sample()
	p, err := i.Plan()
	require.NoError(t, err)
	require.Equal(t, 2600, p.Ordinary)
	require.Equal(t, 2200, p.Burst)
	i.Burst, i.BurstUser = 2400, 2200
	p, err = i.Plan()
	require.ErrorIs(t, err, ErrLanes)
	require.Equal(t, 2600, p.RequiredOrdinary)
	require.Equal(t, 2, p.MinimumReplicas)
	require.Equal(t, 1, p.MaximumReplicas)
	i.Total = 4600
	p, err = i.Plan()
	require.NoError(t, err)
	require.Equal(t, 2400, p.Burst)
	require.Equal(t, 2200, p.MinimumUserJournal)
	require.Equal(t, 2200, p.HotCapacity)
	i.Hot, i.Total = 2000, 2000
	i.DispatchWaitMS, i.QueueBudgetMS = 800, 1000
	p, err = i.Plan()
	require.NoError(t, err)
	require.Equal(t, 800, p.DispatchWaitMS)
	require.Equal(t, 1000, p.QueueBudgetMS)
	require.Equal(t, 0, p.RequiredOrdinary)
	i.Hot, i.Total = 500, 500
	_, err = i.Plan()
	require.NoError(t, err, "classification uses entitlement, not the load")
	i.HotQuota = 1000
	_, err = i.Plan()
	require.ErrorIs(t, err, ErrQuota)
}

func TestHeadroomAndQuotaDoNotMultiplyGlobalEntitlement(t *testing.T) {
	i := sample()
	i.Total, i.Hot, i.HotQuota = 7840, 4000, 4000
	i.Burst, i.BurstUser = 2400, 2200
	i.Replicas, i.Unavailable, i.Surge = 3, 1, 1
	i.HeadroomPct = 10
	i.WriterBudget = 328
	p, err := i.Plan()
	require.ErrorIs(t, err, ErrLanes)
	require.Equal(t, 2223, p.RequiredHot)
	require.Equal(t, 4, p.MinimumReplicas)
	require.Equal(t, 3, p.MaximumReplicas)
	i.Replicas, i.WriterBudget = 4, 410
	p, err = i.Plan()
	require.NoError(t, err)
	require.Equal(t, 6480, p.OrdinaryCapacity)
	require.Equal(t, 4000, p.HotCapacity)
	require.Equal(t, 4000, p.HotSimultaneousHandoffs)
	require.Equal(t, 24000, p.RequiredSite)
	require.Equal(t, 410, p.WriterConnections)
	i.HotQuota = 3999
	_, err = i.Plan()
	require.ErrorIs(t, err, ErrQuota)
}

func TestPlanningBounds(t *testing.T) {
	for _, set := range []func(*Input){
		func(i *Input) { i.Burst = 2400 }, func(i *Input) { i.BurstUser = 1 },
		func(i *Input) { i.Burst = 2400; i.BurstUser = 2401 }, func(i *Input) { i.Burst = 3200; i.BurstUser = 2200 },
		func(i *Input) { i.HeadroomPct = 91 }, func(i *Input) { i.HotQuota = -1 },
		func(i *Input) { i.DispatchWaitMS = 1001 }, func(i *Input) { i.QueueBudgetMS = 2001 },
	} {
		i := sample()
		set(&i)
		_, err := i.Plan()
		require.ErrorIs(t, err, ErrInvalidInput)
	}
	i := sample()
	i.Hot, i.HotQuota = 0, 0
	p, err := i.Plan()
	require.NoError(t, err)
	require.Zero(t, p.Burst)
	require.Equal(t, 1000, p.MinimumUserJournal)
	i.Total, i.Hot, i.HotQuota, i.HeadroomPct = 2000000, 2000000, 2000000, 90
	p, err = i.Plan()
	require.ErrorIs(t, err, ErrLanes)
	require.Equal(t, 20000000, p.RequiredHot)
}

func TestTestedLimitIsSeparateFromGrantedSlots(t *testing.T) {
	i := sample()
	i.TestedPerReplica = 2000
	i.Total, i.Hot = 2000, 2000
	p, err := i.Plan()
	require.NoError(t, err)
	require.Equal(t, 2000, p.RequiredTotal)
	require.Equal(t, 1, p.MinimumReplicas)
	i.HeadroomPct = 5
	p, err = i.Plan()
	require.ErrorIs(t, err, ErrTested)
	require.Equal(t, 2106, p.RequiredTotal)
	require.Equal(t, 2, p.MinimumReplicas)
	require.Equal(t, 1, p.MaximumReplicas)
	i.TestedPerReplica = 0
	p, err = i.Plan()
	require.NoError(t, err)
	require.Equal(t, 1, p.MinimumReplicas)
	i.Replicas = 2
	i.WriterBudget = 164
	i.HeadroomPct = 0
	i.HotQuota = 2200
	i.Total, i.Hot = 3000, 2100
	p, err = i.Plan()
	require.NoError(t, err)
	require.Equal(t, 2200, p.HotCapacity)
	require.Equal(t, 2200, p.HotSimultaneousHandoffs)
}
