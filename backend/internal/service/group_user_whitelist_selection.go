package service

import (
	"context"
	"time"
)

// GroupWhitelistSelection contains only public selector metadata and the current
// user's result. It never carries policy members or changes group visibility.
type GroupWhitelistSelection struct {
	Known   bool
	Enabled bool
	Allowed bool
}

func (s *APIKeyService) GetGroupUserWhitelistSelection(ctx context.Context, userID int64, groupIDs []int64) map[int64]GroupWhitelistSelection {
	if s.groupWhitelist == nil {
		return nil
	}
	return s.groupWhitelist.UserSelection(ctx, userID, groupIDs)
}

// UserSelection evaluates an already-visible list using one immutable snapshot,
// with no SQL/Redis I/O. Cached enabled flags are presentation metadata only;
// stale or incomplete policies still deny selection, exactly as UserAccess does.
// This method is used only by the authenticated group list, never invocation.
func (s *GroupWhitelistService) UserSelection(ctx context.Context, userID int64, groupIDs []int64) map[int64]GroupWhitelistSelection {
	if userID <= 0 {
		return nil
	}
	var snapshot *GroupWhitelistSnapshot
	fresh := false
	if s != nil && ctx.Err() == nil {
		if state := s.state.Load(); state != nil {
			snapshot = state.snapshot
			fresh = time.Since(state.verifiedAt) < GroupWhitelistFreshness
		}
	}
	result := make(map[int64]GroupWhitelistSelection, len(groupIDs))
	for _, groupID := range groupIDs {
		selection := GroupWhitelistSelection{}
		if snapshot != nil {
			if policy, exists := snapshot.Groups[groupID]; exists {
				selection.Known = true
				selection.Enabled = policy.Enabled
				if fresh && !policy.Unavailable {
					selection.Allowed = !policy.Enabled
					if policy.Enabled {
						_, selection.Allowed = policy.Members[userID]
					}
				}
			}
		}
		result[groupID] = selection
	}
	return result
}
