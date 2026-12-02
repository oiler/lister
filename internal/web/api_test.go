package web

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"lister/internal/lists"
)

const (
	listA = "00000000-0000-4000-8000-000000000001"
	listB = "00000000-0000-4000-8000-000000000002"
	itemA = "00000000-0000-4000-8000-000000000010"
)

func signInClient(t *testing.T, base string, mail *captureMailer, email string) *http.Client {
	t.Helper()
	c := newClient(t)
	resp, err := c.PostForm(base+"/signin", url.Values{"email": {email}})
	if err != nil {
		t.Fatal(err)
	}
	body(t, resp)
	resp, err = c.PostForm(base+"/signin/code", url.Values{"code": {codeRe.FindStringSubmatch(mail.last)[1]}})
	if err != nil {
		t.Fatal(err)
	}
	body(t, resp)
	return c
}

func send(t *testing.T, c *http.Client, method, u, contentType, payload string, header ...string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, u, strings.NewReader(payload))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestAPIRequiresSession(t *testing.T) {
	ts, _ := newServer(t)
	resp := send(t, http.DefaultClient, "GET", ts.URL+"/api/lists", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", resp.StatusCode)
	}
}

func TestAPIRoundTripWithETag(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA

	resp := send(t, c, "PUT", base, "application/json", `{"name":"Groceries","create":true}`)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"version"`) {
		t.Fatalf("put list: %d %s", resp.StatusCode, got)
	}
	resp = send(t, c, "PUT", base+"/items/"+itemA, "application/json", `{"text":"milk","create":true}`)
	body(t, resp)

	resp = send(t, c, "GET", base, "", "")
	var l struct {
		Name  string
		Items []struct{ Text string }
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err := json.Unmarshal(b, &l); err != nil || l.Name != "Groceries" || len(l.Items) != 1 || l.Items[0].Text != "milk" {
		t.Fatalf("get: %s", b)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}

	resp = send(t, c, "GET", base, "", "", "If-None-Match", etag)
	body(t, resp)
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("unchanged list: got %d, want 304", resp.StatusCode)
	}

	resp = send(t, c, "PUT", base+"/items/"+itemA, "application/json", `{"checked":true}`)
	body(t, resp)
	resp = send(t, c, "GET", base, "", "", "If-None-Match", etag)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"checked":true`) {
		t.Fatalf("changed list: %d %s", resp.StatusCode, got)
	}

	resp = send(t, c, "GET", ts.URL+"/api/lists", "", "")
	if got := body(t, resp); !strings.Contains(got, `"unchecked":0`) || !strings.Contains(got, `"total":1`) {
		t.Fatalf("index: %s", got)
	}

	resp = send(t, c, "DELETE", base+"/items/"+itemA, "", "")
	body(t, resp)
	resp = send(t, c, "DELETE", base, "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete list: got %d", resp.StatusCode)
	}
	resp = send(t, c, "GET", base, "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("after delete: got %d", resp.StatusCode)
	}
}

func TestAPIOtherUserGetsNotFound(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Ana's","create":true}`))
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		resp := send(t, bo, m, base, "application/json", `{"name":"x","create":true}`)
		body(t, resp)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", m, resp.StatusCode)
		}
	}
}

