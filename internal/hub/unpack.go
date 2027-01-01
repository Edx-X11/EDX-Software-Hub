package hub

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"

	"github.com/Edx-X11/rbi-software-hub/internal/catalog"
)

const (
	mostFiles = 200_000
	mostBytes = 8 << 30
)

// unpack opens an archive into a new folder. os.Root makes sure nothing, links included, lands outside it.
func unpack(ctx context.Context, file, name, to string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	u := &unpacker{root: root}
	if strings.HasSuffix(name, ".zip") {
		return u.zip(file)
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	in := bufio.NewReaderSize(f, 1<<20)
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		z, err := gzip.NewReader(in)
		if err != nil {
			return err
		}
		return u.tar(z)
	case strings.HasSuffix(name, ".tar.bz2"):
		return u.tar(bzip2.NewReader(in))
	case strings.HasSuffix(name, ".tar.xz"):
		if _, err := exec.LookPath("xz"); err != nil {
			return errors.New("it needs the xz program. Install xz (or xz-utils) from your system's packages and try again")
		}
		c := exec.CommandContext(ctx, "xz", "-dc")
		c.Stdin = in
		out, err := c.StdoutPipe()
		if err != nil {
			return err
		}
		if err := c.Start(); err != nil {
			return err
		}
		err = u.tar(out)
		if err == nil {
			_, err = io.Copy(io.Discard, out)
		}
		if err != nil {
			c.Process.Kill()
			c.Wait()
			return err
		}
		return c.Wait()
	}
	return fmt.Errorf("don't know how to open %s", name)
}

type unpacker struct {
	root  *os.Root
	files int
	bytes int64
}

func (u *unpacker) name(n string) (string, error) {
	n = strings.TrimSuffix(strings.TrimPrefix(n, "./"), "/")
	if n == "" || n == "." {
		return "", nil
	}
	if !catalog.CleanPath(n) {
		return "", fmt.Errorf("%q points outside the app", n)
	}
	if u.files++; u.files > mostFiles {
		return "", errors.New("far too many files")
	}
	return n, nil
}

func (u *unpacker) file(n string, r io.Reader, exec bool) error {
	if err := u.root.MkdirAll(path.Dir(n), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if exec {
		mode = 0o755
	}
	f, err := u.root.OpenFile(n, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	c, err := io.Copy(f, io.LimitReader(r, mostBytes-u.bytes+1))
	if u.bytes += c; err == nil && u.bytes > mostBytes {
		err = errors.New("far too big once unpacked")
	}
	return errors.Join(err, f.Close())
}

func (u *unpacker) link(n, target string) error {
	if path.IsAbs(target) || strings.Contains(target, "\\") || !catalog.CleanPath(path.Join(path.Dir(n), target)) {
		return fmt.Errorf("the link %q points outside the app", n)
	}
	if err := u.root.MkdirAll(path.Dir(n), 0o755); err != nil {
		return err
	}
	return u.root.Symlink(target, n)
}

func (u *unpacker) tar(r io.Reader) error {
	t := tar.NewReader(r)
	for {
		e, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if e.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		n, err := u.name(e.Name)
		if err != nil {
			return err
		}
		if n == "" {
			continue
		}
		switch e.Typeflag {
		case tar.TypeDir:
			err = u.root.MkdirAll(n, 0o755)
		case tar.TypeReg:
			err = u.file(n, t, e.Mode&0o111 != 0)
		case tar.TypeSymlink:
			err = u.link(n, e.Linkname)
		case tar.TypeLink:
			l := strings.TrimPrefix(e.Linkname, "./")
			if !catalog.CleanPath(l) {
				return fmt.Errorf("the link %q points outside the app", n)
			}
			if err = u.root.MkdirAll(path.Dir(n), 0o755); err == nil {
				err = u.root.Link(l, n)
			}
		default:
			err = fmt.Errorf("%q isn't a file, folder or link", n)
		}
		if err != nil {
			return err
		}
	}
}

func (u *unpacker) zip(file string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, e := range z.File {
		n, err := u.name(strings.ReplaceAll(e.Name, "\\", "/"))
		if err != nil {
			return err
		}
		if n == "" {
			continue
		}
		m := e.Mode()
		if m.IsDir() || strings.HasSuffix(e.Name, "\\") {
			if err := u.root.MkdirAll(n, 0o755); err != nil {
				return err
			}
			continue
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		switch {
		case m&os.ModeSymlink != 0:
			var b []byte
			if b, err = io.ReadAll(io.LimitReader(r, 4096)); err == nil {
				err = u.link(n, string(b))
			}
		case m.IsRegular():
			err = u.file(n, r, m&0o111 != 0)
		default:
			err = fmt.Errorf("%q isn't a file, folder or link", n)
		}
		r.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
