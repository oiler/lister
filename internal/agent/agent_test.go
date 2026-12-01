package agent

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lister/internal/lists"
	"lister/internal/oauth"
	"lister/internal/store"
)

var ctx = context.Background()

type env struct {
	lists  *lists.Service
	oauth  *oauth.Service
	url    string
	writes int // writes allowed before the limit; -1 for no limit
}

func newEnv(t *testing.T) *env {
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
	e := &env{lists: &lists.Service{DB: db}, oauth: &oauth.Service{DB: db}, writes: -1}
	ts := httptest.NewServer(nil)
	t.Cleanup(ts.Close)
	srv := &Server{Lists: e.lists, OAuth: e.oauth, BaseURL: ts.URL, AllowWrite: func(int64) bool {
		if e.writes < 0 {
			return true
		}
		e.writes--
		return e.writes >= 0
	}}
	ts.Config.Handler = srv.Handler()
	e.url = ts.URL
	return e
}

// token connects an agent for the user and returns its access token.
func (e *env) token(t *testing.T, userID int64) string {
	t.Helper()
	const cb, v = "https://claude.ai/api/mcp/auth_callback", "a-verifier-that-is-long-enough-for-rfc-7636-pkce"
	c, err := e.oauth.Register(ctx, "Claude", []string{cb})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(v))
	code, err := e.oauth.IssueCode(ctx, c.ID, userID, cb, base64.RawURLEncoding.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.oauth.ExchangeCode(ctx, c.ID, code, cb, v)
	if err != nil {
		t.Fatal(err)
	}
	return tok.Access
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func (e *env) session(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	cs, err := c.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   e.url + "/mcp",
		HTTPClient: &http.Client{Transport: bearer(token)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool and decodes its structured result into out. It returns
// the error text for a tool error.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) string {
	t.Helper()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		return res.Content[0].(*mcp.TextContent).Text
	}
	if out != nil {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: %v in %s", name, err, b)
		}
	}
	return ""
}

