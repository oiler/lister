package lists

import (
	"errors"
	"reflect"
	"testing"
)

func TestBulletStyleHidesChecksAndKeepsThem(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "milk", "eggs")
	s.PutItem(ctx, ana, id(1), id(10), ItemPatch{Checked: ptr(true)})
	if _, err := s.SetOptions(ctx, ana, id(1), Options{CheckedLast: true, Style: StyleBullet}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Get(ctx, ana, id(1))
	if l.Options.Style != StyleBullet || l.Items[0].Checked || l.Items[0].Text != "milk" {
		t.Fatalf("got %+v", l)
	}
	if sums, _ := s.Index(ctx, ana); sums[0].Unchecked != 2 || sums[0].Style != StyleBullet {
		t.Fatalf("index: %+v", sums[0])
	}
	if _, md, _ := s.Export(ctx, ana, id(1)); md != "- milk\n- eggs\n" {
		t.Fatalf("export: %q", md)
	}
	if _, gone, err := s.DeleteChecked(ctx, ana, id(1), []string{id(10), id(11)}); err != nil || len(gone) != 0 {
		t.Fatalf("delete checked: %v, %v", gone, err)
	}
	s.SetOptions(ctx, ana, id(1), Options{CheckedLast: true, Style: StyleCheckbox})
	if l, _ := s.Get(ctx, ana, id(1)); !l.Items[0].Checked {
		t.Fatalf("check lost: %+v", l.Items)
	}
}

func TestSharedPersonSeesTheStyle(t *testing.T) {
	s, ana, bo := sharedList(t)
	s.SetOptions(ctx, ana, id(1), Options{Style: StyleNumber})
	if l, _ := s.Get(ctx, bo, id(1)); l.Options.Style != StyleNumber {
		t.Fatalf("got %+v", l.Options)
	}
	if sums, _ := s.Shared(ctx, bo); sums[0].Style != StyleNumber {
		t.Fatalf("shared index: %+v", sums[0])
	}
}

func TestNumberExport(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "one", "two")
	s.PutList(ctx, ana, id(1), "Steps", false)
	s.SetOptions(ctx, ana, id(1), Options{Style: StyleNumber})
	if _, md, _ := s.Export(ctx, ana, id(1)); md != "# Steps\n\n1. one\n2. two\n" {
		t.Fatalf("export: %q", md)
	}
}

func TestStyleMustBeKnown(t *testing.T) {
	s, ana, _ := newService(t)
	listWith(t, s, ana, "a")
	if _, err := s.SetOptions(ctx, ana, id(1), Options{Style: "stars"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}

func TestImportSetsTheStyle(t *testing.T) {
	for md, want := range map[string]string{
		"- [ ] a\n- b\n":   StyleCheckbox,
		"1. a\n2. [x] b\n": StyleCheckbox,
		"1. a\n2) b\n":     StyleNumber,
		"- a\n- b\n":       StyleBullet,
		"1. a\n- b\n":      StyleBullet,
	} {
		_, _, style, err := ParseMarkdown(md)
		if err != nil || style != want {
			t.Errorf("%q: got %q, %v; want %q", md, style, err, want)
		}
	}
}

func TestExportImportKeepsTheStyle(t *testing.T) {
	s, ana, _ := newService(t)
	for _, style := range []string{StyleCheckbox, StyleBullet, StyleNumber} {
		listID, err := s.Create(ctx, ana, "", style, []NewItem{{Text: "a"}, {Text: "b"}})
		if err != nil {
			t.Fatal(err)
		}
		_, md, _ := s.Export(ctx, ana, listID)
		_, items, got, err := ParseMarkdown(md)
		if err != nil || got != style || len(items) != 2 {
			t.Errorf("%s: %q gave %q %+v %v", style, md, got, items, err)
		}
		l, _ := s.Get(ctx, ana, listID)
		if l.Options.Style != style {
			t.Errorf("%s: created as %q", style, l.Options.Style)
		}
	}
}

func TestExportEscapesTextThatLooksLikeABox(t *testing.T) {
	s, ana, _ := newService(t)
	texts := []NewItem{{Text: "[x] done"}, {Text: "[ ]"}, {Text: `\server`}, {Text: `\[x] literal`}}
	for _, style := range []string{StyleBullet, StyleNumber, StyleCheckbox} {
		listID, err := s.Create(ctx, ana, "", style, texts)
		if err != nil {
			t.Fatal(err)
		}
		_, md, _ := s.Export(ctx, ana, listID)
		_, items, got, err := ParseMarkdown(md)
		if err != nil || got != style || !reflect.DeepEqual(items, texts) {
			t.Errorf("%s: %q gave %q %+v %v", style, md, got, items, err)
		}
	}
}
