package lists

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"lister/internal/store"
)

var ctx = context.Background()

func newService(t testing.TB) (*Service, Actor, Actor) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, e := range []string{"ana@example.com", "bo@example.com"} {
		if _, err := db.Exec(`INSERT INTO users (email, created_at) VALUES (?, 0)`, e); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Unix(1_800_000_000, 0)
	return &Service{DB: db, Now: func() time.Time { now = now.Add(time.Second); return now }},
		Actor{ID: 1, Email: "ana@example.com"}, Actor{ID: 2, Email: "bo@example.com"}
}

func id(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func ptr[T any](v T) *T { return &v }

func TestCreateListAndItems(t *testing.T) {
	s, ana, _ := newService(t)
	if _, err := s.PutList(ctx, ana, id(1), "Groceries", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("milk"), Create: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Text: ptr("eggs"), Create: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	l, err := s.Get(ctx, ana, id(1))
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Groceries" || len(l.Items) != 2 || l.Items[0].Text != "milk" || !l.Items[0].Checked || l.Items[1].Text != "eggs" {
		t.Fatalf("got %+v", l)
	}
	sums, err := s.Index(ctx, ana)
	if err != nil || len(sums) != 1 || sums[0].Total != 2 || sums[0].Unchecked != 1 {
		t.Fatalf("index: %+v, %v", sums, err)
	}
}

func TestVersionIncreasesOnEveryChange(t *testing.T) {
	s, ana, _ := newService(t)
	var last int64
	steps := []func() (int64, error){
		func() (int64, error) { return s.PutList(ctx, ana, id(1), "", true) },
		func() (int64, error) {
			return s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a"), Create: true})
		},
		func() (int64, error) { return s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)}) },
		func() (int64, error) { return s.PutList(ctx, ana, id(1), "Renamed", true) },
		func() (int64, error) { return s.DeleteItem(ctx, ana, id(1), id(10)) },
	}
	for i, step := range steps {
		v, err := step()
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if v <= last {
			t.Fatalf("step %d: version %d after %d", i, v, last)
		}
		last = v
	}
	if l, _ := s.Get(ctx, ana, id(1)); l.Version != last {
		t.Fatalf("Get version %d, want %d", l.Version, last)
	}
}

func TestOtherUsersCantSeeOrChangeAList(t *testing.T) {
	s, ana, bo := newService(t)
	s.PutList(ctx, ana, id(1), "Ana's", true)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("secret"), Create: true})

	checks := map[string]error{}
	_, checks["get"] = s.Get(ctx, bo, id(1))
	_, checks["rename"] = s.PutList(ctx, bo, id(1), "Bo's now", true)
	checks["delete list"] = s.DeleteList(ctx, bo, id(1))
	_, checks["add item"] = s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("x"), Create: true})
	_, checks["edit item"] = s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Text: ptr("x")})
	_, checks["delete item"] = s.DeleteItem(ctx, bo, id(1), id(10))
	for name, err := range checks {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: got %v, want ErrNotFound", name, err)
		}
	}
	if sums, _ := s.Index(ctx, bo); len(sums) != 0 {
		t.Errorf("Bo's index shows %+v", sums)
	}
	l, _ := s.Get(ctx, ana, id(1))
	if l.Name != "Ana's" || len(l.Items) != 1 || l.Items[0].Text != "secret" {
		t.Errorf("Ana's list changed: %+v", l)
	}
}

