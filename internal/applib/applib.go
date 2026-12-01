// Package applib is the server-side app library: install packages (.apk,
// .ipa, .zip) uploaded once and kept under the Pocketlab home, so they can be
// installed on any compatible device later.
package applib

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"pocketlab/internal/appinstall"
)

// ErrNotFound is returned for an unknown library id.
var ErrNotFound = errors.New("applib: not found")

// Entry is one stored package.
type Entry struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"` // original file name
	Kind    string    `json:"kind"` // apk | ipa | zip
	Size    int64     `json:"size"`
	SHA256  string    `json:"sha256"`
	AddedAt time.Time `json:"addedAt"`
	// Targets lists where the package can be installed: android, ios-device, ios-simulator.
	Targets []string `json:"targets"`
	File    string   `json:"-"` // absolute path of the stored file (not exposed)
}

// Store keeps entries under dir/<id>/{meta.json,<name>}.
type Store struct {
	mu  sync.Mutex
	dir string
}

// New opens (and creates) a library rooted at dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._+() -]`)

// safeName keeps a file name usable on disk and keeps its extension.
func safeName(name string) string {
	n := unsafeName.ReplaceAllString(filepath.Base(name), "_")
	n = strings.Trim(n, ". ")
	if n == "" {
		n = "package"
	}
	if len(n) > 120 {
		ext := filepath.Ext(n)
		n = n[:120-len(ext)] + ext
	}
	return n
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Add stores the content of src (read from r) under the given file name. The
// file must be an .apk, .ipa or .zip the install rules accept for at least
// one target. Adding identical content again returns the existing entry.
func (s *Store) Add(name string, r io.Reader, limit int64) (Entry, error) {
	name = safeName(name)
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".apk" && ext != ".ipa" && ext != ".zip" {
		return Entry{}, fmt.Errorf("applib: unsupported file %q: use .apk, .ipa or .zip (zip an .app)", name)
	}
	tmp, err := os.CreateTemp(s.dir, ".incoming-*"+ext)
	if err != nil {
		return Entry{}, err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, limit+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Entry{}, err
	}
	if n > limit {
		return Entry{}, fmt.Errorf("applib: file exceeds %d MiB", limit>>20)
	}
	info, err := appinstall.Inspect(tmp.Name())
	if err != nil {
		return Entry{}, err
	}
	sum := hex.EncodeToString(h.Sum(nil))

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.listLocked() {
		if e.SHA256 == sum {
			return e, nil
		}
	}
	e := Entry{ID: newID(), Name: name, Kind: info.Kind, Size: n, SHA256: sum, AddedAt: time.Now().UTC()}
	for _, t := range info.Targets {
		e.Targets = append(e.Targets, t.Name())
	}
	dir := filepath.Join(s.dir, e.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		_ = os.RemoveAll(dir)
		return Entry{}, err
	}
	meta, _ := json.Marshal(e)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return Entry{}, err
	}
	e.File = filepath.Join(dir, name)
	return e, nil
}

var idRe = regexp.MustCompile(`^[0-9a-f]{12}$`)

func (s *Store) load(id string) (Entry, error) {
	if !idRe.MatchString(id) {
		return Entry{}, ErrNotFound
	}
	dir := filepath.Join(s.dir, id)
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return Entry{}, ErrNotFound
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil || e.ID != id {
		return Entry{}, ErrNotFound
	}
	e.File = filepath.Join(dir, safeName(e.Name))
	if _, err := os.Stat(e.File); err != nil {
		return Entry{}, ErrNotFound
	}
	return e, nil
}

// Get returns one entry (with File set).
func (s *Store) Get(id string) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(id)
}

// List returns all entries, newest first.
func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listLocked()
}

func (s *Store) listLocked() []Entry {
	ents, _ := os.ReadDir(s.dir)
	out := []Entry{}
	for _, d := range ents {
		if !d.IsDir() {
			continue
		}
		if e, err := s.load(d.Name()); err == nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AddedAt.After(out[j].AddedAt) })
	return out
}

// Delete removes an entry and its file.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.load(id); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(s.dir, id))
}

// Supports reports whether the entry can be installed on the target name.
func (e Entry) Supports(target string) bool {
	for _, t := range e.Targets {
		if t == target {
			return true
		}
	}
	return false
}
