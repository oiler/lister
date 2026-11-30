package lists

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Each person organizes their own index: tags (D117), archive (D118), and
// one pin (D120) belong to the person, not the list, so a shared person's
// choices never change the owner's index or anyone else's.

const (
	MaxTagRunes      = 30
	MaxTagsPerList   = 10  // one person's tags on one list
	MaxTagsPerPerson = 100 // distinct tags
)

// Bulk actions.
const (
	BulkArchive   = "archive"
	BulkUnarchive = "unarchive"
	BulkPin       = "pin"
	BulkUnpin     = "unpin"
	BulkTag       = "tag"
	BulkUntag     = "untag"
	BulkDelete    = "delete"
)

// Index sorts.
const (
	SortChanged = "" // last change, newest first; the default
	SortName    = "name"
	SortCreated = "created"
)

// Index views.
const (
	ViewMain     = "" // lists not archived
	ViewArchived = "archived"
	ViewAll      = "all"
)

// IndexQuery filters and sorts the index.
type IndexQuery struct {
	Q    string // part of a title, any case
	Tag  string // one of the person's tags, any case
	Sort string
	View string
}

// View is the index as the query shows it. Pinned is the person's pinned
// list when the view and filters include it; it's left out of Own and Shared.
type View struct {
	Pinned *Summary
	Own    []Summary
	Shared []Summary
	Tags   []string // all the person's tags, for the filter menu
	// Tag is the query's tag in the person's spelling, or empty.
	Tag string
	// Archived counts the person's archived lists, so an empty main view can
	// say where they are.
	Archived int
}

