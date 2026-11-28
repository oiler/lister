package lists

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// NewItem is an item for Create: its text and whether it starts checked.
type NewItem struct {
	Text    string
	Checked bool
}

// ImportError says which line of a Markdown import was refused. It wraps
// ErrInvalid.
type ImportError struct {
	Line int // 1-based; 0 when the problem isn't one line
	Msg  string
}

func (e *ImportError) Error() string {
	if e.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("Line %d: %s", e.Line, e.Msg)
}

func (e *ImportError) Unwrap() error { return ErrInvalid }

// A list item: a bullet or number, then an optional [ ], [x], or [X]
// followed by a space or the end of the line, then the text.
var itemLine = regexp.MustCompile(`^(?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[([ xX])\](?:[ \t]+|$))?(.*)$`)

// ParseMarkdown reads a Markdown checklist: the first "# " heading before any
// item is the title, and each bullet or numbered line is an item, checked
// when it starts with [x]. Other lines are skipped, and so are items with no
// text and rules such as "* * *". It reads Export's output back exactly,
// apart from those items and spaces at the ends of the title and items.
func ParseMarkdown(md string) (string, []NewItem, error) {
	var title string
	items := []NewItem{}
	for n, line := range strings.Split(md, "\n") {
		// Tabs would fail validText, and in pasted text they're spacing.
		line = strings.TrimSpace(strings.ReplaceAll(line, "\t", " "))
		if len(items) == 0 && title == "" && strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(line[2:])
			if !validText(title, MaxNameRunes) {
				return "", nil, &ImportError{n + 1, fmt.Sprintf("The title is over %d characters or has a control character.", MaxNameRunes)}
			}
			continue
		}
		m := itemLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text := strings.TrimSpace(m[2])
		if strings.Trim(text, "-*_ ") == "" {
			continue // empty, or a rule such as "* * *" or "- - -"
		}
		if !validText(text, MaxTextRunes) {
			return "", nil, &ImportError{n + 1, fmt.Sprintf("The item is over %d characters or has a control character.", MaxTextRunes)}
		}
		if len(items) == MaxItems {
			return "", nil, &ImportError{0, fmt.Sprintf("A list holds up to %d items.", MaxItems)}
		}
		items = append(items, NewItem{Text: text, Checked: m[1] == "x" || m[1] == "X"})
	}
	if len(items) == 0 {
		return "", nil, &ImportError{0, "No checklist items found."}
	}
	return title, items, nil
}

// Import creates a list the caller owns from a Markdown checklist, and
// returns its ID. A refused line creates nothing.
func (s *Service) Import(ctx context.Context, a Actor, md string) (string, error) {
	title, items, err := ParseMarkdown(md)
	if err != nil {
		return "", err
	}
	return s.Create(ctx, a, title, items)
}

// NewID returns a random UUID version 4, the form of list and item IDs.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)            // never fails; see crypto/rand
	b[6] = b[6]&0x0f | 0x40 // UUID version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 9562 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Create makes a list the caller owns, with a title and items, in one
// transaction, and returns its ID.
func (s *Service) Create(ctx context.Context, a Actor, name string, items []NewItem) (string, error) {
	if !validText(name, MaxNameRunes) || len(items) > MaxItems {
		return "", ErrInvalid
	}
	for _, it := range items {
		if !validText(it.Text, MaxTextRunes) {
			return "", ErrInvalid
		}
	}
	listID := NewID()
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.createList(ctx, tx, a, listID, name); err != nil {
			return err
		}
		return s.appendItems(ctx, tx, a, listID, items)
	})
	if err != nil {
		return "", err
	}
	return listID, nil
}

// AddItems adds unchecked items to the end of a list, for the owner or a
// shared person on a collab list, and returns the list's new version.
func (s *Service) AddItems(ctx context.Context, a Actor, listID string, texts []string) (int64, error) {
	if len(texts) == 0 || len(texts) > MaxItems {
		return 0, ErrInvalid
	}
	items := make([]NewItem, len(texts))
	for i, t := range texts {
		if !validText(t, MaxTextRunes) {
			return 0, ErrInvalid
		}
		items[i] = NewItem{Text: t}
	}
	var version int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.itemEditor(ctx, tx, a, listID); err != nil {
			return err
		}
		if err := s.appendItems(ctx, tx, a, listID, items); err != nil {
			return err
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

// appendItems inserts items at the end of a list, within MaxItems and the
// list owner's MaxItemsPerUser. Checked items record the caller as checker.
func (s *Service) appendItems(ctx context.Context, tx *sql.Tx, a Actor, listID string, items []NewItem) error {
	var n int
	var last float64
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*), coalesce(max(position), 0) FROM items WHERE list_id = ?`, listID).Scan(&n, &last); err != nil {
		return err
	}
	var total int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM items JOIN lists ON lists.id = items.list_id
		 WHERE lists.owner_id = (SELECT owner_id FROM lists WHERE id = ?)`,
		listID).Scan(&total); err != nil {
		return err
	}
	if n+len(items) > MaxItems || total+len(items) > MaxItemsPerUser {
		return ErrLimit
	}
	now := s.now()
	for i, it := range items {
		var by any
		if it.Checked {
			by = a.ID
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO items (id, list_id, text, checked, checked_by, position, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			NewID(), listID, it.Text, it.Checked, by, last+float64(i+1), now, now); err != nil {
			return err
		}
	}
	return nil
}
