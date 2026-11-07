package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.GroupUserWhitelistWriter = (*groupRepository)(nil)

func (r *groupRepository) CreateWithUserWhitelist(ctx context.Context, group *service.Group, write service.GroupWhitelistWrite) error {
	return r.saveWithUserWhitelist(ctx, group, write, true)
}

func (r *groupRepository) UpdateWithUserWhitelist(ctx context.Context, group *service.Group, write service.GroupWhitelistWrite) error {
	return r.saveWithUserWhitelist(ctx, group, write, false)
}

func (r *groupRepository) saveWithUserWhitelist(ctx context.Context, group *service.Group, write service.GroupWhitelistWrite, create bool) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	scoped := &groupRepository{client: tx.Client(), sql: tx.Client()}
	groupID := int64(0)
	if !create {
		// Existing groups retain the standalone replacement's group -> users
		// order, serializing concurrent edits and membership replacements.
		err := scanSingleRow(ctx, tx.Client(), "SELECT id FROM groups WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", []any{group.ID}, &groupID)
		if errors.Is(err, sql.ErrNoRows) {
			return service.ErrGroupNotFound
		}
		if err != nil {
			return err
		}
	}
	// Both INSERT and UPDATE trigger the global revision lock. Resolve and
	// lock all users before either statement, just as lifecycle changes do.
	// Freeze email resolution to avoid discovering another user after that.
	input, err := service.NormalizeGroupWhitelistUpdate(write.Config)
	if err != nil {
		return err
	}
	ids, err := resolveGroupWhitelistMemberIDs(ctx, tx.Client(), input, input.Emails)
	if err != nil {
		return err
	}
	if err := lockGroupWhitelistUsers(ctx, tx.Client(), groupID, write.ActorID, ids); err != nil {
		return err
	}
	write.Config.UserIDs, write.Config.Emails = ids, nil
	if create {
		err = scoped.Create(ctx, group)
	} else {
		err = scoped.Update(ctx, group)
	}
	if err != nil {
		return err
	}
	if _, err = replaceGroupWhitelist(ctx, tx.Client(), group.ID, write.ActorID, write.Config, service.MaxGroupWhitelistSnapshotMembers); err != nil {
		return err
	}
	if write.AccountIDs != nil {
		if !create {
			if _, err := scoped.DeleteAccountGroupsByGroupID(ctx, group.ID); err != nil {
				return err
			}
		}
		if err := scoped.BindAccountsToGroup(ctx, group.ID, *write.AccountIDs); err != nil {
			return err
		}
	}
	return tx.Commit()
}
