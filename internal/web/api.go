package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
)

func (s *Server) apiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/lists", s.api(s.apiIndex))
	mux.HandleFunc("GET /api/export", s.api(s.apiExportAll))
	mux.HandleFunc("POST /api/lists/import", s.api(s.apiImport))
	mux.HandleFunc("POST /api/lists/bulk", s.api(s.apiBulk))
	mux.HandleFunc("GET /api/lists/{list}", s.api(s.apiGetList))
	mux.HandleFunc("PUT /api/lists/{list}", s.api(s.apiPutList))
	mux.HandleFunc("DELETE /api/lists/{list}", s.api(s.apiDeleteList))
	mux.HandleFunc("PUT /api/lists/{list}/items/{item}", s.api(s.apiPutItem))
	mux.HandleFunc("DELETE /api/lists/{list}/items/{item}", s.api(s.apiDeleteItem))
	mux.HandleFunc("POST /api/lists/{list}/delete-checked", s.api(s.apiDeleteChecked))
	mux.HandleFunc("GET /api/lists/{list}/trash", s.api(s.apiTrash))
	mux.HandleFunc("POST /api/lists/{list}/trash/restore", s.api(s.apiRestore))
	mux.HandleFunc("PUT /api/lists/{list}/options", s.api(s.apiSetOptions))
	mux.HandleFunc("GET /api/lists/{list}/export", s.api(s.apiExport))
	mux.HandleFunc("GET /api/lists/{list}/shares", s.api(s.apiShares))
	mux.HandleFunc("POST /api/lists/{list}/shares", s.api(s.apiAddShare))
	mux.HandleFunc("DELETE /api/lists/{list}/shares/{email}", s.api(s.apiRemoveShare))
	mux.HandleFunc("POST /api/lists/{list}/leave", s.api(s.apiLeave))
}

type apiHandler func(w http.ResponseWriter, r *http.Request, user auth.User) error

// api checks the session and turns handler errors into JSON responses.
func (s *Server) api(h apiHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user, ok := s.currentUser(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in"})
			return
		}
		if r.Method != http.MethodGet && !s.allowWrite(user.ID) {
			if s.writeLog.allow(strconv.FormatInt(user.ID, 10), 1, time.Minute) {
				s.event(r, "write_limited", user.Email)
			}
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "slow down"})
			return
		}
		err := h(w, r, user)
		switch {
		case err == nil:
		case errors.Is(err, lists.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		case errors.Is(err, lists.ErrForbidden):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "only the list's owner can do that"})
		case errors.Is(err, lists.ErrSelfShare):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "You can't share a list with yourself."})
		case errors.Is(err, lists.ErrInvalid), errors.Is(err, errBadJSON):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		case errors.Is(err, errTooLarge):
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "too large"})
		case errors.Is(err, errNotJSON):
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send application/json"})
		case errors.Is(err, lists.ErrNotEmpty):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "not empty"})
		case errors.Is(err, lists.ErrLimit):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "limit reached"})
		default:
			// The route pattern, not the path, which can hold an address.
			s.Log.Error("api", "route", r.Pattern, "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "something went wrong"})
		}
	}
}

// allowWrite takes one of the person's writes, which the browser and their
// agents share.
func (s *Server) allowWrite(userID int64) bool {
	return s.writeLimit.allow(strconv.FormatInt(userID, 10), MaxUserWrites, time.Minute)
}

var (
	errNotJSON  = errors.New("web: content type isn't JSON")
	errBadJSON  = errors.New("web: malformed JSON")
	errTooLarge = errors.New("web: request body too large")
)

// readJSON decodes exactly one JSON object with only known fields.
func readJSON(r *http.Request, v any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return errNotJSON
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return errTooLarge
		}
		return errBadJSON
	}
	if _, err := dec.Token(); err != io.EOF {
		return errBadJSON
	}
	return nil
}

func actor(u auth.User) lists.Actor { return lists.Actor{ID: u.ID, Email: u.Email} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) apiIndex(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sums, err := s.Lists.Index(r.Context(), actor(u))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"lists": sums})
	return nil
}

// apiImport creates a list from a Markdown list. A refused line comes
// back in the error, so the page can say which.
func (s *Server) apiImport(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	id, err := s.Lists.Import(r.Context(), actor(u), in.Markdown)
	var ie *lists.ImportError
	if errors.As(err, &ie) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ie.Error()})
		return nil
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
	return nil
}

