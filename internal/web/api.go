package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"lister/internal/auth"
	"lister/internal/lists"
)

func (s *Server) apiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/lists", s.api(s.apiIndex))
	mux.HandleFunc("GET /api/lists/{list}", s.api(s.apiGetList))
	mux.HandleFunc("PUT /api/lists/{list}", s.api(s.apiPutList))
	mux.HandleFunc("DELETE /api/lists/{list}", s.api(s.apiDeleteList))
	mux.HandleFunc("PUT /api/lists/{list}/items/{item}", s.api(s.apiPutItem))
	mux.HandleFunc("DELETE /api/lists/{list}/items/{item}", s.api(s.apiDeleteItem))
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
		err := h(w, r, user)
		switch {
		case err == nil:
		case errors.Is(err, lists.ErrNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		case errors.Is(err, lists.ErrInvalid), errors.Is(err, errBadJSON):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		case errors.Is(err, errNotJSON):
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send application/json"})
		case errors.Is(err, lists.ErrLimit):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "limit reached"})
		default:
			s.Log.Error("api", "path", r.URL.Path, "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "something went wrong"})
		}
	}
}

var (
	errNotJSON = errors.New("web: content type isn't JSON")
	errBadJSON = errors.New("web: malformed JSON")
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
		return errBadJSON
	}
	if _, err := dec.Token(); err != io.EOF {
		return errBadJSON
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) apiIndex(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sums, err := s.Lists.Index(r.Context(), u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"lists": sums})
	return nil
}

func (s *Server) apiGetList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	l, err := s.Lists.Get(r.Context(), u.ID, r.PathValue("list"))
	if err != nil {
		return err
	}
	etag := fmt.Sprintf(`"v%d"`, l.Version)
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
	v, err := s.Lists.PutList(r.Context(), u.ID, r.PathValue("list"), in.Name, in.Create)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

func (s *Server) apiDeleteList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := s.Lists.DeleteList(r.Context(), u.ID, r.PathValue("list")); err != nil {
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
	v, err := s.Lists.PutItem(r.Context(), u.ID, r.PathValue("list"), r.PathValue("item"), p)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}

func (s *Server) apiDeleteItem(w http.ResponseWriter, r *http.Request, u auth.User) error {
	v, err := s.Lists.DeleteItem(r.Context(), u.ID, r.PathValue("list"), r.PathValue("item"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
	return nil
}
