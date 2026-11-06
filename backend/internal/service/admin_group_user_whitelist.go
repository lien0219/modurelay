package service

import (
	"context"
	"fmt"
)

// GroupWhitelistWrite is control-plane input only; it is never part of Group,
// billing, routing, or the public group response.
type GroupWhitelistWrite struct {
	ActorID int64
	Config  GroupWhitelistUpdate
	// AccountIDs is prepared with the existing copy/filter rules by the group
	// service. A non-nil slice joins those bindings to the form transaction.
	AccountIDs *[]int64
}

type GroupUserWhitelistWriter interface {
	CreateWithUserWhitelist(context.Context, *Group, GroupWhitelistWrite) error
	UpdateWithUserWhitelist(context.Context, *Group, GroupWhitelistWrite) error
}

func (s *adminServiceImpl) saveGroupWithUserWhitelist(ctx context.Context, group *Group, write *GroupWhitelistWrite, create bool) error {
	if write == nil {
		if create {
			return s.groupRepo.Create(ctx, group)
		}
		return s.groupRepo.Update(ctx, group)
	}
	if write.ActorID <= 0 || (create && write.Config.Revision != 0) {
		return ErrGroupWhitelistInvalid
	}
	input, err := NormalizeGroupWhitelistUpdate(write.Config)
	if err != nil {
		return err
	}
	repo, ok := s.groupRepo.(GroupUserWhitelistWriter)
	if !ok {
		return ErrGroupWhitelistUnavailable
	}
	prepared := GroupWhitelistWrite{ActorID: write.ActorID, Config: input, AccountIDs: write.AccountIDs}
	if create {
		return repo.CreateWithUserWhitelist(ctx, group, prepared)
	}
	return repo.UpdateWithUserWhitelist(ctx, group, prepared)
}

func (s *adminServiceImpl) groupFormAccountIDs(ctx context.Context, group *Group, sources []int64) ([]int64, error) {
	seen := make(map[int64]struct{}, len(sources))
	unique := make([]int64, 0, len(sources))
	for _, id := range sources {
		if id == group.ID {
			return nil, fmt.Errorf("cannot copy accounts from self")
		}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
	}
	for _, id := range unique {
		source, err := s.groupRepo.GetByIDLite(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("source group %d not found: %w", id, err)
		}
		if !canCopyAccountsFromGroupPlatform(group.Platform, source.Platform) {
			return nil, fmt.Errorf("source group %d platform mismatch: expected %s, got %s", id, group.Platform, source.Platform)
		}
	}
	ids, err := s.groupRepo.GetAccountIDsByGroupIDs(ctx, unique)
	if err != nil {
		return nil, fmt.Errorf("failed to get accounts from source groups: %w", err)
	}
	return s.groupFormOAuthAccountIDs(ctx, group, ids)
}

func (s *adminServiceImpl) groupFormOAuthAccountIDs(ctx context.Context, group *Group, ids []int64) ([]int64, error) {
	if !group.RequireOAuthOnly || !groupSupportsOAuthOnlyFilter(group.Platform) || len(ids) == 0 {
		return ids, nil
	}
	accounts, err := s.accountRepo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch accounts for oauth filter: %w", err)
	}
	oauth := make(map[int64]struct{}, len(accounts))
	for _, account := range accounts {
		if account.Type != AccountTypeAPIKey {
			oauth[account.ID] = struct{}{}
		}
	}
	var filtered []int64
	for _, id := range ids {
		if _, ok := oauth[id]; ok {
			filtered = append(filtered, id)
		}
	}
	return filtered, nil
}