func TestAPIRejectsBadInput(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	cases := []struct {
		name, ctype, payload string
		want                 int
	}{
		{"not JSON content type", "text/plain", `{"name":"x"}`, http.StatusUnsupportedMediaType},
		{"unknown field", "application/json", `{"name":"x","owner":2}`, http.StatusBadRequest},
		{"malformed", "application/json", `{"name":`, http.StatusBadRequest},
		{"two objects", "application/json", `{"name":"x"}{"name":"y"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		resp := send(t, c, "PUT", base, tc.ctype, tc.payload)
		body(t, resp)
		if resp.StatusCode != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}

func TestListPageRequiresSession(t *testing.T) {
	ts, _ := newServer(t)
	c := noRedirect(&http.Client{})
	resp, _ := c.Get(ts.URL + "/lists/" + listA)
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("got %d, want 303", resp.StatusCode)
	}
}

func TestListPageRejectsBadID(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	resp, _ := c.Get(ts.URL + "/lists/..%2F..%2Fapi%2Flists")
	body(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("got %d, want 404", resp.StatusCode)
	}
}

func TestAPISharing(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Wishlist","create":true}`))
	body(t, send(t, ana, "PUT", base+"/items/"+itemA, "application/json", `{"text":"bike","create":true}`))

	resp := send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"invited":true`) {
		t.Fatalf("share: %d %s", resp.StatusCode, got)
	}
	if !strings.Contains(mail.last, "ana@example.com") || !strings.Contains(mail.last, "/lists/"+listA) {
		t.Fatalf("invite email: %s", mail.last)
	}

	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	resp = send(t, bo, "GET", base, "", "")
	if got := body(t, resp); !strings.Contains(got, `"role":"shared"`) || !strings.Contains(got, `"owner":"ana@example.com"`) {
		t.Fatalf("shared get: %s", got)
	}
	resp = send(t, bo, "PUT", base+"/items/"+itemA, "application/json", `{"checked":true}`)
	body(t, resp)
	if resp.StatusCode != 200 {
		t.Fatalf("shared check: got %d", resp.StatusCode)
	}
	for _, tc := range []struct{ method, path, payload string }{
		{"PUT", base + "/items/" + itemA, `{"text":"car"}`},
		{"DELETE", base + "/items/" + itemA, ""},
		{"PUT", base, `{"name":"Mine"}`},
		{"GET", base + "/shares", ""},
		{"POST", base + "/shares", `{"email":"cy@example.com"}`},
	} {
		resp := send(t, bo, tc.method, tc.path, "application/json", tc.payload)
		body(t, resp)
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", tc.method, tc.path, resp.StatusCode)
		}
	}
	resp, _ = bo.Get(ts.URL + "/")
	if got := body(t, resp); !strings.Contains(got, "Shared with you") || !strings.Contains(got, "Wishlist") || !strings.Contains(got, "ana@example.com") {
		t.Fatalf("bo's index: %s", got)
	}

	resp = send(t, ana, "GET", base+"/shares", "", "")
	if got := body(t, resp); !strings.Contains(got, "bo@example.com") {
		t.Fatalf("shares: %s", got)
	}
	resp = send(t, ana, "DELETE", base+"/shares/bo%40example.com", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("remove share: got %d", resp.StatusCode)
	}
	resp = send(t, bo, "GET", base, "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("after removal: got %d, want 404", resp.StatusCode)
	}
}

func TestAPISelfShare(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"x","create":true}`))
	resp := send(t, ana, "POST", base+"/shares", "application/json", `{"email":"ana@example.com"}`)
	if got := body(t, resp); resp.StatusCode != http.StatusBadRequest || !strings.Contains(got, "yourself") {
		t.Fatalf("got %d %s", resp.StatusCode, got)
	}
}

