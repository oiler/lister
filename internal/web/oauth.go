package web

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"lister/internal/agent"
	"lister/internal/lists"
	"lister/internal/oauth"
)

const (
	nextCookie = "lister_next" // where sign-in returns to: a consent page
	// MaxIPRegistrations is client registrations per IP at once, refilling
	// over an hour. Claude registers from its own servers, which many
	// people share, so this is loose.
	MaxIPRegistrations = 20
	// MaxIPTokenRequests is token requests per IP at once, refilling over a minute.
	MaxIPTokenRequests = 60
	// maxAgentBodyBytes fits a list at its limits: 1,000 items of 1,000
	// characters, at up to 4 bytes each, with room for JSON.
	maxAgentBodyBytes = lists.MaxItems*lists.MaxTextRunes*4 + 64<<10
	// maxBulkBodyBytes fits a bulk action on every list a person can own:
	// about 40 bytes for each ID in the JSON, with room for a tag.
	maxBulkBodyBytes = lists.MaxListsOwned*40 + 4<<10
	// Deleting checked items and restoring name up to a list's items.
	maxItemIDsBodyBytes = lists.MaxItems*40 + 4<<10
)

func (s *Server) agentServer() *agent.Server {
	return &agent.Server{
		Lists:   s.Lists,
		OAuth:   s.OAuth,
		BaseURL: s.Auth.BaseURL,
		Log:     s.Log,
		AllowWrite: func(userID int64) bool {
			return s.allowWrite(userID)
		},
	}
}

func (s *Server) oauthRoutes(mux *http.ServeMux) {
	ag := s.agentServer()
	prm := sdkauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               ag.ResourceURL(),
		AuthorizationServers:   []string{s.Auth.BaseURL},
		ScopesSupported:        []string{oauth.Scope},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "Lister",
	})
	mux.Handle("/.well-known/oauth-protected-resource", prm)
	mux.Handle("/.well-known/oauth-protected-resource/mcp", prm)
	mux.HandleFunc("/.well-known/oauth-authorization-server", s.authServerMetadata)
	mux.HandleFunc("POST /oauth/register", s.oauthRegister)
	mux.HandleFunc("GET /oauth/authorize", s.authorizeForm)
	mux.HandleFunc("POST /oauth/authorize", s.authorize)
	mux.HandleFunc("POST /oauth/token", s.oauthToken)
	mux.Handle("/mcp", ag.Handler())
	mux.HandleFunc("GET /account", s.accountPage)
	// The Account page replaced the Agents page; old bookmarks still reach it.
	mux.HandleFunc("GET /agents", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/account", http.StatusMovedPermanently)
	})
	mux.HandleFunc("POST /agents/{grant}/disconnect", s.disconnectAgent)
}

// authServerMetadata is RFC 8414's metadata, which any origin may read.
func (s *Server) authServerMetadata(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	b := s.Auth.BaseURL
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         b,
		"authorization_endpoint":                         b + "/oauth/authorize",
		"token_endpoint":                                 b + "/oauth/token",
		"registration_endpoint":                          b + "/oauth/register",
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"scopes_supported":                               []string{oauth.Scope},
		"authorization_response_iss_parameter_supported": true,
	})
}

func oauthError(w http.ResponseWriter, status int, code, desc string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
}

// oauthRegister is dynamic client registration (RFC 7591). Every client is
// public, whatever it asks for, so the response says token_endpoint_auth_method
// "none" and no secret is issued.
func (s *Server) oauthRegister(w http.ResponseWriter, r *http.Request) {
	if !s.registerLimit.allow(s.clientIP(r), MaxIPRegistrations, time.Hour) {
		s.event(r, "oauth_register_limited", "")
		oauthError(w, http.StatusTooManyRequests, "invalid_client_metadata", "Too many registrations. Try again later.")
		return
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var in struct {
		RedirectURIs []string `json:"redirect_uris"`
		ClientName   string   `json:"client_name"`
	}
	if mt != "application/json" || json.NewDecoder(r.Body).Decode(&in) != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "Send the client metadata as JSON.")
		return
	}
	c, err := s.OAuth.Register(r.Context(), in.ClientName, in.RedirectURIs)
	if errors.Is(err, oauth.ErrInvalidClient) {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata",
			"Redirect URIs must be https, or http on localhost, with no fragment; up to 5. A name is up to 100 printable characters.")
		return
	}
	if err != nil {
		s.Log.Error("oauth register", "err", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "Something went wrong.")
		return
	}
	s.event(r, "oauth_registered", "")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        c.CreatedAt,
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// authzRequest is a checked authorization request.
type authzRequest struct {
	Client      oauth.Client
	RedirectURI string
	State       string
	Challenge   string
	Resource    string
}

