package appinstall

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Limits protect the host from hostile or accidental zip bombs.
var (
	maxEntries   = 50000
	maxExtracted = int64(4 << 30)
)

// extractZip unpacks src into dst. Entries that would escape dst, symlinks
// and macOS metadata are skipped or rejected; file modes are kept (the
// executable bit matters inside an .app).
func extractZip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("appinstall: not a valid zip: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > maxEntries {
		return fmt.Errorf("appinstall: zip has too many entries (%d)", len(zr.File))
	}
	root := filepath.Clean(dst) + string(filepath.Separator)
	var total int64
	for _, f := range zr.File {
		name := f.Name
		if strings.HasPrefix(name, "__MACOSX/") || filepath.Base(name) == ".DS_Store" {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if !strings.HasPrefix(target+string(filepath.Separator), root) || filepath.IsAbs(name) {
			return fmt.Errorf("appinstall: unsafe path in zip: %q", name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := writeEntry(f, target, maxExtracted-total)
		if err != nil {
			return err
		}
		total += n
	}
	return nil
}

func writeEntry(f *zip.File, target string, budget int64) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	mode := f.Mode().Perm() | 0o600
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(rc, budget+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, err
	}
	if n > budget {
		return n, errors.New("appinstall: zip expands beyond the size limit")
	}
	return n, nil
}
