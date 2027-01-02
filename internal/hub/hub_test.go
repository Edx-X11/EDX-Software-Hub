package hub

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
)

type shop struct {
	t     *testing.T
	srv   *httptest.Server
	files map[string][]byte
	priv  ed25519.PrivateKey
	c     catalog.Catalogue
	h     *Hub
}

func targz(t *testing.T, es ...tar.Header) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, e := range es {
		body := []byte(e.Uname) // the tests keep a file's contents here
		e.Uname = ""
		if e.Typeflag == 0 {
			e.Typeflag = tar.TypeReg
		}
		if e.Typeflag == tar.TypeReg {
			e.Size = int64(len(body))
		}
		if e.Mode == 0 {
			e.Mode = 0o755
		}
		if err := w.WriteHeader(&e); err != nil {
			t.Fatal(err)
		}
		if e.Typeflag == tar.TypeReg {
			w.Write(body)
		}
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func open4shop(t *testing.T) *shop {
	t.Setenv("EDXHUB_STORE", "none")
	t.Setenv("EDXHUB_HOME", t.TempDir())
	_, priv, _ := ed25519.GenerateKey(nil)
	s := &shop{t: t, files: map[string][]byte{}, priv: priv}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := s.files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(s.srv.Close)
	s.c = catalog.Catalogue{Format: 1, Store: "Test", Serial: 1, Expires: time.Now().Add(time.Hour)}
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	s.h = h
	t.Cleanup(func() { removeAll(h.Root) })
	if err := h.AddStore(Store{"test", s.srv.URL, base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))}); err != nil {
		t.Fatal(err)
	}
	return s
}

// put lists one version of the test app, Wellies.
func (s *shop) put(version string, file []byte) {
	name := "wellies-" + version + ".tar.gz"
	s.files[name] = file
	sum := sha256.Sum256(file)
	s.c.Apps = []catalog.App{{ID: "xyz.etworks.Wellies", Alias: "wellies", Name: "Wellies", Version: version, Data: map[string][]string{runtime.GOOS: {"{config}/wellies"}},
		Builds: []catalog.Build{{Platform: runtime.GOOS + "/" + runtime.GOARCH, Name: name, Kind: "archive", Run: "w/bin/wellies", Bins: map[string]string{"wellies": "w/bin/wellies"},
			File: catalog.File{URL: s.srv.URL + "/" + name, Size: int64(len(file)), SHA256: hex.EncodeToString(sum[:])}}}}}
	s.c.Serial++
	s.publish()
}

func (s *shop) publish() {
	d, _ := json.Marshal(s.c)
	s.files["catalogue.json"], s.files["catalogue.json.sig"] = d, catalog.Sign(d, s.priv)
}

func (s *shop) install() (*Receipt, error) {
	ls, err := s.h.Lists(context.Background(), true)
	if err != nil {
		return nil, err
	}
	return s.h.Install(context.Background(), &ls[0], ls[0].Find("wellies"), false)
}

func wellies(v string) tar.Header {
	return tar.Header{Name: "w/bin/wellies", Uname: "#!/bin/sh\necho " + v + "\n"}
}

func (s *shop) says() string {
	b, _ := os.ReadFile(filepath.Join(s.h.Bin, "wellies")) // through the link
	return string(b)
}

func needUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("reads through a link")
	}
}