func TestAPIOptionsAndExport(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Gifts 2026","create":true}`))
	body(t, send(t, ana, "PUT", base+"/items/"+itemA, "application/json", `{"text":"bike","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))

	resp := send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":true,"hideOwnerChecks":false,"checkedLast":true}`)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"version"`) {
		t.Fatalf("set options: %d %s", resp.StatusCode, got)
	}
	resp = send(t, ana, "GET", base, "", "")
	if got := body(t, resp); !strings.Contains(got, `"hideSharedChecks":true`) || !strings.Contains(got, `"checkedLast":true`) {
		t.Fatalf("owner's options: %s", got)
	}

	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	resp = send(t, bo, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false}`)
	body(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("shared options: got %d, want 403", resp.StatusCode)
	}
	resp = send(t, bo, "GET", base+"/export", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("shared export: got %d, want 403", resp.StatusCode)
	}

	resp = send(t, ana, "GET", base+"/export", "", "")
	got := body(t, resp)
	if got != "# Gifts 2026\n\n- [ ] bike\n" {
		t.Errorf("export body: %q", got)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Errorf("content type: %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != `attachment; filename="Gifts 2026.md"` {
		t.Errorf("disposition: %q", cd)
	}
}

func TestAPIExportAll(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	a, b := ts.URL+"/api/lists/"+listA, ts.URL+"/api/lists/"+listB
	body(t, send(t, ana, "PUT", a, "application/json", `{"name":"Groceries","create":true}`))
	body(t, send(t, ana, "PUT", a+"/items/"+itemA, "application/json", `{"text":"milk","create":true}`))
	body(t, send(t, ana, "POST", a+"/shares", "application/json", `{"email":"bo@example.com"}`))
	body(t, send(t, bo, "PUT", b, "application/json", `{"name":"groceries","create":true}`))

	read := func(q string) map[string]string {
		t.Helper()
		resp := send(t, bo, "GET", ts.URL+"/api/export"+q, "", "")
		raw := body(t, resp)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
			t.Fatalf("%s: %d %q", q, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if cd := resp.Header.Get("Content-Disposition"); !regexp.MustCompile(`^attachment; filename="lister-\d{4}-\d{2}-\d{2}\.zip"$`).MatchString(cd) {
			t.Errorf("disposition: %q", cd)
		}
		zr, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			md, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
			out[f.Name] = string(md)
		}
		return out
	}
	if got, want := read(""), map[string]string{"groceries.md": "# groceries\n\n"}; !maps.Equal(got, want) {
		t.Errorf("own: got %q, want %q", got, want)
	}
	if got, want := read("?shared=1"), map[string]string{
		"groceries.md":                "# groceries\n\n",
		"Shared with me/Groceries.md": "# Groceries\n\n- [ ] milk\n",
	}; !maps.Equal(got, want) {
		t.Errorf("with shared: got %q, want %q", got, want)
	}

	resp := send(t, http.DefaultClient, "GET", ts.URL+"/api/export", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("signed out: got %d, want 401", resp.StatusCode)
	}
	// The footer's form goes to /export, which sends a signed-out browser to sign in.
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp = send(t, noFollow, "GET", ts.URL+"/export?shared=1", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/signin" {
		t.Errorf("signed out form: got %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp = send(t, bo, "GET", ts.URL+"/export", "", "")
	body(t, resp)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Errorf("signed in form: got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestUniqueFilename(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range []struct{ fname, folder, want string }{
		{"Groceries.md", "", "Groceries.md"},
		{"groceries.md", "", "groceries 2.md"},
		{"Groceries 2.md", "", "Groceries 2 2.md"},
		{"GROCERIES.md", "", "GROCERIES 3.md"},
		{"Groceries.md", "Shared with me/", "Groceries.md"},
		{"list.md", "", "list.md"},
		{"list.md", "", "list 2.md"},
		{"Λίστας.md", "", "Λίστας.md"},
		{"ΛΊΣΤΑΣ.md", "", "ΛΊΣΤΑΣ 2.md"},
	} {
		if got := uniqueFilename(c.fname, c.folder, seen); got != c.want {
			t.Errorf("%q in %q: got %q, want %q", c.fname, c.folder, got, c.want)
		}
	}
}

func TestExportFilenameFallsBack(t *testing.T) {
	for name, want := range map[string]string{
		"Groceries":           "Groceries.md",
		"":                    "list.md",
		`a"b`:                 "list.md",
		"../../etc/passwd":    "list.md",
		"Liste für Weihnacht": "Liste für Weihnacht.md",
		"Con":                 "list.md",
		"nul.txt":             "list.md",
		"COM1":                "list.md",
		"Console":             "Console.md",
	} {
		if got := exportFilename(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestDispositionEncodesUnicodeNames(t *testing.T) {
	if got := disposition("Groceries.md"); got != `attachment; filename="Groceries.md"` {
		t.Errorf("ASCII: %q", got)
	}
	want := `attachment; filename="list.md"; filename*=UTF-8''Liste%20f%C3%BCr%20Weihnacht.md`
	if got := disposition("Liste für Weihnacht.md"); got != want {
		t.Errorf("Unicode: got %q, want %q", got, want)
	}
}

var stopRe = regexp.MustCompile(`/invites/stop\?t=([A-Za-z0-9_-]+)`)

func TestInviteCarriesStopLink(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Wishlist","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))
	m := stopRe.FindStringSubmatch(mail.last)
	if m == nil {
		t.Fatalf("no stop link: %s", mail.last)
	}
	if mail.headers["List-Unsubscribe"] != "<http://test/invites/stop?t="+m[1]+">" ||
		mail.headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Fatalf("headers: %v", mail.headers)
	}

	// The GET only shows a button.
	stranger := newClient(t)
	resp := send(t, stranger, "GET", ts.URL+"/invites/stop?t="+m[1], "", "")
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, "bo@example.com") || !strings.Contains(got, `name="t"`) {
		t.Fatalf("stop page: %d %s", resp.StatusCode, got)
	}
	// A mail app's one-click POST carries the token in the URL, and no Origin.
	resp = send(t, stranger, "POST", ts.URL+"/invites/stop?t="+m[1], "application/x-www-form-urlencoded", "List-Unsubscribe=One-Click")
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, "won't send") {
		t.Fatalf("one-click stop: %d %s", resp.StatusCode, got)
	}

	// The next share to bo sends no invite.
	other := ts.URL + "/api/lists/" + listB
	body(t, send(t, ana, "PUT", other, "application/json", `{"name":"Groceries","create":true}`))
	resp = send(t, ana, "POST", other+"/shares", "application/json", `{"email":"bo@example.com"}`)
	if got := body(t, resp); !strings.Contains(got, `"invited":false`) {
		t.Fatalf("share after stop: %s", got)
	}

	resp = send(t, stranger, "POST", ts.URL+"/invites/stop", "application/x-www-form-urlencoded", "t=wrong")
	if body(t, resp); resp.StatusCode != 404 {
		t.Fatalf("wrong token: %d", resp.StatusCode)
	}
}

func TestHealthz(t *testing.T) {
	ts, _ := newServer(t)
	resp := send(t, newClient(t), "GET", ts.URL+"/healthz", "", "")
	if got := body(t, resp); resp.StatusCode != 200 || got != "ok\n" {
		t.Fatalf("healthz: %d %q", resp.StatusCode, got)
	}
}

func TestListPageRendersChristmasClass(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Gifts","create":true}`))
	if got := body(t, send(t, ana, "GET", ts.URL+"/lists/"+listA, "", "")); strings.Contains(got, `class="christmas"`) {
		t.Fatal("christmas class before the option is on")
	}
	body(t, send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":true,"hideOwnerChecks":false,"checkedLast":false,"christmas":true}`))
	if got := body(t, send(t, ana, "GET", ts.URL+"/lists/"+listA, "", "")); !strings.Contains(got, `<html lang="en" class="christmas">`) {
		t.Fatalf("no christmas class: %s", got[:200])
	}
}

func TestLeaveRoute(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Wishlist","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))
	if resp := send(t, ana, "POST", base+"/leave", "", ""); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("owner leaving: %d", resp.StatusCode)
	}
	if resp := send(t, bo, "POST", base+"/leave", "", ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("leaving: %d %s", resp.StatusCode, body(t, resp))
	}
	if resp := send(t, bo, "GET", base, "", ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("after leaving: %d", resp.StatusCode)
	}
}

