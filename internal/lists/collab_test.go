package lists

import (
	"errors"
	"testing"
)

func collabList(t *testing.T) (*Service, Actor, Actor) {
	t.Helper()
	s, ana, bo := sharedList(t)
	if _, err := s.SetOptions(ctx, ana, id(1), Options{Collab: true}); err != nil {
		t.Fatal(err)
	}
	return s, ana, bo
}

func TestCollabLetsSharedPeopleChangeItems(t *testing.T) {
	s, ana, bo := collabList(t)
	if _, err := s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("helmet"), Create: true}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Text: ptr("red bike")}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if _, err := s.AddItems(ctx, bo, id(1), []string{"bell"}); err != nil {
		t.Fatalf("add items: %v", err)
	}
	if _, err := s.DeleteItem(ctx, bo, id(1), id(11)); err != nil {
		t.Fatalf("remove: %v", err)
	}
	l, _ := s.Get(ctx, ana, id(1))
	if len(l.Items) != 2 || l.Items[0].Text != "red bike" || l.Items[1].Text != "bell" {
		t.Fatalf("owner sees %+v", l.Items)
	}
	if got, _ := s.Get(ctx, bo, id(1)); !got.Options.Collab {
		t.Fatal("the shared person doesn't learn collab is on")
	}
}

func TestCollabKeepsListChangesOwnerOnly(t *testing.T) {
	s, _, bo := collabList(t)
	checks := map[string]error{}
	_, checks["rename"] = s.PutList(ctx, bo, id(1), "Mine", false)
	checks["delete list"] = s.DeleteList(ctx, bo, id(1))
	_, checks["options"] = s.SetOptions(ctx, bo, id(1), Options{})
	_, checks["see shares"] = s.Shares(ctx, bo, id(1))
	_, checks["add share"] = s.AddShare(ctx, bo, id(1), "cy@example.com")
	_, _, checks["export"] = s.Export(ctx, bo, id(1))
	for name, err := range checks {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s: got %v, want ErrForbidden", name, err)
		}
	}
}

func TestCollabOffRefusesItemChanges(t *testing.T) {
	s, ana, bo := collabList(t)
	if _, err := s.SetOptions(ctx, ana, id(1), Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(10), ItemPatch{Text: ptr("car")}); !errors.Is(err, ErrForbidden) {
		t.Errorf("edit: got %v", err)
	}
	if _, err := s.DeleteItem(ctx, bo, id(1), id(10)); !errors.Is(err, ErrForbidden) {
		t.Errorf("remove: got %v", err)
	}
	if _, err := s.AddItems(ctx, bo, id(1), []string{"x"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("add items: got %v", err)
	}
}

// Collab doesn't reach strangers: someone the list isn't shared with still
// can't see it.
func TestCollabNeedsAShare(t *testing.T) {
	s, ana, _ := collabList(t)
	cy := Actor{ID: 3, Email: "cy@example.com"}
	if _, err := s.DB.Exec(`INSERT INTO users (id, email, created_at) VALUES (3, 'cy@example.com', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, cy, id(1), id(12), ItemPatch{Text: ptr("x"), Create: true}); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger adds: got %v", err)
	}
	if _, err := s.DeleteItem(ctx, cy, id(1), id(10)); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger removes: got %v", err)
	}
	if l, _ := s.Get(ctx, ana, id(1)); len(l.Items) != 1 {
		t.Fatalf("a stranger changed the list: %+v", l.Items)
	}
}

// Items a shared person adds count against the owner's limits, not their own.
func TestCollabItemsCountAgainstOwner(t *testing.T) {
	s, ana, bo := collabList(t)
	// Fill the owner's other lists to one item short of their limit.
	if _, err := s.PutList(ctx, ana, id(2), "Big", true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxItemsPerUser-2; i++ {
		if _, err := s.DB.Exec(`INSERT INTO items (id, list_id, text, position, created_at, updated_at) VALUES (?, ?, 'x', ?, 0, 0)`,
			id(100000+i), id(2), i); err != nil {
			t.Fatal(err)
		}
	}
	// The owner has MaxItemsPerUser-1 items: one more fits, two don't.
	if _, err := s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("a"), Create: true}); err != nil {
		t.Fatalf("last item: %v", err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(12), ItemPatch{Text: ptr("b"), Create: true}); !errors.Is(err, ErrLimit) {
		t.Fatalf("past the owner's limit: got %v, want ErrLimit", err)
	}
	if _, err := s.AddItems(ctx, bo, id(1), []string{"c"}); !errors.Is(err, ErrLimit) {
		t.Fatalf("add items past the owner's limit: got %v, want ErrLimit", err)
	}
}

// A create without restore never brings a missing list back, so a shared
// person adding to a list the owner deleted can't take over its ID.
func TestCreateWithoutRestoreLeavesAMissingListGone(t *testing.T) {
	s, ana, bo := collabList(t)
	if err := s.DeleteList(ctx, ana, id(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(11), ItemPatch{Text: ptr("milk"), Create: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, bo, id(1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the deleted list came back: %v", err)
	}
}
