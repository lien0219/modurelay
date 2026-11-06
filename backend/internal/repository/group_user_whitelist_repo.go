package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type groupWhitelistRepository struct {
	db                 *sql.DB
	maxSnapshotMembers int
}

func NewGroupWhitelistRepository(db *sql.DB) service.GroupWhitelistRepository {
	return &groupWhitelistRepository{db: db, maxSnapshotMembers: service.MaxGroupWhitelistSnapshotMembers}
}

type whitelistQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (r *groupWhitelistRepository) LoadSnapshot(ctx context.Context, known int64, knownIdentity string) (*service.GroupWhitelistSnapshot, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result := &service.GroupWhitelistSnapshot{}
	// pg_dump --clean restore may reuse or decrease the numeric revision.
	// The table/row identity forces a full reload across table recreation or
	// replacement of this row. xmin alone is not a permanent unique epoch.
	if err := tx.QueryRowContext(ctx, "SELECT revision,tableoid::text || ':' || xmin::text FROM group_user_whitelist_revision WHERE id=1").Scan(&result.Revision, &result.Identity); err != nil {
		return nil, err
	}
	if result.Revision == known && result.Identity == knownIdentity {
		return result, tx.Commit()
	}
	result.Groups = make(map[int64]service.GroupWhitelistPolicy)
	rows, err := tx.QueryContext(ctx, `SELECT g.id, COALESCE(s.whitelist_enabled,FALSE)
		FROM groups g LEFT JOIN group_user_whitelist_settings s ON s.group_id=g.id
		WHERE g.deleted_at IS NULL AND g.status='active' ORDER BY g.id LIMIT $1`, service.MaxGroupWhitelistGroups+1)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var enabled bool
		if err := rows.Scan(&id, &enabled); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if len(result.Groups) == service.MaxGroupWhitelistGroups {
			result.GroupsTruncated = true
			break
		}
		policy := service.GroupWhitelistPolicy{Enabled: enabled}
		if enabled {
			policy.Members = make(map[int64]struct{})
		}
		result.Groups[id] = policy
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT m.group_id,m.user_id FROM group_user_whitelist_members m
		JOIN group_user_whitelist_settings s ON s.group_id=m.group_id AND s.whitelist_enabled
		JOIN groups g ON g.id=m.group_id AND g.deleted_at IS NULL AND g.status='active'
		JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL AND u.status='active'
		ORDER BY m.group_id,m.user_id LIMIT $1`, r.maxSnapshotMembers+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var groupID, userID int64
		if err := rows.Scan(&groupID, &userID); err != nil {
			return nil, err
		}
		if count == r.maxSnapshotMembers {
			// The boundary row proves this group and all following enabled
			// groups may be incomplete. Never publish a partially loaded set.
			for id, policy := range result.Groups {
				if id >= groupID && policy.Enabled {
					policy.Members, policy.Unavailable = nil, true
					result.Groups[id] = policy
				}
			}
			break
		}
		count++
		policy, ok := result.Groups[groupID]
		if !ok && result.GroupsTruncated {
			continue
		}
		if !ok || !policy.Enabled {
			return nil, errors.New("inconsistent group whitelist snapshot")
		}
		if policy.Unavailable {
			continue
		}
		if len(policy.Members) == service.MaxGroupWhitelistMembers {
			policy.Members, policy.Unavailable = nil, true
			result.Groups[groupID] = policy
			continue
		}
		policy.Members[userID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

func (r *groupWhitelistRepository) Get(ctx context.Context, groupID int64) (*service.GroupWhitelistConfig, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := readGroupWhitelist(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

func readGroupWhitelist(ctx context.Context, q whitelistQuerier, groupID int64) (*service.GroupWhitelistConfig, error) {
	result := &service.GroupWhitelistConfig{GroupID: groupID, Users: []service.GroupWhitelistUser{}}
	err := scanSingleRow(ctx, q, `SELECT COALESCE(s.whitelist_enabled,FALSE),COALESCE(s.revision,0)
		FROM groups g LEFT JOIN group_user_whitelist_settings s ON s.group_id=g.id
		WHERE g.id=$1 AND g.deleted_at IS NULL`, []any{groupID}, &result.Enabled, &result.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT u.id,u.email,u.status FROM group_user_whitelist_members m
		JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL WHERE m.group_id=$1
		ORDER BY u.id LIMIT $2`, groupID, service.MaxGroupWhitelistMembers+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var user service.GroupWhitelistUser
		if err := rows.Scan(&user.ID, &user.Email, &user.Status); err != nil {
			return nil, err
		}
		result.Users = append(result.Users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result.Users) > service.MaxGroupWhitelistMembers {
		return nil, service.ErrGroupWhitelistInvalid
	}
	return result, nil
}

