// Package lists stores lists and their items, and enforces who can change them.
package lists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"lister/internal/auth"
)

const (
	MaxNameRunes           = 200
	MaxTextRunes           = 1000
	MaxItems               = 1000  // per list
	MaxItemsPerUser        = 10000 // across a user's lists, so one account can't fill the disk
	MaxListsOwned          = 500
	MaxShares              = 20 // people per list
	MaxInvitesPerDay       = 20 // invite emails per owner
	MaxInvitesPerRecipient = 3  // invite emails to one address, across owners
	// MaxInvitesSiteWide keeps invites to a share of the mail provider's
	// daily quota, so sign-in emails always have room. See auth.MaxSignInEmailsPerDay.
	MaxInvitesSiteWide = 25
	inviteWindow       = 24 * time.Hour
	// emptyListAge is how long an empty list waits before the index sweeps
	// it, so a list someone is still filling in isn't swept.
	emptyListAge = time.Hour
)

var (
	// ErrNotFound covers lists and items that don't exist and ones the caller
	// can't see, so responses don't reveal which.
	ErrNotFound = errors.New("lists: not found")
	// ErrForbidden means the caller can see the list but not make this change.
	ErrForbidden = errors.New("lists: not allowed")
	ErrInvalid   = errors.New("lists: invalid input")
	ErrLimit     = errors.New("lists: limit reached")
	ErrSelfShare = errors.New("lists: can't share with yourself")
	// ErrNotEmpty means the list has a title, items, or shares, so it wasn't discarded.
	ErrNotEmpty = errors.New("lists: not empty")
)

// List styles: how a list shows its items. Bullet and number lists keep
// their items' checks but don't show them.
const (
	StyleCheckbox = "checkbox"
	StyleBullet   = "bullet"
	StyleNumber   = "number"
)

func validStyle(s string) bool { return s == StyleCheckbox || s == StyleBullet || s == StyleNumber }

// Roles a caller can have on a list.
const (
	RoleOwner  = "owner"
	RoleShared = "shared"
)

// Actor is the signed-in person making a request.
type Actor struct {
	ID    int64
	Email string
}

type Summary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unchecked int    `json:"unchecked"`
	Total     int    `json:"total"`
	UpdatedAt int64  `json:"updatedAt"`
	CreatedAt int64  `json:"createdAt"`
	Owner     string `json:"owner,omitempty"` // set for lists shared with the caller
	Style     string `json:"style"`
	// The caller's own organization of the list (D117, D118, D120).
	Tags     []string `json:"tags"`
	Archived bool     `json:"archived"`
	Pinned   bool     `json:"pinned"`
}

type Item struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Checked  bool    `json:"checked"`
	Position float64 `json:"position"`
}

// Options are per-list settings that only the owner changes.
type Options struct {
	HideSharedChecks bool `json:"hideSharedChecks"` // the owner doesn't see shared people's checks
	HideOwnerChecks  bool `json:"hideOwnerChecks"`  // shared people don't see the owner's checks
	CheckedLast      bool `json:"checkedLast"`      // checked items sort below the others
	// Christmas gives the list a holiday look for everyone who opens it. It's
	// a sub-option of HideSharedChecks, for gift lists, and is off without it.
	Christmas bool `json:"christmas"`
	// Collab lets shared people add, edit, and remove items (D115).
	Collab bool `json:"collab"`
	// Style is StyleCheckbox, StyleBullet, or StyleNumber. Only checkbox
	// lists show checks; the check options above have no effect on others.
	Style string `json:"style"`
}

type List struct {
	Options Options `json:"options"`
	Role    string  `json:"role"`            // RoleOwner or RoleShared
	Owner   string  `json:"owner,omitempty"` // set for a shared person
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Version int64   `json:"version"`
	Items   []Item  `json:"items"`
	// Unix seconds. EditedAt moves with the title and items, not with checks.
	CreatedAt int64 `json:"createdAt"`
	EditedAt  int64 `json:"editedAt"`
	// Pinned is the caller's own pin (D120).
	Pinned bool `json:"pinned"`
	// Tags and Archived are the owner's own marks, for the list page's
	// Options (D146). A shared person's response leaves them out.
	Tags     []string `json:"tags,omitempty"`
	Archived bool     `json:"archived,omitempty"`
}

