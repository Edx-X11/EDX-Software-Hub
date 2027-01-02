// Package window is the store as an app: a small server that only this computer can reach, and a window to show it in.
package window

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
	"github.com/Edx-X11/EDX-Software-Hub/internal/hub"
	"github.com/Edx-X11/EDX-Software-Hub/site"
)

//go:embed ui
var ui embed.FS

// The same port each time if it's free, so the window remembers its theme.
const port = 41874

// ID is the app's own name in the store.
const ID = "xyz.etworks.HubApp"

// Job is something being done to one app, or waiting its turn.
type Job struct {
	What   string `json:"what"` // install, update or uninstall
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Going  bool   `json:"going"`
	Failed string `json:"failed,omitempty"`

	purge bool
	stop  context.CancelFunc
}

type server struct {
	h     *hub.Hub
	token string
	ctx   context.Context

	mu      sync.Mutex
	changed chan struct{} // closed and replaced each time there's something new to show
	mark    int64
	lists   []hub.Shelf
	trouble string
	asking  bool
	jobs    map[string]*Job
	queue   []string
	work    chan struct{}
	note    string
	pics    map[string][]byte
	open    int       // windows waiting for news
	seen    time.Time // when one last asked for anything
}

type listing struct {
	ID        string   `json:"id"`
	Alias     string   `json:"alias"`
	Name      string   `json:"name"`
	Summary   string   `json:"summary"`
	About     []string `json:"about"`
	Words     string   `json:"words"`
	Shelf     string   `json:"shelf"`
	Version   string   `json:"version"`
	Listed    string   `json:"listed"`
	Licence   string   `json:"licence"`
	Homepage  string   `json:"homepage"`
	Source    string   `json:"source"`
	Store     string   `json:"store"`
	Needs     string   `json:"needs"`
	Size      int64    `json:"size"`
	Seal      string   `json:"seal"`
	Sum       string   `json:"sum"`
	On        []string `json:"on"` // the computers it comes for
	Fits      bool     `json:"fits"`
	Window    bool     `json:"window"`
	Commands  []string `json:"commands"`
	Installed string   `json:"installed"`
	Update    bool     `json:"update"`
	Held      bool     `json:"held"`
	Settings  []string `json:"settings"`
	Job       *Job     `json:"job,omitempty"`
}

type view struct {
	Mark     int64     `json:"mark"`
	Version  string    `json:"version"`
	Computer string    `json:"computer"`
	Apps     []listing `json:"apps"`
	Asking   bool      `json:"asking"`
	Trouble  string    `json:"trouble"`
	Old      string    `json:"old"`
	Note     string    `json:"note"`
}

type running struct {
	Address string `json:"address"`
	Token   string `json:"token"`
}

