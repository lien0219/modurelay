package admin

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"
)

func TestAnnouncementRequestValidationAcceptsBroadcastNotifyMode(t *testing.T) {
	mode := "broadcast"
	requests := []any{
		CreateAnnouncementRequest{
			Title:      "announcement",
			Content:    "content",
			NotifyMode: mode,
		},
		UpdateAnnouncementRequest{NotifyMode: &mode},
	}

	for _, request := range requests {
		require.NoError(t, binding.Validator.ValidateStruct(request))
	}
}
