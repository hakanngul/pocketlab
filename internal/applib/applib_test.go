package applib

import (
	"archive/zip"
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, c := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	_ = zw.Close()
	return b.Bytes()
}

func TestAddListGetDelete(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.Add("My App.apk", strings.NewReader("APK"), 1<<20)
	if err != nil || e.Kind != "apk" || !e.Supports("android") || e.Supports("ios-device") {
		t.Fatalf("apk: %+v %v", e, err)
	}
	if b, _ := os.ReadFile(e.File); string(b) != "APK" || !strings.HasSuffix(e.File, "My App.apk") {
		t.Fatalf("stored file %q", e.File)
	}
	// same content again: same entry
	if e2, err := s.Add("other.apk", strings.NewReader("APK"), 1<<20); err != nil || e2.ID != e.ID {
		t.Fatalf("dedupe: %+v %v", e2, err)
	}
	z := zipBytes(t, map[string]string{"My.app/bin": "x"})
	ez, err := s.Add("sim.zip", bytes.NewReader(z), 1<<20)
	if err != nil || ez.Kind != "zip" || !ez.Supports("ios-simulator") || ez.Supports("android") {
		t.Fatalf("zip: %+v %v", ez, err)
	}
	if got := s.List(); len(got) != 2 || got[0].ID != ez.ID {
		t.Fatalf("list newest first: %+v", got)
	}
	g, err := s.Get(e.ID)
	if err != nil || g.File == "" {
		t.Fatalf("get: %+v %v", g, err)
	}
	if err := s.Delete(e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if _, err := s.Get("../../etc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("traversal id: %v", err)
	}
}

func TestAddRejects(t *testing.T) {
	s, _ := New(t.TempDir())
	if _, err := s.Add("a.txt", strings.NewReader("x"), 1<<20); err == nil {
		t.Error("txt must be rejected")
	}
	if _, err := s.Add("a.zip", strings.NewReader("not zip"), 1<<20); err == nil {
		t.Error("bad zip must be rejected")
	}
	if _, err := s.Add("a.zip", bytes.NewReader(zipBytes(t, map[string]string{"r.txt": "x"})), 1<<20); err == nil {
		t.Error("empty zip must be rejected")
	}
	if _, err := s.Add("big.apk", strings.NewReader(strings.Repeat("x", 100)), 10); err == nil {
		t.Error("oversize must be rejected")
	}
	if got := s.List(); len(got) != 0 {
		t.Errorf("rejected uploads left entries: %+v", got)
	}
	ents, _ := os.ReadDir(s.dir)
	if len(ents) != 0 {
		t.Errorf("leftover files: %v", ents)
	}
}

func TestRoutes(t *testing.T) {
	s, _ := New(t.TempDir())
	h := Routes(s)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "../../evil.apk")
	_, _ = fw.Write([]byte("APK"))
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "File") || strings.Contains(rec.Body.String(), s.dir) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if got := s.List(); len(got) != 1 || got[0].Name != "evil.apk" {
		t.Fatalf("name not sanitized: %+v", got)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"android"`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	id := s.List()[0].ID
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("DELETE", "/"+id, nil))
	if rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("DELETE", "/"+id, nil))
	if rec.Code != 404 {
		t.Fatalf("delete twice: %d", rec.Code)
	}
}
