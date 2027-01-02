// Package hub installs, updates and removes apps for one person, without needing an administrator.
package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
	"github.com/Edx-X11/EDX-Software-Hub/trust"
)

// Hub is the folders it works in and what it says while working.
type Hub struct {
	System, Arch        string
	Root                string // everything the hub owns
	Bin                 string // commands
	Menu, Icons         string // menu entries and their pictures
	MacApps             string
	Config, Data, Cache string // where apps keep settings, for --purge
	Say                 func(format string, v ...any)
	Progress            func(name string, done, total int64)
}

// New finds the right folders for this computer. EDXHUB_HOME puts all of them in one place, for trying things out.
func New() (*Hub, error) {
	h := &Hub{System: runtime.GOOS, Arch: runtime.GOARCH, Say: func(string, ...any) {}, Progress: func(string, int64, int64) {}}
	if d := os.Getenv("EDXHUB_HOME"); d != "" {
		d, err := filepath.Abs(d)
		if err != nil {
			return nil, err
		}
		j := func(s string) string { return filepath.Join(d, s) }
		h.Root, h.Bin, h.Menu, h.Icons, h.MacApps, h.Config, h.Data, h.Cache = j("hub"), j("bin"), j("menu"), j("icons"), j("Applications"), j("config"), j("data"), j("cache")
		return h, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	env := func(k, def string) string {
		if v := os.Getenv(k); filepath.IsAbs(v) {
			return v
		}
		return def
	}
	switch h.System {
	case "windows":
		local, roam := env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), env("APPDATA", filepath.Join(home, "AppData", "Roaming"))
		h.Root, h.Config, h.Data, h.Cache = filepath.Join(local, "EDX Hub"), roam, local, local
		h.Bin = filepath.Join(h.Root, "bin")
		h.Menu = filepath.Join(roam, "Microsoft", "Windows", "Start Menu", "Programs", "EDX Hub")
	case "darwin":
		lib := filepath.Join(home, "Library")
		h.Config, h.Data, h.Cache = filepath.Join(lib, "Application Support"), filepath.Join(lib, "Application Support"), filepath.Join(lib, "Caches")
		h.Root, h.Bin, h.MacApps = filepath.Join(h.Config, "EDX Hub"), filepath.Join(home, ".local", "bin"), filepath.Join(home, "Applications")
	default:
		h.Config, h.Data, h.Cache = env("XDG_CONFIG_HOME", filepath.Join(home, ".config")), env("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), env("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
		h.Root, h.Bin = filepath.Join(h.Data, "edxhub"), filepath.Join(home, ".local", "bin")
		h.Menu, h.Icons = filepath.Join(h.Data, "applications"), filepath.Join(h.Data, "icons", "hicolor", "256x256", "apps")
	}
	return h, nil
}

// Receipt is the record of one installed app: everything put on the computer, so all of it can be taken off.
type Receipt struct {
	ID       string              `json:"id"`
	Alias    string              `json:"alias"`
	Name     string              `json:"name"`
	Version  string              `json:"version"`
	Platform string              `json:"platform"`
	SHA256   string              `json:"sha256"`
	Store    string              `json:"store"`
	When     time.Time           `json:"when"`
	Dir      string              `json:"dir"`             // the app itself
	Run      string              `json:"run"`             // the program to start
	Files    []string            `json:"files,omitempty"` // commands, menu entry, picture
	App      *catalog.App        `json:"app,omitempty"`   // its listing at the time, with just this build
	Data     map[string][]string `json:"data,omitempty"`
	Held     bool                `json:"held,omitempty"` // update leaves it alone
}

type State struct {
	Apps map[string]*Receipt `json:"apps"`
}

type Store struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeWhole(p, append(b, '\n'), 0o600)
}