func TestDiscardEmptyRoute(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	empty, named := ts.URL+"/api/lists/"+listA, ts.URL+"/api/lists/"+listB
	body(t, send(t, ana, "PUT", empty, "application/json", `{"name":"","create":true}`))
	body(t, send(t, ana, "PUT", named, "application/json", `{"name":"Groceries","create":true}`))
	if resp := send(t, ana, "DELETE", named+"?empty=1", "", ""); resp.StatusCode != http.StatusConflict {
		t.Fatalf("named list: %d", resp.StatusCode)
	}
	if resp := send(t, ana, "GET", named, "", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("named list deleted: %d", resp.StatusCode)
	}
	if resp := send(t, ana, "DELETE", empty+"?empty=1", "", ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("empty list: %d", resp.StatusCode)
	}
	if resp := send(t, ana, "GET", empty, "", ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("empty list kept: %d", resp.StatusCode)
	}
}

// blockInvites shares a list with bo and stops invites through the email's link.
func blockInvites(t *testing.T, ts *httptest.Server, mail *captureMailer) string {
	t.Helper()
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Wishlist","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))
	token := stopRe.FindStringSubmatch(mail.last)[1]
	body(t, send(t, newClient(t), "POST", ts.URL+"/invites/stop", "application/x-www-form-urlencoded", "t="+token))
	return token
}

func TestInvitesBackOnFromStopPage(t *testing.T) {
	ts, mail := newServer(t)
	token := blockInvites(t, ts, mail)
	resp := send(t, newClient(t), "GET", ts.URL+"/invites/stop?t="+token, "", "")
	body(t, resp)
	resp = send(t, newClient(t), "POST", ts.URL+"/invites/stop", "application/x-www-form-urlencoded", "t="+token)
	if got := body(t, resp); !strings.Contains(got, `action="/invites/start"`) {
		t.Fatalf("stop page has no undo: %s", got)
	}
	resp = send(t, newClient(t), "POST", ts.URL+"/invites/start", "application/x-www-form-urlencoded", "t="+token)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, "back on") {
		t.Fatalf("start: %d %s", resp.StatusCode, got)
	}
	// Another owner, since an owner invites an address at most once a day.
	cy := signInClient(t, ts.URL, mail, "cy@example.com")
	other := ts.URL + "/api/lists/" + listB
	body(t, send(t, cy, "PUT", other, "application/json", `{"name":"Groceries","create":true}`))
	if got := body(t, send(t, cy, "POST", other+"/shares", "application/json", `{"email":"bo@example.com"}`)); !strings.Contains(got, `"invited":true`) {
		t.Fatalf("share after invites back on: %s", got)
	}
	resp = send(t, newClient(t), "POST", ts.URL+"/invites/start", "application/x-www-form-urlencoded", "t=wrong")
	if body(t, resp); resp.StatusCode != 404 {
		t.Fatalf("wrong token: %d", resp.StatusCode)
	}
}