func TestInstallUpdateUninstall(t *testing.T) {
	needUnix(t)
	s := open4shop(t)
	s.put("1.0", targz(t, wellies("one")))
	r1, err := s.install()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.says(), "one") {
		t.Fatal("the command doesn't lead to the app")
	}
	if _, err := s.install(); !errors.Is(err, ErrNothing) {
		t.Fatalf("installing twice: %v", err)
	}
	s.put("1.10", targz(t, wellies("ten")))
	if _, err := s.install(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.says(), "ten") {
		t.Fatal("still the old one")
	}
	if _, err := os.Stat(r1.Dir); err == nil {
		t.Fatal("the old version is still there")
	}
	s.put("1.9", targz(t, wellies("nine"))) // 1.9 is older than 1.10
	if _, err := s.install(); !errors.Is(err, ErrNothing) || !strings.Contains(s.says(), "ten") {
		t.Fatalf("went backwards: %v", err)
	}
	settings := filepath.Join(s.h.Config, "wellies")
	os.MkdirAll(settings, 0o755)
	st, _ := s.h.State()
	r := st.Find("wellies")
	if err := s.h.Uninstall(context.Background(), r, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatal("uninstalling lost the settings")
	}
	for _, d := range []string{filepath.Join(s.h.Root, "apps"), s.h.Bin, filepath.Join(s.h.Root, "tmp")} {
		if left, _ := os.ReadDir(d); len(left) > 0 {
			t.Fatalf("left behind in %s: %v", d, left)
		}
	}
	s.put("2.0", targz(t, wellies("two")))
	r, err = s.install()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.h.Uninstall(context.Background(), r, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(settings); err == nil {
		t.Fatal("purge kept the settings")
	}
}

func TestBrokenUpdateKeepsTheOldOne(t *testing.T) {
	needUnix(t)
	s := open4shop(t)
	s.put("1.0", targz(t, wellies("one")))
	if _, err := s.install(); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(){
		"changed on the way": func() { s.put("1.1", targz(t, wellies("bad"))); b := s.files["wellies-1.1.tar.gz"]; b[len(b)/2] ^= 1 },
		"cut short": func() {
			s.put("1.1", targz(t, wellies("bad")))
			s.files["wellies-1.1.tar.gz"] = s.files["wellies-1.1.tar.gz"][:20]
		},
		"longer": func() {
			s.put("1.1", targz(t, wellies("bad")))
			s.files["wellies-1.1.tar.gz"] = append(s.files["wellies-1.1.tar.gz"], 'x')
		},
		"not an archive":   func() { s.put("1.1", []byte("hello")) },
		"no program in it": func() { s.put("1.1", targz(t, tar.Header{Name: "w/readme", Uname: "hi"})) },
		"gone":             func() { s.put("1.1", targz(t, wellies("bad"))); delete(s.files, "wellies-1.1.tar.gz") },
	} {
		f()
		if _, err := s.install(); err == nil {
			t.Errorf("%s: installed it anyway", name)
		}
		if !strings.Contains(s.says(), "one") {
			t.Errorf("%s: lost the working copy", name)
		}
		if left, _ := os.ReadDir(filepath.Join(s.h.Root, "tmp")); len(left) > 0 {
			t.Errorf("%s: left files behind", name)
		}
	}
}