// Open shows the store in a window and comes back when the last one has been closed.
func Open(ctx context.Context, h *hub.Hub, show func(string) error) error {
	p := filepath.Join(h.Root, "window.json")
	if b, err := os.ReadFile(p); err == nil { // already running: another window on the same one
		var r running
		if json.Unmarshal(b, &r) == nil && alive(r) {
			return show("http://" + r.Address + "/#" + r.Token)
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	defer l.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s := newServer(ctx, h)
	r := running{l.Addr().String(), s.token}
	b, _ := json.Marshal(r)
	if err := os.MkdirAll(h.Root, 0o755); err != nil {
		return err
	}
	os.Remove(p)
	if err := os.WriteFile(p, b, 0o600); err != nil { // only this person can read it
		return err
	}
	defer os.Remove(p)
	srv := &http.Server{Handler: s.handler(r.Address), ReadHeaderTimeout: 10 * time.Second}
	gone := make(chan error, 1)
	go func() { gone <- srv.Serve(l) }()
	defer srv.Close()
	go s.worker()
	go s.refresh(false)
	if err := show("http://" + r.Address + "/#" + s.token); err != nil {
		return err
	}
	for t := time.NewTicker(time.Second); ; {
		select {
		case <-ctx.Done():
			return nil
		case err := <-gone:
			return err
		case <-t.C:
			if s.idle() {
				return nil
			}
		}
	}
}

func alive(r running) bool {
	q, err := http.NewRequest("GET", "http://"+r.Address+"/api/now", nil)
	if err != nil || !strings.HasPrefix(r.Address, "127.0.0.1:") {
		return false
	}
	q.Header.Set("X-Hub", r.Token)
	res, err := (&http.Client{Timeout: 3 * time.Second}).Do(q)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}

func newServer(ctx context.Context, h *hub.Hub) *server {
	b := make([]byte, 32)
	rand.Read(b)
	return &server{h: h, token: hex.EncodeToString(b), ctx: ctx, changed: make(chan struct{}), mark: time.Now().UnixMilli(), jobs: map[string]*Job{}, work: make(chan struct{}, 1), pics: map[string][]byte{}, seen: time.Now().Add(45 * time.Second)}
}

// idle is true once every window has been shut for a while and nothing is being done.
func (s *server) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open == 0 && len(s.queue) == 0 && time.Since(s.seen) > 15*time.Second
}

// news wakes the windows up. Hold the lock.
func (s *server) news() {
	s.mark++
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *server) handler(host string) http.Handler {
	m := http.NewServeMux()
	page := func(pattern string, from fs.FS, name string) {
		m.HandleFunc("GET "+pattern, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, from, name) })
	}
	page("/{$}", ui, "ui/window.html")
	for _, n := range []string{"window.css", "window.js"} {
		page("/"+n, ui, "ui/"+n)
	}
	for _, n := range []string{"store.css", "theme.js", "edx-logo.png", "favicon.png"} {
		page("/"+n, site.Files, n)
	}
	m.Handle("GET /fonts/", http.FileServerFS(site.Files))
	m.HandleFunc("GET /pic/{kind}/{alias}", s.picture)
	m.HandleFunc("GET /api/now", s.mine(func(w http.ResponseWriter, r *http.Request) { s.answer(w) }))
	m.HandleFunc("GET /api/wait", s.mine(s.wait))
	m.HandleFunc("POST /api/do", s.mine(s.do))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other websites can't borrow this: the name has to be this computer's own, and nothing may frame it or read from it.
		if r.Host != host {
			http.Error(w, "not here", http.StatusForbidden)
			return
		}
		g := w.Header()
		g.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; font-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		g.Set("X-Content-Type-Options", "nosniff")
		g.Set("Cross-Origin-Resource-Policy", "same-origin")
		g.Set("Cross-Origin-Opener-Policy", "same-origin")
		g.Set("Referrer-Policy", "no-referrer")
		g.Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}

// mine lets through only the window this program opened, which was given the token.
func (s *server) mine(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Hub")), []byte(s.token)) != 1 {
			http.Error(w, "not yours", http.StatusForbidden)
			return
		}
		s.mu.Lock()
		if t := time.Now(); t.After(s.seen) {
			s.seen = t
		}
		s.mu.Unlock()
		f(w, r)
	}
}

func (s *server) answer(w http.ResponseWriter) {
	v, err := s.view()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// wait answers when something changes, or after a while anyway.
func (s *server) wait(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	s.mu.Lock()
	c, now := s.changed, s.mark
	s.open++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.open--
		s.seen = time.Now()
		s.mu.Unlock()
	}()
	if since == now {
		select {
		case <-c:
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
		case <-time.After(25 * time.Second):
		}
	}
	s.answer(w)
}

func (s *server) view() (*view, error) {
	// What's installed is read while nothing can finish, or a job could end in between and its app still look as it was.
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.h.State()
	if err != nil {
		return nil, err
	}
	v := &view{Mark: s.mark, Version: hub.Version, Computer: hub.Friendly(s.h.System + "/" + s.h.Arch), Apps: []listing{}, Asking: s.asking, Trouble: s.trouble, Note: s.note}
	have := map[string]bool{}
	add := func(a *catalog.App, store string, r *hub.Receipt) {
		have[a.ID] = true
		l := listing{ID: a.ID, Alias: a.Alias, Name: a.Name, Summary: a.Summary, About: a.About, Words: strings.ToLower(a.Name + " " + a.Alias + " " + a.Summary + " " + a.Shelf + " " + strings.Join(a.Words, " ")), Shelf: a.Shelf,
			Version: a.Version, Listed: a.Listed.Format("2 January 2006"), Licence: a.Licence, Homepage: web(a.Homepage), Source: web(a.Source), Store: store}
		for _, b := range a.Builds {
			l.On = append(l.On, hub.Friendly(b.Platform))
		}
		if b := a.Build(s.h.System, s.h.Arch); b != nil {
			l.Fits, l.Needs, l.Size, l.Sum, l.Seal, l.Window = true, b.Needs, b.Size, b.SHA256, strings.Join(catalog.Seal(b.SHA256), " "), b.Window
			for n := range b.Bins {
				l.Commands = append(l.Commands, n)
			}
			if r != nil {
				l.Update = r.Store == store && b.SHA256 != r.SHA256 && !catalog.Newer(r.Version, a.Version)
			}
		}
		if r != nil {
			l.Installed, l.Held, l.Settings = r.Version, r.Held, s.h.DataDirs(r)
		}
		if j := s.jobs[a.ID]; j != nil {
			c := *j
			l.Job = &c
		}
		v.Apps = append(v.Apps, l)
	}
	for i := range s.lists {
		if s.lists[i].Old != nil {
			v.Old = s.lists[i].Made.Local().Format("2 January, 15:04")
		}
		for k := range s.lists[i].Apps {
			a := &s.lists[i].Apps[k]
			r := st.Apps[a.ID]
			if have[a.ID] || r != nil && r.Store != s.lists[i].Store.Name && s.sells(r.Store, a.ID) {
				continue
			}
			add(a, s.lists[i].Store.Name, r)
		}
	}
	for _, r := range st.List() { // still yours, even if the store can't be reached or has stopped listing it
		if !have[r.ID] && r.App != nil {
			add(r.App, r.Store, r)
		}
	}
	return v, nil
}