func TestInvitesOnFromAccount(t *testing.T) {
	ts, mail := newServer(t)
	blockInvites(t, ts, mail)
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	if got := body(t, send(t, bo, "GET", ts.URL+"/account", "", "")); !strings.Contains(got, "Invite emails are off") {
		t.Fatalf("account lacks the note: %s", got)
	}
	body(t, send(t, bo, "POST", ts.URL+"/invites/on", "application/x-www-form-urlencoded", ""))
	if got := body(t, send(t, bo, "GET", ts.URL+"/account", "", "")); strings.Contains(got, "Invite emails are off") {
		t.Fatalf("note after turning invites on: %s", got)
	}
}

func TestChristmasThemeColor(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Gifts","create":true}`))
	// One light theme: a single theme-color, with no dark one, on a list page
	// and on a page built from the plain head.
	for _, path := range []string{"/lists/" + listA, "/"} {
		got := body(t, send(t, ana, "GET", ts.URL+path, "", ""))
		if !strings.Contains(got, `<meta name="theme-color" content="#fbfaf7">`) && !strings.Contains(got, `<meta name="theme-color" id="theme-color" content="#fbfaf7">`) || strings.Count(got, `name="theme-color"`) != 1 {
			t.Fatalf("%s theme color: %s", path, got[:min(len(got), 600)])
		}
	}
	body(t, send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":true,"hideOwnerChecks":false,"checkedLast":false,"christmas":true}`))
	got := body(t, send(t, ana, "GET", ts.URL+"/lists/"+listA, "", ""))
	if !strings.Contains(got, `content="#fbf5ea"`) || strings.Contains(got, `content="#fbfaf7"`) || strings.Count(got, `name="theme-color"`) != 1 {
		t.Fatalf("christmas theme color: %s", got[:min(len(got), 600)])
	}
}

func TestHomeScreenIcons(t *testing.T) {
	ts, _ := newServer(t)
	got := body(t, send(t, newClient(t), "GET", ts.URL+"/signin", "", ""))
	if !strings.Contains(got, `<link rel="apple-touch-icon" href="/static/icon-180.png">`) {
		t.Fatalf("no apple-touch-icon: %s", got)
	}
	for _, p := range []string{"/static/icon-180.png", "/static/icon-192.png", "/static/icon-512.png", "/static/icon-maskable-512.png"} {
		resp := send(t, newClient(t), "GET", ts.URL+p, "", "")
		body(t, resp)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
			t.Errorf("%s: %d %s", p, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}

func TestInvitesOffAndOnFromAccount(t *testing.T) {
	ts, mail := newServer(t)
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	if got := body(t, send(t, bo, "GET", ts.URL+"/account", "", "")); !strings.Contains(got, `action="/invites/off"`) {
		t.Fatalf("account lacks the stop button: %s", got)
	}
	body(t, send(t, bo, "POST", ts.URL+"/invites/off", "application/x-www-form-urlencoded", ""))
	got := body(t, send(t, bo, "GET", ts.URL+"/account", "", ""))
	if !strings.Contains(got, "Invite emails are off") || strings.Contains(got, `action="/invites/off"`) {
		t.Fatalf("account after stopping: %s", got)
	}
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Wishlist","create":true}`))
	if got := body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`)); !strings.Contains(got, `"invited":false`) {
		t.Fatalf("share after stopping: %s", got)
	}
	// The same share to an address with invites on sends one, so the block is what stopped bo's.
	if got := body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"cy@example.com"}`)); !strings.Contains(got, `"invited":true`) {
		t.Fatalf("share to an unblocked address: %s", got)
	}
	body(t, send(t, bo, "POST", ts.URL+"/invites/on", "application/x-www-form-urlencoded", ""))
	got = body(t, send(t, bo, "GET", ts.URL+"/account", "", ""))
	if strings.Contains(got, "Invite emails are off") || !strings.Contains(got, `action="/invites/off"`) {
		t.Fatalf("account after turning invites on: %s", got)
	}
	if resp := send(t, newClient(t), "POST", ts.URL+"/invites/off", "application/x-www-form-urlencoded", ""); resp.Request.URL.Path != "/signin" {
		t.Fatalf("signed out: landed on %s", resp.Request.URL.Path)
	}
}

func TestCollabThroughAPI(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Groceries","create":true}`))
	body(t, send(t, ana, "PUT", base+"/items/"+itemA, "application/json", `{"text":"milk","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))

	edit := func() int {
		resp := send(t, bo, "PUT", base+"/items/"+itemA, "application/json", `{"text":"oat milk"}`)
		body(t, resp)
		return resp.StatusCode
	}
	if got := edit(); got != http.StatusForbidden {
		t.Fatalf("edit before collab: %d", got)
	}
	resp := send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":true}`)
	if b := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("set collab: %d %s", resp.StatusCode, b)
	}
	if got := body(t, send(t, bo, "GET", base, "", "")); !strings.Contains(got, `"collab":true`) {
		t.Fatalf("shared person's options: %s", got)
	}
	if got := edit(); got != 200 {
		t.Fatalf("edit with collab: %d", got)
	}
	resp = send(t, bo, "DELETE", base+"/items/"+itemA, "", "")
	body(t, resp)
	if resp.StatusCode != 200 {
		t.Fatalf("remove with collab: %d", resp.StatusCode)
	}
}

// A page loaded before collab existed sends options without it, which must
// not turn collab off.
func TestOptionsWithoutCollabKeepIt(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Groceries","create":true}`))
	body(t, send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":true}`))
	resp := send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":true,"christmas":false}`)
	if b := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("old options body: %d %s", resp.StatusCode, b)
	}
	if got := body(t, send(t, ana, "GET", base, "", "")); !strings.Contains(got, `"collab":true`) || !strings.Contains(got, `"checkedLast":true`) {
		t.Fatalf("options: %s", got)
	}
}

func TestBulkAPI(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	body(t, send(t, ana, "PUT", ts.URL+"/api/lists/"+listA, "application/json", `{"name":"A","create":true}`))
	body(t, send(t, ana, "PUT", ts.URL+"/api/lists/"+listB, "application/json", `{"name":"B","create":true}`))
	resp := send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`","`+listB+`"],"action":"delete"}`)
	if got := body(t, resp); resp.StatusCode != 200 || got != "{\"deleted\":2,\"left\":0}\n" {
		t.Fatalf("bulk delete: %d %q", resp.StatusCode, got)
	}
	resp = send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"archive"}`)
	if body(t, resp); resp.StatusCode != 404 {
		t.Fatalf("bulk on a missing list: %d", resp.StatusCode)
	}
}

func TestBulkTakesFiveHundredIDs(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	ids := make([]string, 500)
	for i := range ids {
		ids[i] = fmt.Sprintf(`"00000000-0000-4000-8000-%012d"`, i)
	}
	resp := send(t, c, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":[`+strings.Join(ids, ",")+`],"action":"archive"}`)
	body(t, resp)
	// None of these lists exist, so the answer is 404, not 413.
	if resp.StatusCode != 404 {
		t.Fatalf("got %d, want 404", resp.StatusCode)
	}
}

