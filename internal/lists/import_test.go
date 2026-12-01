package lists

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseMarkdown(t *testing.T) {
	cases := []struct {
		name, md string
		title    string
		items    []NewItem
	}{
		{"checklist", "# Trip\n- [x] Passport\n- [ ] Charger\n- Snacks\n", "Trip",
			[]NewItem{{"Passport", true}, {"Charger", false}, {"Snacks", false}}},
		{"other markers and nesting", "* [X] a\r\n+ b\n  - [ ] c\n1. d\n2) [x] e\n", "",
			[]NewItem{{"a", true}, {"b", false}, {"c", false}, {"d", false}, {"e", true}}},
		{"prose and later headings skipped", "Intro text.\n\n- one\n# Late\n## Sub\n- two\n", "",
			[]NewItem{{"one", false}, {"two", false}}},
		{"empty items skipped, tabs become spaces", "- [ ]\n-\t[ ] a\tb\n- [ ] \n", "",
			[]NewItem{{"a b", false}}},
		{"box without a space is text", "- [x]done\n", "", []NewItem{{"[x]done", false}}},
		{"rules skipped", "- a\n* * *\n- - -\n- b\n", "", []NewItem{{"a", false}, {"b", false}}},
		{"heading text kept as written", "# # Hash\n- a\n", "# Hash", []NewItem{{"a", false}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, items, _, err := ParseMarkdown(c.md)
			if err != nil {
				t.Fatal(err)
			}
			if title != c.title || !reflect.DeepEqual(items, c.items) {
				t.Fatalf("got %q %+v, want %q %+v", title, items, c.title, c.items)
			}
		})
	}
}

func TestParseMarkdownRefuses(t *testing.T) {
	long := "- " + strings.Repeat("a", MaxTextRunes+1)
	for name, md := range map[string]string{
		"no items":     "# Only a title\nSome prose.\n",
		"long item":    "- ok\n" + long + "\n",
		"control char": "- a\x01b\n",
		"too many":     strings.Repeat("- a\n", MaxItems+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, _, err := ParseMarkdown(md); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
		})
	}
	_, _, _, err := ParseMarkdown("- ok\n" + long + "\n")
	var ie *ImportError
	if !errors.As(err, &ie) || ie.Line != 2 {
		t.Fatalf("got %v, want an ImportError on line 2", err)
	}
}

func TestImportCreatesListAndRecordsChecker(t *testing.T) {
	s, ana, bo := newService(t)
	listID, err := s.Import(ctx, ana, "# Trip\n- [x] Passport\n- [ ] Charger\n")
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Get(ctx, ana, listID)
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Trip" || len(l.Items) != 2 || !l.Items[0].Checked || l.Items[1].Text != "Charger" || l.Role != RoleOwner {
		t.Fatalf("got %+v", l)
	}
	var by int64
	s.DB.QueryRow(`SELECT checked_by FROM items WHERE list_id = ? AND checked = 1`, listID).Scan(&by)
	if by != ana.ID {
		t.Fatalf("checked_by = %d, want %d", by, ana.ID)
	}
	if _, err := s.Get(ctx, bo, listID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person sees it: %v", err)
	}
	if _, err := s.Import(ctx, ana, "no items"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}

func TestCreateRespectsLimits(t *testing.T) {
	s, ana, _ := newService(t)
	for i := 0; i < MaxListsOwned; i++ {
		if _, err := s.DB.Exec(`INSERT INTO lists (id, owner_id, created_at, updated_at) VALUES (?, 1, 0, 0)`, id(1000+i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, ana, "", "", []NewItem{{Text: "a"}}); !errors.Is(err, ErrLimit) {
		t.Fatalf("got %v, want ErrLimit", err)
	}
	s2, ana2, _ := newService(t)
	if _, err := s2.Create(ctx, ana2, "", "", make([]NewItem, MaxItems+1)); !errors.Is(err, ErrLimit) && !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want a refusal", err)
	}
}

func TestAddItems(t *testing.T) {
	s, ana, bo := newService(t)
	listID, err := s.Create(ctx, ana, "Groceries", "", []NewItem{{Text: "milk"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddItems(ctx, ana, listID, []string{"eggs", "bread"}); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Get(ctx, ana, listID)
	var got []string
	for _, it := range l.Items {
		got = append(got, it.Text)
	}
	if strings.Join(got, ",") != "milk,eggs,bread" {
		t.Fatalf("got %v", got)
	}
	if _, err := s.AddShare(ctx, ana, listID, bo.Email); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddItems(ctx, bo, listID, []string{"x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("shared person: got %v, want ErrForbidden", err)
	}
	if _, err := s.AddItems(ctx, ana, listID, []string{"bad\nline"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	if _, err := s.AddItems(ctx, ana, listID, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no items: got %v, want ErrInvalid", err)
	}
	l, _ = s.Get(ctx, ana, listID)
	if len(l.Items) != 3 {
		t.Fatalf("a refused call changed the list: %d items", len(l.Items))
	}
}

// Exporting a list and importing the Markdown gives back the same list, for
// any title and item texts the API accepts that don't start or end with
// spaces and aren't empty or only rule characters.
func FuzzExportImportRoundTrip(f *testing.F) {
	f.Add("Trip", "Passport", "Charger", true)
	f.Add("", "[x] looks checked", "- dash", false)
	f.Add("# hash", "  ", "1. numbered", true)
	// One database for every input: a temp folder named for a seed holds a
	// "#", which the SQLite URI would read as the start of a fragment.
	s, ana, _ := newService(f)
	f.Fuzz(func(t *testing.T, name, a, b string, checkA bool) {
		name, a, b = strings.TrimSpace(name), strings.TrimSpace(a), strings.TrimSpace(b)
		rule := func(s string) bool { return strings.Trim(s, "-*_ ") == "" }
		if !validText(name, MaxNameRunes) || !validText(a, MaxTextRunes) || !validText(b, MaxTextRunes) || rule(a) || rule(b) {
			t.Skip()
		}
		want := []NewItem{{a, checkA}, {b, false}}
		listID, err := s.Create(ctx, ana, name, "", want)
		if err != nil {
			t.Fatal(err)
		}
		defer s.DeleteList(ctx, ana, listID)
		_, md, err := s.Export(ctx, ana, listID)
		if err != nil {
			t.Fatal(err)
		}
		gotName, got, _, err := ParseMarkdown(md)
		if err != nil {
			t.Fatalf("%q: %v", md, err)
		}
		if gotName != name || !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: got %q %+v, want %q %+v", md, gotName, got, name, want)
		}
	})
}