// errBadClient means the request can't be sent back to the client, because
// its client or redirect URI isn't one lister knows.
var errBadClient = errors.New("web: unknown client or redirect URI")

// parseAuthz checks an authorization request. errBadClient means show an
// error page; any other error is an OAuth error code to send back to the
// client's redirect URI.
func (s *Server) parseAuthz(r *http.Request, v url.Values) (authzRequest, error) {
	c, err := s.OAuth.Client(r.Context(), v.Get("client_id"))
	if errors.Is(err, oauth.ErrNotFound) {
		return authzRequest{}, errBadClient
	}
	if err != nil {
		return authzRequest{}, err
	}
	a := authzRequest{Client: c, RedirectURI: v.Get("redirect_uri"), State: v.Get("state"), Challenge: v.Get("code_challenge"), Resource: v.Get("resource")}
	if a.RedirectURI == "" && len(c.RedirectURIs) == 1 {
		a.RedirectURI = c.RedirectURIs[0]
	}
	if !c.AllowsRedirect(a.RedirectURI) {
		return authzRequest{}, errBadClient
	}
	switch {
	case v.Get("response_type") != "code":
		return a, oauthCode("unsupported_response_type")
	case v.Get("code_challenge_method") != "S256" || !oauth.ValidChallenge(a.Challenge):
		return a, oauthCode("invalid_request")
	case a.Resource != "" && a.Resource != s.agentServer().ResourceURL():
		return a, oauthCode("invalid_target")
	}
	return a, nil
}

type oauthCode string

func (c oauthCode) Error() string { return string(c) }