// ItemPatch holds the fields a PutItem call sets. Nil fields stay as they
// are. Create allows making the item if it doesn't exist; without it, a
// missing item is ErrNotFound, so an edit can't bring back a deleted item.
type ItemPatch struct {
	Text    *string `json:"text"`
	Checked *bool   `json:"checked"`
	Create  bool    `json:"create"`
	// Restore, with Create, also makes the list again for the caller if it
	// no longer exists, for an owner's page left open on a list swept as
	// empty. Only the owner's page sends it, so a shared person can't take
	// over the ID of a list its owner deleted.
	Restore bool `json:"restore"`
	// Before places the item just before the item with this ID, or at the
	// end of the list when it's "". It moves an existing item, or places a
	// new one. An anchor that no longer exists puts a new item at the end
	// and leaves an existing one where it is, so a move that loses a race
	// with a delete doesn't fail the edits sent with it.
	Before *string `json:"before"`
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

// ValidID reports whether id has the form of a list or item ID.
func ValidID(id string) bool { return idPattern.MatchString(id) }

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

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// access returns the caller's role on the list, or ErrNotFound if the list
// doesn't exist or the caller can't see it. Every method checks access
// through here.
func (s *Service) access(ctx context.Context, q queryer, a Actor, listID string) (string, error) {
	var owner int64
	err := q.QueryRowContext(ctx, `SELECT owner_id FROM lists WHERE id = ?`, listID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if owner == a.ID {
		return RoleOwner, nil
	}
	var one int
	err = q.QueryRowContext(ctx, `SELECT 1 FROM shares WHERE list_id = ? AND email = ?`, listID, a.Email).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return RoleShared, nil
}

// ownerOnly returns nil for the owner, ErrForbidden for a shared person, and
// ErrNotFound for anyone else.
func (s *Service) ownerOnly(ctx context.Context, q queryer, a Actor, listID string) error {
	role, err := s.access(ctx, q, a, listID)
	if err != nil {
		return err
	}
	if role != RoleOwner {
		return ErrForbidden
	}
	return nil
}

// itemEditor returns the caller's role if they can add, edit, and remove
// items: the owner, or a shared person on a collab list. Anyone else who can
// see the list gets ErrForbidden, and a stranger ErrNotFound.
func (s *Service) itemEditor(ctx context.Context, q queryer, a Actor, listID string) (string, error) {
	role, err := s.access(ctx, q, a, listID)
	if err != nil || role == RoleOwner {
		return role, err
	}
	var collab bool
	if err := q.QueryRowContext(ctx, `SELECT collab FROM lists WHERE id = ?`, listID).Scan(&collab); err != nil {
		return "", err
	}
	if !collab {
		return "", ErrForbidden
	}
	return role, nil
}

// Whether an item shows as checked, in SQL, for each view. A check with no
// checked_by, made before it existed or by a deleted user, is never hidden,
// so it shows the same as it did before the hide options existed. Only a
// checkbox list shows checks; other styles keep them hidden.
const (
	ownerSeesChecked  = `(l.style = 'checkbox' AND i.checked = 1 AND NOT (l.hide_shared_checks = 1 AND i.checked_by IS NOT NULL AND i.checked_by != l.owner_id))`
	sharedSeesChecked = `(l.style = 'checkbox' AND i.checked = 1 AND NOT (l.hide_owner_checks = 1 AND i.checked_by IS NOT NULL AND i.checked_by = l.owner_id))`
)

// Index returns the caller's own lists, most recently changed first. It
// first deletes the caller's lists that have been empty for emptyListAge.
func (s *Service) Index(ctx context.Context, a Actor) ([]Summary, error) {
	if _, err := s.DB.ExecContext(ctx,
		`DELETE FROM lists WHERE owner_id = ? AND updated_at <= ? AND `+emptyList,
		a.ID, s.now()-int64(emptyListAge.Seconds())); err != nil {
		return nil, err
	}
	return s.summaries(ctx, a,
		`SELECT l.id, l.name, l.updated_at, l.created_at, count(i.id), coalesce(sum(i.id IS NOT NULL AND NOT `+ownerSeesChecked+`), 0), '', l.style
		 FROM lists l LEFT JOIN items i ON i.list_id = l.id AND i.deleted_at IS NULL
		 WHERE l.owner_id = ?
		 GROUP BY l.id ORDER BY l.updated_at DESC, l.id`, a.ID)
}

// Shared returns lists other people shared with the caller.
func (s *Service) Shared(ctx context.Context, a Actor) ([]Summary, error) {
	return s.summaries(ctx, a,
		`SELECT l.id, l.name, l.updated_at, l.created_at, count(i.id), coalesce(sum(i.id IS NOT NULL AND NOT `+sharedSeesChecked+`), 0), u.email, l.style
		 FROM shares sh
		 JOIN lists l ON l.id = sh.list_id
		 JOIN users u ON u.id = l.owner_id
		 LEFT JOIN items i ON i.list_id = l.id AND i.deleted_at IS NULL
		 WHERE sh.email = ? AND l.owner_id != ?
		 GROUP BY l.id ORDER BY l.updated_at DESC, l.id`, a.Email, a.ID)
}

// summaries runs an index query and adds the caller's tags, archive, and pin.
func (s *Service) summaries(ctx context.Context, a Actor, query string, args ...any) ([]Summary, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := []Summary{}
	for rows.Next() {
		x := Summary{Tags: []string{}}
		if err := rows.Scan(&x.ID, &x.Name, &x.UpdatedAt, &x.CreatedAt, &x.Total, &x.Unchecked, &x.Owner, &x.Style); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.annotate(ctx, a, out)
}

// Get returns a list the caller can see, with its items in order.
func (s *Service) Get(ctx context.Context, a Actor, listID string) (List, error) {
	role, err := s.access(ctx, s.DB, a, listID)
	if err != nil {
		return List{}, err
	}
	l := List{ID: listID, Role: role, Items: []Item{}}
	var owner string
	if err := s.DB.QueryRowContext(ctx,
		`SELECT l.name, l.version, u.email, l.hide_shared_checks, l.hide_owner_checks, l.checked_last, l.christmas, l.collab, l.style, l.created_at, l.edited_at
		 FROM lists l JOIN users u ON u.id = l.owner_id WHERE l.id = ?`,
		listID).Scan(&l.Name, &l.Version, &owner, &l.Options.HideSharedChecks, &l.Options.HideOwnerChecks, &l.Options.CheckedLast, &l.Options.Christmas,
		&l.Options.Collab, &l.Options.Style, &l.CreatedAt, &l.EditedAt); errors.Is(err, sql.ErrNoRows) {
		return List{}, ErrNotFound // deleted since access checked it
	} else if err != nil {
		return List{}, err
	}
	seesChecked := ownerSeesChecked
	if role == RoleShared {
		l.Owner = owner
		// Shared people learn that the owner can't see their checks, so the
		// page can tell them (the owner's call, v0.6.0). They don't learn
		// whether the owner hides their own checks.
		l.Options = Options{HideSharedChecks: l.Options.HideSharedChecks, CheckedLast: l.Options.CheckedLast, Christmas: l.Options.Christmas, Collab: l.Options.Collab, Style: l.Options.Style}
		seesChecked = sharedSeesChecked
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT i.id, i.text, `+seesChecked+`, i.position FROM items i JOIN lists l ON l.id = i.list_id
		 WHERE i.list_id = ? AND i.deleted_at IS NULL ORDER BY i.position, i.id`, listID)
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
	if err := rows.Err(); err != nil {
		return List{}, err
	}
	var archived bool
	err = s.DB.QueryRowContext(ctx,
		`SELECT pinned, archived_at IS NOT NULL FROM list_marks WHERE user_id = ? AND list_id = ?`, a.ID, listID).Scan(&l.Pinned, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil || role != RoleOwner {
		return l, err
	}
	l.Archived = archived
	tags, err := s.DB.QueryContext(ctx, `SELECT tag FROM list_tags WHERE user_id = ? AND list_id = ? ORDER BY tag_key`, a.ID, listID)
	if err != nil {
		return List{}, err
	}
	defer tags.Close()
	for tags.Next() {
		var t string
		if err := tags.Scan(&t); err != nil {
			return List{}, err
		}
		l.Tags = append(l.Tags, t)
	}
	return l, tags.Err()
}

// TagNames returns every tag the caller uses, in order, for the list
// page's tag dialog.
func (s *Service) TagNames(ctx context.Context, a Actor) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT MIN(tag) FROM list_tags WHERE user_id = ? GROUP BY tag_key ORDER BY tag_key`, a.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Style returns the style of a list the caller can see.
func (s *Service) Style(ctx context.Context, a Actor, listID string) (string, error) {
	if _, err := s.access(ctx, s.DB, a, listID); err != nil {
		return "", err
	}
	var style string
	err := s.DB.QueryRowContext(ctx, `SELECT style FROM lists WHERE id = ?`, listID).Scan(&style)
	return style, err
}

// PutList renames a list the caller owns. With create, it also makes the
// list if it doesn't exist. It returns the list's new version.
func (s *Service) PutList(ctx context.Context, a Actor, listID, name string, create bool) (int64, error) {
	if !idPattern.MatchString(listID) || !validText(name, MaxNameRunes) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		err := s.ownerOnly(ctx, tx, a, listID)
		switch {
		case errors.Is(err, ErrNotFound) && create && !s.exists(ctx, tx, listID):
			version = 1
			return s.createList(ctx, tx, a, listID, name)
		case err != nil:
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lists SET name = ?, edited_at = ? WHERE id = ?`, name, s.now(), listID); err != nil {
			return err
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// createList makes a list the caller owns, within MaxListsOwned.
func (s *Service) createList(ctx context.Context, tx *sql.Tx, a Actor, listID, name string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM lists WHERE owner_id = ?`, a.ID).Scan(&n); err != nil {
		return err
	}
	if n >= MaxListsOwned {
		return ErrLimit
	}
	now := s.now()
	_, err := tx.ExecContext(ctx,
		`INSERT INTO lists (id, owner_id, name, created_at, updated_at, edited_at) VALUES (?, ?, ?, ?, ?, ?)`,
		listID, a.ID, name, now, now, now)
	return err
}

// exists reports whether any list has this ID, so a create can't take over
// someone else's list.
func (s *Service) exists(ctx context.Context, tx *sql.Tx, listID string) bool {
	var one int
	return tx.QueryRowContext(ctx, `SELECT 1 FROM lists WHERE id = ?`, listID).Scan(&one) == nil
}

// DeleteList deletes a list the caller owns, with its items and shares.
func (s *Service) DeleteList(ctx context.Context, a Actor, listID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.ownerOnly(ctx, tx, a, listID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ?`, listID)
		return err
	})
}

// PutItem changes the fields set in p. With p.Create, it also makes the item
// if it doesn't exist, before p.Before or at the end of the list. A shared person can only check
// and uncheck existing items, unless the list is in collab mode (itemEditor).
// It returns the list's new version.
func (s *Service) PutItem(ctx context.Context, a Actor, listID, itemID string, p ItemPatch) (int64, error) {
	if !idPattern.MatchString(listID) || !idPattern.MatchString(itemID) ||
		(p.Text == nil && p.Checked == nil && p.Before == nil) ||
		(p.Text != nil && !validText(*p.Text, MaxTextRunes)) ||
		(p.Before != nil && *p.Before != "" && !idPattern.MatchString(*p.Before)) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		role, err := s.access(ctx, tx, a, listID)
		if errors.Is(err, ErrNotFound) && p.Create && p.Restore && !s.exists(ctx, tx, listID) {
			// A page left open on a list that was swept or discarded as empty
			// brings it back, so the new item isn't lost.
			role, err = RoleOwner, s.createList(ctx, tx, a, listID, "")
		}
		if err != nil {
			return err
		}
		if role != RoleOwner && (p.Text != nil || p.Create || p.Before != nil) {
			if _, err := s.itemEditor(ctx, tx, a, listID); err != nil {
				return err
			}
		}
		var itemList string
		var trashed bool
		err = tx.QueryRowContext(ctx, `SELECT list_id, deleted_at IS NOT NULL FROM items WHERE id = ?`, itemID).Scan(&itemList, &trashed)
		now := s.now()
		switch {
		case errors.Is(err, sql.ErrNoRows) && !p.Create:
			return ErrNotFound
		case errors.Is(err, sql.ErrNoRows):
			if err := s.roomFor(ctx, tx, listID, 1); err != nil {
				return err
			}
			before := ""
			if p.Before != nil {
				before = *p.Before
			}
			pos, ok, err := s.placeBefore(ctx, tx, listID, itemID, before)
			if err != nil {
				return err
			}
			if !ok {
				if pos, _, err = s.placeBefore(ctx, tx, listID, itemID, ""); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO items (id, list_id, text, checked, checked_by, position, created_at, updated_at)
				 VALUES (?, ?, coalesce(?, ''), coalesce(?, 0), ?, ?, ?, ?)`,
				itemID, listID, p.Text, p.Checked, checker(p, a), pos, now, now); err != nil {
				return err
			}
		case err != nil:
			return err
		case itemList != listID:
			return ErrNotFound
		case trashed && p.Create:
			// A create that arrives after someone else deleted the item, such
			// as a retry whose first answer was lost. The delete stands, and
			// the page carries on; a 404 on a create would mean the list is gone.
			return tx.QueryRowContext(ctx, `SELECT version FROM lists WHERE id = ?`, listID).Scan(&version)
		case trashed:
			// A trashed item is gone for edits, as a deleted one is.
			return ErrNotFound
		default:
			// Checking records who checked, even over an existing check;
			// clearing a check clears who checked it.
			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET text = coalesce(?, text), checked = coalesce(?, checked),
				 checked_by = CASE WHEN ? THEN ? ELSE checked_by END, updated_at = ? WHERE id = ?`,
				p.Text, p.Checked, p.Checked != nil, checker(p, a), now, itemID); err != nil {
				return err
			}
			if p.Before != nil && *p.Before != itemID {
				pos, ok, err := s.placeBefore(ctx, tx, listID, itemID, *p.Before)
				if err != nil {
					return err
				}
				if ok {
					if _, err := tx.ExecContext(ctx, `UPDATE items SET position = ? WHERE id = ?`, pos, itemID); err != nil {
						return err
					}
				}
			}
		}
		if p.Text != nil || p.Create || p.Before != nil {
			if err := s.edited(ctx, tx, listID); err != nil {
				return err
			}
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// roomFor returns ErrLimit unless the list can take n more items within
// MaxItems, and its owner within MaxItemsPerUser. Items count against the
// list's owner, whoever adds them; items in the trash don't count.
func (s *Service) roomFor(ctx context.Context, tx *sql.Tx, listID string, n int) error {
	var inList, total int
	if err := tx.QueryRowContext(ctx,
		`SELECT coalesce(sum(items.list_id = ?), 0), count(*) FROM items JOIN lists ON lists.id = items.list_id
		 WHERE lists.owner_id = (SELECT owner_id FROM lists WHERE id = ?) AND items.deleted_at IS NULL`,
		listID, listID).Scan(&inList, &total); err != nil {
		return err
	}
	if inList+n > MaxItems || total+n > MaxItemsPerUser {
		return ErrLimit
	}
	return nil
}

// placeBefore finds the position for itemID just before the item before, or
// at the end when before is "", among the list's other items. It reports
// false when the anchor isn't in the list. When halving can't fit a number
// between two neighbors, it renumbers the list's items 1, 2, 3 in their
// current order first. Items in the trash keep their places among the
// others, and the end is after them too, so a restore puts an item back
// where it was. sync.js computes the same order among the items it shows.
func (s *Service) placeBefore(ctx context.Context, tx *sql.Tx, listID, itemID, before string) (float64, bool, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id, position, deleted_at IS NOT NULL FROM items WHERE list_id = ? AND id != ? ORDER BY position, id`, listID, itemID)
	if err != nil {
		return 0, false, err
	}
	var ids []string
	var pos []float64
	at := -1
	for rows.Next() {
		var id string
		var p float64
		var trashed bool
		if err := rows.Scan(&id, &p, &trashed); err != nil {
			rows.Close()
			return 0, false, err
		}
		if id == before && !trashed {
			at = len(ids)
		}
		ids = append(ids, id)
		pos = append(pos, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	if before == "" {
		at = len(ids)
	} else if at < 0 {
		return 0, false, nil
	}
	p, fits := between(pos, at)
	if fits {
		return p, true, nil
	}
	for i, id := range ids {
		pos[i] = float64(i + 1)
		if _, err := tx.ExecContext(ctx, `UPDATE items SET position = ? WHERE id = ?`, pos[i], id); err != nil {
			return 0, false, err
		}
	}
	p, _ = between(pos, at)
	return p, true, nil
}

// between is the position for a new entry at index at of the sorted
// positions pos, and whether it fits strictly between its neighbors.
func between(pos []float64, at int) (float64, bool) {
	switch {
	case len(pos) == 0:
		return 1, true
	case at == len(pos):
		p := pos[at-1] + 1
		return p, p > pos[at-1] && !math.IsInf(p, 0)
	case at == 0:
		p := pos[0] - 1
		return p, p < pos[0] && !math.IsInf(p, 0)
	}
	lo, hi := pos[at-1], pos[at]
	p := lo + (hi-lo)/2
	return p, lo < p && p < hi
}

// checker is the user to record as checking the item: the caller when p
// checks it, and nobody when p clears it or doesn't set the check.
func checker(p ItemPatch, a Actor) any {
	if p.Checked != nil && *p.Checked {
		return a.ID
	}
	return nil
}

// SetOptions sets a list's options. Owner only. An empty style is
// checkbox. It returns the list's new version, so other open pages pick up
// the change.
func (s *Service) SetOptions(ctx context.Context, a Actor, listID string, o Options) (int64, error) {
	if o.Style == "" {
		o.Style = StyleCheckbox
	}
	if !validStyle(o.Style) {
		return 0, ErrInvalid
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.ownerOnly(ctx, tx, a, listID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE lists SET hide_shared_checks = ?, hide_owner_checks = ?, checked_last = ?, christmas = ?, collab = ?, style = ? WHERE id = ?`,
			o.HideSharedChecks, o.HideOwnerChecks, o.CheckedLast, o.Christmas && o.HideSharedChecks, o.Collab, o.Style, listID); err != nil {
			return err
		}
		var err error
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// Export returns a list's title and the list as Markdown, as the owner sees
// it. Owner only.
func (s *Service) Export(ctx context.Context, a Actor, listID string) (string, string, error) {
	if err := s.ownerOnly(ctx, s.DB, a, listID); err != nil {
		return "", "", err
	}
	l, err := s.Get(ctx, a, listID)
	if err != nil {
		return "", "", err
	}
	return l.Name, markdown(l), nil
}

// ExportFile is one list in ExportAll: its title, the Markdown, and whether
// it's shared with the caller rather than owned.
type ExportFile struct {
	Name     string
	Markdown string
	Shared   bool
}

// ExportAll returns every list the caller owns, archived ones included, each
// as Export writes it, then, with shared, every list shared with the caller,
// as the caller sees it. It leaves out untitled lists with no items.
func (s *Service) ExportAll(ctx context.Context, a Actor, shared bool) ([]ExportFile, error) {
	sums, err := s.Index(ctx, a)
	if err != nil {
		return nil, err
	}
	if shared {
		more, err := s.Shared(ctx, a)
		if err != nil {
			return nil, err
		}
		sums = append(sums, more...)
	}
	out := []ExportFile{}
	for _, sum := range sums {
		if sum.Name == "" && sum.Total == 0 {
			continue
		}
		l, err := s.Get(ctx, a, sum.ID)
		if errors.Is(err, ErrNotFound) {
			continue // deleted or unshared since the index was read
		}
		if err != nil {
			return nil, err
		}
		out = append(out, ExportFile{Name: l.Name, Markdown: markdown(l), Shared: l.Role == RoleShared})
	}
	return out, nil
}

// markdown writes a list as the caller sees it, in its style.
func markdown(l List) string {
	var b strings.Builder
	if l.Name != "" {
		fmt.Fprintf(&b, "# %s\n\n", l.Name)
	}
	for n, it := range l.Items {
		text := escapeItem(it.Text)
		switch l.Options.Style {
		case StyleBullet:
			fmt.Fprintf(&b, "- %s\n", text)
		case StyleNumber:
			fmt.Fprintf(&b, "%d. %s\n", n+1, text)
		default:
			box := " "
			if it.Checked {
				box = "x"
			}
			fmt.Fprintf(&b, "- [%s] %s\n", box, text)
		}
	}
	return b.String()
}

// DeleteItem moves an item to the trash, or deletes it for good when its
// text is empty, for the owner or a shared person on a collab list. It
// returns the list's new version.
func (s *Service) DeleteItem(ctx context.Context, a Actor, listID, itemID string) (int64, error) {
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.itemEditor(ctx, tx, a, listID); err != nil {
			return err
		}
		n, err := s.trashItems(ctx, tx, listID, []string{itemID})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		if err := s.edited(ctx, tx, listID); err != nil {
			return err
		}
		version, err = s.bump(ctx, tx, listID)
		return err
	})
	return version, err
}

// Shares returns the addresses a list the caller owns is shared with.
func (s *Service) Shares(ctx context.Context, a Actor, listID string) ([]string, error) {
	if err := s.ownerOnly(ctx, s.DB, a, listID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT email FROM shares WHERE list_id = ? ORDER BY created_at, email`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AddShare shares a list the caller owns with email. It reports whether to
// send an invite: not if the owner hit the daily invite limit, already
// invited this address to this list in the last day, or the address turned
// invites off.
func (s *Service) AddShare(ctx context.Context, a Actor, listID, email string) (bool, error) {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return false, ErrInvalid
	}
	if email == a.Email {
		// Checked before access, so the owner gets a clear message; anyone
		// else trying this on someone's list still gets ErrNotFound below.
		if err := s.ownerOnly(ctx, s.DB, a, listID); err != nil {
			return false, err
		}
		return false, ErrSelfShare
	}
	invite := false
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.ownerOnly(ctx, tx, a, listID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM shares WHERE list_id = ?`, listID).Scan(&n); err != nil {
			return err
		}
		var already int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM shares WHERE list_id = ? AND email = ?`, listID, email).Scan(&already); err != nil {
			return err
		}
		if already > 0 {
			return nil
		}
		if n >= MaxShares {
			return ErrLimit
		}
		now := s.now()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO shares (list_id, email, created_at) VALUES (?, ?, ?)`, listID, email, now); err != nil {
			return err
		}
		// Within a day: an owner sends at most MaxInvitesPerDay invites and at
		// most one to any address, and an address gets at most
		// MaxInvitesPerRecipient from everyone, so lister can't be used to
		// flood someone's inbox.
		since := now - int64(inviteWindow.Seconds())
		if _, err := tx.ExecContext(ctx, `DELETE FROM invites WHERE created_at <= ?`, since); err != nil {
			return err
		}
		var sent, repeat, received int
		if err := tx.QueryRowContext(ctx,
			`SELECT coalesce(sum(owner_id = ?), 0), coalesce(sum(owner_id = ? AND email = ?), 0), coalesce(sum(email = ?), 0)
			 FROM invites WHERE created_at > ? AND (owner_id = ? OR email = ?)`,
			a.ID, a.ID, email, email, since, a.ID, email).Scan(&sent, &repeat, &received); err != nil {
			return err
		}
		if sent >= MaxInvitesPerDay || repeat > 0 || received >= MaxInvitesPerRecipient {
			return nil
		}
		var siteWide int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM invites WHERE created_at > ?`, since).Scan(&siteWide); err != nil {
			return err
		}
		if siteWide >= MaxInvitesSiteWide {
			return nil
		}
		var blocked int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM invite_blocks WHERE email = ?`, email).Scan(&blocked); err != nil {
			return err
		}
		if blocked > 0 {
			return nil
		}
		invite = true
		_, err := tx.ExecContext(ctx,
			`INSERT INTO invites (owner_id, list_id, email, created_at) VALUES (?, ?, ?, ?)`, a.ID, listID, email, now)
		return err
	})
	return invite, err
}

// CancelInvite forgets the most recent invite to email for this list, after
// the email failed to send, so it doesn't count against the limits.
func (s *Service) CancelInvite(ctx context.Context, a Actor, listID, email string) error {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return ErrInvalid
	}
	_, err = s.DB.ExecContext(ctx,
		`DELETE FROM invites WHERE rowid = (SELECT max(rowid) FROM invites WHERE owner_id = ? AND list_id = ? AND email = ?)`,
		a.ID, listID, email)
	return err
}

// RemoveShare stops sharing a list the caller owns with email.
func (s *Service) RemoveShare(ctx context.Context, a Actor, listID, email string) error {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return ErrInvalid
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.ownerOnly(ctx, tx, a, listID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shares WHERE list_id = ? AND email = ?`, listID, email); err != nil {
			return err
		}
		return forgetMarks(ctx, tx, listID, email)
	})
}

// edited records a change to the list's title or items.
func (s *Service) edited(ctx context.Context, tx *sql.Tx, listID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE lists SET edited_at = ? WHERE id = ?`, s.now(), listID)
	return err
}

// emptyList matches a row of lists with no title, no items, and no
// shares. Use it where the table is lists, not an alias.
const emptyList = `name = '' AND NOT EXISTS (SELECT 1 FROM items WHERE items.list_id = lists.id)
	AND NOT EXISTS (SELECT 1 FROM shares WHERE shares.list_id = lists.id)`

// DiscardIfEmpty deletes a list the caller owns if it's empty, or returns
// ErrNotEmpty and changes nothing.
func (s *Service) DiscardIfEmpty(ctx context.Context, a Actor, listID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.ownerOnly(ctx, tx, a, listID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ? AND `+emptyList, listID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrNotEmpty
		}
		return nil
	})
}

// Leave removes the caller's own share of a list. The owner can't leave
// their own list.
func (s *Service) Leave(ctx context.Context, a Actor, listID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		role, err := s.access(ctx, tx, a, listID)
		if err != nil {
			return err
		}
		if role != RoleShared {
			return ErrForbidden
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM shares WHERE list_id = ? AND email = ?`, listID, a.Email)
		if err != nil {
			return err
		}
		return forgetMarks(ctx, tx, listID, a.Email)
	})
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
