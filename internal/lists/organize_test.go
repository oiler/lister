package lists

import (
	"errors"
	"strings"
	"testing"
)

// organized makes three lists Ana owns and one Bo owns and shares with Ana.
func organized(t *testing.T) (*Service, Actor, Actor) {
	t.Helper()
	s, ana, bo := newService(t)
	// In order, so created_at runs 1, 2, 3.
	for i, name := range []string{"Groceries", "books", ""} {
		n := i + 1
		if _, err := s.PutList(ctx, ana, id(n), name, true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PutItem(ctx, ana, id(n), id(100+n), ItemPatch{Text: ptr("x"), Create: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PutList(ctx, bo, id(4), "Bo's trip", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddShare(ctx, bo, id(4), ana.Email); err != nil {
		t.Fatal(err)
	}
	return s, ana, bo
}

func ids(sums []Summary) string {
	var out []string
	for _, x := range sums {
		out = append(out, x.ID[len(x.ID)-1:])
	}
	return strings.Join(out, ",")
}

func TestTagsAreEachPersonsOwn(t *testing.T) {
	s, ana, bo := organized(t)
	if _, err := s.Bulk(ctx, ana, []string{id(1), id(4)}, BulkTag, "Home"); err != nil {
		t.Fatal(err)
	}
	// Matching ignores case and keeps the first spelling.
	if _, err := s.Bulk(ctx, ana, []string{id(2)}, BulkTag, "home"); err != nil {
		t.Fatal(err)
	}
	v, err := s.View(ctx, ana, IndexQuery{Tag: "HOME"})
	if err != nil {
		t.Fatal(err)
	}
	if ids(v.Own) != "1,2" && ids(v.Own) != "2,1" || ids(v.Shared) != "4" || strings.Join(v.Tags, ",") != "Home" {
		t.Fatalf("view: own %s shared %s tags %v", ids(v.Own), ids(v.Shared), v.Tags)
	}
	if v.Own[0].Tags[0] != "Home" {
		t.Fatalf("row tags: %v", v.Own[0].Tags)
	}
	bv, _ := s.View(ctx, bo, IndexQuery{})
	if len(bv.Tags) != 0 || len(bv.Own[0].Tags) != 0 {
		t.Fatalf("the owner sees Ana's tags: %+v", bv)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1), id(2), id(4)}, BulkUntag, "HOME"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.View(ctx, ana, IndexQuery{}); len(v.Tags) != 0 {
		t.Fatalf("a tag on no list stays: %v", v.Tags)
	}
}

func TestTagRules(t *testing.T) {
	s, ana, _ := organized(t)
	for _, bad := range []string{"", "  ", strings.Repeat("a", MaxTagRunes+1), "a\nb", "rtl‮"} {
		if _, err := s.Bulk(ctx, ana, []string{id(1)}, BulkTag, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: got %v, want ErrInvalid", bad, err)
		}
	}
	for i := 0; i < MaxTagsPerList; i++ {
		if _, err := s.Bulk(ctx, ana, []string{id(1)}, BulkTag, "t"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1)}, BulkTag, "one more"); !errors.Is(err, ErrLimit) {
		t.Fatalf("past the per-list limit: %v", err)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1)}, BulkTag, "TA"); err != nil {
		t.Fatalf("an existing tag in another case isn't a new one: %v", err)
	}
}

func TestDistinctTagLimit(t *testing.T) {
	s, ana, _ := organized(t)
	for i := 0; i < MaxTagsPerPerson; i++ {
		if _, err := s.DB.Exec(`INSERT INTO list_tags (user_id, list_id, tag, tag_key) VALUES (?, ?, ?, ?)`, ana.ID, id(1+2*(i%2)), "t"+strings.Repeat("x", i), "t"+strings.Repeat("x", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Bulk(ctx, ana, []string{id(2)}, BulkTag, "new"); !errors.Is(err, ErrLimit) {
		t.Fatalf("past the per-person limit: %v", err)
	}
}

func TestArchiveIsEachPersonsOwn(t *testing.T) {
	s, ana, bo := organized(t)
	if _, err := s.Bulk(ctx, ana, []string{id(1), id(4)}, BulkArchive, ""); err != nil {
		t.Fatal(err)
	}
	v, _ := s.View(ctx, ana, IndexQuery{})
	if ids(v.Own) != "2,3" && ids(v.Own) != "3,2" || len(v.Shared) != 0 {
		t.Fatalf("index after archive: own %s shared %s", ids(v.Own), ids(v.Shared))
	}
	a, _ := s.View(ctx, ana, IndexQuery{View: ViewArchived})
	if ids(a.Own) != "1" || ids(a.Shared) != "4" || !a.Own[0].Archived {
		t.Fatalf("archived view: own %s shared %s", ids(a.Own), ids(a.Shared))
	}
	if bv, _ := s.View(ctx, bo, IndexQuery{}); ids(bv.Own) != "4" {
		t.Fatalf("Ana's archive changed Bo's index: %s", ids(bv.Own))
	}
	if _, err := s.Get(ctx, ana, id(1)); err != nil {
		t.Fatalf("an archived list doesn't open: %v", err)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1)}, BulkUnarchive, ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.View(ctx, ana, IndexQuery{}); len(v.Own) != 3 {
		t.Fatalf("unarchive: %s", ids(v.Own))
	}
}

func TestPin(t *testing.T) {
	s, ana, bo := organized(t)
	if _, err := s.Bulk(ctx, ana, []string{id(1), id(2)}, BulkPin, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("pin two: %v", err)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(2)}, BulkPin, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(4)}, BulkPin, ""); err != nil {
		t.Fatal(err)
	}
	v, _ := s.View(ctx, ana, IndexQuery{})
	if v.Pinned == nil || ids([]Summary{*v.Pinned}) != "4" || len(v.Shared) != 0 || len(v.Own) != 3 {
		t.Fatalf("pin moves: pinned %+v own %s shared %s", v.Pinned, ids(v.Own), ids(v.Shared))
	}
	if l, _ := s.Get(ctx, ana, id(4)); !l.Pinned {
		t.Fatal("Get doesn't say it's pinned")
	}
	if bv, _ := s.View(ctx, bo, IndexQuery{}); bv.Pinned != nil {
		t.Fatal("Ana's pin shows for Bo")
	}
	// Archiving the pinned list unpins it, so it isn't pinned once unarchived.
	s.Bulk(ctx, ana, []string{id(4)}, BulkArchive, "")
	s.Bulk(ctx, ana, []string{id(4)}, BulkUnarchive, "")
	if v, _ := s.View(ctx, ana, IndexQuery{}); v.Pinned != nil {
		t.Fatal("an archived list stayed pinned")
	}
	s.Bulk(ctx, ana, []string{id(4)}, BulkArchive, "")
	// Pinning an archived list brings it back.
	s.Bulk(ctx, ana, []string{id(4)}, BulkPin, "")
	if v, _ := s.View(ctx, ana, IndexQuery{}); v.Pinned == nil {
		t.Fatal("pinning an archived list didn't bring it back")
	}
	s.Bulk(ctx, ana, []string{id(4)}, BulkUnpin, "")
	if v, _ := s.View(ctx, ana, IndexQuery{}); v.Pinned != nil || len(v.Shared) != 1 {
		t.Fatal("unpin")
	}
}

func TestBulkDeleteLeavesSharedLists(t *testing.T) {
	s, ana, bo := organized(t)
	s.Bulk(ctx, ana, []string{id(4)}, BulkTag, "trip")
	res, err := s.Bulk(ctx, ana, []string{id(1), id(4)}, BulkDelete, "")
	if err != nil || res.Deleted != 1 || res.Left != 1 {
		t.Fatalf("got %+v %v", res, err)
	}
	if _, err := s.Get(ctx, ana, id(4)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still shared with Ana: %v", err)
	}
	if _, err := s.Get(ctx, bo, id(4)); err != nil {
		t.Fatalf("Bo's list was deleted: %v", err)
	}
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM list_tags WHERE list_id = ?`, id(4)).Scan(&n)
	if n != 0 {
		t.Fatal("Ana's tags stayed on a list she left")
	}
}

func TestBulkChecksEveryListFirst(t *testing.T) {
	s, ana, _ := organized(t)
	stranger := id(9)
	s.DB.Exec(`INSERT INTO users (id, email, created_at) VALUES (3, 'cy@example.com', 0)`)
	s.PutList(ctx, Actor{ID: 3, Email: "cy@example.com"}, stranger, "Cy's", true)
	if _, err := s.Bulk(ctx, ana, []string{id(1), stranger}, BulkDelete, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, ana, id(1)); err != nil {
		t.Fatalf("part of a refused batch ran: %v", err)
	}
	for _, bad := range [][]string{nil, {"not-an-id"}, make([]string, MaxListsOwned+1)} {
		if _, err := s.Bulk(ctx, ana, bad, BulkArchive, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("%d ids: got %v", len(bad), err)
		}
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1)}, "explode", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown action: %v", err)
	}
}

func TestRemovedShareDropsMarks(t *testing.T) {
	s, ana, bo := organized(t)
	s.Bulk(ctx, ana, []string{id(4)}, BulkPin, "")
	s.Bulk(ctx, ana, []string{id(4)}, BulkTag, "trip")
	if err := s.RemoveShare(ctx, bo, id(4), ana.Email); err != nil {
		t.Fatal(err)
	}
	var marks, tags int
	s.DB.QueryRow(`SELECT count(*) FROM list_marks WHERE list_id = ?`, id(4)).Scan(&marks)
	s.DB.QueryRow(`SELECT count(*) FROM list_tags WHERE list_id = ?`, id(4)).Scan(&tags)
	if marks+tags != 0 {
		t.Fatalf("%d marks and %d tags stayed after the share was removed", marks, tags)
	}
}

func TestFilterAndSort(t *testing.T) {
	s, ana, _ := organized(t)
	v, _ := s.View(ctx, ana, IndexQuery{Q: "ROC"})
	if ids(v.Own) != "1" {
		t.Fatalf("search: %s", ids(v.Own))
	}
	v, _ = s.View(ctx, ana, IndexQuery{Sort: SortName})
	if ids(v.Own) != "2,1,3" {
		t.Fatalf("name sort, untitled last: %s", ids(v.Own))
	}
	v, _ = s.View(ctx, ana, IndexQuery{Sort: SortCreated})
	if ids(v.Own) != "3,2,1" {
		t.Fatalf("created sort, newest first: %s", ids(v.Own))
	}
	s.PutItem(ctx, ana, id(1), id(101), ItemPatch{Checked: ptr(true)})
	v, _ = s.View(ctx, ana, IndexQuery{})
	if v.Own[0].ID != id(1) {
		t.Fatalf("last change sort: %s", ids(v.Own))
	}
}

// Tags match without case in every script, the same as the index and page do.
func TestTagsFoldNonASCIICase(t *testing.T) {
	s, ana, _ := organized(t)
	s.Bulk(ctx, ana, []string{id(1)}, BulkTag, "été")
	s.Bulk(ctx, ana, []string{id(2)}, BulkTag, "ÉTÉ")
	v, _ := s.View(ctx, ana, IndexQuery{})
	if len(v.Tags) != 1 || v.Tags[0] != "été" {
		t.Fatalf("tags: %v", v.Tags)
	}
	if _, err := s.Bulk(ctx, ana, []string{id(1), id(2)}, BulkUntag, "ÉTÉ"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.View(ctx, ana, IndexQuery{}); len(v.Tags) != 0 {
		t.Fatalf("untag missed one: %v", v.Tags)
	}
}

func TestBulkCountsEachListOnce(t *testing.T) {
	s, ana, _ := organized(t)
	res, err := s.Bulk(ctx, ana, []string{id(1), id(1)}, BulkDelete, "")
	if err != nil || res.Deleted != 1 {
		t.Fatalf("got %+v %v", res, err)
	}
}

// The view tells the main index how many lists are archived, so an empty
// index can say where they went, and gives the tag filter its stored spelling.
func TestViewReportsArchivedAndTagSpelling(t *testing.T) {
	s, ana, _ := organized(t)
	s.Bulk(ctx, ana, []string{id(1), id(2), id(3)}, BulkArchive, "")
	s.Bulk(ctx, ana, []string{id(4)}, BulkTag, "Trip")
	v, _ := s.View(ctx, ana, IndexQuery{Tag: "trip"})
	if v.Archived != 3 || v.Tag != "Trip" {
		t.Fatalf("archived %d, tag %q", v.Archived, v.Tag)
	}
}
