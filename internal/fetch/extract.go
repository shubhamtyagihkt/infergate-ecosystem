package fetch

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// Extract unpacks a .tar.gz, .tgz, .tar.zst or .zip archive into dir. Entries
// that would land outside dir are refused.
func Extract(archive, dir string) error {
	if strings.HasSuffix(archive, ".zip") {
		return unzip(archive, dir)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	var r io.Reader
	switch {
	case strings.HasSuffix(archive, ".tar.gz"), strings.HasSuffix(archive, ".tgz"):
		r, err = gzip.NewReader(f)
	case strings.HasSuffix(archive, ".tar.zst"):
		var z *zstd.Decoder
		if z, err = zstd.NewReader(f); err == nil {
			defer z.Close()
			r = z
		}
	default:
		err = fmt.Errorf("unknown archive type: %s", archive)
	}
	if err != nil {
		return err
	}
	return untar(tar.NewReader(r), dir)
}

// within resolves name below dir.
func within(dir, name string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("archive entry %q escapes the target directory", name)
	}
	return filepath.Join(dir, filepath.FromSlash(name)), nil
}

func write(path string, mode os.FileMode, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Replace rather than follow whatever is already there.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func untar(tr *tar.Reader, dir string) error {
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if filepath.Clean(h.Name) == "." {
			continue
		}
		path, err := within(dir, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0o755)
		case tar.TypeReg:
			err = write(path, h.FileInfo().Mode().Perm(), tr)
		case tar.TypeSymlink:
			// Libraries are linked to siblings; the target must stay inside dir.
			if filepath.IsAbs(h.Linkname) {
				return fmt.Errorf("archive link %q is absolute", h.Name)
			}
			if _, err = within(dir, filepath.ToSlash(filepath.Join(filepath.Dir(h.Name), h.Linkname))); err != nil {
				return err
			}
			_ = os.Remove(path)
			if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
				err = os.Symlink(h.Linkname, path)
			}
		}
		if err != nil {
			return err
		}
	}
}

func unzip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, e := range zr.File {
		path, err := within(dir, e.Name)
		if err != nil {
			return err
		}
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		err = write(path, e.Mode().Perm(), r)
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