func TestNoTokenIsRefused(t *testing.T) {
	e := newEnv(t)
	for _, tok := range []string{"", "lat_not-a-real-token"} {
		req, _ := http.NewRequest("POST", e.url+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp") {
			t.Fatalf("%q: got %d %q", tok, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
	}
}

func TestToolsListed(t *testing.T) {
	e := newEnv(t)
	cs := e.session(t, e.token(t, 1))
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "add_items,create_list,edit_item,get_list,import_markdown,list_lists,rename_list,set_checked" {
		t.Fatalf("tools: %s", got)
	}
}

// The milestone's proof: an agent creates a list, adds to it, checks an
// item off, and reads it back, as the person who connected it.
func TestOwnerFlow(t *testing.T) {
	e := newEnv(t)
	cs := e.session(t, e.token(t, 1))
	var created struct{ ID, URL string }
	if msg := call(t, cs, "create_list", map[string]any{"name": "Groceries", "items": []string{"milk", "eggs"}}, &created); msg != "" {
		t.Fatal(msg)
	}
	if created.URL != e.url+"/lists/"+created.ID {
		t.Fatalf("url: %+v", created)
	}
	if msg := call(t, cs, "add_items", map[string]any{"list_id": created.ID, "items": []string{"coffee"}}, nil); msg != "" {
		t.Fatal(msg)
	}
	var l listOut
	call(t, cs, "get_list", map[string]any{"list_id": created.ID}, &l)
	if len(l.Items) != 3 || l.Items[2].Text != "coffee" || l.Role != "owner" {
		t.Fatalf("list: %+v", l)
	}
	if msg := call(t, cs, "set_checked", map[string]any{"list_id": created.ID, "item_id": l.Items[1].ID, "checked": true}, nil); msg != "" {
		t.Fatal(msg)
	}
	got, err := e.lists.Get(ctx, lists.Actor{ID: 1, Email: "ana@example.com"}, created.ID)
	if err != nil || !got.Items[1].Checked || got.Items[0].Checked {
		t.Fatalf("in the database: %+v %v", got, err)
	}
	var all listListsOut
	call(t, cs, "list_lists", nil, &all)
	if len(all.Lists) != 1 || all.Lists[0].Name != "Groceries" || all.Lists[0].ItemsLeft != 2 {
		t.Fatalf("list_lists: %+v", all)
	}
}

func TestSharedPersonPermissions(t *testing.T) {
	e := newEnv(t)
	ana := lists.Actor{ID: 1, Email: "ana@example.com"}
	listID, err := e.lists.Create(ctx, ana, "Gifts", "", []lists.NewItem{{Text: "scarf"}})
	if err != nil {
		t.Fatal(err)
	}
	private, _ := e.lists.Create(ctx, ana, "Private", "", []lists.NewItem{{Text: "secret"}})
	if _, err := e.lists.AddShare(ctx, ana, listID, "bo@example.com"); err != nil {
		t.Fatal(err)
	}
	cs := e.session(t, e.token(t, 2))
	var all listListsOut
	call(t, cs, "list_lists", nil, &all)
	if len(all.Lists) != 1 || all.Lists[0].Role != "shared" || all.Lists[0].Owner != "ana@example.com" {
		t.Fatalf("list_lists: %+v", all)
	}
	if msg := call(t, cs, "add_items", map[string]any{"list_id": listID, "items": []string{"x"}}, nil); !strings.Contains(msg, "Only the list's owner") {
		t.Fatalf("add_items on a shared list: %q", msg)
	}
	var l listOut
	call(t, cs, "get_list", map[string]any{"list_id": listID}, &l)
	if msg := call(t, cs, "set_checked", map[string]any{"list_id": listID, "item_id": l.Items[0].ID, "checked": true}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(t, cs, "get_list", map[string]any{"list_id": private}, nil); !strings.Contains(msg, "List not found") {
		t.Fatalf("get_list on someone else's list: %q", msg)
	}
	if msg := call(t, cs, "set_checked", map[string]any{"list_id": private, "item_id": l.Items[0].ID, "checked": true}, nil); !strings.Contains(msg, "not found") {
		t.Fatalf("set_checked on someone else's list: %q", msg)
	}
}

func TestImportMarkdown(t *testing.T) {
	e := newEnv(t)
	cs := e.session(t, e.token(t, 1))
	var created createdOut
	if msg := call(t, cs, "import_markdown", map[string]any{"markdown": "# Trip\n- [x] Passport\n- Snacks\n"}, &created); msg != "" {
		t.Fatal(msg)
	}
	if created.Name != "Trip" || created.Items != 2 {
		t.Fatalf("got %+v", created)
	}
	if msg := call(t, cs, "import_markdown", map[string]any{"markdown": "just prose"}, nil); msg != "No list items found." {
		t.Fatalf("got %q", msg)
	}
}

func TestWriteLimit(t *testing.T) {
	e := newEnv(t)
	cs := e.session(t, e.token(t, 1))
	e.writes = 1
	if msg := call(t, cs, "create_list", map[string]any{"name": "One"}, nil); msg != "" {
		t.Fatal(msg)
	}
	if msg := call(t, cs, "create_list", map[string]any{"name": "Two"}, nil); !strings.Contains(msg, "Too many changes") {
		t.Fatalf("got %q", msg)
	}
	if msg := call(t, cs, "list_lists", nil, nil); msg != "" {
		t.Fatalf("reads count against the write limit: %q", msg)
	}
}

func TestCollabAndEditTools(t *testing.T) {
	e := newEnv(t)
	ana := lists.Actor{ID: 1, Email: "ana@example.com"}
	listID, _ := e.lists.Create(ctx, ana, "Groceries", "", []lists.NewItem{{Text: "coffee"}})
	if _, err := e.lists.AddShare(ctx, ana, listID, "bo@example.com"); err != nil {
		t.Fatal(err)
	}
	bo := e.session(t, e.token(t, 2))
	var l listOut
	call(t, bo, "get_list", map[string]any{"list_id": listID}, &l)
	if l.CanEdit {
		t.Fatal("canEdit before collab is on")
	}
	itemID := l.Items[0].ID
	if msg := call(t, bo, "edit_item", map[string]any{"list_id": listID, "item_id": itemID, "text": "tea"}, nil); !strings.Contains(msg, "unless the owner turns on collab") {
		t.Fatalf("edit without collab: %q", msg)
	}
	if _, err := e.lists.SetOptions(ctx, ana, listID, lists.Options{Collab: true}); err != nil {
		t.Fatal(err)
	}
	call(t, bo, "get_list", map[string]any{"list_id": listID}, &l)
	if !l.CanEdit {
		t.Fatal("canEdit false with collab on")
	}
	if msg := call(t, bo, "add_items", map[string]any{"list_id": listID, "items": []string{"milk"}}, nil); msg != "" {
		t.Fatalf("add with collab: %s", msg)
	}
	if msg := call(t, bo, "edit_item", map[string]any{"list_id": listID, "item_id": itemID, "text": "decaf coffee"}, nil); msg != "" {
		t.Fatalf("edit with collab: %s", msg)
	}
	if msg := call(t, bo, "rename_list", map[string]any{"list_id": listID, "name": "Mine"}, nil); msg != "Only the list's owner can rename it." {
		t.Fatalf("shared person renames: %q", msg)
	}
	owner := e.session(t, e.token(t, 1))
	if msg := call(t, owner, "rename_list", map[string]any{"list_id": listID, "name": "Weekly groceries"}, nil); msg != "" {
		t.Fatalf("owner renames: %s", msg)
	}
	got, _ := e.lists.Get(ctx, ana, listID)
	if got.Name != "Weekly groceries" || got.Items[0].Text != "decaf coffee" || len(got.Items) != 2 {
		t.Fatalf("in the database: %+v", got)
	}
}

func TestEditToolsRefuseBlankAndAreMarkedDestructive(t *testing.T) {
	e := newEnv(t)
	ana := lists.Actor{ID: 1, Email: "ana@example.com"}
	listID, _ := e.lists.Create(ctx, ana, "Groceries", "", []lists.NewItem{{Text: "coffee"}})
	cs := e.session(t, e.token(t, 1))
	var l listOut
	call(t, cs, "get_list", map[string]any{"list_id": listID}, &l)
	if msg := call(t, cs, "edit_item", map[string]any{"list_id": listID, "item_id": l.Items[0].ID, "text": "  "}, nil); !strings.Contains(msg, "can't be blank") {
		t.Fatalf("blank edit: %q", msg)
	}
	res, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name != "edit_item" && tool.Name != "rename_list" {
			continue
		}
		if a := tool.Annotations; a == nil || a.DestructiveHint == nil || !*a.DestructiveHint {
			t.Errorf("%s isn't marked destructive", tool.Name)
		}
	}
}

func TestListListsShowsTagsArchiveAndPin(t *testing.T) {
	e := newEnv(t)
	ana := lists.Actor{ID: 1, Email: "ana@example.com"}
	home, _ := e.lists.Create(ctx, ana, "Home", "", nil)
	old, _ := e.lists.Create(ctx, ana, "Old", "", nil)
	e.lists.Bulk(ctx, ana, []string{home}, lists.BulkTag, "house")
	e.lists.Bulk(ctx, ana, []string{home}, lists.BulkPin, "")
	e.lists.Bulk(ctx, ana, []string{old}, lists.BulkArchive, "")
	cs := e.session(t, e.token(t, 1))
	var out listListsOut
	call(t, cs, "list_lists", nil, &out)
	got := map[string]listSummary{}
	for _, l := range out.Lists {
		got[l.Name] = l
	}
	if h := got["Home"]; len(h.Tags) != 1 || h.Tags[0] != "house" || !h.Pinned || h.Archived {
		t.Fatalf("Home: %+v", h)
	}
	if o := got["Old"]; !o.Archived {
		t.Fatalf("Old: %+v", o)
	}
}

func TestStylesForAgents(t *testing.T) {
	e := newEnv(t)
	cs := e.session(t, e.token(t, 1))
	var created createdOut
	if msg := call(t, cs, "import_markdown", map[string]any{"markdown": "1. one\n2. two\n"}, &created); msg != "" {
		t.Fatal(msg)
	}
	var l listOut
	call(t, cs, "get_list", map[string]any{"list_id": created.ID}, &l)
	if l.Style != lists.StyleNumber {
		t.Fatalf("style: %+v", l)
	}
	msg := call(t, cs, "set_checked", map[string]any{"list_id": created.ID, "item_id": l.Items[0].ID, "checked": true}, nil)
	if !strings.Contains(msg, "no checkboxes") {
		t.Fatalf("set_checked on a number list: %q", msg)
	}
	var all listListsOut
	call(t, cs, "list_lists", nil, &all)
	if all.Lists[0].Style != lists.StyleNumber {
		t.Fatalf("list_lists: %+v", all.Lists)
	}
}
