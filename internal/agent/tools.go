package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lister/internal/lists"
)

// The tools stop short of removing items, deleting lists, and sharing (D111,
// D116), so an agent that misreads a request can't lose a whole item or list,
// or email anyone. Editing and renaming overwrite text, with no history, so
// they're marked destructive for clients that ask before such calls.

type listSummary struct {
	ID        string   `json:"id"`
	Name      string   `json:"name" jsonschema:"the list's title; empty for an untitled list"`
	Role      string   `json:"role" jsonschema:"owner, or shared when someone else owns it"`
	Owner     string   `json:"owner,omitempty" jsonschema:"the owner's email address, for a list shared with the person"`
	ItemsLeft int      `json:"itemsLeft" jsonschema:"items not checked off; every item on a bullet or number list"`
	Total     int      `json:"total"`
	Style     string   `json:"style" jsonschema:"checkbox, bullet, or number; only checkbox lists show checks"`
	URL       string   `json:"url"`
	Tags      []string `json:"tags" jsonschema:"the person's own tags on the list"`
	Archived  bool     `json:"archived" jsonschema:"the person archived it: it's off their main index but still there"`
	Pinned    bool     `json:"pinned" jsonschema:"the person's one pinned list, shown first on their index"`
}

type listListsOut struct {
	Lists []listSummary `json:"lists"`
}

type listIn struct {
	ListID string `json:"list_id" jsonschema:"the list's ID, from list_lists"`
}

type item struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

type listOut struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role" jsonschema:"owner, or shared when someone else owns it"`
	Owner   string `json:"owner,omitempty"`
	CanEdit bool   `json:"canEdit" jsonschema:"whether the person can add and edit items: true for the owner, and for a shared person when the owner turned on collab"`
	Style   string `json:"style" jsonschema:"checkbox, bullet, or number; only checkbox lists show checks"`
	URL     string `json:"url"`
	Items   []item `json:"items"`
}

type createIn struct {
	Name  string   `json:"name,omitempty" jsonschema:"the list's title; optional"`
	Items []string `json:"items,omitempty" jsonschema:"item texts, in order; optional"`
}

type createdOut struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Items int    `json:"items" jsonschema:"how many items the list has"`
	URL   string `json:"url"`
}

type addIn struct {
	ListID string   `json:"list_id" jsonschema:"the list's ID, from list_lists"`
	Items  []string `json:"items" jsonschema:"item texts to add to the end, in order"`
}

type addOut struct {
	Added int `json:"added"`
}

type checkIn struct {
	ListID  string `json:"list_id" jsonschema:"the list's ID, from list_lists"`
	ItemID  string `json:"item_id" jsonschema:"the item's ID, from get_list"`
	Checked bool   `json:"checked" jsonschema:"true to check the item off, false to uncheck it"`
}

type checkOut struct {
	ItemID  string `json:"item_id"`
	Checked bool   `json:"checked"`
}

type editIn struct {
	ListID string `json:"list_id" jsonschema:"the list's ID, from list_lists"`
	ItemID string `json:"item_id" jsonschema:"the item's ID, from get_list"`
	Text   string `json:"text" jsonschema:"the item's new text, on one line"`
}

type editOut struct {
	ItemID string `json:"item_id"`
	Text   string `json:"text"`
}

type renameIn struct {
	ListID string `json:"list_id" jsonschema:"the list's ID, from list_lists"`
	Name   string `json:"name" jsonschema:"the list's new title; empty for no title"`
}

type importIn struct {
	Markdown string `json:"markdown" jsonschema:"a Markdown list: an optional '# Title' line, then lines such as '- [ ] milk', '- [x] eggs', '- bread', or '1. step'"`
}

var (
	readOnly   = &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}
	additive   = &mcp.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)}
	idempotent = &mcp.ToolAnnotations{DestructiveHint: ptr(false), IdempotentHint: true, OpenWorldHint: ptr(false)}
	overwrites = &mcp.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: ptr(false)}
)

func ptr[T any](v T) *T { return &v }

