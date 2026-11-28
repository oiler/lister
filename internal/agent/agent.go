// Package agent is lister's MCP server. Its tools act as the person who
// connected the agent, through the same lists.Service calls and access
// checks the HTTP API uses.
package agent

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lister/internal/lists"
	"lister/internal/oauth"
)

type Server struct {
	Lists   *lists.Service
	OAuth   *oauth.Service
	BaseURL string // the service's origin, such as https://li.uselister.com
	// AllowWrite reports whether the person may make another change now. It
	// shares the browser's per-person write limit.
	AllowWrite func(userID int64) bool
	Log        *slog.Logger
}

// ResourceURL is the MCP endpoint's address, which tokens are issued for.
func (s *Server) ResourceURL() string { return s.BaseURL + "/mcp" }

// MetadataURL is where the endpoint's protected resource metadata is.
func (s *Server) MetadataURL() string { return s.BaseURL + "/.well-known/oauth-protected-resource/mcp" }

// Handler serves MCP over Streamable HTTP. It takes bearer tokens only,
// never the session cookie, so a web page can't use a signed-in browser
// to call it.
func (s *Server) Handler() http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: "lister", Title: "Lister", Version: "0.9.0"}, &mcp.ServerOptions{
		Instructions: "Lister holds the person's lists, such as groceries and wishlists, and lists other people shared with them. " +
			"Use list_lists to find a list's ID, then get_list for its items. The person can add and edit items on lists they own, " +
			"and on lists shared with them when the owner turned on collab (get_list's canEdit). Otherwise they can only check items off. " +
			"Only the owner renames a list. No tool removes items, deletes lists, or shares them.",
		Logger: s.Log,
	})
	s.addTools(srv)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		Logger:       s.Log,
	})
	return auth.RequireBearerToken(s.verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.MetadataURL(),
		Scopes:              []string{oauth.Scope},
	})(h)
}

func (s *Server) verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	u, exp, err := s.OAuth.Verify(ctx, token)
	if errors.Is(err, oauth.ErrInvalidToken) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		return nil, err
	}
	return &auth.TokenInfo{
		Scopes:     []string{oauth.Scope},
		Expiration: exp,
		UserID:     strconv.FormatInt(u.ID, 10),
		Extra:      map[string]any{"email": u.Email},
	}, nil
}

// actor is the person the request's token acts for.
func actor(req *mcp.CallToolRequest) (lists.Actor, error) {
	ti := req.Extra.TokenInfo
	if ti == nil {
		return lists.Actor{}, errors.New("not signed in")
	}
	id, err := strconv.ParseInt(ti.UserID, 10, 64)
	email, _ := ti.Extra["email"].(string)
	if err != nil || email == "" {
		return lists.Actor{}, errors.New("not signed in")
	}
	return lists.Actor{ID: id, Email: email}, nil
}