func TestItemIDCantMoveBetweenLists(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "One", true)
	s.PutList(ctx, ana, id(2), "Two", true)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a"), Create: true})
	if _, err := s.PutItem(ctx, ana, id(2), id(10), ItemPatch{Text: ptr("b"), Create: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestDeleteListRemovesItems(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "One", true)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a"), Create: true})
	if err := s.DeleteList(ctx, ana, id(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, ana, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM items`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d items left", n)
	}
}

func TestValidation(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	cases := map[string]error{}
	_, cases["bad list id"] = s.PutList(ctx, ana, "../etc", "x", true)
	_, cases["uppercase id"] = s.PutList(ctx, ana, strings.ToUpper("0000000a-0000-4000-8000-000000000001"), "x", true)
	_, cases["long name"] = s.PutList(ctx, ana, id(1), strings.Repeat("é", MaxNameRunes+1), true)
	_, cases["bad item id"] = s.PutItem(ctx, ana, id(1), "x", ItemPatch{Text: ptr("a")})
	_, cases["long text"] = s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr(strings.Repeat("a", MaxTextRunes+1))})
	_, cases["newline"] = s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a\nb")})
	_, cases["empty patch"] = s.PutItem(ctx, ana, id(1), id(10), ItemPatch{})
	for name, err := range cases {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
	if _, err := s.PutList(ctx, ana, id(1), strings.Repeat("é", MaxNameRunes), true); err != nil {
		t.Errorf("name at the limit: %v", err)
	}
}

func TestItemLimit(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	for i := range MaxItems {
		if _, err := s.PutItem(ctx, ana, id(1), id(100+i), ItemPatch{Text: ptr("a"), Create: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(5000), ItemPatch{Text: ptr("a"), Create: true}); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}
	// Editing an existing item still works at the limit.
	if _, err := s.PutItem(ctx, ana, id(1), id(100), ItemPatch{Checked: ptr(true)}); err != nil {
		t.Fatalf("edit at limit: %v", err)
	}
}

func TestListLimit(t *testing.T) {
	s, ana, _ := newService(t)
	for i := range MaxListsOwned {
		if _, err := s.PutList(ctx, ana, id(100+i), "", true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PutList(ctx, ana, id(5000), "", true); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}
	if _, err := s.PutList(ctx, ana, id(100), "rename at limit", true); err != nil {
		t.Fatalf("rename at limit: %v", err)
	}
}

func TestEditDoesNotRecreateDeletedItem(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit of a missing item: got %v, want ErrNotFound", err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a"), Create: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	// Retrying a create that already landed is fine.
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("a"), Create: true}); err != nil {
		t.Fatalf("create retry: %v", err)
	}
}

func TestRenameDoesNotRecreateDeletedList(t *testing.T) {
	s, ana, _ := newService(t)
	if _, err := s.PutList(ctx, ana, id(1), "Trip", false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename of a missing list: got %v, want ErrNotFound", err)
	}
	if _, err := s.PutList(ctx, ana, id(1), "Trip", true); err != nil {
		t.Fatalf("create: %v", err)
	}
}

// sharedList makes a list owned by Ana with one item, shared with Bo.
func sharedList(t *testing.T) (*Service, Actor, Actor) {
	t.Helper()
	s, ana, bo := newService(t)
	s.PutList(ctx, ana, id(1), "Wishlist", true)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("bike"), Create: true})
	if _, err := s.AddShare(ctx, ana, id(1), "Bo@Example.com"); err != nil {
		t.Fatal(err)
	}
	return s, ana, bo
}

func TestSharedPersonSeesAndChecks(t *testing.T) {
	s, _, bo := sharedList(t)
	l, err := s.Get(ctx, bo, id(1))
	if err != nil || l.Role != "shared" || l.Owner != "ana@example.com" || len(l.Items) != 1 {
		t.Fatalf("get: %+v, %v", l, err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)}); err != nil {
		t.Fatalf("check: %v", err)
	}
	sums, err := s.Shared(ctx, bo)
	if err != nil || len(sums) != 1 || sums[0].Owner != "ana@example.com" || sums[0].Unchecked != 0 {
		t.Fatalf("shared index: %+v, %v", sums, err)
	}
}

func TestSharedPersonCantChangeTheList(t *testing.T) {
	s, _, bo := sharedList(t)
	checks := map[string]error{}
	_, checks["edit text"] = s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Text: ptr("car")})
	_, checks["check and edit text"] = s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Text: ptr("car"), Checked: ptr(true)})
	_, checks["add item"] = s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("x"), Create: true})
	_, checks["check with create"] = s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true), Create: true})
	_, checks["delete item"] = s.DeleteItem(ctx, bo, id(1), id(10))
	_, checks["rename"] = s.PutList(ctx, bo, id(1), "Mine", false)
	_, checks["rename with create"] = s.PutList(ctx, bo, id(1), "Mine", true)
	checks["delete list"] = s.DeleteList(ctx, bo, id(1))
	_, checks["see shares"] = s.Shares(ctx, bo, id(1))
	_, checks["add share"] = s.AddShare(ctx, bo, id(1), "cy@example.com")
	checks["remove share"] = s.RemoveShare(ctx, bo, id(1), "bo@example.com")
	for name, err := range checks {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: got %v, want ErrForbidden", name, err)
		}
	}
}

func TestRemovingAShareEndsAccess(t *testing.T) {
	s, ana, bo := sharedList(t)
	if err := s.RemoveShare(ctx, ana, id(1), "bo@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, bo, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if sums, _ := s.Shared(ctx, bo); len(sums) != 0 {
		t.Fatalf("still in shared index: %+v", sums)
	}
}

func TestShareRules(t *testing.T) {
	s, ana, _ := sharedList(t)
	if _, err := s.AddShare(ctx, ana, id(1), "ANA@example.com"); !errors.Is(err, ErrSelfShare) {
		t.Errorf("self share: got %v", err)
	}
	if _, err := s.AddShare(ctx, ana, id(1), "not an email"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad email: got %v", err)
	}
	emails, err := s.Shares(ctx, ana, id(1))
	if err != nil || len(emails) != 1 || emails[0] != "bo@example.com" {
		t.Errorf("shares: %v, %v", emails, err)
	}
	for i := 2; i <= MaxShares; i++ {
		if _, err := s.AddShare(ctx, ana, id(1), fmt.Sprintf("p%d@example.com", i)); err != nil {
			t.Fatalf("share %d: %v", i, err)
		}
	}
	if _, err := s.AddShare(ctx, ana, id(1), "one.more@example.com"); !errors.Is(err, ErrLimit) {
		t.Errorf("over the limit: got %v", err)
	}
}

func TestInviteLimits(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	invite, _ := s.AddShare(ctx, ana, id(1), "bo@example.com")
	if !invite {
		t.Fatal("first share should send an invite")
	}
	s.RemoveShare(ctx, ana, id(1), "bo@example.com")
	if invite, _ := s.AddShare(ctx, ana, id(1), "bo@example.com"); invite {
		t.Error("re-sharing the same day sent a second invite")
	}
	sent := 1
	for i := 0; sent < MaxInvitesPerDay; i++ {
		list := id(100 + i/MaxShares)
		s.PutList(ctx, ana, list, "", true)
		invite, err := s.AddShare(ctx, ana, list, fmt.Sprintf("p%d@example.com", i))
		if err != nil {
			t.Fatal(err)
		}
		if invite {
			sent++
		}
	}
	s.PutList(ctx, ana, id(999), "", true)
	invite, err := s.AddShare(ctx, ana, id(999), "late@example.com")
	if err != nil || invite {
		t.Fatalf("past the daily limit: invite %v, err %v; want a share with no invite", invite, err)
	}
}

func TestShareOnOneListDoesntOpenAnother(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.PutList(ctx, ana, id(2), "Private", true)
	if _, err := s.Get(ctx, bo, id(2)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	cy := Actor{ID: 3, Email: "cy@example.com"}
	if _, err := s.Get(ctx, cy, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unshared person: got %v, want ErrNotFound", err)
	}
}

func TestOneInvitePerAddressPerDay(t *testing.T) {
	s, ana, _ := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	s.PutList(ctx, ana, id(2), "", true)
	first, _ := s.AddShare(ctx, ana, id(1), "bo@example.com")
	second, _ := s.AddShare(ctx, ana, id(2), "bo@example.com")
	if !first || second {
		t.Fatalf("invites: first %v, second %v; want one email for two lists", first, second)
	}
}

func TestInvitesToOneAddressCappedAcrossOwners(t *testing.T) {
	s, _, _ := newService(t)
	sent := 0
	for i := range MaxInvitesPerRecipient + 2 {
		email := fmt.Sprintf("owner%d@example.com", i)
		res, err := s.DB.Exec(`INSERT INTO users (email, created_at) VALUES (?, 0)`, email)
		if err != nil {
			t.Fatal(err)
		}
		uid, _ := res.LastInsertId()
		owner := Actor{ID: uid, Email: email}
		s.PutList(ctx, owner, id(100+i), "", true)
		if invite, _ := s.AddShare(ctx, owner, id(100+i), "victim@example.com"); invite {
			sent++
		}
	}
	if sent != MaxInvitesPerRecipient {
		t.Fatalf("sent %d invites to one address, want %d", sent, MaxInvitesPerRecipient)
	}
}

func checkedFor(t *testing.T, s *Service, a Actor, item string) bool {
	t.Helper()
	l, err := s.Get(ctx, a, id(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items {
		if it.ID == item {
			return it.Checked
		}
	}
	t.Fatalf("no item %s", item)
	return false
}

func TestHideSharedChecksFromOwner(t *testing.T) {
	s, ana, bo := sharedList(t)
	if _, err := s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true}); err != nil {
		t.Fatal(err)
	}
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	if checkedFor(t, s, ana, id(10)) {
		t.Error("owner sees a shared person's check while hiding them")
	}
	if !checkedFor(t, s, bo, id(10)) {
		t.Error("shared person doesn't see their own check")
	}
	if sums, _ := s.Index(ctx, ana); sums[0].Unchecked != 1 {
		t.Errorf("owner's index count: %+v", sums[0])
	}
	s.SetOptions(ctx, ana, id(1), Options{})
	if !checkedFor(t, s, ana, id(10)) {
		t.Error("owner doesn't see the check after turning the option off")
	}
}

func TestHideOwnerChecksFromSharedPeople(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.SetOptions(ctx, ana, id(1), Options{HideOwnerChecks: true})
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)})
	if checkedFor(t, s, bo, id(10)) {
		t.Error("shared person sees the owner's hidden check")
	}
	if !checkedFor(t, s, ana, id(10)) {
		t.Error("owner doesn't see their own check")
	}
	if sums, _ := s.Shared(ctx, bo); sums[0].Unchecked != 1 {
		t.Errorf("shared index count: %+v", sums[0])
	}
}

func TestSharedPeopleSeeEachOthersChecks(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.AddShare(ctx, ana, id(1), "cy@example.com")
	cy := Actor{ID: 3, Email: "cy@example.com"}
	s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, HideOwnerChecks: true})
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	if !checkedFor(t, s, cy, id(10)) {
		t.Error("one shared person doesn't see another's check")
	}
}

func TestCheckingTakesOverTheCheck(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, HideOwnerChecks: true})
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)}) // the owner sees it unchecked
	if checkedFor(t, s, bo, id(10)) {
		t.Error("the check is now the owner's, which shared people shouldn't see")
	}
	if !checkedFor(t, s, ana, id(10)) {
		t.Error("owner doesn't see their own check")
	}
}

func TestOptionsAreOwnerOnlyAndPartlyPrivate(t *testing.T) {
	s, ana, bo := sharedList(t)
	before, _ := s.Get(ctx, ana, id(1))
	v, err := s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, HideOwnerChecks: true, CheckedLast: true})
	if err != nil || v <= before.Version {
		t.Fatalf("set options: version %d after %d, %v", v, before.Version, err)
	}
	if _, err := s.SetOptions(ctx, bo, id(1), Options{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("shared person set options: got %v", err)
	}
	l, _ := s.Get(ctx, bo, id(1))
	if l.Options != (Options{HideSharedChecks: true, CheckedLast: true, Style: StyleCheckbox}) {
		t.Errorf("shared person sees options %+v, want hideSharedChecks and checkedLast", l.Options)
	}
	l, _ = s.Get(ctx, ana, id(1))
	if l.Options != (Options{HideSharedChecks: true, HideOwnerChecks: true, CheckedLast: true, Style: StyleCheckbox}) {
		t.Errorf("owner sees options %+v", l.Options)
	}
}

func TestExport(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Text: ptr("socks"), Create: true})
	s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Checked: ptr(true)})
	name, md, err := s.Export(ctx, ana, id(1))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Wishlist\n\n- [ ] bike\n- [x] socks\n"
	if name != "Wishlist" || md != want {
		t.Fatalf("got %q %q, want %q", name, md, want)
	}
	if _, _, err := s.Export(ctx, bo, id(1)); !errors.Is(err, ErrForbidden) {
		t.Errorf("shared person export: got %v", err)
	}
}

func TestExportAll(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)})
	s.SetOptions(ctx, ana, id(1), Options{HideOwnerChecks: true})
	// Bo's own list, archived, and an untitled empty one, left out.
	s.PutList(ctx, bo, id(2), "Groceries", true)
	s.PutItem(ctx, bo, id(2), id(20), ItemPatch{Text: ptr("milk"), Create: true})
	if _, err := s.Bulk(ctx, bo, []string{id(2)}, BulkArchive, ""); err != nil {
		t.Fatal(err)
	}
	s.PutList(ctx, bo, id(3), "", true)

	files, err := s.ExportAll(ctx, bo, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ExportFile{{Name: "Groceries", Markdown: "# Groceries\n\n- [ ] milk\n"}}
	if !slices.Equal(files, want) {
		t.Fatalf("own only: got %+v, want %+v", files, want)
	}

	files, err = s.ExportAll(ctx, bo, true)
	if err != nil {
		t.Fatal(err)
	}
	// Ana hides her checks from shared people, so Bo exports bike unchecked.
	want = append(want, ExportFile{Name: "Wishlist", Markdown: "# Wishlist\n\n- [ ] bike\n", Shared: true})
	if !slices.Equal(files, want) {
		t.Fatalf("with shared: got %+v, want %+v", files, want)
	}

	files, err = s.ExportAll(ctx, ana, true)
	if err != nil {
		t.Fatal(err)
	}
	want = []ExportFile{{Name: "Wishlist", Markdown: "# Wishlist\n\n- [x] bike\n"}}
	if !slices.Equal(files, want) {
		t.Fatalf("owner: got %+v, want %+v", files, want)
	}
}

func TestOldChecksStayVisibleToEveryone(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	// A check from before checked_by existed has no record of who made it.
	if _, err := s.DB.Exec(`UPDATE items SET checked_by = NULL`); err != nil {
		t.Fatal(err)
	}
	s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, HideOwnerChecks: true})
	if !checkedFor(t, s, bo, id(10)) || !checkedFor(t, s, ana, id(10)) {
		t.Error("an old check is hidden from someone")
	}
	if sums, _ := s.Shared(ctx, bo); sums[0].Unchecked != 0 {
		t.Errorf("shared index counts an old check as unchecked: %+v", sums[0])
	}
}

func TestClearingACheckClearsWhoChecked(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true})
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(false)})
	var by sql.NullInt64
	s.DB.QueryRow(`SELECT checked_by FROM items WHERE id = ?`, id(10)).Scan(&by)
	if by.Valid {
		t.Errorf("checked_by is %d after clearing", by.Int64)
	}
}

func TestInviteSiteWideCap(t *testing.T) {
	s, ana, bo := newService(t)
	sent := 0
	for i := 0; i < MaxInvitesSiteWide; i++ {
		owner := ana
		if i%2 == 1 {
			owner = bo
		}
		list := id(100 + i)
		s.PutList(ctx, owner, list, "", true)
		invite, err := s.AddShare(ctx, owner, list, fmt.Sprintf("p%d@example.com", i))
		if err != nil {
			t.Fatal(err)
		}
		if invite {
			sent++
		}
	}
	if sent != MaxInvitesSiteWide {
		t.Fatalf("sent %d invites before the cap", sent)
	}
	s.PutList(ctx, bo, id(999), "", true)
	invite, err := s.AddShare(ctx, bo, id(999), "late@example.com")
	if err != nil || invite {
		t.Fatalf("past the site-wide cap: invite %v, err %v; want a share with no invite", invite, err)
	}
}

func TestBlockInvites(t *testing.T) {
	s, ana, _ := newService(t)
	token, err := s.OptOutToken(ctx, "Cy@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if email, err := s.OptOutEmail(ctx, token); err != nil || email != "cy@example.com" {
		t.Fatalf("token email: %q, %v", email, err)
	}
	if _, err := s.BlockInvites(ctx, "wrong"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong token: %v", err)
	}
	for range 2 { // blocking twice is fine
		if _, err := s.BlockInvites(ctx, token); err != nil {
			t.Fatal(err)
		}
	}
	s.PutList(ctx, ana, id(1), "", true)
	invite, err := s.AddShare(ctx, ana, id(1), "cy@example.com")
	if err != nil || invite {
		t.Fatalf("blocked address: invite %v, err %v; want a share with no invite", invite, err)
	}
	if emails, _ := s.Shares(ctx, ana, id(1)); len(emails) != 1 {
		t.Fatalf("share not kept: %v", emails)
	}
}

func TestOptOutTokenExpires(t *testing.T) {
	s, _, _ := newService(t)
	token, _ := s.OptOutToken(ctx, "cy@example.com")
	later := time.Unix(1_800_000_000, 0).Add(optoutTTL + time.Hour)
	s.Now = func() time.Time { return later }
	if _, err := s.BlockInvites(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestItemsPerUserCap(t *testing.T) {
	s, ana, bo := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	s.PutList(ctx, ana, id(2), "", true)
	if _, err := s.DB.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO items (id, list_id, position, created_at, updated_at) SELECT 'x' || i, ?, i, 0, 0 FROM n`,
		MaxItemsPerUser, id(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(2), id(20), ItemPatch{Text: ptr("one more"), Create: true}); !errors.Is(err, ErrLimit) {
		t.Fatalf("over the per-user cap: %v", err)
	}
	s.PutList(ctx, bo, id(3), "", true)
	if _, err := s.PutItem(ctx, bo, id(3), id(30), ItemPatch{Text: ptr("mine"), Create: true}); err != nil {
		t.Fatalf("another user's cap: %v", err)
	}
}

func TestChristmasNeedsHideSharedChecks(t *testing.T) {
	s, ana, bo := sharedList(t)
	if _, err := s.SetOptions(ctx, ana, id(1), Options{Christmas: true}); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Get(ctx, ana, id(1)); l.Options.Christmas {
		t.Error("christmas on without hideSharedChecks")
	}
	if _, err := s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true, Christmas: true}); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Get(ctx, ana, id(1)); !l.Options.Christmas {
		t.Error("owner doesn't see christmas")
	}
	if l, _ := s.Get(ctx, bo, id(1)); l.Options != (Options{HideSharedChecks: true, Christmas: true, Style: StyleCheckbox}) {
		t.Errorf("shared person sees options %+v, want hideSharedChecks and christmas", l.Options)
	}
}

func TestLeaveASharedList(t *testing.T) {
	s, ana, bo := sharedList(t)
	if err := s.Leave(ctx, ana, id(1)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner leaving: got %v, want ErrForbidden", err)
	}
	cy := Actor{ID: 99, Email: "cy@example.com"}
	if err := s.Leave(ctx, cy, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger leaving: got %v, want ErrNotFound", err)
	}
	if err := s.Leave(ctx, bo, id(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, bo, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after leaving: got %v, want ErrNotFound", err)
	}
	if emails, _ := s.Shares(ctx, ana, id(1)); len(emails) != 0 {
		t.Fatalf("owner still lists %v", emails)
	}
}

func TestUnblockInvites(t *testing.T) {
	s, ana, _ := newService(t)
	token, _ := s.OptOutToken(ctx, "cy@example.com")
	s.BlockInvites(ctx, token)
	if blocked, err := s.InvitesBlocked(ctx, "cy@example.com"); err != nil || !blocked {
		t.Fatalf("blocked: got %v, %v", blocked, err)
	}
	if err := s.UnblockInvites(ctx, "cy@example.com"); err != nil {
		t.Fatal(err)
	}
	if blocked, _ := s.InvitesBlocked(ctx, "cy@example.com"); blocked {
		t.Fatal("still blocked")
	}
	s.PutList(ctx, ana, id(1), "", true)
	if invite, err := s.AddShare(ctx, ana, id(1), "cy@example.com"); err != nil || !invite {
		t.Fatalf("after unblocking: invite %v, err %v", invite, err)
	}
}

func TestDiscardIfEmpty(t *testing.T) {
	s, ana, bo := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	s.PutList(ctx, ana, id(2), "Named", true)
	s.PutList(ctx, ana, id(3), "", true)
	s.PutItem(ctx, ana, id(3), id(30), ItemPatch{Text: ptr(""), Create: true})
	s.PutList(ctx, ana, id(4), "", true)
	s.AddShare(ctx, ana, id(4), bo.Email)
	if err := s.DiscardIfEmpty(ctx, bo, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's list: got %v", err)
	}
	if err := s.DiscardIfEmpty(ctx, ana, id(1)); err != nil {
		t.Fatalf("empty list: got %v", err)
	}
	if _, err := s.Get(ctx, ana, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty list kept: %v", err)
	}
	for _, n := range []int{2, 3, 4} {
		if err := s.DiscardIfEmpty(ctx, ana, id(n)); !errors.Is(err, ErrNotEmpty) {
			t.Errorf("list %d: got %v, want ErrNotEmpty", n, err)
		}
		if _, err := s.Get(ctx, ana, id(n)); err != nil {
			t.Errorf("list %d deleted: %v", n, err)
		}
	}
}

func TestIndexSweepsOldEmptyLists(t *testing.T) {
	s, ana, bo := newService(t)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	s.PutList(ctx, ana, id(1), "", true) // empty, will be old
	s.PutList(ctx, ana, id(2), "Named", true)
	s.PutList(ctx, ana, id(3), "", true)
	s.AddShare(ctx, ana, id(3), bo.Email)
	s.PutList(ctx, bo, id(5), "", true) // someone else's empty list
	now = now.Add(emptyListAge)
	s.PutList(ctx, ana, id(4), "", true) // empty, but new
	sums, err := s.Index(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 3 {
		t.Fatalf("index: %+v", sums)
	}
	if _, err := s.Get(ctx, ana, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old empty list kept: %v", err)
	}
	for _, n := range []int{2, 3, 4} {
		if _, err := s.Get(ctx, ana, id(n)); err != nil {
			t.Errorf("list %d swept: %v", n, err)
		}
	}
	if _, err := s.Get(ctx, bo, id(5)); err != nil {
		t.Fatalf("another owner's list swept: %v", err)
	}
}

func TestEditedAtIgnoresChecks(t *testing.T) {
	s, ana, bo := newService(t)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	s.PutList(ctx, ana, id(1), "Gifts", true)
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("scarf"), Create: true})
	s.AddShare(ctx, ana, id(1), bo.Email)
	edited := func(want int64) {
		t.Helper()
		l, err := s.Get(ctx, bo, id(1))
		if err != nil || l.CreatedAt != 1_800_000_000 || l.EditedAt != want {
			t.Fatalf("got created %d, edited %d, %v; want edited %d", l.CreatedAt, l.EditedAt, err, want)
		}
	}
	edited(1_800_000_000)
	now = now.Add(time.Minute)
	s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Checked: ptr(true)})
	s.SetOptions(ctx, ana, id(1), Options{HideSharedChecks: true})
	edited(1_800_000_000)
	for _, change := range []func(){
		func() { s.PutList(ctx, ana, id(1), "Gift ideas", false) },
		func() { s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("red scarf")}) },
		func() { s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Text: ptr("hat"), Create: true}) },
		func() { s.DeleteItem(ctx, ana, id(1), id(11)) },
	} {
		now = now.Add(time.Minute)
		change()
		edited(now.Unix())
	}
}

func TestAddingAnItemRecreatesASweptList(t *testing.T) {
	s, ana, bo := newService(t)
	s.PutList(ctx, ana, id(1), "", true)
	if err := s.DiscardIfEmpty(ctx, ana, id(1)); err != nil {
		t.Fatal(err)
	}
	// A page still open on the list adds an item: the list comes back.
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("milk"), Create: true, Restore: true}); err != nil {
		t.Fatalf("add to a swept list: %v", err)
	}
	if l, err := s.Get(ctx, ana, id(1)); err != nil || len(l.Items) != 1 || l.Role != RoleOwner {
		t.Fatalf("got %+v, %v", l, err)
	}
	// Someone else's list is still off limits.
	if _, err := s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("x"), Create: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's list: %v", err)
	}
	// An edit without create doesn't bring a list back.
	if _, err := s.PutItem(ctx, bo, id(2), id(12), ItemPatch{Text: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit on a missing list: %v", err)
	}
	if _, err := s.Get(ctx, bo, id(2)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("edit made a list: %v", err)
	}
}
