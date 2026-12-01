package lists

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// TrashTTL is how long a deleted item stays in its list's trash.
const TrashTTL = 30 * 24 * time.Hour

// maxTrashPerUser caps the items in the trash across an owner's lists, so
// deleting and adding again can't fill the disk while trashed items don't
// count against MaxItemsPerUser. Past it, the oldest go for good. A
// variable so tests can lower it.
var maxTrashPerUser = MaxItemsPerUser

// TrashItem is an item in a list's trash.
type TrashItem struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	DeletedAt int64  `json:"deletedAt"` // Unix seconds
}

// trashCutoff is the oldest deleted_at still in the trash.
func (s *Service) trashCutoff() int64 { return s.now() - int64(TrashTTL.Seconds()) }

// validIDs reports whether ids holds at most MaxItems item IDs.
func validIDs(ids []string) bool {
	if len(ids) > MaxItems {
		return false
	}
	for _, id := range ids {
		if !idPattern.MatchString(id) {
			return false
		}
	}
	return true
}

// placeholders returns "?, ?, ?" for n values, and the values as args.
func placeholders(ids []string) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", "), args
}

// trashItems moves the list's live items with these IDs to the trash, and
// deletes for good those whose text is empty or only spaces, since there's
// nothing to bring back; list.js offers Undo by the same rule. It keeps the
// owner's trash within maxTrashPerUser. It returns how many it removed from
// the list.
func (s *Service) trashItems(ctx context.Context, tx *sql.Tx, listID string, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	in, args := placeholders(ids)
	where := `list_id = ? AND deleted_at IS NULL AND id IN (` + in + `)`
	args = append([]any{listID}, args...)
	res, err := tx.ExecContext(ctx, `DELETE FROM items WHERE `+where+` AND trim(text, ' ') = ''`, args...)
	if err != nil {
		return 0, err
	}
	gone, _ := res.RowsAffected()
	res, err = tx.ExecContext(ctx, `UPDATE items SET deleted_at = ? WHERE `+where, append([]any{s.now()}, args...)...)
	if err != nil {
		return 0, err
	}
	trashed, _ := res.RowsAffected()
	if trashed > 0 {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM items WHERE id IN (
			   SELECT items.id FROM items JOIN lists ON lists.id = items.list_id
			   WHERE lists.owner_id = (SELECT owner_id FROM lists WHERE id = ?) AND items.deleted_at IS NOT NULL
			   ORDER BY items.deleted_at DESC, items.rowid DESC LIMIT -1 OFFSET ?)`,
			listID, maxTrashPerUser); err != nil {
			return 0, err
		}
	}
	return gone + trashed, nil
}

// DeleteChecked moves to the trash those of the given items that the caller
// sees as checked, for the owner or a shared person on a collab list. The
// page sends the checked items it shows, so a check made a moment ago on
// another device doesn't delete an item unseen. It returns the list's
// version and the IDs it removed.
func (s *Service) DeleteChecked(ctx context.Context, a Actor, listID string, ids []string) (int64, []string, error) {
	if !validIDs(ids) {
		return 0, nil, ErrInvalid
	}
	var version int64
	gone := []string{}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		role, err := s.itemEditor(ctx, tx, a, listID)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			seesChecked := ownerSeesChecked
			if role == RoleShared {
				seesChecked = sharedSeesChecked
			}
			in, args := placeholders(ids)
			rows, err := tx.QueryContext(ctx,
				`SELECT i.id FROM items i JOIN lists l ON l.id = i.list_id
				 WHERE i.list_id = ? AND i.deleted_at IS NULL AND `+seesChecked+` AND i.id IN (`+in+`)
				 ORDER BY i.position, i.id`,
				append([]any{listID}, args...)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				gone = append(gone, id)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		if len(gone) == 0 {
			return tx.QueryRowContext(ctx, `SELECT version FROM lists WHERE id = ?`, listID).Scan(&version)
		}
		if _, err := s.trashItems(ctx, tx, listID, gone); err != nil {
			return err
		}
		if err := s.edited(ctx, tx, listID); err != nil {
			return err
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, gone, err
}

// Trash returns the list's trash, newest first, for the owner or a shared
// person on a collab list.
func (s *Service) Trash(ctx context.Context, a Actor, listID string) ([]TrashItem, error) {
	if _, err := s.itemEditor(ctx, s.DB, a, listID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, text, deleted_at FROM items WHERE list_id = ? AND deleted_at > ?
		 ORDER BY deleted_at DESC, position, id`, listID, s.trashCutoff())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrashItem{}
	for rows.Next() {
		var it TrashItem
		if err := rows.Scan(&it.ID, &it.Text, &it.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Restore takes the given items out of the trash, back where they were.
// IDs that aren't in the list's trash are skipped. A restore that would pass
// the item limits restores nothing and returns ErrLimit. It returns the
// list's version.
func (s *Service) Restore(ctx context.Context, a Actor, listID string, ids []string) (int64, error) {
	if !validIDs(ids) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.itemEditor(ctx, tx, a, listID); err != nil {
			return err
		}
		var n int64
		if len(ids) > 0 {
			in, args := placeholders(ids)
			where := `list_id = ? AND deleted_at > ? AND id IN (` + in + `)`
			args = append([]any{listID, s.trashCutoff()}, args...)
			var want int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM items WHERE `+where, args...).Scan(&want); err != nil {
				return err
			}
			if err := s.roomFor(ctx, tx, listID, want); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `UPDATE items SET deleted_at = NULL WHERE `+where, args...)
			if err != nil {
				return err
			}
			n, _ = res.RowsAffected()
		}
		if n == 0 {
			return tx.QueryRowContext(ctx, `SELECT version FROM lists WHERE id = ?`, listID).Scan(&version)
		}
		if err := s.edited(ctx, tx, listID); err != nil {
			return err
		}
		var err error
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// PurgeTrash deletes, for good, every item in the trash longer than TrashTTL.
func (s *Service) PurgeTrash(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM items WHERE deleted_at <= ?`, s.trashCutoff())
	return err
}