// Pinning doesn't change the list's version, so the ETag carries the pin.
func TestETagChangesWithPin(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, c, "PUT", base, "application/json", `{"name":"A","create":true}`))
	resp := send(t, c, "GET", base, "", "")
	body(t, resp)
	etag := resp.Header.Get("ETag")
	body(t, send(t, c, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"pin"}`))
	resp = send(t, c, "GET", base, "", "", "If-None-Match", etag)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"pinned":true`) {
		t.Fatalf("after pinning: %d %s", resp.StatusCode, got)
	}
}

// The owner's list carries their tags and archive, and the ETag changes
// with them; a shared person's doesn't carry them (D146).
func TestListTagsAndArchiveForOwner(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"A","create":true}`))
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))
	resp := send(t, ana, "GET", base, "", "")
	if got := body(t, resp); strings.Contains(got, `"tags"`) || strings.Contains(got, `"archived"`) {
		t.Fatalf("untagged list: %s", got)
	}
	etag := resp.Header.Get("ETag")
	body(t, send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"tag","tag":"Food"}`))
	resp = send(t, ana, "GET", base, "", "", "If-None-Match", etag)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"tags":["Food"]`) {
		t.Fatalf("after tagging: %d %s", resp.StatusCode, got)
	}
	etag = resp.Header.Get("ETag")
	body(t, send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"archive"}`))
	resp = send(t, ana, "GET", base, "", "", "If-None-Match", etag)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"archived":true`) {
		t.Fatalf("after archiving: %d %s", resp.StatusCode, got)
	}
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	body(t, send(t, bo, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"tag","tag":"Mine"}`))
	if got := body(t, send(t, bo, "GET", base, "", "")); strings.Contains(got, `"tags"`) || strings.Contains(got, `"archived"`) {
		t.Fatalf("shared person sees tags or archive: %s", got)
	}
	page := body(t, send(t, ana, "GET", ts.URL+"/lists/"+listA, "", ""))
	if !strings.Contains(page, `data-tags="Food"`) {
		t.Fatalf("list page lacks the person's tags")
	}
}

