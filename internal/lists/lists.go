// Package lists stores lists and their items, and enforces who can change them.
package lists

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNameRunes  = 200
	MaxTextRunes  = 1000
	MaxItems      = 1000 // per list
	MaxListsOwned = 500
)

var (
	// ErrNotFound covers lists and items that don't exist and ones the user
	// can't see, so responses don't reveal which.
	ErrNotFound = errors.New("lists: not found")
	ErrInvalid  = errors.New("lists: invalid input")
	ErrLimit    = errors.New("lists: limit reached")
)

type Summary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unchecked int    `json:"unchecked"`
	Total     int    `json:"total"`
	UpdatedAt int64  `json:"updatedAt"`
}

type Item struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Checked  bool    `json:"checked"`
	Position float64 `json:"position"`
}

type List struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int64  `json:"version"`
	Items   []Item `json:"items"`
}

// ItemPatch holds the fields a PutItem call sets. Nil fields stay as they
// are. Create allows making the item if it doesn't exist; without it, a
// missing item is ErrNotFound, so an edit can't bring back a deleted item.
type ItemPatch struct {
	Text    *string `json:"text"`
	Checked *bool   `json:"checked"`
	Create  bool    `json:"create"`
}

type Service struct {
	DB  *sql.DB
	Now func() time.Time // replaced in tests
}

func (s *Service) now() int64 {
	if s.Now != nil {
		return s.Now().Unix()
	}
	return time.Now().Unix()
}

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// validText rejects invalid UTF-8, control characters (including newlines),
// and strings longer than max runes.
func validText(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Index returns the user's lists, most recently changed first.
func (s *Service) Index(ctx context.Context, userID int64) ([]Summary, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT l.id, l.name, l.updated_at,
		        count(i.id), coalesce(sum(i.checked = 0), 0)
		 FROM lists l LEFT JOIN items i ON i.list_id = l.id
		 WHERE l.owner_id = ?
		 GROUP BY l.id ORDER BY l.updated_at DESC, l.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		if err := rows.Scan(&x.ID, &x.Name, &x.UpdatedAt, &x.Total, &x.Unchecked); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ValidID reports whether id has the form of a list or item ID.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Get returns a list the user owns, with its items in order.
func (s *Service) Get(ctx context.Context, userID int64, listID string) (List, error) {
	l := List{ID: listID, Items: []Item{}}
	err := s.DB.QueryRowContext(ctx,
		`SELECT name, version FROM lists WHERE id = ? AND owner_id = ?`, listID, userID).Scan(&l.Name, &l.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return List{}, ErrNotFound
	}
	if err != nil {
		return List{}, err
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, text, checked, position FROM items WHERE list_id = ? ORDER BY position, id`, listID)
	if err != nil {
		return List{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Text, &it.Checked, &it.Position); err != nil {
			return List{}, err
		}
		l.Items = append(l.Items, it)
	}
	return l, rows.Err()
}

// PutList renames a list the user owns. With create, it also makes the list
// if it doesn't exist. It returns the list's new version.
func (s *Service) PutList(ctx context.Context, userID int64, listID, name string, create bool) (int64, error) {
	if !idPattern.MatchString(listID) || !validText(name, MaxNameRunes) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var owner int64
		err := tx.QueryRowContext(ctx, `SELECT owner_id FROM lists WHERE id = ?`, listID).Scan(&owner)
		switch {
		case errors.Is(err, sql.ErrNoRows) && !create:
			return ErrNotFound
		case errors.Is(err, sql.ErrNoRows):
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lists WHERE owner_id = ?`, userID).Scan(&n); err != nil {
				return err
			}
			if n >= MaxListsOwned {
				return ErrLimit
			}
			now := s.now()
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO lists (id, owner_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
				listID, userID, name, now, now); err != nil {
				return err
			}
			version = 1
			return nil
		case err != nil:
			return err
		case owner != userID:
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET name = ? WHERE id = ?`, name, listID); err != nil {
			return err
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// DeleteList deletes a list the user owns, and its items.
func (s *Service) DeleteList(ctx context.Context, userID int64, listID string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM lists WHERE id = ? AND owner_id = ?`, listID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// PutItem changes the fields set in p. With p.Create, it also makes the item
// at the end of the list if it doesn't exist. It returns the list's new version.
func (s *Service) PutItem(ctx context.Context, userID int64, listID, itemID string, p ItemPatch) (int64, error) {
	if !idPattern.MatchString(listID) || !idPattern.MatchString(itemID) ||
		(p.Text == nil && p.Checked == nil) ||
		(p.Text != nil && !validText(*p.Text, MaxTextRunes)) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.owns(ctx, tx, userID, listID); err != nil {
			return err
		}
		var itemList string
		err := tx.QueryRowContext(ctx, `SELECT list_id FROM items WHERE id = ?`, itemID).Scan(&itemList)
		now := s.now()
		switch {
		case errors.Is(err, sql.ErrNoRows) && !p.Create:
			return ErrNotFound
		case errors.Is(err, sql.ErrNoRows):
			var n int
			var last float64
			if err := tx.QueryRowContext(ctx,
				`SELECT count(*), coalesce(max(position), 0) FROM items WHERE list_id = ?`, listID).Scan(&n, &last); err != nil {
				return err
			}
			if n >= MaxItems {
				return ErrLimit
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO items (id, list_id, text, checked, position, created_at, updated_at)
				 VALUES (?, ?, coalesce(?, ''), coalesce(?, 0), ?, ?, ?)`,
				itemID, listID, p.Text, p.Checked, last+1, now, now); err != nil {
				return err
			}
		case err != nil:
			return err
		case itemList != listID:
			return ErrNotFound
		default:
			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET text = coalesce(?, text), checked = coalesce(?, checked), updated_at = ? WHERE id = ?`,
				p.Text, p.Checked, now, itemID); err != nil {
				return err
			}
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// DeleteItem deletes an item from a list the user owns. It returns the
// list's new version.
func (s *Service) DeleteItem(ctx context.Context, userID int64, listID, itemID string) (int64, error) {
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.owns(ctx, tx, userID, listID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM items WHERE id = ? AND list_id = ?`, itemID, listID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrNotFound
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

func (s *Service) owns(ctx context.Context, tx *sql.Tx, userID int64, listID string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM lists WHERE id = ? AND owner_id = ?`, listID, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// bump records a change to the list and returns its new version.
func (s *Service) bump(ctx context.Context, tx *sql.Tx, listID string) (int64, error) {
	var v int64
	err := tx.QueryRowContext(ctx,
		`UPDATE lists SET version = version + 1, updated_at = ? WHERE id = ? RETURNING version`,
		s.now(), listID).Scan(&v)
	return v, err
}

func (s *Service) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
