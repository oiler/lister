package lists

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// listWith makes a list owned by a with one item per text, ids 10, 11, ...
func listWith(t *testing.T, s *Service, a Actor, texts ...string) {
	t.Helper()
	if _, err := s.PutList(ctx, a, id(1), "", true); err != nil {
		t.Fatal(err)
	}
	for i, text := range texts {
		if _, err := s.PutItem(ctx, a, id(1), id(10+i), ItemPatch{Text: ptr(text), Create: true}); err != nil {
			t.Fatal(err)
		}
	}
}

func texts(t *testing.T, s *Service, a Actor) []string {
	t.Helper()
	l, err := s.Get(ctx, a, id(1))
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, it := range l.Items {
		out = append(out, it.Text)
	}
	return out
}

func trashTexts(t *testing.T, s *Service, a Actor) []string {
	t.Helper()
	tr, err := s.Trash(ctx, a, id(1))
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, it := range tr {
		out = append(out, it.Text)
	}
	return out
}

func TestDeleteMovesToTrashAndRestorePutsBack(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk", "eggs", "bread")
	if _, err := s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Checked: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteItem(ctx, ana, id(1), id(11)); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, s, ana); !slices.Equal(got, []string{"milk", "bread"}) {
		t.Fatalf("list: %v", got)
	}
	if got := trashTexts(t, s, ana); !slices.Equal(got, []string{"eggs"}) {
		t.Fatalf("trash: %v", got)
	}
	sums, _ := s.Index(ctx, ana)
	if sums[0].Total != 2 || sums[0].Unchecked != 2 {
		t.Fatalf("index counts trashed items: %+v", sums[0])
	}
	if _, md, err := s.Export(ctx, ana, id(1)); err != nil || md != "- [ ] milk\n- [ ] bread\n" {
		t.Fatalf("export: %q", md)
	}
	// An edit to a trashed item is not found, as for a deleted one.
	if _, err := s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Text: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit trashed: %v", err)
	}
	if _, err := s.Restore(ctx, ana, id(1), []string{id(11), id(99)}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Get(ctx, ana, id(1))
	if len(l.Items) != 3 || l.Items[1].Text != "eggs" || !l.Items[1].Checked {
		t.Fatalf("restored: %+v", l.Items)
	}
	if got := trashTexts(t, s, ana); len(got) != 0 {
		t.Fatalf("trash after restore: %v", got)
	}
}