func (s *server) sells(store, id string) bool {
	for _, l := range s.lists {
		if l.Store.Name == store {
			for _, a := range l.Apps {
				if a.ID == id {
					return true
				}
			}
		}
	}
	return false
}

// web keeps anything but ordinary web links out of the window.
func web(u string) string {
	if strings.HasPrefix(u, "https://") {
		return u
	}
	return ""
}

func (s *server) refresh(fresh bool) {
	s.mu.Lock()
	if s.asking {
		s.mu.Unlock()
		return
	}
	s.asking = true
	s.news()
	s.mu.Unlock()
	ls, err := s.h.Lists(s.ctx, fresh)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asking, s.trouble = false, ""
	if err != nil {
		s.trouble = err.Error()
	} else {
		s.lists = ls
	}
	s.news()
}

type order struct {
	What  string `json:"what"`
	ID    string `json:"id"`
	Purge bool   `json:"purge"`
}

func (s *server) do(w http.ResponseWriter, r *http.Request) {
	var o order
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&o) != nil {
		http.Error(w, "that isn't an order", http.StatusBadRequest)
		return
	}
	if err := s.order(o); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.answer(w)
}

func (s *server) order(o order) error {
	st, err := s.h.State()
	if err != nil {
		return err
	}
	r := st.Apps[o.ID]
	switch o.What {
	case "refresh":
		go s.refresh(true)
		return nil
	case "all":
		v, err := s.view()
		if err != nil {
			return err
		}
		for _, a := range v.Apps {
			if a.Update && !a.Held {
				s.add(a.ID, &Job{What: "update"})
			}
		}
		return nil
	case "install":
		s.add(o.ID, &Job{What: map[bool]string{true: "update", false: "install"}[r != nil]})
		return nil
	case "stop":
		s.mu.Lock()
		defer s.mu.Unlock()
		if j := s.jobs[o.ID]; j != nil {
			if j.stop != nil {
				j.stop()
			} else {
				delete(s.jobs, o.ID)
				s.news()
			}
		}
		return nil
	case "clear":
		s.mu.Lock()
		defer s.mu.Unlock()
		if o.ID == "" {
			s.note = ""
		} else if j := s.jobs[o.ID]; j != nil && j.Failed != "" {
			delete(s.jobs, o.ID)
		}
		s.news()
		return nil
	}
	if r == nil {
		return errors.New("that isn't installed")
	}
	switch o.What {
	case "uninstall":
		s.add(o.ID, &Job{What: "uninstall", purge: o.Purge})
	case "hold", "unhold": // in turn, so it can be pressed while something else is being put in
		s.add(o.ID, &Job{What: o.What})
	case "run":
		if r.App == nil || len(r.App.Builds) != 1 || !r.App.Builds[0].Window {
			return fmt.Errorf("%s runs in a terminal", r.Name)
		}
		failed := make(chan error, 1)
		go func() { failed <- s.h.Run(r, nil) }()
		select {
		case err := <-failed: // most apps stay open, so one that comes straight back with an error didn't start
			if err != nil {
				return fmt.Errorf("%s didn't start: %v", r.Name, err)
			}
		case <-time.After(1200 * time.Millisecond):
		}
	default:
		return errors.New("the hub doesn't know how to do that")
	}
	return nil
}

func (s *server) add(id string, j *Job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if was := s.jobs[id]; was != nil && was.Failed == "" {
		return // already on its way
	}
	s.jobs[id] = j
	s.queue = append(s.queue, id)
	s.news()
	select {
	case s.work <- struct{}{}:
	default:
	}
}