// annotate adds the caller's tags, archive, and pin to summaries.
func (s *Service) annotate(ctx context.Context, a Actor, sums []Summary) error {
	if len(sums) == 0 {
		return nil
	}
	at := make(map[string]int, len(sums))
	for i := range sums {
		at[sums[i].ID] = i
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT list_id, archived_at IS NOT NULL, pinned FROM list_marks WHERE user_id = ?`, a.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var archived, pinned bool
		if err := rows.Scan(&id, &archived, &pinned); err != nil {
			rows.Close()
			return err
		}
		if i, ok := at[id]; ok {
			sums[i].Archived, sums[i].Pinned = archived, pinned
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = s.DB.QueryContext(ctx,
		`SELECT list_id, tag FROM list_tags WHERE user_id = ? ORDER BY tag_key`, a.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, tag string
		if err := rows.Scan(&id, &tag); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			sums[i].Tags = append(sums[i].Tags, tag)
		}
	}
	return rows.Err()
}

// View returns the caller's index, filtered and sorted.
func (s *Service) View(ctx context.Context, a Actor, q IndexQuery) (View, error) {
	own, err := s.Index(ctx, a)
	if err != nil {
		return View{}, err
	}
	shared, err := s.Shared(ctx, a)
	if err != nil {
		return View{}, err
	}
	v := View{Tags: []string{}}
	seen := map[string]bool{}
	for _, x := range append(append([]Summary{}, own...), shared...) {
		if x.Archived {
			v.Archived++
		}
		for _, t := range x.Tags {
			if strings.EqualFold(t, q.Tag) {
				v.Tag = t
			}
			if k := strings.ToLower(t); !seen[k] {
				seen[k] = true
				v.Tags = append(v.Tags, t)
			}
		}
	}
	sort.Slice(v.Tags, func(i, j int) bool { return strings.ToLower(v.Tags[i]) < strings.ToLower(v.Tags[j]) })

	keep := func(x Summary) bool {
		switch q.View {
		case ViewMain:
			if x.Archived {
				return false
			}
		case ViewArchived:
			if !x.Archived {
				return false
			}
		}
		if q.Q != "" && !strings.Contains(strings.ToLower(x.Name), strings.ToLower(strings.TrimSpace(q.Q))) {
			return false
		}
		if q.Tag != "" {
			found := false
			for _, t := range x.Tags {
				found = found || strings.EqualFold(t, q.Tag)
			}
			if !found {
				return false
			}
		}
		return true
	}
	pick := func(in []Summary) []Summary {
		out := []Summary{}
		for _, x := range in {
			if !keep(x) {
				continue
			}
			if x.Pinned && q.View != ViewArchived {
				p := x
				v.Pinned = &p
				continue
			}
			out = append(out, x)
		}
		sortSummaries(out, q.Sort)
		return out
	}
	v.Own, v.Shared = pick(own), pick(shared)
	return v, nil
}

func sortSummaries(xs []Summary, by string) {
	sort.SliceStable(xs, func(i, j int) bool {
		a, b := xs[i], xs[j]
		switch by {
		case SortName:
			// Untitled lists go last.
			if (a.Name == "") != (b.Name == "") {
				return b.Name == ""
			}
			if an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name); an != bn {
				return an < bn
			}
		case SortCreated:
			if a.CreatedAt != b.CreatedAt {
				return a.CreatedAt > b.CreatedAt
			}
		default:
			if a.UpdatedAt != b.UpdatedAt {
				return a.UpdatedAt > b.UpdatedAt
			}
		}
		return a.ID < b.ID
	})
}

// cleanTag trims a tag and checks it.
func cleanTag(t string) (string, bool) {
	t = strings.TrimSpace(t)
	if t == "" || !utf8.ValidString(t) || utf8.RuneCountInString(t) > MaxTagRunes {
		return "", false
	}
	for _, r := range t {
		if !unicode.IsPrint(r) && r != ' ' || unicode.Is(unicode.Cf, r) {
			return "", false
		}
	}
	return t, true
}

// BulkResult counts what a delete did: lists deleted, and shared lists left.
type BulkResult struct {
	Deleted int `json:"deleted"`
	Left    int `json:"left"`
}

// Bulk applies one action to several lists, in one transaction. It checks
// every list first: if the caller can't see one, nothing changes. Delete
// deletes the caller's own lists and leaves shared ones (D119). Pin takes
// exactly one list.
func (s *Service) Bulk(ctx context.Context, a Actor, ids []string, action, tag string) (BulkResult, error) {
	var res BulkResult
	var key string // the tag in lowercase, for matching
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) == 0 || len(ids) > MaxListsOwned {
		return res, ErrInvalid
	}
	for _, id := range ids {
		if !ValidID(id) {
			return res, ErrInvalid
		}
	}
	switch action {
	case BulkArchive, BulkUnarchive, BulkUnpin, BulkDelete:
	case BulkPin:
		if len(ids) != 1 {
			return res, ErrInvalid
		}
	case BulkTag, BulkUntag:
		var ok bool
		if tag, ok = cleanTag(tag); !ok {
			return res, ErrInvalid
		}
		key = strings.ToLower(tag)
	default:
		return res, ErrInvalid
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		roles := make([]string, len(ids))
		for i, id := range ids {
			role, err := s.access(ctx, tx, a, id)
			if err != nil {
				return err
			}
			roles[i] = role
		}
		now := s.now()
		mark := func(id, set string, args ...any) error {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO list_marks (user_id, list_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, a.ID, id); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE list_marks SET `+set+` WHERE user_id = ? AND list_id = ?`,
				append(args, a.ID, id)...)
			return err
		}
		if action == BulkTag {
			// Reuse the person's spelling of a tag they already have.
			var existing string
			err := tx.QueryRowContext(ctx, `SELECT tag FROM list_tags WHERE user_id = ? AND tag_key = ? LIMIT 1`, a.ID, key).Scan(&existing)
			switch {
			case err == nil:
				tag = existing
			case errors.Is(err, sql.ErrNoRows):
				var n int
				if err := tx.QueryRowContext(ctx,
					`SELECT count(DISTINCT tag_key) FROM list_tags WHERE user_id = ?`, a.ID).Scan(&n); err != nil {
					return err
				}
				if n >= MaxTagsPerPerson {
					return ErrLimit
				}
			default:
				return err
			}
		}
		if action == BulkPin {
			if _, err := tx.ExecContext(ctx, `UPDATE list_marks SET pinned = 0 WHERE user_id = ? AND pinned = 1`, a.ID); err != nil {
				return err
			}
		}
		for i, id := range ids {
			var err error
			switch action {
			case BulkArchive:
				err = mark(id, `archived_at = ?, pinned = 0`, now)
			case BulkUnarchive:
				err = mark(id, `archived_at = NULL`)
			case BulkPin:
				err = mark(id, `pinned = 1, archived_at = NULL`)
			case BulkUnpin:
				err = mark(id, `pinned = 0`)
			case BulkTag:
				var have, n int
				if err := tx.QueryRowContext(ctx,
					`SELECT coalesce(sum(tag_key = ?), 0), count(*) FROM list_tags WHERE user_id = ? AND list_id = ?`,
					key, a.ID, id).Scan(&have, &n); err != nil {
					return err
				}
				if have == 0 && n >= MaxTagsPerList {
					return ErrLimit
				}
				_, err = tx.ExecContext(ctx,
					`INSERT INTO list_tags (user_id, list_id, tag, tag_key) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, a.ID, id, tag, key)
			case BulkUntag:
				_, err = tx.ExecContext(ctx,
					`DELETE FROM list_tags WHERE user_id = ? AND list_id = ? AND tag_key = ?`, a.ID, id, key)
			case BulkDelete:
				if roles[i] == RoleOwner {
					_, err = tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ?`, id)
					res.Deleted++
				} else {
					if _, err = tx.ExecContext(ctx, `DELETE FROM shares WHERE list_id = ? AND email = ?`, id, a.Email); err == nil {
						err = forgetMarks(ctx, tx, id, a.Email)
					}
					res.Left++
				}
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return BulkResult{}, err
	}
	return res, nil
}

// forgetMarks deletes a person's archive, pin, and tags on a list they no
// longer share, so nothing stale is left if it's shared with them again.
func forgetMarks(ctx context.Context, tx *sql.Tx, listID, email string) error {
	for _, q := range []string{
		`DELETE FROM list_marks WHERE list_id = ? AND user_id = (SELECT id FROM users WHERE email = ?)`,
		`DELETE FROM list_tags WHERE list_id = ? AND user_id = (SELECT id FROM users WHERE email = ?)`,
	} {
		if _, err := tx.ExecContext(ctx, q, listID, email); err != nil {
			return err
		}
	}
	return nil
}
