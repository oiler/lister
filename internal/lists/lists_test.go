package lists

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lister/internal/store"
)

var ctx = context.Background()

func newService(t *testing.T) (*Service, Actor, Actor) {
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