func TestAPIMovesItems(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	const itemB = "00000000-0000-4000-8000-000000000011"
	body(t, send(t, c, "PUT", base, "application/json", `{"name":"","create":true}`))
	body(t, send(t, c, "PUT", base+"/items/"+itemA, "application/json", `{"text":"a","create":true}`))
	body(t, send(t, c, "PUT", base+"/items/"+itemB, "application/json", `{"text":"b","create":true}`))
	resp := send(t, c, "PUT", base+"/items/"+itemB, "application/json", `{"before":"`+itemA+`"}`)
	if got := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("move: %d %s", resp.StatusCode, got)
	}
	resp = send(t, c, "PUT", base+"/items/"+itemA, "application/json", `{"before":"x"}`)
	if body(t, resp); resp.StatusCode != 400 {
		t.Fatalf("bad anchor: got %d, want 400", resp.StatusCode)
	}
	var l struct{ Items []struct{ Text string } }
	if err := json.Unmarshal([]byte(body(t, send(t, c, "GET", base, "", ""))), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Items) != 2 || l.Items[0].Text != "b" || l.Items[1].Text != "a" {
		t.Fatalf("got %+v", l.Items)
	}
}

func TestAPITrash(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	const itemB = "00000000-0000-4000-8000-000000000011"
	body(t, send(t, c, "PUT", base, "application/json", `{"name":"","create":true}`))
	body(t, send(t, c, "PUT", base+"/items/"+itemA, "application/json", `{"text":"a","create":true,"checked":true}`))
	body(t, send(t, c, "PUT", base+"/items/"+itemB, "application/json", `{"text":"b","create":true}`))

	resp := send(t, c, "POST", base+"/delete-checked", "application/json", `{"ids":["`+itemA+`","`+itemB+`"]}`)
	var del struct {
		Version int64
		IDs     []string
	}
	if err := json.Unmarshal([]byte(body(t, resp)), &del); err != nil || resp.StatusCode != 200 || len(del.IDs) != 1 || del.IDs[0] != itemA || del.Version == 0 {
		t.Fatalf("delete checked: %d %+v %v", resp.StatusCode, del, err)
	}
	resp = send(t, c, "GET", base+"/trash", "", "")
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"text":"a"`) || !strings.Contains(got, `"deletedAt"`) {
		t.Fatalf("trash: %d %s", resp.StatusCode, got)
	}
	resp = send(t, c, "POST", base+"/trash/restore", "application/json", `{"ids":["`+itemA+`"]}`)
	if got := body(t, resp); resp.StatusCode != 200 || !strings.Contains(got, `"version"`) {
		t.Fatalf("restore: %d %s", resp.StatusCode, got)
	}
	if got := body(t, send(t, c, "GET", base, "", "")); !strings.Contains(got, `"text":"a"`) {
		t.Fatalf("not restored: %s", got)
	}
	resp = send(t, c, "POST", base+"/trash/restore", "application/json", `{"ids":["nope"]}`)
	if body(t, resp); resp.StatusCode != 400 {
		t.Fatalf("bad id: got %d, want 400", resp.StatusCode)
	}
}

func TestDeleteCheckedTakesAThousandIDs(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, c, "PUT", base, "application/json", `{"name":"","create":true}`))
	ids := make([]string, lists.MaxItems)
	for i := range ids {
		ids[i] = fmt.Sprintf(`"00000000-0000-4000-8000-%012d"`, i)
	}
	resp := send(t, c, "POST", base+"/delete-checked", "application/json", `{"ids":[`+strings.Join(ids, ",")+`]}`)
	if got := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("got %d %s", resp.StatusCode, got)
	}
}

// A page loaded before list styles sends options without a style, which
// must keep the list's style.
func TestOptionsWithoutStyleKeepIt(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Steps","create":true}`))
	body(t, send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":false,"style":"number"}`))
	resp := send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":true,"christmas":false,"collab":true}`)
	if b := body(t, resp); resp.StatusCode != 200 {
		t.Fatalf("old options body: %d %s", resp.StatusCode, b)
	}
	if got := body(t, send(t, ana, "GET", base, "", "")); !strings.Contains(got, `"style":"number"`) || !strings.Contains(got, `"collab":true`) {
		t.Fatalf("options: %s", got)
	}
	resp = send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":false,"style":"stars"}`)
	if body(t, resp); resp.StatusCode != 400 {
		t.Fatalf("bad style: got %d, want 400", resp.StatusCode)
	}
	resp = send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":false,"style":""}`)
	if body(t, resp); resp.StatusCode != 400 {
		t.Fatalf("empty style: got %d, want 400", resp.StatusCode)
	}
}

