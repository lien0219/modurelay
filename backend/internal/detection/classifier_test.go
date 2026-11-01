package detection

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClassifySourceRequiresServiceEvidence(t *testing.T) {
	got := ClassifySource(SourceSignals{
		OfficialHost:       true,
		ProtocolConsistent: true,
		ModelNameMatches:   true,
	})

	require.Equal(t, SourceUnableToConfirm, got.Level)
	require.Contains(t, got.Reasons, "service-side identity evidence is missing")
}

func TestClassifySourceDoesNotUpgradeInconsistentProtocolOnOfficialHost(t *testing.T) {
	got := ClassifySource(SourceSignals{OfficialHost: true, ModelNameMatches: true})

	require.Equal(t, SourceUnableToConfirm, got.Level)
	require.Contains(t, got.CounterEvidence, "official host alone cannot validate an incompatible protocol path")
}

func TestClassifySourceMarksAuthorizedOfficialEndpointVerified(t *testing.T) {
	got := ClassifySource(SourceSignals{
		OfficialHost:              true,
		AuthorizedServiceIdentity: true,
		ModelNameMatches:          true,
	})

	require.Equal(t, SourceVerifiedOfficial, got.Level)
}

func TestClassifySourceDoesNotTrustProxyHeaders(t *testing.T) {
	got := ClassifySource(SourceSignals{
		OfficialHost:     false,
		ProxyOnlyHeaders: true,
		ModelNameMatches: true,
	})

	require.Equal(t, SourceUnableToConfirm, got.Level)
	require.Contains(t, got.CounterEvidence, "proxy-only headers are not source proof")
}