func (s *Server) addTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_lists",
		Title:       "List my lists",
		Description: "Lists the person's own lists and the lists other people shared with them, with each list's ID, how many items are left, and the person's own tags, archive, and pin on it. Archived lists are included and marked.",
		Annotations: readOnly,
	}, s.listLists)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_list",
		Title:       "Get a list",
		Description: "Returns one list's title and items, with each item's ID and whether it's checked, as the person sees it. The owner can hide some checks, so a check may not show.",
		Annotations: readOnly,
	}, s.getList)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "create_list",
		Title:       "Create a list",
		Description: fmt.Sprintf("Creates a list the person owns, with an optional title and items. Item texts are single lines of up to %d characters.", lists.MaxTextRunes),
		Annotations: additive,
	}, s.createList)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "add_items",
		Title:       "Add items",
		Description: "Adds items to the end of a list the person owns, or a list shared with them when its owner turned on collab (get_list's canEdit).",
		Annotations: additive,
	}, s.addItems)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "edit_item",
		Title:       "Edit an item",
		Description: "Changes one item's text, on a list the person owns or a list shared with them when its owner turned on collab (get_list's canEdit). The text can't be blank.",
		Annotations: overwrites,
	}, s.editItem)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "rename_list",
		Title:       "Rename a list",
		Description: "Changes the title of a list the person owns. Only the owner can rename a list.",
		Annotations: overwrites,
	}, s.renameList)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "set_checked",
		Title:       "Check or uncheck an item",
		Description: "Checks an item off, or unchecks it, on a list the person owns or that's shared with them. Only checkbox lists have checks; bullet and number lists don't.",
		Annotations: idempotent,
	}, s.setChecked)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "import_markdown",
		Title:       "Create a list from Markdown",
		Description: "Creates a list the person owns from Markdown. The first '# ' heading is the title; bullet and numbered lines are items, checked when they start with [x]. Other lines are skipped. Any [ ] or [x] makes a checkbox list; otherwise all-numbered lines make a number list, and anything else a bullet list.",
		Annotations: additive,
	}, s.importMarkdown)
}

func (s *Server) listURL(id string) string { return s.BaseURL + "/lists/" + id }

func (s *Server) listLists(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listListsOut, error) {
	a, err := actor(req)
	if err != nil {
		return nil, listListsOut{}, err
	}
	own, err := s.Lists.Index(ctx, a)
	if err != nil {
		return nil, listListsOut{}, s.fail(err)
	}
	shared, err := s.Lists.Shared(ctx, a)
	if err != nil {
		return nil, listListsOut{}, s.fail(err)
	}
	out := listListsOut{Lists: []listSummary{}}
	for _, l := range own {
		out.Lists = append(out.Lists, listSummary{ID: l.ID, Name: l.Name, Role: lists.RoleOwner, ItemsLeft: l.Unchecked, Total: l.Total, Style: l.Style, URL: s.listURL(l.ID),
			Tags: l.Tags, Archived: l.Archived, Pinned: l.Pinned})
	}
	for _, l := range shared {
		out.Lists = append(out.Lists, listSummary{ID: l.ID, Name: l.Name, Role: lists.RoleShared, Owner: l.Owner, ItemsLeft: l.Unchecked, Total: l.Total, Style: l.Style, URL: s.listURL(l.ID),
			Tags: l.Tags, Archived: l.Archived, Pinned: l.Pinned})
	}
	return nil, out, nil
}

func (s *Server) getList(ctx context.Context, req *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, listOut, error) {
	a, err := actor(req)
	if err != nil {
		return nil, listOut{}, err
	}
	if !lists.ValidID(in.ListID) {
		return nil, listOut{}, errNoList
	}
	l, err := s.Lists.Get(ctx, a, in.ListID)
	if err != nil {
		return nil, listOut{}, s.explain(err, "")
	}
	out := listOut{ID: l.ID, Name: l.Name, Role: l.Role, Owner: l.Owner, CanEdit: l.Role == lists.RoleOwner || l.Options.Collab, Style: l.Options.Style, URL: s.listURL(l.ID), Items: []item{}}
	for _, it := range l.Items {
		out.Items = append(out.Items, item{ID: it.ID, Text: it.Text, Checked: it.Checked})
	}
	return nil, out, nil
}

func (s *Server) createList(ctx context.Context, req *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, createdOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, createdOut{}, err
	}
	items := make([]lists.NewItem, len(in.Items))
	for i, t := range in.Items {
		items[i] = lists.NewItem{Text: t}
	}
	id, err := s.Lists.Create(ctx, a, in.Name, lists.StyleCheckbox, items)
	if err != nil {
		return nil, createdOut{}, s.explain(err, "")
	}
	return nil, createdOut{ID: id, Name: in.Name, Items: len(items), URL: s.listURL(id)}, nil
}

func (s *Server) addItems(ctx context.Context, req *mcp.CallToolRequest, in addIn) (*mcp.CallToolResult, addOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, addOut{}, err
	}
	if !lists.ValidID(in.ListID) {
		return nil, addOut{}, errNoList
	}
	if len(in.Items) == 0 {
		return nil, addOut{}, errors.New("Give at least one item to add.")
	}
	if _, err := s.Lists.AddItems(ctx, a, in.ListID, in.Items); err != nil {
		return nil, addOut{}, s.explain(err, errNoCollab)
	}
	return nil, addOut{Added: len(in.Items)}, nil
}

func (s *Server) editItem(ctx context.Context, req *mcp.CallToolRequest, in editIn) (*mcp.CallToolResult, editOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, editOut{}, err
	}
	if !lists.ValidID(in.ListID) || !lists.ValidID(in.ItemID) {
		return nil, editOut{}, errNoItem
	}
	if strings.TrimSpace(in.Text) == "" {
		// A blank item is a removal in effect, which no tool does (D116).
		return nil, editOut{}, errors.New("An item's text can't be blank. No tool removes items; the person can remove one in lister.")
	}
	if _, err := s.Lists.PutItem(ctx, a, in.ListID, in.ItemID, lists.ItemPatch{Text: &in.Text}); err != nil {
		if errors.Is(err, lists.ErrNotFound) {
			return nil, editOut{}, errNoItem
		}
		return nil, editOut{}, s.explain(err, errNoCollab)
	}
	return nil, editOut{ItemID: in.ItemID, Text: in.Text}, nil
}