func TestArchivesCantEscape(t *testing.T) {
	needUnix(t)
	s := open4shop(t)
	out := filepath.Join(t.TempDir(), "outside")
	for name, es := range map[string][]tar.Header{
		"dots":          {{Name: "../../evil", Uname: "x"}},
		"absolute":      {{Name: out, Uname: "x"}},
		"link out":      {{Name: "w/l", Typeflag: tar.TypeSymlink, Linkname: "../../../x"}},
		"absolute link": {{Name: "w/l", Typeflag: tar.TypeSymlink, Linkname: filepath.Dir(out)}, {Name: "w/l/outside", Uname: "x"}},
		"hard link":     {{Name: "w/l", Typeflag: tar.TypeLink, Linkname: "../../installed.json"}},
		"device":        {{Name: "w/d", Typeflag: tar.TypeChar}},
		"same twice":    {{Name: "w/a", Uname: "x"}, {Name: "w/a", Uname: "y"}},
	} {
		s.put("1.0", targz(t, append(es, wellies("one"))...))
		if _, err := s.install(); err == nil {
			t.Errorf("%s: let it through", name)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("wrote outside")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create(`..\..\evil`)
	w.Write([]byte("x"))
	z.Close()
	f := filepath.Join(t.TempDir(), "x.zip")
	os.WriteFile(f, b.Bytes(), 0o644)
	if err := unpack(context.Background(), f, "x.zip", filepath.Join(t.TempDir(), "to")); err == nil {
		t.Error("a zip got out with backslashes")
	}
}

func TestOnlyTheStoresOwnList(t *testing.T) {
	s := open4shop(t)
	s.put("1.0", targz(t, wellies("one")))
	ctx := context.Background()
	if _, err := s.h.Lists(ctx, true); err != nil {
		t.Fatal(err)
	}
	old, oldSig := s.files["catalogue.json"], s.files["catalogue.json.sig"]
	wipe := func() { os.RemoveAll(filepath.Join(s.h.Root, "lists")) }

	s.files["catalogue.json"] = bytes.Replace(old, []byte("Wellies"), []byte("Willies"), 1)
	wipe()
	if _, err := s.h.Lists(ctx, true); err == nil {
		t.Error("took a changed list")
	}
	_, other, _ := ed25519.GenerateKey(nil)
	s.files["catalogue.json"], s.files["catalogue.json.sig"] = old, catalog.Sign(old, other)
	wipe()
	if _, err := s.h.Lists(ctx, true); err == nil {
		t.Error("took a list signed by somebody else")
	}
	s.put("1.1", targz(t, wellies("two")))
	if _, err := s.h.Lists(ctx, true); err != nil {
		t.Fatal(err)
	}
	s.files["catalogue.json"], s.files["catalogue.json.sig"] = old, oldSig
	wipe()
	if _, err := s.h.Lists(ctx, true); err == nil {
		t.Error("took an old list after a newer one")
	}
	s.c.Expires = time.Now().Add(-time.Minute)
	s.put("1.2", targz(t, wellies("three")))
	if _, err := s.install(); err == nil {
		t.Error("installed from a list that had run out")
	}
}

func TestLeavesOtherPeoplesCommandsAlone(t *testing.T) {
	needUnix(t)
	s := open4shop(t)
	s.put("1.0", targz(t, wellies("one")))
	os.MkdirAll(s.h.Bin, 0o755)
	mine := filepath.Join(s.h.Bin, "wellies")
	os.WriteFile(mine, []byte("my own"), 0o755)
	if _, err := s.install(); err == nil {
		t.Fatal("installed over somebody's own command")
	}
	if b, _ := os.ReadFile(mine); string(b) != "my own" {
		t.Fatal("changed it")
	}
}

func TestDoctorClearsLeftovers(t *testing.T) {
	needUnix(t)
	s := open4shop(t)
	s.put("1.0", targz(t, wellies("one")))
	if _, err := s.install(); err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(s.h.Root, "apps", "xyz.etworks.Wellies", "0.9-deadbeef")
	os.MkdirAll(junk, 0o555)
	ps, err := s.h.Doctor()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Fix != nil {
			if err := p.Fix(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := os.Stat(junk); err == nil {
		t.Error("the leftovers are still there")
	}
	if !strings.Contains(s.says(), "one") {
		t.Error("doctor broke the app")
	}
}

func TestMenuEntryQuoting(t *testing.T) {
	a := &catalog.App{ID: "a.b.C", Name: "N", Summary: `back\slash`}
	got := string(menuEntry(a, &catalog.Build{}, `/home/a b/$x/"q"/100%/p`, "i"))
	if !strings.Contains(got, `Exec="/home/a b/\\$x/\\"q\\"/100%%/p"`) || !strings.Contains(got, `back\\slash`) {
		t.Error(got)
	}
}

// A list that arrives while something is being installed: neither may undo the other.
func TestListAndInstallAtOnce(t *testing.T) {
	s := open4shop(t)
	s.put("1.0.0", targz(t, tar.Header{Name: "w/bin/wellies", Uname: "#!/bin/sh\n"}))
	ls, err := s.h.Lists(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	h := *s.h
	var during error
	h.Progress = func(string, int64, int64) { // in the middle of the download
		s.c.Serial = 50
		s.publish()
		_, during = s.h.Lists(context.Background(), true)
	}
	if _, err := h.Install(context.Background(), &ls[0], &ls[0].Apps[0], false); err != nil || during != nil {
		t.Fatal(err, during)
	}
	s.c.Serial = 40
	s.publish()
	if _, err := s.h.Lists(context.Background(), true); err == nil {
		t.Error("an older list was taken after the install")
	}
	stop := make(chan struct{})
	go func() {
		defer close(stop)
		for i := int64(51); i < 400; i++ {
			s.h.see("test", i)
		}
	}()
	for range 60 {
		if _, err := h.Install(context.Background(), &ls[0], &ls[0].Apps[0], true); err != nil {
			t.Fatal(err)
		}
		if st, err := s.h.State(); err != nil || len(st.Apps) != 1 {
			t.Fatal("the app was forgotten", err)
		}
	}
	<-stop
}

func TestOddFolderNames(t *testing.T) {
	s := open4shop(t)
	t.Setenv("EDXHUB_STORE", "none")
	t.Setenv("EDXHUB_HOME", filepath.Join(t.TempDir(), "my [old] *stuff"))
	if runtime.GOOS == "windows" {
		t.Setenv("EDXHUB_STORE", "none")
		t.Setenv("EDXHUB_HOME", filepath.Join(t.TempDir(), "my [old] stuff"))
	}
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer removeAll(h.Root)
	s.h = h
	h.AddStore(Store{"test", s.srv.URL, base64.StdEncoding.EncodeToString(s.priv.Public().(ed25519.PublicKey))})
	s.put("1.0.0", targz(t, tar.Header{Name: "w/bin/wellies", Uname: "#!/bin/sh\n"}))
	if _, err := s.install(); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(h.Root, "apps", "a.b.C", "1.0-left"), 0o755)
	ps, err := h.Doctor()
	n := 0
	for _, p := range ps {
		if p.Fix != nil {
			n++
		}
	}
	if err != nil || n != 1 {
		t.Error("doctor should find the one leftover", n, err)
	}
}

// Whatever is in an archive, nothing may land outside its folder or hang.
func FuzzUnpack(f *testing.F) {
	tt := &testing.T{}
	f.Add(targz(tt, tar.Header{Name: "a/b", Uname: "x"}, tar.Header{Name: "a/c", Typeflag: tar.TypeSymlink, Linkname: "b"}), byte(0))
	f.Add(targz(tt, tar.Header{Name: "a", Typeflag: tar.TypeSymlink, Linkname: ".."}, tar.Header{Name: "a/x", Uname: "x"}), byte(0))
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	e, _ := w.Create("a/b.txt")
	e.Write([]byte("hello"))
	w.Close()
	f.Add(z.Bytes(), byte(1))
	f.Fuzz(func(t *testing.T, b []byte, kind byte) {
		d := t.TempDir()
		in, name := filepath.Join(d, "in"), "x.tar.gz"
		if kind%2 == 1 {
			name = "x.zip"
		} else if len(b) > 2 && b[0] != 0x1f { // let it get past the gzip
			var g bytes.Buffer
			z := gzip.NewWriter(&g)
			z.Write(b)
			z.Close()
			b = g.Bytes()
		}
		os.WriteFile(in, b, 0o600)
		out := filepath.Join(d, "box", "out")
		unpack(context.Background(), in, name, out)
		for _, p := range []string{d, filepath.Join(d, "box")} {
			es, _ := os.ReadDir(p)
			if len(es) > 2 || p != d && len(es) > 1 {
				t.Fatal("something got out", es)
			}
		}
		filepath.WalkDir(out, func(p string, e os.DirEntry, err error) error {
			if err == nil && e.Type()&os.ModeSymlink != 0 {
				to, _ := os.Readlink(p)
				if r, err := filepath.Rel(out, filepath.Join(filepath.Dir(p), to)); err != nil || filepath.IsAbs(to) || strings.HasPrefix(r, "..") {
					t.Fatal("a link points outside", p, to)
				}
			}
			return nil
		})
	})
}

// The app that's released has to know its store, and nobody can take the store's name.
func TestTheBuiltInStore(t *testing.T) {
	t.Setenv("EDXHUB_HOME", t.TempDir())
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	all, err := h.Stores()
	if err != nil || len(all) != 1 || all[0].Name != "edx" || !strings.HasPrefix(all[0].URL, "https://") {
		t.Fatal(all, err)
	}
	if _, err := catalog.ParseKey(all[0].Key); err != nil {
		t.Fatal(err)
	}
	if h.AddStore(Store{"edx", "https://example.org", all[0].Key}) == nil {
		t.Error("another store took the name")
	}
}