func (r *groupWhitelistRepository) ResolveEmails(ctx context.Context, emails []string) ([]service.GroupWhitelistUser, error) {
	return resolveWhitelistEmails(ctx, r.db, emails)
}

func resolveWhitelistEmails(ctx context.Context, q whitelistQuerier, emails []string) ([]service.GroupWhitelistUser, error) {
	if len(emails) == 0 {
		return []service.GroupWhitelistUser{}, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id,email,status FROM users WHERE deleted_at IS NULL
		AND LOWER(TRIM(email))=ANY($1::text[]) ORDER BY id LIMIT $2`, pq.Array(emails), service.MaxGroupWhitelistEmailBatch*2+1)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	byEmail := make(map[string][]service.GroupWhitelistUser, len(emails))
	for rows.Next() {
		var user service.GroupWhitelistUser
		if err := rows.Scan(&user.ID, &user.Email, &user.Status); err != nil {
			return nil, err
		}
		key := strings.ToLower(strings.TrimSpace(user.Email))
		byEmail[key] = append(byEmail[key], user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := make([]service.GroupWhitelistUser, 0, len(emails))
	for _, email := range emails {
		users := byEmail[email]
		if len(users) != 1 {
			return nil, infraerrors.BadRequest(service.ErrGroupWhitelistInvalid.Reason, fmt.Sprintf("Registered email not found or ambiguous: %s", email))
		}
		result = append(result, users[0])
	}
	return result, nil
}

func (r *groupWhitelistRepository) Replace(ctx context.Context, groupID, actorID int64, input service.GroupWhitelistUpdate) (*service.GroupWhitelistConfig, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := replaceGroupWhitelist(ctx, tx, groupID, actorID, input, r.maxSnapshotMembers)
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}

func replaceGroupWhitelist(ctx context.Context, tx sqlExecutor, groupID, actorID int64, input service.GroupWhitelistUpdate, maxSnapshotMembers int) (*service.GroupWhitelistConfig, error) {
	emails, err := service.NormalizeGroupWhitelistEmails(input.Emails)
	if err != nil {
		return nil, err
	}
	if len(input.UserIDs)+len(emails) > service.MaxGroupWhitelistMembers || input.Revision < 0 {
		return nil, service.ErrGroupWhitelistInvalid
	}
	var lockedID int64
	err = scanSingleRow(ctx, tx, "SELECT id FROM groups WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", []any{groupID}, &lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	var revision int64
	var previouslyEnabled bool
	err = scanSingleRow(ctx, tx, "SELECT revision,whitelist_enabled FROM group_user_whitelist_settings WHERE group_id=$1", []any{groupID}, &revision, &previouslyEnabled)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if revision != input.Revision {
		return nil, service.ErrGroupWhitelistConflict
	}
	ordered, err := resolveGroupWhitelistMemberIDs(ctx, tx, input, emails)
	if err != nil {
		return nil, err
	}
	if err := lockGroupWhitelistUsers(ctx, tx, groupID, actorID, ordered); err != nil {
		return nil, err
	}
	return writeGroupWhitelist(ctx, tx, groupID, actorID, input, ordered, revision, previouslyEnabled, maxSnapshotMembers)
}

func resolveGroupWhitelistMemberIDs(ctx context.Context, q whitelistQuerier, input service.GroupWhitelistUpdate, emails []string) ([]int64, error) {
	resolved, err := resolveWhitelistEmails(ctx, q, emails)
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]struct{}, len(input.UserIDs)+len(resolved))
	for _, id := range input.UserIDs {
		if id <= 0 {
			return nil, service.ErrGroupWhitelistInvalid
		}
		ids[id] = struct{}{}
	}
	for _, user := range resolved {
		ids[user.ID] = struct{}{}
	}
	if len(ids) > service.MaxGroupWhitelistMembers || (input.Enabled && len(ids) == 0) {
		return nil, service.ErrGroupWhitelistInvalid
	}
	ordered := make([]int64, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	return ordered, nil
}

func lockGroupWhitelistUsers(ctx context.Context, tx sqlExecutor, groupID, actorID int64, ordered []int64) error {
	// Lock desired and existing users before taking the global revision row.
	// Soft deletion also locks users before deleting memberships; keeping that
	// order prevents a removed-user deletion from deadlocking with this save.
	rows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE deleted_at IS NULL
		AND (id=ANY($1::bigint[]) OR id=$3 OR id IN (
			SELECT user_id FROM group_user_whitelist_members WHERE group_id=$2))
		ORDER BY id FOR SHARE`, pq.Array(ordered), groupID, actorID)
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		if i := sort.Search(len(ordered), func(i int) bool { return ordered[i] >= id }); i < len(ordered) && ordered[i] == id {
			count++
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if count != len(ordered) {
		return infraerrors.BadRequest(service.ErrGroupWhitelistInvalid.Reason, "One or more whitelist users no longer exist")
	}
	return nil
}

func writeGroupWhitelist(ctx context.Context, tx sqlExecutor, groupID, actorID int64, input service.GroupWhitelistUpdate, ordered []int64, revision int64, previouslyEnabled bool, maxSnapshotMembers int) (*service.GroupWhitelistConfig, error) {
	actor := sql.NullInt64{Int64: actorID, Valid: actorID > 0}
	_, err := tx.ExecContext(ctx, `INSERT INTO group_user_whitelist_settings(group_id,whitelist_enabled,revision,updated_by)
		VALUES($1,$2,$3,$4) ON CONFLICT(group_id) DO UPDATE SET whitelist_enabled=EXCLUDED.whitelist_enabled,
		revision=EXCLUDED.revision,updated_by=EXCLUDED.updated_by,updated_at=NOW()`, groupID, input.Enabled, revision+1, actor)
	if err != nil {
		return nil, err
	}
	// The settings trigger now holds the revision row. Read old effective
	// membership under that lock so concurrent user disablement cannot make
	// an apparently size-neutral replacement exceed global capacity.
	previousEffective, err := countEffectiveWhitelistMembers(ctx, tx, groupID, previouslyEnabled)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM group_user_whitelist_members WHERE group_id=$1 AND NOT(user_id=ANY($2::bigint[]))", groupID, pq.Array(ordered))
	if err != nil {
		return nil, err
	}
	if len(ordered) > 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO group_user_whitelist_members(group_id,user_id,created_by)
			SELECT $1,id,$3 FROM unnest($2::bigint[]) AS id ON CONFLICT(group_id,user_id) DO NOTHING`, groupID, pq.Array(ordered), actor)
		if err != nil {
			return nil, err
		}
	}
	if input.Enabled {
		currentEffective, err := countEffectiveWhitelistMembers(ctx, tx, groupID, true)
		if err != nil {
			return nil, err
		}
		if currentEffective > previousEffective {
			// Settings/membership triggers already hold the singleton revision
			// row until commit, serializing concurrent whitelist saves. Capacity
			// rejection rolls back the policy and revision together. Decreasing
			// or disabling remains possible after user/group reactivation.
			var total int
			err = scanSingleRow(ctx, tx, `SELECT COUNT(*) FROM (
				SELECT m.user_id FROM group_user_whitelist_members m
				JOIN group_user_whitelist_settings s ON s.group_id=m.group_id AND s.whitelist_enabled
				JOIN groups g ON g.id=m.group_id AND g.deleted_at IS NULL AND g.status='active'
				JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL AND u.status='active'
				LIMIT $1) effective`, []any{maxSnapshotMembers + 1}, &total)
			if err != nil {
				return nil, err
			}
			if total > maxSnapshotMembers {
				return nil, infraerrors.BadRequest(service.ErrGroupWhitelistInvalid.Reason, "Whitelist cache capacity exceeded")
			}
		}
	}
	result, err := readGroupWhitelist(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func countEffectiveWhitelistMembers(ctx context.Context, q whitelistQuerier, groupID int64, enabled bool) (int, error) {
	if !enabled {
		return 0, nil
	}
	var count int
	err := scanSingleRow(ctx, q, `SELECT COUNT(*) FROM group_user_whitelist_members m
		JOIN groups g ON g.id=m.group_id AND g.deleted_at IS NULL AND g.status='active'
		JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL AND u.status='active'
		WHERE m.group_id=$1`, []any{groupID}, &count)
	return count, err
}

func (r *groupWhitelistRepository) Summaries(ctx context.Context, groupIDs []int64) ([]service.GroupWhitelistSummary, error) {
	result := []service.GroupWhitelistSummary{}
	if len(groupIDs) == 0 {
		return result, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT g.id,COALESCE(s.whitelist_enabled,FALSE),COUNT(u.id)
		FROM groups g LEFT JOIN group_user_whitelist_settings s ON s.group_id=g.id
		LEFT JOIN group_user_whitelist_members m ON m.group_id=g.id
		LEFT JOIN users u ON u.id=m.user_id AND u.deleted_at IS NULL
		WHERE g.id=ANY($1::bigint[]) AND g.deleted_at IS NULL GROUP BY g.id,s.whitelist_enabled ORDER BY g.id`, pq.Array(groupIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var summary service.GroupWhitelistSummary
		if err := rows.Scan(&summary.GroupID, &summary.Enabled, &summary.MemberCount); err != nil {
			return nil, err
		}
		result = append(result, summary)
	}
	return result, rows.Err()
}
