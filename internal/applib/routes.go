package applib

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// MaxSize caps one library upload.
const MaxSize = 512 << 20

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

// Routes serves the library: GET / (list), POST / (multipart "file"),
// GET /{id}, DELETE /{id}.
func Routes(s *Store) http.Handler {
	r := chi.NewRouter()
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.List())
	})
	r.Post("/", func(w http.ResponseWriter, req *http.Request) {
		req.Body = http.MaxBytesReader(w, req.Body, MaxSize+1<<20)
		mr, err := req.MultipartReader()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "expected multipart form with a 'file' field: "+err.Error())
			return
		}
		for {
			part, perr := mr.NextPart()
			if perr == io.EOF {
				break
			}
			if perr != nil {
				writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "reading upload: "+perr.Error())
				return
			}
			if part.FormName() != "file" {
				continue
			}
			e, aerr := s.Add(part.FileName(), part, MaxSize)
			if aerr != nil {
				writeErr(w, http.StatusBadRequest, "BAD_PACKAGE", aerr.Error())
				return
			}
			writeJSON(w, http.StatusCreated, e)
			return
		}
		writeErr(w, http.StatusBadRequest, "BAD_REQUEST", "multipart field 'file' is required")
	})
	r.Get("/{id}", func(w http.ResponseWriter, req *http.Request) {
		e, err := s.Get(chi.URLParam(req, "id"))
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, "NOT_FOUND", "no such library entry")
			return
		}
		writeJSON(w, http.StatusOK, e)
	})
	r.Delete("/{id}", func(w http.ResponseWriter, req *http.Request) {
		if err := s.Delete(chi.URLParam(req, "id")); err != nil {
			if errors.Is(err, ErrNotFound) {
				writeErr(w, http.StatusNotFound, "NOT_FOUND", "no such library entry")
				return
			}
			writeErr(w, http.StatusInternalServerError, "INTERNAL", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return r
}
