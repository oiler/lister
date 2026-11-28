package web

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const (
	cb       = "https://claude.ai/api/mcp/auth_callback"
	verifier = "a-verifier-that-is-long-enough-for-rfc-7636-pkce"
)

func s256(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func registerClient(t *testing.T, base string) string {
	t.Helper()
	resp := send(t, http.DefaultClient, "POST", base+"/oauth/register", "application/json",
		`{"client_name":"Claude","redirect_uris":["`+cb+`"],"token_endpoint_auth_method":"client_secret_post","grant_types":["authorization_code"]}`)
	var out struct {
		ClientID string `json:"client_id"`
		Method   string `json:"token_endpoint_auth_method"`
	}
	b := body(t, resp)
	if resp.StatusCode != http.StatusCreated || json.Unmarshal([]byte(b), &out) != nil || out.Method != "none" {
		t.Fatalf("register: %d %s", resp.StatusCode, b)
	}
	return out.ClientID
}

func authorizeURL(base, clientID, state string) string {
	return base + "/oauth/authorize?" + url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {cb}, "state": {state},
		"code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}, "resource": {"http://test/mcp"},
	}.Encode()
}

// noRedirects stops a client at the first redirect, so a test can read it.
func noRedirects(c *http.Client) *http.Client {
	c2 := *c
	c2.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c2
}

var hiddenRe = regexp.MustCompile(`name="([a-z_]+)" value="([^"]*)"`)

// consent loads the consent page and returns its form fields.
func consent(t *testing.T, c *http.Client, u string) (url.Values, *http.Response) {
	t.Helper()
	resp := send(t, noRedirects(c), "GET", u, "", "")
	page := body(t, resp)
	if resp.StatusCode != 200 || !strings.Contains(page, "<strong>Claude</strong> wants to use lister as you") {
		t.Fatalf("consent page: %d %s", resp.StatusCode, page)
	}
	f := url.Values{}
	for _, m := range hiddenRe.FindAllStringSubmatch(page, -1) {
		if m[1] != "decision" {
			f.Set(m[1], strings.ReplaceAll(m[2], "&#43;", "+"))
		}
	}
	return f, resp
}

func token(t *testing.T, base string, form url.Values) (int, map[string]any) {
	t.Helper()
	resp := send(t, http.DefaultClient, "POST", base+"/oauth/token", "application/x-www-form-urlencoded", form.Encode())
	var out map[string]any
	json.Unmarshal([]byte(body(t, resp)), &out)
	return resp.StatusCode, out
}

func mcpCall(t *testing.T, base, access string) int {
	t.Helper()
	resp := send(t, http.DefaultClient, "POST", base+"/mcp", "application/json",
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_lists","arguments":{}}}`,
		"Authorization", "Bearer "+access, "Accept", "application/json, text/event-stream", "Mcp-Protocol-Version", "2025-11-25")
	body(t, resp)
	return resp.StatusCode
}

// connectAgent runs the whole browser flow for a signed-in client and
// returns the tokens.
func connectAgent(t *testing.T, base string, c *http.Client) (access, refresh, clientID string) {
	t.Helper()
	clientID = registerClient(t, base)
	f, _ := consent(t, c, authorizeURL(base, clientID, "st8"))
	f.Set("decision", "allow")
	resp := send(t, noRedirects(c), "POST", base+"/oauth/authorize", "application/x-www-form-urlencoded", f.Encode())
	body(t, resp)
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc.String(), cb+"?") || loc.Query().Get("state") != "st8" || loc.Query().Get("iss") != "http://test" {
		t.Fatalf("allow: %d %s", resp.StatusCode, loc)
	}
	status, tok := token(t, base, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {loc.Query().Get("code")},
		"redirect_uri": {cb}, "code_verifier": {verifier}, "resource": {"http://test/mcp"},
	})
	if status != 200 || tok["token_type"] != "Bearer" {
		t.Fatalf("token: %d %v", status, tok)
	}
	return tok["access_token"].(string), tok["refresh_token"].(string), clientID
}

func TestMetadata(t *testing.T) {
	ts, _ := newServer(t)
	resp := send(t, http.DefaultClient, "GET", ts.URL+"/.well-known/oauth-protected-resource/mcp", "", "")
	b := body(t, resp)
	if !strings.Contains(b, `"authorization_servers":["http://test"]`) || !strings.Contains(b, `"resource":"http://test/mcp"`) {
		t.Fatalf("protected resource: %s", b)
	}
	resp = send(t, http.DefaultClient, "GET", ts.URL+"/.well-known/oauth-authorization-server", "", "")
	b = body(t, resp)
	if !strings.Contains(b, `"code_challenge_methods_supported":["S256"]`) || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("auth server: %s", b)
	}
}

