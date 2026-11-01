package service

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUsageLogPerformanceFieldsAreIndependentNullable(t *testing.T) {
	t.Parallel()

	logType := reflect.TypeOf(UsageLog{})
	for _, name := range []string{"DisplayFirstTokenMs", "UpstreamInternalTTFTMs", "FirstOutputMs", "UpstreamHeaderMs", "GatewayDurationMs"} {
		field, ok := logType.FieldByName(name)
		require.True(t, ok, "%s must be stored independently of FirstTokenMs", name)
		require.Equal(t, reflect.TypeOf((*int)(nil)), field.Type, name)
	}
	for _, name := range []string{"TTFTDisplaySource", "UpstreamTTFTSource"} {
		field, ok := logType.FieldByName(name)
		require.True(t, ok, "%s must be nullable for historical rows", name)
		require.Equal(t, reflect.TypeOf((*string)(nil)), field.Type, name)
	}
}