// writeWhole never leaves half a file behind.
func writeWhole(p string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(p), ".edxhub-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Chmod(f.Name(), mode)
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (h *Hub) State() (*State, error) {
	s := &State{}
	b, err := os.ReadFile(filepath.Join(h.Root, "installed.json"))
	if err == nil {
		err = json.Unmarshal(b, s)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("the list of installed apps can't be read (%s): %w", filepath.Join(h.Root, "installed.json"), err)
	}
	if s.Apps == nil {
		s.Apps = map[string]*Receipt{}
	}
	return s, nil
}

func (h *Hub) newest(store string) string { return filepath.Join(h.Root, "newest", store) }

// seen is the newest list had from each store. It has a file of its own, because lists are fetched while apps are being
// installed, and neither may undo what the other has just written down.
func (h *Hub) seen(store string) (n int64, err error) {
	b, err := os.ReadFile(h.newest(store))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err == nil {
		n, err = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	}
	if err != nil {
		err = fmt.Errorf("can't tell which list was the newest one: %w", err)
	}
	return n, err
}

func (h *Hub) see(store string, n int64) error {
	if had, err := h.seen(store); err != nil || had >= n {
		return err
	}
	p := h.newest(store)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeWhole(p, []byte(strconv.FormatInt(n, 10)+"\n"), 0o600)
}

func (h *Hub) save(s *State) error { return writeJSON(filepath.Join(h.Root, "installed.json"), s) }

// Find looks an installed app up by any of its names.
func (s *State) Find(name string) *Receipt {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, r := range s.Apps {
		if strings.ToLower(r.ID) == n || r.Alias == n || strings.ToLower(r.Name) == n {
			return r
		}
	}
	return nil
}

func (s *State) List() []*Receipt {
	var out []*Receipt
	for _, r := range s.Apps {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Lock keeps two copies of the hub from changing things at once. A lock left by a crash goes stale after ten minutes.
func (h *Hub) Lock() (func(), error) {
	if err := os.MkdirAll(h.Root, 0o755); err != nil {
		return nil, err
	}
	p := filepath.Join(h.Root, "busy")
	for range 2 {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintln(f, os.Getpid())
			f.Close()
			stop := make(chan struct{})
			go func() {
				for t := time.NewTicker(time.Minute); ; {
					select {
					case <-stop:
						t.Stop()
						return
					case now := <-t.C:
						os.Chtimes(p, now, now)
					}
				}
			}()
			return func() { close(stop); os.Remove(p) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		i, err := os.Stat(p)
		if err == nil && time.Since(i.ModTime()) < 10*time.Minute {
			return nil, errors.New("another edxhub is busy installing or removing something. Try again when it's done")
		}
		os.Remove(p)
	}
	return nil, errors.New("couldn't start: " + p + " is in the way")
}

// ------------------------------------------------------------------ stores

// ownKey is the built-in store's key. EDXHUB_STORE=none leaves that store out, so tests only ever see their own.
func ownKey() string {
	if os.Getenv("EDXHUB_STORE") == "none" {
		return ""
	}
	return trust.Key()
}

func (h *Hub) Stores() ([]Store, error) {
	var out []Store
	if k := ownKey(); k != "" {
		out = append(out, Store{"edx", trust.URL, k})
	}
	b, err := os.ReadFile(filepath.Join(h.Root, "stores.json"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	var more []Store
	if err == nil {
		err = json.Unmarshal(b, &more)
	}
	return append(out, more...), err
}

func (h *Hub) AddStore(s Store) error {
	if !filterName(s.Name) || s.Name == "edx" && ownKey() != "" {
		return errors.New("give the store a short name in small letters, and not edx")
	}
	if err := allowed(s.URL); err != nil {
		return err
	}
	if _, err := catalog.ParseKey(s.Key); err != nil {
		return err
	}
	all, err := h.Stores()
	if err != nil {
		return err
	}
	mine := []Store{}
	for _, o := range all {
		if o.Name == s.Name {
			return fmt.Errorf("there's already a store called %s", s.Name)
		}
		if o.Name != "edx" || ownKey() == "" {
			mine = append(mine, o)
		}
	}
	s.URL = strings.TrimRight(s.URL, "/")
	return writeJSON(filepath.Join(h.Root, "stores.json"), append(mine, s))
}

func (h *Hub) RemoveStore(name string) error {
	all, err := h.Stores()
	if err != nil {
		return err
	}
	mine, found := []Store{}, false
	for _, o := range all {
		switch {
		case o.Name == "edx" && ownKey() != "":
		case o.Name == name:
			found = true
		default:
			mine = append(mine, o)
		}
	}
	if !found {
		return fmt.Errorf("there's no added store called %s", name)
	}
	os.Remove(h.cached(name))
	os.Remove(h.cached(name) + ".sig")
	os.Remove(h.newest(name))
	return writeJSON(filepath.Join(h.Root, "stores.json"), mine)
}

func filterName(s string) bool {
	if len(s) < 2 || len(s) > 24 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func (h *Hub) cached(store string) string { return filepath.Join(h.Root, "lists", store+".json") }

// Shelf is one store's list, checked.
type Shelf struct {
	Store Store
	*catalog.Catalogue
	Old error // why this is a saved copy and not today's, if it is
}

// Lists gets every store's list. With fresh unset, one saved in the last hour is good enough.
func (h *Hub) Lists(ctx context.Context, fresh bool) ([]Shelf, error) {
	stores, err := h.Stores()
	if err != nil {
		return nil, err
	}
	if len(stores) == 0 {
		return nil, errors.New("this copy of edxhub has no store in it yet. Add one with: edxhub store add NAME ADDRESS KEY")
	}
	var out []Shelf
	var bad []string
	for _, s := range stores {
		sh, err := h.list(ctx, s, fresh)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", s.Name, err))
			continue
		}
		out = append(out, *sh)
	}
	if len(out) == 0 {
		return nil, errors.New(strings.Join(bad, "\n"))
	}
	for _, b := range bad {
		h.Say("! %s", b)
	}
	return out, nil
}

func (h *Hub) list(ctx context.Context, s Store, fresh bool) (*Shelf, error) {
	key, err := catalog.ParseKey(s.Key)
	if err != nil {
		return nil, err
	}
	p := h.cached(s.Name)
	saved := func() (*catalog.Catalogue, error) {
		d, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		g, err := os.ReadFile(p + ".sig")
		if err != nil {
			return nil, err
		}
		return catalog.Open(d, g, key) // checked again each time it's read
	}
	if i, err := os.Stat(p); err == nil && !fresh && time.Since(i.ModTime()) < time.Hour {
		if c, err := saved(); err == nil {
			return &Shelf{Store: s, Catalogue: c}, nil
		}
	}
	data, sig, err := fetchList(ctx, s.URL)
	if err != nil {
		if c, e := saved(); e == nil {
			return &Shelf{Store: s, Catalogue: c, Old: err}, nil
		}
		return nil, err
	}
	c, err := catalog.Open(data, sig, key)
	if err != nil {
		return nil, err
	}
	newest, err := h.seen(s.Name)
	if err != nil {
		return nil, err
	}
	if c.Serial < newest {
		return nil, errors.New("the store sent an older list than one you've already had, so it's been turned down")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := errors.Join(writeWhole(p+".sig", sig, 0o644), writeWhole(p, data, 0o644)); err != nil {
		return nil, err
	}
	if c.Serial > newest {
		if err := h.see(s.Name, c.Serial); err != nil {
			return nil, err
		}
	}
	return &Shelf{Store: s, Catalogue: c}, nil
}

// ------------------------------------------------------------------ installing

// Mine says whether a file is one the hub put there.
func (s *State) mine(p string) *Receipt {
	for _, r := range s.Apps {
		for _, f := range r.Files {
			if f == p {
				return r
			}
		}
	}
	return nil
}

var ErrNothing = errors.New("already up to date")

// Install puts an app on, or moves it to the store's version. Nothing changes until the new copy is complete and checked.
func (h *Hub) Install(ctx context.Context, sh *Shelf, a *catalog.App, again bool) (*Receipt, error) {
	b := a.Build(h.System, h.Arch)
	if b == nil {
		return nil, fmt.Errorf("%s doesn't come for %s yet", a.Name, Friendly(h.System+"/"+h.Arch))
	}
	if time.Now().After(sh.Expires) {
		return nil, fmt.Errorf("the store's list ran out on %s, so it can't be trusted for installing. Check your clock and your connection", sh.Expires.Format("2 January 2006"))
	}
	st, err := h.State()
	if err != nil {
		return nil, err
	}
	old := st.Apps[a.ID]
	if old != nil {
		if old.Store != sh.Store.Name {
			return nil, fmt.Errorf("%s came from the %s store. Uninstall it first to take it from %s", a.Name, old.Store, sh.Store.Name)
		}
		if !again && old.SHA256 == b.SHA256 {
			return old, ErrNothing
		}
		if catalog.Newer(old.Version, a.Version) {
			return old, ErrNothing
		}
	}
	// Commands that belong to something else stay as they are.
	for name := range b.Bins {
		p := h.binPath(name)
		if _, err := os.Lstat(p); err == nil {
			if r := st.mine(p); r == nil || r.ID != a.ID {
				return nil, fmt.Errorf("there's already a %q command at %s that the hub didn't put there. Move it away and try again", name, p)
			}
		}
	}

	tmp := filepath.Join(h.Root, "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(tmp, a.Alias+"-")
	if err != nil {
		return nil, err
	}
	defer removeAll(work)
	file := filepath.Join(work, "download")
	if err := h.download(ctx, a.Name, b.File, file); err != nil {
		return nil, err
	}

	r := &Receipt{ID: a.ID, Alias: a.Alias, Name: a.Name, Version: a.Version, Platform: b.Platform, SHA256: b.SHA256, Store: sh.Store.Name, When: time.Now().UTC().Truncate(time.Second), Data: a.Data}
	if old != nil {
		r.Held = old.Held
	}
	listing := *a
	listing.Builds = []catalog.Build{*b}
	r.App = &listing
	fresh := filepath.Join(work, "app")
	switch b.Kind {
	case "archive":
		err = unpack(ctx, file, b.Name, fresh)
	case "program", "jar":
		if err = os.MkdirAll(filepath.Dir(filepath.Join(fresh, filepath.FromSlash(b.Run))), 0o755); err == nil {
			if err = os.Rename(file, filepath.Join(fresh, filepath.FromSlash(b.Run))); err == nil {
				err = os.Chmod(filepath.Join(fresh, filepath.FromSlash(b.Run)), 0o755)
			}
		}
	case "dmg", "app":
		return h.installMac(ctx, st, old, r, a, b, file, work)
	}
	if err != nil {
		return nil, fmt.Errorf("couldn't unpack %s: %w", a.Name, err)
	}
	for _, p := range append([]string{b.Run}, values(b.Bins)...) {
		if i, err := os.Stat(filepath.Join(fresh, filepath.FromSlash(p))); err != nil || i.IsDir() {
			return nil, fmt.Errorf("%s's download is missing %s, so it wasn't installed", a.Name, p)
		}
	}

	r.Dir = filepath.Join(h.Root, "apps", a.ID, a.Version+"-"+b.SHA256[:8])
	if old != nil && old.Dir == r.Dir { // the same version again: step aside first
		r.Dir += "-" + fmt.Sprint(time.Now().Unix())
	}
	if err := os.MkdirAll(filepath.Dir(r.Dir), 0o755); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(r.Dir); err == nil { // left behind by something that was interrupted
		removeAll(r.Dir)
	}
	if err := os.Rename(fresh, r.Dir); err != nil {
		return nil, err
	}
	r.Run = filepath.Join(r.Dir, filepath.FromSlash(b.Run))
	h.seal(r.Dir)

	undo := func() { removeAll(r.Dir) }
	files, err := h.link(ctx, a, b, r)
	r.Files = files
	if err == nil {
		st.Apps[a.ID] = r
		err = h.save(st)
	}
	if err != nil {
		was := map[string]bool{}
		if old != nil && old.App != nil && len(old.App.Builds) == 1 { // point everything back at the copy that was working
			for _, f := range old.Files {
				was[f] = true
			}
			h.link(context.WithoutCancel(ctx), old.App, &old.App.Builds[0], old)
		}
		for _, f := range files {
			if !was[f] {
				os.Remove(f)
			}
		}
		undo()
		return nil, err
	}
	if old != nil {
		h.forget(old, r)
	}
	h.refreshMenus(ctx)
	h.missing(r)
	return r, nil
}

// starter is how a program is started. Most start themselves.
func starter(run string) []string {
	switch strings.ToLower(filepath.Ext(run)) {
	case ".jar":
		return []string{"java", "-jar", run}
	case ".ps1":
		return []string{"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", run}
	}
	return []string{run}
}

// seal makes the app's folder read-only, so its own updater leaves updating to the hub.
func (h *Hub) seal(dir string) {
	if h.System == "windows" {
		return
	}
	var dirs []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for _, d := range dirs {
		os.Chmod(d, 0o555)
	}
}

// removeAll also manages folders that seal made read-only.
func removeAll(dir string) error {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			os.Chmod(p, 0o755)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

func values(m map[string]string) (out []string) {
	for _, v := range m {
		out = append(out, v)
	}
	return
}

// forget takes away what an older copy had that the new one doesn't use.
func (h *Hub) forget(old, now *Receipt) {
	keep := map[string]bool{}
	if now != nil {
		for _, f := range now.Files {
			keep[f] = true
		}
	}
	for _, f := range old.Files {
		if !keep[f] {
			os.Remove(f)
		}
	}
	if now == nil || old.Dir != now.Dir {
		if h.inside(old.Dir) {
			if err := removeAll(old.Dir); err != nil {
				h.Say("! %s is probably still open, so its old files stay until the next edxhub doctor --fix", old.Name)
			}
			os.Remove(filepath.Dir(old.Dir)) // only goes if it's empty
		}
	}
}

// inside guards every removal: only the hub's own apps folder or a Mac app it installed.
func (h *Hub) inside(p string) bool {
	in := func(base string) bool {
		rel, err := filepath.Rel(base, p)
		return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
	}
	return in(filepath.Join(h.Root, "apps")) || h.MacApps != "" && filepath.Dir(p) == h.MacApps && strings.HasSuffix(p, ".app")
}

// Uninstall takes an app off. Settings stay unless purge is set.
func (h *Hub) Uninstall(ctx context.Context, r *Receipt, purge bool) error {
	st, err := h.State()
	if err != nil {
		return err
	}
	if h.System == "windows" && !h.canRemove(r.Dir) {
		return fmt.Errorf("%s is open. Close it and try again", r.Name)
	}
	h.forget(r, nil)
	delete(st.Apps, r.ID)
	if err := h.save(st); err != nil {
		return err
	}
	if purge {
		for _, d := range h.DataDirs(r) {
			if err := os.RemoveAll(d); err != nil {
				return err
			}
		}
	}
	h.refreshMenus(ctx)
	return nil
}

func (h *Hub) canRemove(dir string) bool {
	if _, err := os.Stat(dir); err != nil {
		return true
	}
	t := dir + ".going"
	if os.Rename(dir, t) != nil {
		return false
	}
	return os.Rename(t, dir) == nil
}

// DataDirs are the settings folders of an app that are really there.
func (h *Hub) DataDirs(r *Receipt) (out []string) {
	sys := h.System
	if _, ok := r.Data[sys]; !ok && sys != "windows" && sys != "darwin" {
		sys = "linux" // the BSDs keep settings in the same places
	}
	for _, p := range r.Data[sys] {
		if !catalog.DataPath(p) {
			continue
		}
		base, rest, _ := strings.Cut(p, "/")
		d := filepath.Join(map[string]string{"{config}": h.Config, "{data}": h.Data, "{cache}": h.Cache}[base], filepath.FromSlash(rest))
		if i, err := os.Lstat(d); err == nil && i.IsDir() && d != h.Root {
			out = append(out, d)
		}
	}
	return
}

// Hold stops or restarts updates for an app.
func (h *Hub) Hold(id string, on bool) error {
	st, err := h.State()
	if err != nil {
		return err
	}
	if r := st.Apps[id]; r != nil {
		r.Held = on
	}
	return h.save(st)
}

// Run starts an installed app.
func (h *Hub) Run(r *Receipt, args []string) error {
	if strings.HasSuffix(r.Dir, ".app") {
		c := []string{"-a", r.Dir}
		if len(args) > 0 {
			c = append(append(c, "--args"), args...)
		}
		return exec.Command("open", c...).Run()
	}
	line := append(starter(r.Run), args...)
	c := exec.Command(line[0], line[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// Friendly is a platform's name in words.
func Friendly(p string) string {
	sys, arch, _ := strings.Cut(p, "/")
	if p == "any/any" {
		return "Any computer"
	}
	n := map[string]string{"linux": "Linux", "windows": "Windows", "darwin": "macOS", "freebsd": "FreeBSD", "openbsd": "OpenBSD", "netbsd": "NetBSD", "dragonfly": "DragonFly BSD", "illumos": "illumos", "solaris": "Solaris", "android": "Android", "ios": "iPhone and iPad"}[sys]
	if n == "" {
		n = sys
	}
	a := map[string]string{"amd64": "64-bit PC", "386": "32-bit PC", "arm64": "ARM64", "arm": "32-bit ARM", "armv7": "32-bit ARM", "riscv64": "RISC-V", "any": ""}
	if sys == "android" {
		a["arm64"], a["amd64"] = "nearly every phone and tablet", "Chromebook or emulator"
	}
	w, ok := a[arch]
	if sys == "darwin" {
		w = map[string]string{"arm64": "Apple silicon", "amd64": "Intel", "any": ""}[arch]
	} else if !ok {
		w = arch
	}
	if w == "" {
		return n
	}
	return n + " (" + w + ")"
}

// Problem is something doctor found.
type Problem struct {
	What string
	Fix  func() error // nil if a person has to do it
}

// Doctor looks for anything broken, missing or left over.
func (h *Hub) Doctor() ([]Problem, error) {
	st, err := h.State()
	if err != nil {
		return nil, err
	}
	var out []Problem
	used := map[string]bool{}
	for _, r := range st.List() {
		used[r.Dir] = true
		if _, err := os.Stat(r.Run); err != nil {
			out = append(out, Problem{What: fmt.Sprintf("%s's program is gone. Put it back with: edxhub install --again %s", r.Name, r.Alias)})
			continue
		}
		for _, f := range r.Files {
			if _, err := os.Stat(f); err != nil { // follows links, so a dangling one counts
				out = append(out, Problem{What: fmt.Sprintf("%s has lost %s. Put it back with: edxhub install --again %s", r.Name, f, r.Alias)})
			}
		}
	}
	left := inFolder(filepath.Join(h.Root, "tmp"))
	for _, d := range inFolder(filepath.Join(h.Root, "apps")) {
		left = append(left, inFolder(d)...)
	}
	for _, p := range left {
		if !used[p] {
			out = append(out, Problem{"leftover files from before: " + p, func() error { return removeAll(p) }})
		}
	}
	if len(st.Apps) > 0 && !h.OnPath() {
		out = append(out, Problem{What: h.PathHelp()})
	}
	return out, nil
}

// inFolder is what's in a folder. Glob would trip over folders with [ or * in their names.
func inFolder(d string) (out []string) {
	es, _ := os.ReadDir(d)
	for _, e := range es {
		out = append(out, filepath.Join(d, e.Name()))
	}
	return
}

func (h *Hub) OnPath() bool {
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(p) == h.Bin || h.System == "windows" && strings.EqualFold(filepath.Clean(p), h.Bin) {
			return true
		}
	}
	return false
}

func (h *Hub) PathHelp() string {
	if h.System == "windows" {
		return "to type app names in a terminal, add this folder to your Path: " + h.Bin
	}
	return "to type app names in a terminal, add this line to your shell's settings: export PATH=\"" + h.Bin + ":$PATH\""
}

func copyFile(dst io.Writer, src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(dst, f)
	return err
}