func TestEmptyItemIsDeletedForGood(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk")
	if _, err := s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Text: ptr(""), Create: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteItem(ctx, ana, id(1), id(11)); err != nil {
		t.Fatal(err)
	}
	if got := trashTexts(t, s, ana); len(got) != 0 {
		t.Fatalf("trash: %v", got)
	}
	if _, err := s.DeleteItem(ctx, ana, id(1), id(11)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestDeleteTwiceIsNotFound(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk")
	if _, err := s.DeleteItem(ctx, ana, id(1), id(10)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteItem(ctx, ana, id(1), id(10)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestDeleteCheckedTakesOnlyVisibleChecks(t *testing.T) {
	s, ana, bo := sharedList(t)
	for i, text := range []string{"a", "b", "c", "d"} {
		if _, err := s.PutItem(ctx, ana, id(1), id(20+i), ItemPatch{Text: ptr(text), Create: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, Collab: true}); err != nil {
		t.Fatal(err)
	}
	s.PutItem(ctx, ana, id(1), id(20), ItemPatch{Checked: ptr(true)})
	s.PutItem(ctx, bo, id(1), id(21), ItemPatch{Checked: ptr(true)})
	// Ana asks for every item; only her own check is visible to her, and d
	// isn't checked at all.
	_, gone, err := s.DeleteChecked(ctx, ana, id(1), []string{id(20), id(21), id(23), id(99)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gone, []string{id(20)}) {
		t.Fatalf("deleted %v", gone)
	}
	// Bo sees his own check.
	if _, gone, err = s.DeleteChecked(ctx, bo, id(1), []string{id(21)}); err != nil || !slices.Equal(gone, []string{id(21)}) {
		t.Fatalf("bo deleted %v, %v", gone, err)
	}
	if got := trashTexts(t, s, bo); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("trash, newest first: %v", got)
	}
}

func TestTrashIsForItemEditors(t *testing.T) {
	s, ana, bo := sharedList(t)
	if _, err := s.PutItem(ctx, ana, id(1), id(20), ItemPatch{Text: ptr("a"), Create: true}); err != nil {
		t.Fatal(err)
	}
	s.DeleteItem(ctx, ana, id(1), id(20))
	if _, err := s.Trash(ctx, bo, id(1)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("trash without collab: %v", err)
	}
	if _, err := s.Restore(ctx, bo, id(1), []string{id(20)}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("restore without collab: %v", err)
	}
	if _, _, err := s.DeleteChecked(ctx, bo, id(1), []string{id(20)}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete checked without collab: %v", err)
	}
	stranger := Actor{ID: 99, Email: "x@example.com"}
	if _, err := s.Trash(ctx, stranger, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
}

func TestTrashExpiresAfterThirtyDays(t *testing.T) {
	s, ana, _ := newService(t)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	listWith(t, s, ana, "milk", "eggs")
	s.DeleteItem(ctx, ana, id(1), id(10))
	now = now.Add(TrashTTL - time.Hour)
	s.DeleteItem(ctx, ana, id(1), id(11))
	now = now.Add(2 * time.Hour)
	if got := trashTexts(t, s, ana); !slices.Equal(got, []string{"eggs"}) {
		t.Fatalf("trash: %v", got)
	}
	if _, err := s.Restore(ctx, ana, id(1), []string{id(10)}); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, s, ana); len(got) != 0 {
		t.Fatalf("restored an expired item: %v", got)
	}
	if err := s.PurgeTrash(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM items`).Scan(&n)
	if n != 1 {
		t.Fatalf("rows after purge: %d", n)
	}
}

func TestTrashKeepsAListFromBeingEmpty(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk")
	s.DeleteItem(ctx, ana, id(1), id(10))
	if err := s.DiscardIfEmpty(ctx, ana, id(1)); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("discard: %v", err)
	}
}

func TestTrashedItemsDontCountAgainstLimits(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana)
	for i := range MaxItems {
		if _, err := s.PutItem(ctx, ana, id(1), id(1000+i), ItemPatch{Text: ptr("x"), Create: true}); err != nil {
			t.Fatal(err)
		}
	}
	s.DeleteItem(ctx, ana, id(1), id(1000))
	if _, err := s.PutItem(ctx, ana, id(1), id(5000), ItemPatch{Text: ptr("y"), Create: true}); err != nil {
		t.Fatalf("add after trashing one: %v", err)
	}
	// The list is full again, so restoring would pass the limit.
	if _, err := s.Restore(ctx, ana, id(1), []string{id(1000)}); !errors.Is(err, ErrLimit) {
		t.Fatalf("restore over limit: %v", err)
	}
}

func TestMoveAnchoredOnTrashedItemStays(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "a", "b", "c")
	s.DeleteItem(ctx, ana, id(1), id(10))
	if _, err := s.PutItem(ctx, ana, id(1), id(12), ItemPatch{Before: ptr(id(10))}); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, s, ana); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("order: %v", got)
	}
}

func TestRestoreKeepsItsPlaceAfterAnAdd(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "a", "b", "c")
	s.DeleteItem(ctx, ana, id(1), id(12))
	if _, err := s.PutItem(ctx, ana, id(1), id(13), ItemPatch{Text: ptr("d"), Create: true}); err != nil {
		t.Fatal(err)
	}
	// The agents' add_items appends too, after a trashed item far down.
	s.DeleteItem(ctx, ana, id(1), id(13))
	if _, err := s.DB.Exec(`UPDATE items SET position = 10 WHERE id = ?`, id(13)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddItems(ctx, ana, id(1), []string{"e"}); err != nil {
		t.Fatal(err)
	}
	s.Restore(ctx, ana, id(1), []string{id(12), id(13)})
	if got := texts(t, s, ana); !slices.Equal(got, []string{"a", "b", "c", "d", "e"}) {
		t.Fatalf("order: %v", got)
	}
}

func TestRestoreKeepsItsPlaceAfterRenumbering(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "a", "t", "b")
	s.DeleteItem(ctx, ana, id(1), id(11))
	// No number fits between t and b, so placing before b renumbers.
	if _, err := s.DB.Exec(`UPDATE items SET position = CASE id WHEN ? THEN 1 WHEN ? THEN 1.5 ELSE 1.5000000000000002 END`, id(10), id(11)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(13), ItemPatch{Text: ptr("new"), Create: true, Before: ptr(id(12))}); err != nil {
		t.Fatal(err)
	}
	s.Restore(ctx, ana, id(1), []string{id(11)})
	if got := texts(t, s, ana); !slices.Equal(got, []string{"a", "t", "new", "b"}) {
		t.Fatalf("order: %v", got)
	}
}

func TestCreateOfATrashedItemLeavesItDeleted(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk")
	s.DeleteItem(ctx, ana, id(1), id(10))
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("milk"), Create: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got := texts(t, s, ana); len(got) != 0 {
		t.Fatalf("list: %v", got)
	}
}

func TestSpacesOnlyItemIsDeletedForGood(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "  ")
	s.DeleteItem(ctx, ana, id(1), id(10))
	if got := trashTexts(t, s, ana); len(got) != 0 {
		t.Fatalf("trash: %v", got)
	}
}

func TestTrashIsCappedPerOwner(t *testing.T) {
	s, ana, _ := newService(t)
	old := maxTrashPerUser
	maxTrashPerUser = 2
	t.Cleanup(func() { maxTrashPerUser = old })
	listWith(t, s, ana, "a", "b", "c")
	for i := range 3 {
		s.DeleteItem(ctx, ana, id(1), id(10+i))
	}
	if got := trashTexts(t, s, ana); !slices.Equal(got, []string{"c", "b"}) {
		t.Fatalf("trash: %v", got)
	}
}
