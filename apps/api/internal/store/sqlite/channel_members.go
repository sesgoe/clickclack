package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

// requirePrivateChannelAccessTx enforces private channel membership for human
// workspace members while granting all workspace bots automatic visibility.
func requirePrivateChannelAccessTx(ctx context.Context, tx *sql.Tx, workspaceID, channelID, userID string) error {
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT kind FROM channels WHERE id = ? AND workspace_id = ?`, channelID, workspaceID).Scan(&kind); err != nil {
		return err
	}
	if kind != "private" {
		return nil
	}
	var userKind string
	if err := tx.QueryRowContext(ctx, `SELECT kind FROM users WHERE id = ?`, userID).Scan(&userKind); err != nil {
		return err
	}
	if userKind == "bot" {
		return nil
	}
	var one int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM channel_members WHERE channel_id = ? AND user_id = ?`, channelID, userID).Scan(&one); err != nil {
		return err
	}
	return nil
}

func seedPrivateChannelMembersTx(ctx context.Context, tx *sql.Tx, workspaceID, channelID, creatorID string, memberIDs []string) error {
	seen := make(map[string]struct{}, len(memberIDs)+1)
	ordered := make([]string, 0, len(memberIDs)+1)
	addCandidate := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
	}
	addCandidate(creatorID)
	for _, id := range memberIDs {
		addCandidate(id)
	}
	createdAt := now()
	for _, id := range ordered {
		var userKind, role string
		err := tx.QueryRowContext(ctx, `
			SELECT u.kind, wm.role
			FROM workspace_members wm
			JOIN users u ON u.id = wm.user_id
			WHERE wm.workspace_id = ? AND wm.user_id = ?`, workspaceID, id).Scan(&userKind, &role)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errors.New("channel member must belong to the workspace")
			}
			return err
		}
		if role == store.WorkspaceRoleGuest {
			return store.ErrModerationRestricted
		}
		if userKind == "bot" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO channel_members (channel_id, user_id, added_by, created_at)
			VALUES (?, ?, ?, ?)`, channelID, id, creatorID, createdAt); err != nil {
			return err
		}
	}
	return nil
}

func privateChannelRecipientUserIDsTx(ctx context.Context, tx *sql.Tx, workspaceID, channelID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT user_id FROM channel_members WHERE channel_id = ?
		UNION
		SELECT wm.user_id
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = ? AND u.kind = 'bot'`, channelID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		out = append(out, userID)
	}
	return out, rows.Err()
}

func (s *Store) ListChannelMembers(ctx context.Context, channelID, requesterID string) ([]store.User, error) {
	ch, err := s.GetChannel(ctx, channelID, requesterID)
	if err != nil {
		return nil, err
	}
	if ch.Kind != "private" {
		return []store.User{}, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.kind, u.display_name, u.handle, u.avatar_url, u.created_at
		FROM channel_members cm
		JOIN users u ON u.id = cm.user_id
		WHERE cm.channel_id = ?
		ORDER BY LOWER(u.display_name), u.id`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]store.User, 0)
	for rows.Next() {
		var u store.User
		if err := rows.Scan(&u.ID, &u.Kind, &u.DisplayName, &u.Handle, &u.AvatarURL, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) AddChannelMember(ctx context.Context, channelID, actorUserID, targetUserID string) (store.Event, error) {
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" {
		return store.Event{}, errors.New("user_id is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Event{}, err
	}
	defer tx.Rollback()
	var workspaceID, kind string
	if err := tx.QueryRowContext(ctx, `SELECT workspace_id, kind FROM channels WHERE id = ?`, channelID).Scan(&workspaceID, &kind); err != nil {
		return store.Event{}, err
	}
	if err := requireMembershipTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return store.Event{}, err
	}
	if err := requireGuestChannelAccessTx(ctx, tx, workspaceID, channelID, actorUserID); err != nil {
		return store.Event{}, err
	}
	if err := requireNonGuestTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return store.Event{}, err
	}
	if err := requireNoModerationBlockTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return store.Event{}, err
	}
	if kind != "private" {
		return store.Event{}, errors.New("only private channels have explicit members")
	}
	var targetKind, targetRole string
	if err := tx.QueryRowContext(ctx, `
		SELECT u.kind, wm.role
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = ? AND wm.user_id = ?`, workspaceID, targetUserID).Scan(&targetKind, &targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return store.Event{}, errors.New("user is not a member of this workspace")
		}
		return store.Event{}, err
	}
	if targetRole == store.WorkspaceRoleGuest {
		return store.Event{}, store.ErrModerationRestricted
	}
	if targetKind == "bot" {
		return store.Event{}, nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO channel_members (channel_id, user_id, added_by, created_at)
		VALUES (?, ?, ?, ?)`, channelID, targetUserID, actorUserID, now()); err != nil {
		return store.Event{}, err
	}
	event, err := insertEventWithRecipients(ctx, tx, workspaceID, channelID, "channel.created", nil, map[string]string{"channel_id": channelID}, []string{targetUserID})
	if err != nil {
		return store.Event{}, err
	}
	return event, tx.Commit()
}

func (s *Store) RemoveChannelMember(ctx context.Context, channelID, actorUserID, targetUserID string) error {
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" {
		return errors.New("user_id is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var workspaceID, kind string
	if err := tx.QueryRowContext(ctx, `SELECT workspace_id, kind FROM channels WHERE id = ?`, channelID).Scan(&workspaceID, &kind); err != nil {
		return err
	}
	if err := requireMembershipTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return err
	}
	if err := requireGuestChannelAccessTx(ctx, tx, workspaceID, channelID, actorUserID); err != nil {
		return err
	}
	if err := requireNonGuestTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return err
	}
	if err := requireNoModerationBlockTx(ctx, tx, workspaceID, actorUserID); err != nil {
		return err
	}
	if kind != "private" {
		return errors.New("only private channels have explicit members")
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM channel_members WHERE channel_id = ?`, channelID).Scan(&count); err != nil {
		return err
	}
	if count <= 1 {
		return errors.New("cannot remove the last member of a private channel")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM channel_members WHERE channel_id = ? AND user_id = ?`, channelID, targetUserID); err != nil {
		return err
	}
	return tx.Commit()
}
