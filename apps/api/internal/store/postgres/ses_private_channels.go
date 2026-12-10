package postgres

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/postgres/storedb"
)

// seedPrivateChannelAudienceTx atomically restricts a newly created private
// channel on top of upstream's channel_audiences + channel_members tables.
// Requested human members, the creator, and every non-guest bot in the
// workspace are inserted into channel_members, and the sorted member IDs are
// returned so channel.created is delivered only to authorized recipients.
func seedPrivateChannelAudienceTx(ctx context.Context, tx *sql.Tx, workspaceID, channelID, creatorID string, memberIDs []string) ([]string, error) {
	q := storedb.New(tx)
	if err := q.PutChannelAudience(ctx, storedb.PutChannelAudienceParams{
		ChannelID:  channelID,
		Restricted: 1,
	}); err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(memberIDs)+4)
	ids := make([]string, 0, len(memberIDs)+4)
	addValidated := func(id string) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil
		}
		if _, ok := seen[id]; ok {
			return nil
		}
		role, err := memberRoleTx(ctx, tx, workspaceID, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errors.New("channel member must belong to the workspace")
			}
			return err
		}
		if role == store.WorkspaceRoleGuest {
			return store.ErrModerationRestricted
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
		return nil
	}

	if err := addValidated(creatorID); err != nil {
		return nil, err
	}
	for _, id := range memberIDs {
		if err := addValidated(id); err != nil {
			return nil, err
		}
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT wm.user_id
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1 AND u.kind = 'bot' AND wm.role <> $2`,
		workspaceID, store.WorkspaceRoleGuest,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var botID string
		if err := rows.Scan(&botID); err != nil {
			return nil, err
		}
		if _, ok := seen[botID]; !ok {
			seen[botID] = struct{}{}
			ids = append(ids, botID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) > 1000 {
		return nil, errors.New("at most 1000 channel members are allowed")
	}
	slices.Sort(ids)
	for _, id := range ids {
		if err := q.AddChannelMember(ctx, storedb.AddChannelMemberParams{
			ChannelID:   channelID,
			WorkspaceID: workspaceID,
			UserID:      id,
		}); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// addBotToRestrictedChannelsTx grants a newly created workspace bot membership
// in every existing restricted channel in that workspace.
func addBotToRestrictedChannelsTx(ctx context.Context, tx *sql.Tx, workspaceID, botUserID string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO channel_members (channel_id, workspace_id, user_id)
		SELECT ca.channel_id, c.workspace_id, $1
		FROM channel_audiences ca
		JOIN channels c ON c.id = ca.channel_id
		WHERE c.workspace_id = $2 AND ca.restricted = 1
		ON CONFLICT (channel_id, user_id) DO NOTHING`,
		botUserID, workspaceID,
	)
	return err
}
