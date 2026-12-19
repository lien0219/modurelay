package setup

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBootstrapDatabaseRequiresExplicitAdminSecret(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.invalid")
	t.Setenv("ADMIN_PASSWORD", "   ")
	require.ErrorContains(t, BootstrapDatabaseFromEnv(), "ADMIN_EMAIL and ADMIN_PASSWORD")
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "not-used-test-fixture")
	require.ErrorContains(t, BootstrapDatabaseFromEnv(), "ADMIN_EMAIL and ADMIN_PASSWORD")
}