func TestAgentConnectsThroughSignIn(t *testing.T) {
	ts, mail := newServer(t)
	clientID := registerClient(t, ts.URL)
	c := newClient(t)
	// Not signed in: the consent page sends the person to sign in first.
	resp := send(t, noRedirects(c), "GET", authorizeURL(ts.URL, clientID, "st8"), "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/signin" {
		t.Fatalf("got %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	body(t, send(t, c, "POST", ts.URL+"/signin", "application/x-www-form-urlencoded", "email=ana%40example.com"))
	resp = send(t, noRedirects(c), "POST", ts.URL+"/signin/code", "application/x-www-form-urlencoded",
		"code="+codeRe.FindStringSubmatch(mail.last)[1])
	body(t, resp)
	if loc := resp.Header.Get("Location"); !strings.HasPrefix(loc, "/oauth/authorize?") {
		t.Fatalf("sign-in went to %q, not back to the consent page", loc)
	}
	_, page := consent(t, c, authorizeURL(ts.URL, clientID, "st8"))
	if csp := page.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' https://claude.ai;") {
		t.Fatalf("CSP: %s", csp)
	}
	access, refresh, agentID := connectAgent(t, ts.URL, c)
	if got := mcpCall(t, ts.URL, access); got != 200 {
		t.Fatalf("mcp: %d", got)
	}
	status, tok := token(t, ts.URL, url.Values{"grant_type": {"refresh_token"}, "client_id": {agentID}, "refresh_token": {refresh}})
	if status != 200 || tok["access_token"] == access {
		t.Fatalf("refresh: %d %v", status, tok)
	}
	if got := mcpCall(t, ts.URL, tok["access_token"].(string)); got != 200 {
		t.Fatalf("mcp with the refreshed token: %d", got)
	}
}

func TestSignInReturnOnlyToConsent(t *testing.T) {
	ts, mail := newServer(t)
	c := newClient(t)
	u, _ := url.Parse(ts.URL)
	c.Jar.SetCookies(u, []*http.Cookie{{Name: "lister_next", Value: "https://evil.example/", Path: "/"}})
	body(t, send(t, c, "POST", ts.URL+"/signin", "application/x-www-form-urlencoded", "email=ana%40example.com"))
	resp := send(t, noRedirects(c), "POST", ts.URL+"/signin/code", "application/x-www-form-urlencoded",
		"code="+codeRe.FindStringSubmatch(mail.last)[1])
	body(t, resp)
	if loc := resp.Header.Get("Location"); loc != "/" {
		t.Fatalf("went to %q", loc)
	}
}

func TestAuthorizeRefusals(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	clientID := registerClient(t, ts.URL)
	good := authorizeURL(ts.URL, clientID, "s")

	// An unknown client or redirect URI gets a page, never a redirect.
	for _, u := range []string{
		strings.Replace(good, "client_id="+clientID, "client_id=lc_nope", 1),
		strings.Replace(good, url.QueryEscape(cb), url.QueryEscape("https://evil.example/cb"), 1),
	} {
		resp := send(t, noRedirects(c), "GET", u, "", "")
		page := body(t, resp)
		if resp.StatusCode != 400 || !strings.Contains(page, "recognize the app that sent you here") {
			t.Fatalf("%s: %d %s", u, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	// Other problems go back to the client as OAuth errors.
	for want, u := range map[string]string{
		"invalid_request":           strings.Replace(good, "code_challenge_method=S256", "code_challenge_method=plain", 1),
		"unsupported_response_type": strings.Replace(good, "response_type=code", "response_type=token", 1),
		"invalid_target":            strings.Replace(good, url.QueryEscape("http://test/mcp"), url.QueryEscape("https://other.example/mcp"), 1),
	} {
		resp := send(t, noRedirects(c), "GET", u, "", "")
		body(t, resp)
		loc, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != http.StatusSeeOther || loc.Query().Get("error") != want || loc.Query().Get("state") != "s" {
			t.Errorf("%s: %d %s", want, resp.StatusCode, loc)
		}
	}
	// Cancel sends access_denied.
	f, _ := consent(t, c, good)
	f.Set("decision", "deny")
	resp := send(t, noRedirects(c), "POST", ts.URL+"/oauth/authorize", "application/x-www-form-urlencoded", f.Encode())
	body(t, resp)
	if loc, _ := url.Parse(resp.Header.Get("Location")); loc.Query().Get("error") != "access_denied" || loc.Query().Has("code") {
		t.Fatalf("cancel: %s", loc)
	}
	// A cross-site post of the consent form is refused.
	f.Set("decision", "allow")
	resp = send(t, noRedirects(c), "POST", ts.URL+"/oauth/authorize", "application/x-www-form-urlencoded", f.Encode(), "Sec-Fetch-Site", "cross-site")
	body(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site allow: %d", resp.StatusCode)
	}
}

func TestTokenEndpointRefusals(t *testing.T) {
	ts, _ := newServer(t)
	clientID := registerClient(t, ts.URL)
	for want, f := range map[string]url.Values{
		"invalid_client":         {"grant_type": {"authorization_code"}, "client_id": {"lc_nope"}, "code": {"x"}},
		"unsupported_grant_type": {"grant_type": {"password"}, "client_id": {clientID}},
		"invalid_grant":          {"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {"x"}, "code_verifier": {verifier}},
		"invalid_target":         {"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {"x"}, "resource": {"https://other.example/mcp"}},
	} {
		if _, out := token(t, ts.URL, f); out["error"] != want {
			t.Errorf("%s: got %v", want, out)
		}
	}
	// Browser-based MCP clients post here cross-origin, with no cookies.
	resp := send(t, http.DefaultClient, "POST", ts.URL+"/oauth/token", "application/x-www-form-urlencoded",
		url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {"x"}}.Encode(), "Sec-Fetch-Site", "cross-site")
	body(t, resp)
	if resp.StatusCode != 400 {
		t.Fatalf("cross-origin token request: %d, want 400 invalid_grant", resp.StatusCode)
	}
}

func TestAgentsPageAndDisconnect(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	access, _, _ := connectAgent(t, ts.URL, c)
	page := body(t, send(t, c, "GET", ts.URL+"/agents", "", ""))
	m := regexp.MustCompile(`/agents/(lg_[A-Za-z0-9_-]+)/disconnect`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "<strong>Claude</strong>") {
		t.Fatalf("agents page: %s", page)
	}
	other := signInClient(t, ts.URL, mail, "bo@example.com")
	body(t, send(t, other, "POST", ts.URL+"/agents/"+m[1]+"/disconnect", "", ""))
	if got := mcpCall(t, ts.URL, access); got != 200 {
		t.Fatalf("another person disconnected the agent: %d", got)
	}
	body(t, send(t, c, "POST", ts.URL+"/agents/"+m[1]+"/disconnect", "", ""))
	if got := mcpCall(t, ts.URL, access); got != 401 {
		t.Fatalf("after disconnect: %d", got)
	}
	if page := body(t, send(t, c, "GET", ts.URL+"/agents", "", "")); !strings.Contains(page, "No agents are connected") {
		t.Fatalf("agents page after disconnect: %s", page)
	}
}

func TestSignOutEverywhereDisconnectsAgents(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	access, refresh, clientID := connectAgent(t, ts.URL, c)
	body(t, send(t, c, "POST", ts.URL+"/signout/all", "", ""))
	if got := mcpCall(t, ts.URL, access); got != 401 {
		t.Fatalf("mcp after sign out everywhere: %d", got)
	}
	if status, _ := token(t, ts.URL, url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh}}); status != 400 {
		t.Fatalf("refresh after sign out everywhere: %d", status)
	}
}

func TestMCPIgnoresSessionCookie(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	resp := send(t, c, "POST", ts.URL+"/mcp", "application/json",
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Accept", "application/json, text/event-stream")
	body(t, resp)
	if resp.StatusCode != 401 {
		t.Fatalf("a session cookie reached /mcp: %d", resp.StatusCode)
	}
}

func TestImportAPI(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	resp := send(t, c, "POST", ts.URL+"/api/lists/import", "application/json", `{"markdown":"# Trip\n- [x] Passport\n- Snacks"}`)
	var out struct{ ID, Error string }
	json.Unmarshal([]byte(body(t, resp)), &out)
	if resp.StatusCode != 200 || out.ID == "" {
		t.Fatalf("import: %d %+v", resp.StatusCode, out)
	}
	if got := body(t, send(t, c, "GET", ts.URL+"/api/lists/"+out.ID, "", "")); !strings.Contains(got, `"name":"Trip"`) {
		t.Fatalf("imported list: %s", got)
	}
	resp = send(t, c, "POST", ts.URL+"/api/lists/import", "application/json", `{"markdown":"no items here"}`)
	if got := body(t, resp); resp.StatusCode != 400 || !strings.Contains(got, "No checklist items found.") {
		t.Fatalf("bad import: %d %s", resp.StatusCode, got)
	}
	// A 1,000-item import is over the usual 16 KB body limit.
	big := strings.Repeat(`- an item that takes some room\n`, 1000)
	resp = send(t, c, "POST", ts.URL+"/api/lists/import", "application/json", `{"markdown":"`+big+`"}`)
	if got := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("large import: %d %s", resp.StatusCode, got)
	}
}

func TestImportTooLarge(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	resp := send(t, c, "POST", ts.URL+"/api/lists/import", "application/json", `{"markdown":"`+strings.Repeat("a", maxAgentBodyBytes)+`"}`)
	if got := body(t, resp); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d %s, want 413", resp.StatusCode, got)
	}
}
