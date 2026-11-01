package admin

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestCompareAzureMetersKeepsRegionAndUnitSeparate(t *testing.T) {
	old := []azureMeter{
		{MeterID: "m1", SKUName: "GPT", Region: "eastus", Unit: "1M Tokens", Currency: "USD", Price: "2.00"},
		{MeterID: "m1", SKUName: "GPT", Region: "westeurope", Unit: "1M Tokens", Currency: "USD", Price: "3.00"},
	}
	latest := []azureMeter{
		{MeterID: "m1", SKUName: "GPT", Region: "eastus", Unit: "1M Tokens", Currency: "USD", Price: "2.50"},
		{MeterID: "m1", SKUName: "GPT", Region: "westeurope", Unit: "1M Tokens", Currency: "USD", Price: "3.00"},
	}
	changes := compareAzureMeters(old, latest)
	require.Len(t, changes, 1)
	require.Equal(t, "price_changed", changes[0].Kind)
	require.Equal(t, "2.00", changes[0].PreviousPrice)
	require.Equal(t, "2.50", changes[0].LatestPrice)
	require.Contains(t, changes[0].Key, "eastus")
}
func TestCompareAzureMetersNewAndRemovedMeters(t *testing.T) {
	old := []azureMeter{{MeterID: "old", SKUName: "A", Region: "eastus", Unit: "1K Tokens", Currency: "USD", Price: "1"}}
	latest := []azureMeter{{MeterID: "new", SKUName: "B", Region: "eastus", Unit: "1M Tokens", Currency: "USD", Price: "2"}}
	changes := compareAzureMeters(old, latest)
	require.Len(t, changes, 2)
	require.Equal(t, "new_meter", changes[0].Kind)
	require.Equal(t, "meter_missing", changes[1].Kind)
}
func TestCompareAzureMetersExactDecimal(t *testing.T) {
	old := []azureMeter{{MeterID: "m", SKUName: "A", Region: "global", Unit: "1M Tokens", Currency: "USD", Price: "0.000001"}}
	latest := []azureMeter{{MeterID: "m", SKUName: "A", Region: "global", Unit: "1M Tokens", Currency: "USD", Price: "0.000002"}}
	changes := compareAzureMeters(old, latest)
	require.Len(t, changes, 1)
}