// apiBulk applies one action to several lists: archive, unarchive, pin,
// unpin, tag, untag, or delete. It counts as one write.
func (s *Server) apiBulk(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
		Tag    string   `json:"tag"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	res, err := s.Lists.Bulk(r.Context(), actor(u), in.IDs, in.Action, in.Tag)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (s *Server) apiGetList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	l, err := s.Lists.Get(r.Context(), actor(u), r.PathValue("list"))
	if err != nil {
		return err
	}
	// The pin, archive, and tags are the caller's own and don't change the
	// version (D120), so the ETag carries them, the tags as a hash.
	h := fnv.New32a()
	h.Write([]byte(strings.Join(l.Tags, "\n")))
	etag := fmt.Sprintf(`"v%d-p%t-a%t-t%x"`, l.Version, l.Pinned, l.Archived, h.Sum32())
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

func (s *Server) apiPutList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		Name   string `json:"name"`
		Create bool   `json:"create"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	v, err := s.Lists.PutList(r.Context(), actor(u), r.PathValue("list"), in.Name, in.Create)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

// apiDeleteList deletes a list. With ?empty=1, it deletes the list only if
// it has no title, items, or shares, for leaving a list that ended up empty.
func (s *Server) apiDeleteList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	del := s.Lists.DeleteList
	if r.URL.Query().Get("empty") == "1" {
		del = s.Lists.DiscardIfEmpty
	}
	if err := del(r.Context(), actor(u), r.PathValue("list")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) apiPutItem(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var p lists.ItemPatch
	if err := readJSON(r, &p); err != nil {
		return err
	}
	v, err := s.Lists.PutItem(r.Context(), actor(u), r.PathValue("list"), r.PathValue("item"), p)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

func (s *Server) apiDeleteItem(w http.ResponseWriter, r *http.Request, u auth.User) error {
	v, err := s.Lists.DeleteItem(r.Context(), actor(u), r.PathValue("list"), r.PathValue("item"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

// itemIDs is a request body naming items, for deleting checked items and
// restoring from the trash.
type itemIDs struct {
	IDs []string `json:"ids"`
}

func (s *Server) apiDeleteChecked(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in itemIDs
	if err := readJSON(r, &in); err != nil {
		return err
	}
	v, ids, err := s.Lists.DeleteChecked(r.Context(), actor(u), r.PathValue("list"), in.IDs)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"version": v, "ids": ids})
	return nil
}

func (s *Server) apiTrash(w http.ResponseWriter, r *http.Request, u auth.User) error {
	items, err := s.Lists.Trash(r.Context(), actor(u), r.PathValue("list"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Server) apiRestore(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in itemIDs
	if err := readJSON(r, &in); err != nil {
		return err
	}
	v, err := s.Lists.Restore(r.Context(), actor(u), r.PathValue("list"), in.IDs)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

func (s *Server) apiShares(w http.ResponseWriter, r *http.Request, u auth.User) error {
	emails, err := s.Lists.Shares(r.Context(), actor(u), r.PathValue("list"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"emails": emails})
	return nil
}

func (s *Server) apiAddShare(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	listID := r.PathValue("list")
	invite, err := s.Lists.AddShare(r.Context(), actor(u), listID, in.Email)
	if err != nil {
		return err
	}
	if invite {
		if err := s.sendInvite(r, u, listID, in.Email); err != nil {
			s.Log.Error("invite email", "err", err)
			invite = false
			if err := s.Lists.CancelInvite(r.Context(), actor(u), listID, in.Email); err != nil {
				s.Log.Error("cancel invite", "err", err)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"invited": invite})
	return nil
}

// sendInvite emails a link to the list. The list's name stays out of the
// subject, and the body names only the owner's address. Every invite carries
// a link, and List-Unsubscribe headers, that stop further invites.
func (s *Server) sendInvite(r *http.Request, owner auth.User, listID, email string) error {
	to, err := auth.NormalizeEmail(email)
	if err != nil {
		return err
	}
	token, err := s.Lists.OptOutToken(r.Context(), to)
	if err != nil {
		return err
	}
	stop := s.Auth.BaseURL + "/invites/stop?t=" + token
	body := fmt.Sprintf("%s shared a list with you on lister.\n\nOpen it here:\n%s/lists/%s\n\nYou'll sign in with this email address. If you weren't expecting this, you can ignore it.\n\nTo stop all list invites to this address:\n%s\n",
		owner.Email, s.Auth.BaseURL, listID, stop)
	return s.Auth.Mailer.Send(r.Context(), auth.Email{
		To:      to,
		Subject: "A list was shared with you on lister",
		Body:    body,
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + stop + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	})
}

func (s *Server) apiRemoveShare(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := s.Lists.RemoveShare(r.Context(), actor(u), r.PathValue("list"), r.PathValue("email")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// apiLeave removes the caller's own share of a list.
func (s *Server) apiLeave(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := s.Lists.Leave(r.Context(), actor(u), r.PathValue("list")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) apiSetOptions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var in struct {
		lists.Options
		// A page loaded before v0.10.0 leaves collab out, and one before
		// v0.14.0 leaves style out, which keeps each as is.
		Collab *bool   `json:"collab"`
		Style  *string `json:"style"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	o := in.Options
	if in.Collab == nil || in.Style == nil {
		cur, err := s.Lists.Get(r.Context(), actor(u), r.PathValue("list"))
		if err != nil {
			return err
		}
		o.Collab, o.Style = cur.Options.Collab, cur.Options.Style
	}
	if in.Collab != nil {
		o.Collab = *in.Collab
	}
	if in.Style != nil {
		// SetOptions reads an empty style as checkbox, for Go callers; here
		// it's a request for an unknown style.
		if *in.Style == "" {
			return lists.ErrInvalid
		}
		o.Style = *in.Style
	}
	v, err := s.Lists.SetOptions(r.Context(), actor(u), r.PathValue("list"), o)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

func (s *Server) apiExport(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name, md, err := s.Lists.Export(r.Context(), actor(u), r.PathValue("list"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", disposition(exportFilename(name)))
	io.WriteString(w, md)
	return nil
}

// exportAll serves Export all's footer form. Signed out, it sends the browser
// to sign in rather than showing the API's JSON error.
func (s *Server) exportAll(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	s.api(s.apiExportAll)(w, r)
}

// sharedFolder holds the lists shared with the caller in Export all's zip.
const sharedFolder = "Shared with me/"

// apiExportAll writes a zip of the caller's lists, one Markdown file each,
// and with ?shared=1 the lists shared with them in sharedFolder. The zip is
// built before anything is sent, so a failure is an error, not a broken file.
func (s *Server) apiExportAll(w http.ResponseWriter, r *http.Request, u auth.User) error {
	files, err := s.Lists.ExportAll(r.Context(), actor(u), r.URL.Query().Get("shared") == "1")
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	modified := time.Now()
	seen := map[string]bool{}
	for _, f := range files {
		folder := ""
		if f.Shared {
			folder = sharedFolder
		}
		fw, err := zw.CreateHeader(&zip.FileHeader{
			Name:     folder + uniqueFilename(exportFilename(f.Name), folder, seen),
			Method:   zip.Deflate,
			Modified: modified,
		})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.Markdown); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", disposition("lister-"+modified.UTC().Format("2006-01-02")+".zip"))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	_, err = buf.WriteTo(w)
	if err != nil {
		// Headers are sent; the client sees a cut-off download.
		s.Log.Error("export all", "err", err)
	}
	return nil
}

// uniqueFilename returns fname, or fname with " 2", " 3", and so on before
// its extension when an earlier file in folder has that name, ignoring case
// as macOS and Windows file systems do. It records the name in seen.
func uniqueFilename(fname, folder string, seen map[string]bool) string {
	base, ext := strings.TrimSuffix(fname, ".md"), ".md"
	name := fname
	key := func(n string) string { return folder + strings.ToUpper(strings.ToLower(n)) }
	for n := 2; seen[key(name)]; n++ {
		name = base + " " + strconv.Itoa(n) + ext
	}
	seen[key(name)] = true
	return name
}

var safeFilename = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,80}$`)

// windowsReserved matches names Windows can't create a file for, with any
// extension, such as "Con" or "nul.txt".
var windowsReserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])(\.|$)`)

// exportFilename turns a list's title into a download name. A title that
// isn't letters, digits, spaces, dots, dashes, or underscores, starting with a
// letter or digit, falls back to list.md. That keeps quotes, slashes, and
// control characters out of the name.
func exportFilename(name string) string {
	if !safeFilename.MatchString(name) || windowsReserved.MatchString(name) {
		return "list.md"
	}
	return name + ".md"
}

// disposition makes the download header. A name with non-ASCII letters goes
// in filename*, percent-encoded, with list.md as the plain fallback.
func disposition(fname string) string {
	for i := 0; i < len(fname); i++ {
		if fname[i] >= 0x80 {
			return `attachment; filename="list.md"; filename*=UTF-8''` + url.PathEscape(fname)
		}
	}
	return fmt.Sprintf(`attachment; filename="%s"`, fname)
}