// worker does one thing at a time, in the order they were asked for.
func (s *server) worker() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.work:
		}
		for {
			s.mu.Lock()
			if len(s.queue) == 0 || s.ctx.Err() != nil {
				s.mu.Unlock()
				break
			}
			id := s.queue[0]
			j := s.jobs[id]
			if j == nil || j.Going || j.Failed != "" { // called off while it waited
				s.queue = s.queue[1:]
				s.mu.Unlock()
				continue
			}
			ctx, stop := context.WithCancel(s.ctx)
			j.Going, j.stop = true, stop
			s.news()
			s.mu.Unlock()
			err := s.carry(ctx, id, j)
			called := ctx.Err() != nil
			stop()
			s.mu.Lock()
			s.queue = s.queue[1:]
			j.Going, j.stop = false, nil
			if err == nil || called || errors.Is(err, hub.ErrNothing) {
				delete(s.jobs, id)
			} else {
				j.Failed = err.Error()
			}
			s.news()
			s.mu.Unlock()
		}
	}
}

func (s *server) carry(ctx context.Context, id string, j *Job) error {
	h := *s.h
	var last time.Time
	h.Progress = func(_ string, done, total int64) {
		if done < total && time.Since(last) < 120*time.Millisecond {
			return
		}
		last = time.Now()
		s.mu.Lock()
		j.Done, j.Total = done, total
		s.news()
		s.mu.Unlock()
	}
	h.Say = func(f string, v ...any) {
		s.mu.Lock()
		s.note = strings.TrimLeft(fmt.Sprintf(f, v...), "!• ")
		s.news()
		s.mu.Unlock()
	}
	if j.What == "hold" || j.What == "unhold" {
		done, err := h.Lock()
		if err != nil {
			return err
		}
		defer done()
		return h.Hold(id, j.What == "hold")
	}
	if j.What == "uninstall" {
		st, err := h.State()
		if err != nil {
			return err
		}
		r := st.Apps[id]
		if r == nil {
			return nil
		}
		done, err := h.Lock()
		if err != nil {
			return err
		}
		defer done()
		return h.Uninstall(ctx, r, j.purge)
	}
	ls, err := h.Lists(ctx, false)
	if err != nil {
		return err
	}
	st, err := h.State()
	if err != nil {
		return err
	}
	for i := range ls {
		for k := range ls[i].Apps {
			a := &ls[i].Apps[k]
			if r := st.Apps[id]; a.ID != id || r != nil && r.Store != ls[i].Store.Name {
				continue
			}
			done, err := h.Lock()
			if err != nil {
				return err
			}
			defer done()
			r, err := h.Install(ctx, &ls[i], a, false)
			if err == nil && j.What == "install" && len(a.Build(h.System, h.Arch).Bins) > 0 && !r.App.Builds[0].Window && !h.OnPath() {
				h.Say("%s", h.PathHelp())
			}
			if err == nil && id == ID {
				h.Say("EDX Hub has been updated. Close this window and open it again to use the new one")
			}
			return err
		}
	}
	return errors.New("the store doesn't have that any more")
}

// picture sends an app's picture, screenshot or cloth. They come through here so the window never talks to the internet itself.
func (s *server) picture(w http.ResponseWriter, r *http.Request) {
	kind, alias := r.PathValue("kind"), r.PathValue("alias")
	s.mu.Lock()
	var a *catalog.App
	for i := range s.lists {
		if a = s.lists[i].Find(alias); a != nil {
			break
		}
	}
	s.mu.Unlock()
	if a == nil {
		if st, err := s.h.State(); err == nil {
			if r := st.Find(alias); r != nil {
				a = r.App
			}
		}
	}
	if a == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if kind == "cloth" {
		b := a.Build(s.h.System, s.h.Arch)
		if b == nil {
			b = &a.Builds[0]
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		io.WriteString(w, strings.Replace(catalog.TartanSVG("t", b.SHA256, 640, 64, 2), "<svg ", `<svg xmlns="http://www.w3.org/2000/svg" `, 1))
		return
	}
	u := map[string]string{"icon": a.Icon.URL, "shot": a.Shot}[kind]
	if u == "" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	b := s.pics[u]
	s.mu.Unlock()
	if b == nil {
		var err error
		if b, err = hub.Picture(r.Context(), u); err != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "no picture", http.StatusBadGateway)
			return
		}
		s.mu.Lock()
		s.pics[u] = b
		s.mu.Unlock()
	}
	t := http.DetectContentType(b)
	if t != "image/png" && t != "image/webp" && t != "image/jpeg" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", t)
	w.Write(b)
}
