package main

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/admissionplan"
	"github.com/stretchr/testify/require"
)

func TestAdmissionCapacityPlan(t *testing.T) {
	in := admissionplan.Input{Total: 400000, Hot: 60000, Replicas: 100, Unavailable: 1, Surge: 2, Instance: 4800, OrdinaryUser: 512, Site: 489600, WriterBudget: 9000, WriterPerReplica: 82, BodyMiB: 1024}
	plan, err := in.Plan()
	require.NoError(t, err)
	require.Equal(t, 720, plan.Burst)
	require.Equal(t, 4080, plan.Ordinary)
	require.Equal(t, 8364, plan.WriterConnections)
	require.Equal(t, 489600, plan.RequiredSite)
	require.GreaterOrEqual(t, plan.HotCapacity, 60000)
	require.GreaterOrEqual(t, plan.OrdinaryCapacity, 340000)
	for _, change := range []func(*admissionplan.Input){
		func(i *admissionplan.Input) { i.Site = 168000 }, func(i *admissionplan.Input) { i.WriterBudget = 97 },
		func(i *admissionplan.Input) { i.Replicas = 80 }, func(i *admissionplan.Input) { i.OrdinaryUser = 1900 },
		func(i *admissionplan.Input) { i.Unavailable = 100 }, func(i *admissionplan.Input) { i.Hot = 100 },
	} {
		invalid := in
		change(&invalid)
		_, err := invalid.Plan()
		require.Error(t, err)
	}
	in.BodyMiB = 64
	plan, err = in.Plan()
	require.NoError(t, err)
	require.Less(t, plan.HotSimultaneousHandoffs, plan.HotCapacity, "a steady overlap is not an arrival burst")
}