// Index rows show a pin and an archive icon, at most two tags and how
// many more, and the owner of a shared list.
func TestIndexRows(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Gifts","create":true}`))
	for _, tag := range []string{"A", "B", "C"} {
		body(t, send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"tag","tag":"`+tag+`"}`))
	}
	body(t, send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"pin"}`))
	got := body(t, send(t, ana, "GET", ts.URL+"/", "", ""))
	if !strings.Contains(got, `aria-label="Pinned"`) || strings.Count(got, `<span class="index-list__tag">`) != 2 || !strings.Contains(got, `<span aria-hidden="true">+1</span><span class="visually-hidden">1 more tag</span>`) {
		t.Fatalf("pinned row with three tags: %s", got)
	}
	body(t, send(t, ana, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"archive"}`))
	got = body(t, send(t, ana, "GET", ts.URL+"/?view=all", "", ""))
	if !strings.Contains(got, `aria-label="Archived"`) || !strings.Contains(got, "index-list__title--archived") {
		t.Fatalf("archived row: %s", got)
	}
	body(t, send(t, ana, "POST", base+"/shares", "application/json", `{"email":"bo@example.com"}`))
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	if got := body(t, send(t, bo, "GET", ts.URL+"/", "", "")); !strings.Contains(got, `<span class="index-list__owner">ana@example.com</span>`) {
		t.Fatalf("shared row: %s", got)
	}
}

func TestIndexCountsByStyle(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	base := ts.URL + "/api/lists/" + listA
	body(t, send(t, ana, "PUT", base, "application/json", `{"name":"Steps","create":true}`))
	body(t, send(t, ana, "PUT", base+"/items/"+itemA, "application/json", `{"text":"a","create":true,"checked":true}`))
	if got := body(t, send(t, ana, "GET", ts.URL+"/", "", "")); !strings.Contains(got, `<span aria-hidden="true">1/1</span>`) || !strings.Contains(got, "1 of 1 checked") {
		t.Fatalf("checkbox list: %s", got)
	}
	body(t, send(t, ana, "PUT", base+"/options", "application/json", `{"hideSharedChecks":false,"hideOwnerChecks":false,"checkedLast":false,"christmas":false,"collab":false,"style":"bullet"}`))
	if got := body(t, send(t, ana, "GET", ts.URL+"/", "", "")); !strings.Contains(got, "1 item<") {
		t.Fatalf("bullet list: %s", got)
	}
}

// A tag no list has any more still shows as chosen, so All can clear it.
func TestIndexKeepsAStaleTagClearable(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	body(t, send(t, ana, "PUT", ts.URL+"/api/lists/"+listA, "application/json", `{"name":"A","create":true}`))
	got := body(t, send(t, ana, "GET", ts.URL+"/?tag=Trip", "", ""))
	if !strings.Contains(got, `<option value="Trip" selected>Trip</option>`) || !strings.Contains(got, `<option value="">All</option>`) {
		t.Fatalf("stale tag: %s", got)
	}
}