// sendBack redirects to the client with params, the state, and the issuer
// (RFC 9207).
func (s *Server) sendBack(w http.ResponseWriter, r *http.Request, a authzRequest, params url.Values) {
	u, _ := url.Parse(a.RedirectURI) // checked against the client's URIs
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	if a.State != "" {
		q.Set("state", a.State)
	}
	q.Set("iss", s.Auth.BaseURL)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

// authzFailed answers a request that parseAuthz refused.
func (s *Server) authzFailed(w http.ResponseWriter, r *http.Request, a authzRequest, err error) {
	var code oauthCode
	switch {
	case errors.Is(err, errBadClient):
		s.render(w, http.StatusBadRequest, "consent.html", map[string]any{
			"Error": "Lister doesn't recognize the app that sent you here. Go back to the app and connect again."})
	case errors.As(err, &code):
		s.sendBack(w, r, a, url.Values{"error": {string(code)}})
	default:
		s.fail(w, err)
	}
}

func (s *Server) authorizeForm(w http.ResponseWriter, r *http.Request) {
	a, err := s.parseAuthz(r, r.URL.Query())
	if err != nil {
		s.authzFailed(w, r, a, err)
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.setCookie(w, nextCookie, r.URL.RequestURI(), 15*time.Minute)
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	// Browsers apply form-action to the redirect that follows the post, so
	// the client's origin has to be allowed too.
	u, _ := url.Parse(a.RedirectURI)
	w.Header().Set("Content-Security-Policy", strings.Replace(csp, "form-action 'self'", "form-action 'self' "+u.Scheme+"://"+u.Host, 1))
	host := u.Hostname()
	s.render(w, http.StatusOK, "consent.html", map[string]any{
		"Email": user.Email, "Req": a, "Host": host,
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Request too large.", http.StatusRequestEntityTooLarge)
		return
	}
	a, err := s.parseAuthz(r, r.PostForm)
	if err != nil {
		s.authzFailed(w, r, a, err)
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.render(w, http.StatusUnauthorized, "consent.html", map[string]any{
			"Error": "You were signed out. Go back to the app and connect again."})
		return
	}
	if r.PostFormValue("decision") != "allow" {
		s.event(r, "oauth_denied", user.Email)
		s.sendBack(w, r, a, url.Values{"error": {"access_denied"}})
		return
	}
	code, err := s.OAuth.IssueCode(r.Context(), a.Client.ID, user.ID, a.RedirectURI, a.Challenge)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.event(r, "oauth_granted", user.Email)
	s.sendBack(w, r, a, url.Values{"code": {code}})
}

// oauthToken is the token endpoint, for codes and refresh tokens.
func (s *Server) oauthToken(w http.ResponseWriter, r *http.Request) {
	if !s.tokenLimit.allow(s.clientIP(r), MaxIPTokenRequests, time.Minute) {
		s.event(r, "oauth_token_limited", "")
		oauthError(w, http.StatusTooManyRequests, "invalid_request", "Too many requests. Try again in a minute.")
		return
	}
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "Send a form.")
		return
	}
	f := r.PostForm
	c, err := s.OAuth.Client(r.Context(), f.Get("client_id"))
	if errors.Is(err, oauth.ErrNotFound) {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "Unknown client. Register again.")
		return
	}
	if err != nil {
		s.Log.Error("oauth token", "err", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "Something went wrong.")
		return
	}
	if res := f.Get("resource"); res != "" && res != s.agentServer().ResourceURL() {
		oauthError(w, http.StatusBadRequest, "invalid_target", "Tokens are for "+s.agentServer().ResourceURL()+" only.")
		return
	}
	var tok oauth.Tokens
	switch f.Get("grant_type") {
	case "authorization_code":
		redirect := f.Get("redirect_uri")
		if redirect == "" && len(c.RedirectURIs) == 1 {
			redirect = c.RedirectURIs[0]
		}
		tok, err = s.OAuth.ExchangeCode(r.Context(), c.ID, f.Get("code"), redirect, f.Get("code_verifier"))
		if errors.Is(err, oauth.ErrCodeReused) {
			s.event(r, "oauth_code_reused", "")
		}
	case "refresh_token":
		tok, err = s.OAuth.Refresh(r.Context(), c.ID, f.Get("refresh_token"))
		if errors.Is(err, oauth.ErrRefreshReused) {
			s.event(r, "oauth_refresh_reused", "")
		}
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "Use authorization_code or refresh_token.")
		return
	}
	if errors.Is(err, oauth.ErrInvalidGrant) {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The code or refresh token is invalid, expired, or used. Connect again.")
		return
	}
	if err != nil {
		s.Log.Error("oauth token", "err", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "Something went wrong.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  tok.Access,
		"token_type":    "Bearer",
		"expires_in":    tok.ExpiresIn,
		"refresh_token": tok.Refresh,
		"scope":         oauth.Scope,
	})
}

// returnPath is where a finished sign-in goes: back to a consent page that
// sent the person to sign in, or the index.
func (s *Server) returnPath(w http.ResponseWriter, r *http.Request) string {
	next := s.cookie(r, nextCookie)
	if next == "" {
		return "/"
	}
	s.setCookie(w, nextCookie, "", -1)
	if !strings.HasPrefix(next, "/oauth/authorize?") {
		return "/"
	}
	return next
}

type agentRow struct {
	ID, Name, Connected, LastUsed string
}

// accountPage holds everything about the person's account (D143): import
// and export, agents, invite emails, sessions, and deleting the account.
func (s *Server) accountPage(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	grants, err := s.OAuth.Grants(r.Context(), user.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	rows := make([]agentRow, len(grants))
	for i, g := range grants {
		rows[i] = agentRow{ID: g.ID, Name: g.ClientName, Connected: day(g.CreatedAt), LastUsed: day(g.LastUsedAt)}
	}
	off, err := s.Lists.InvitesBlocked(r.Context(), user.Email)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "account.html", map[string]any{
		"Email": user.Email, "Agents": rows, "MCP": s.agentServer().ResourceURL(), "InvitesOff": off,
	})
}

// day formats Unix seconds as a date, in UTC, the server's only zone.
func day(unix int64) string { return time.Unix(unix, 0).UTC().Format("Jan 2, 2006") }

func (s *Server) disconnectAgent(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	err := s.OAuth.Revoke(r.Context(), user.ID, r.PathValue("grant"))
	if err != nil && !errors.Is(err, oauth.ErrNotFound) {
		s.fail(w, err)
		return
	}
	if err == nil {
		s.event(r, "oauth_revoked", user.Email)
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}