func (s *Server) renameList(ctx context.Context, req *mcp.CallToolRequest, in renameIn) (*mcp.CallToolResult, createdOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, createdOut{}, err
	}
	if !lists.ValidID(in.ListID) {
		return nil, createdOut{}, errNoList
	}
	if _, err := s.Lists.PutList(ctx, a, in.ListID, in.Name, false); err != nil {
		return nil, createdOut{}, s.explain(err, "Only the list's owner can rename it.")
	}
	return nil, createdOut{ID: in.ListID, Name: in.Name, URL: s.listURL(in.ListID)}, nil
}

func (s *Server) setChecked(ctx context.Context, req *mcp.CallToolRequest, in checkIn) (*mcp.CallToolResult, checkOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, checkOut{}, err
	}
	if !lists.ValidID(in.ListID) || !lists.ValidID(in.ItemID) {
		return nil, checkOut{}, errNoItem
	}
	// A check on a bullet or number list would save but never show.
	style, err := s.Lists.Style(ctx, a, in.ListID)
	if err != nil {
		return nil, checkOut{}, s.explain(err, "")
	}
	if style != lists.StyleCheckbox {
		return nil, checkOut{}, fmt.Errorf("This list uses %ss, so it has no checkboxes. The owner can switch it to checkboxes in its options.", style)
	}
	if _, err := s.Lists.PutItem(ctx, a, in.ListID, in.ItemID, lists.ItemPatch{Checked: &in.Checked}); err != nil {
		if errors.Is(err, lists.ErrNotFound) {
			return nil, checkOut{}, errNoItem
		}
		return nil, checkOut{}, s.explain(err, "")
	}
	return nil, checkOut{ItemID: in.ItemID, Checked: in.Checked}, nil
}

func (s *Server) importMarkdown(ctx context.Context, req *mcp.CallToolRequest, in importIn) (*mcp.CallToolResult, createdOut, error) {
	a, err := s.writer(req)
	if err != nil {
		return nil, createdOut{}, err
	}
	name, items, style, err := lists.ParseMarkdown(in.Markdown)
	if err != nil {
		return nil, createdOut{}, s.explain(err, "")
	}
	id, err := s.Lists.Create(ctx, a, name, style, items)
	if err != nil {
		return nil, createdOut{}, s.explain(err, "")
	}
	return nil, createdOut{ID: id, Name: name, Items: len(items), URL: s.listURL(id)}, nil
}

// writer is the request's person, if they're within the write limit.
func (s *Server) writer(req *mcp.CallToolRequest) (lists.Actor, error) {
	a, err := actor(req)
	if err != nil {
		return a, err
	}
	if s.AllowWrite != nil && !s.AllowWrite(a.ID) {
		return a, errors.New("Too many changes in a minute. Wait a moment and try again.")
	}
	return a, nil
}

// errNoCollab is the forbidden message for changing items.
const errNoCollab = "Only the list's owner can add or edit items, unless the owner turns on collab for the list. On a list shared with the person, they can check items off."

var (
	errNoList = errors.New("List not found. Use list_lists to see the lists the person can open.")
	errNoItem = errors.New("List or item not found. Use get_list to see the list's items and their IDs.")
)

// explain turns a lists error into words an agent can act on. forbidden is
// the message for ErrForbidden.
func (s *Server) explain(err error, forbidden string) error {
	var ie *lists.ImportError
	switch {
	case errors.As(err, &ie):
		return errors.New(ie.Error())
	case errors.Is(err, lists.ErrNotFound):
		return errNoList
	case errors.Is(err, lists.ErrForbidden) && forbidden != "":
		return errors.New(forbidden)
	case errors.Is(err, lists.ErrForbidden):
		return errors.New("Only the list's owner can do that.")
	case errors.Is(err, lists.ErrInvalid):
		return fmt.Errorf("Lister can't take that. A title is up to %d characters, an item up to %d, each on one line, and a list holds up to %d items.",
			lists.MaxNameRunes, lists.MaxTextRunes, lists.MaxItems)
	case errors.Is(err, lists.ErrLimit):
		return fmt.Errorf("That goes past lister's limits: %d items in a list, %d items across a person's lists, and %d lists.",
			lists.MaxItems, lists.MaxItemsPerUser, lists.MaxListsOwned)
	}
	return s.fail(err)
}

// fail logs an unexpected error and returns a generic one, so details stay
// out of tool results.
func (s *Server) fail(err error) error {
	if s.Log != nil {
		s.Log.Error("mcp tool", "err", err)
	}
	return errors.New("Something went wrong in lister. Try again.")
}
