package lists

import (
	"errors"
	"math"
	"slices"
	"testing"
)

// order returns the list's item IDs in display order, by their last digits.
func order(t *testing.T, s *Service, a Actor, listID string) []string {
	t.Helper()
	l, err := s.Get(ctx, a, listID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range l.Items {
		got = append(got, it.ID[len(it.ID)-2:])
	}
	return got
}

// threeItems makes list 1 with items 10, 11, and 12, in that order.
func threeItems(t *testing.T) (*Service, Actor, Actor) {
	t.Helper()
	s, ana, bo := newService(t)
	for _, n := range []int{10, 11, 12} {
		if _, err := s.PutItem(ctx, ana, id(1), id(n), ItemPatch{Text: ptr("x"), Create: true, Restore: true}); err != nil {
			t.Fatal(err)
		}
	}
	return s, ana, bo
}

func TestCreateBeforeAnItem(t *testing.T) {
	s, ana, _ := threeItems(t)
	if _, err := s.PutItem(ctx, ana, id(1), id(13), ItemPatch{Text: ptr("y"), Create: true, Before: ptr(id(11))}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(14), ItemPatch{Text: ptr("z"), Create: true, Before: ptr(id(10))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"14", "10", "13", "11", "12"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMoveAnItem(t *testing.T) {
	s, ana, _ := threeItems(t)
	v0, _ := s.Get(ctx, ana, id(1))
	if _, err := s.PutItem(ctx, ana, id(1), id(12), ItemPatch{Before: ptr(id(10))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"12", "10", "11"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(12), ItemPatch{Before: ptr("")}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"10", "11", "12"}; !slices.Equal(got, want) {
		t.Fatalf("to the end: got %v, want %v", got, want)
	}
	v1, _ := s.Get(ctx, ana, id(1))
	if v1.Version <= v0.Version || v1.EditedAt <= v0.EditedAt {
		t.Fatalf("a move should bump the version and the edited date: %+v then %+v", v0, v1)
	}
}

func TestMoveBeforeItselfChangesNothing(t *testing.T) {
	s, ana, _ := threeItems(t)
	if _, err := s.PutItem(ctx, ana, id(1), id(11), ItemPatch{Before: ptr(id(11))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"10", "11", "12"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMissingAnchor(t *testing.T) {
	s, ana, _ := threeItems(t)
	// A move whose anchor was deleted leaves the item in place, and the text
	// sent with it still saves.
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Text: ptr("kept"), Before: ptr(id(99))}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Get(ctx, ana, id(1))
	if l.Items[0].ID != id(10) || l.Items[0].Text != "kept" {
		t.Fatalf("got %+v", l.Items)
	}
	// A new item with a missing anchor goes at the end.
	if _, err := s.PutItem(ctx, ana, id(1), id(13), ItemPatch{Text: ptr("y"), Create: true, Before: ptr(id(99))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"10", "11", "12", "13"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// An anchor on another list counts as missing.
	if _, err := s.PutItem(ctx, ana, id(2), id(20), ItemPatch{Text: ptr("other"), Create: true, Restore: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, ana, id(1), id(13), ItemPatch{Before: ptr(id(20))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"10", "11", "12", "13"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBeforeMustBeAnID(t *testing.T) {
	s, ana, _ := threeItems(t)
	if _, err := s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Before: ptr("nope")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}

func TestRenumbersWhenOutOfRoom(t *testing.T) {
	s, ana, _ := threeItems(t)
	// Moving the last item before the middle one, back and forth, halves the
	// gap each time until no number fits.
	for i := range 80 {
		mover, anchor := id(12), id(11)
		if i%2 == 1 {
			mover, anchor = id(11), id(12)
		}
		if _, err := s.PutItem(ctx, ana, id(1), mover, ItemPatch{Before: ptr(anchor)}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := order(t, s, ana, id(1)), []string{"10", "11", "12"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// Inserting repeatedly just before 11 also keeps working.
	for n := 20; n < 90; n++ {
		if _, err := s.PutItem(ctx, ana, id(1), id(n), ItemPatch{Text: ptr("x"), Create: true, Before: ptr(id(11))}); err != nil {
			t.Fatal(err)
		}
	}
	got := order(t, s, ana, id(1))
	if got[0] != "10" || got[len(got)-2] != "11" || got[len(got)-1] != "12" || got[1] != "20" || got[len(got)-3] != "89" {
		t.Fatalf("got %v", got)
	}
	l, _ := s.Get(ctx, ana, id(1))
	for i := 1; i < len(l.Items); i++ {
		if !(l.Items[i-1].Position < l.Items[i].Position) {
			t.Fatalf("positions not strictly increasing at %d: %v, %v", i, l.Items[i-1].Position, l.Items[i].Position)
		}
	}
}

func TestBetween(t *testing.T) {
	cases := []struct {
		pos  []float64
		at   int
		want float64
		fits bool
	}{
		{nil, 0, 1, true},
		{[]float64{1, 2}, 2, 3, true},
		{[]float64{1, 2}, 0, 0, true},
		{[]float64{1, 2}, 1, 1.5, true},
		{[]float64{1, math.Nextafter(1, 2)}, 1, 0, false},
		{[]float64{math.MaxFloat64}, 1, 0, false},
	}
	for _, c := range cases {
		got, fits := between(c.pos, c.at)
		if fits != c.fits || (fits && got != c.want) {
			t.Errorf("between(%v, %d) = %v, %v; want %v, %v", c.pos, c.at, got, fits, c.want, c.fits)
		}
	}
}

func TestOnlyItemEditorsMove(t *testing.T) {
	s, ana, bo := threeItems(t)
	if _, err := s.AddShare(ctx, ana, id(1), bo.Email); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(12), ItemPatch{Before: ptr(id(10))}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("without collab: got %v, want ErrForbidden", err)
	}
	if _, err := s.SetOptions(ctx, ana, id(1), Options{Collab: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutItem(ctx, bo, id(1), id(12), ItemPatch{Before: ptr(id(10))}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(t, s, ana, id(1)), []string{"12", "10", "11"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
