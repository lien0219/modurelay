package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSupportTicketPartnershipMigrationExtendsCategoryConstraint(t *testing.T) {
	content, err := FS.ReadFile("297_support_ticket_partnership_category.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(content)), " ")

	require.Contains(t, sql, "DROP CONSTRAINT IF EXISTS support_tickets_category_check")
	require.Contains(t, sql, "CHECK (category IN ('technical', 'billing', 'account', 'other', 'partnership'))")
}
