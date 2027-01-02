package window

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/hub"
)

func start(t *testing.T) (*server, *httptest.Server) {
	t.Setenv("EDXHUB_STORE", "none")
	t.Setenv("EDXHUB_HOME", t.TempDir())
	h, err := hub.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	s := newServer(ctx, h)
	w := httptest.NewUnstartedServer(nil)
	w.Config.Handler = s.handler(w.Listener.Addr().String())
	w.Start()
	t.Cleanup(w.Close)
	return s, w
}

func ask(t *testing.T, w *httptest.Server, method, path, token, host, body string) (int, string) {
	r, err := http.NewRequest(method, w.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("X-Hub", token)
	}
	if host != "" {
		r.Host = host
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'none'") && res.StatusCode == 200 {
		t.Error(path, "has no policy")
	}
	return res.StatusCode, string(b)
}

// A website open in the same browser mustn't be able to install or remove anything, or see what's installed.
func TestOnlyItsOwnWindow(t *testing.T) {
	s, w := start(t)
	order := `{"what":"install","id":"xyz.etworks.Quill"}`
	for _, c := range []struct {
		method, path, token, host string
		want                      int
	}{
		{"GET", "/", "", "", 200},
		{"GET", "/window.js", "", "", 200},
		{"GET", "/fonts/Gelasio.woff", "", "", 200},
		{"GET", "/api/now", "", "", 403},
		{"GET", "/api/now", strings.Repeat("0", 64), "", 403},
		{"GET", "/api/now", s.token, "", 200},
		{"GET", "/api/now", s.token, "evil.example", 403},
		{"GET", "/", "", "evil.example", 403},
		{"POST", "/api/do", "", "", 403},
		{"POST", "/api/do", s.token, "evil.example", 403},
		{"GET", "/api/do", s.token, "", 405},
		{"POST", "/api/do", s.token, "", 200},
	} {
		if got, _ := ask(t, w, c.method, c.path, c.token, c.host, order); got != c.want {
			t.Errorf("%s %s from %q with a token of %d: %d, not %d", c.method, c.path, c.host, len(c.token), got, c.want)
		}
	}
	if len(s.queue) != 1 {
		t.Errorf("%d things waiting, not 1", len(s.queue))
	}
}

func TestWaitingAndStopping(t *testing.T) {
	s, w := start(t)
	s.seen = time.Now().Add(-time.Minute)
	if !s.idle() {
		t.Error("should stop once nobody is there")
	}
	done := make(chan string, 1)
	go func() {
		_, b := ask(t, w, "GET", "/api/wait?since="+strconv.FormatInt(s.mark, 10), s.token, "", "")
		done <- b
	}()
	time.Sleep(150 * time.Millisecond)
	if s.idle() {
		t.Error("stopped with a window open")
	}
	s.add("xyz.etworks.Quill", &Job{What: "install"})
	s.add("xyz.etworks.Quill", &Job{What: "install"}) // pressing twice is the same as once
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the window wasn't told")
	}
	if len(s.queue) != 1 {
		t.Error("queued twice")
	}
	if err := s.order(order{What: "stop", ID: "xyz.etworks.Quill"}); err != nil || len(s.jobs) != 0 {
		t.Error("couldn't be called off", err)
	}
	if err := s.order(order{What: "uninstall", ID: "xyz.etworks.Quill"}); err == nil {
		t.Error("took off something that isn't there")
	}
	// A job that goes wrong says why and lets the next one go.
	go s.worker()
	s.add("a.b.C", &Job{What: "install"})
	for range 100 {
		time.Sleep(20 * time.Millisecond)
		s.mu.Lock()
		j := s.jobs["a.b.C"]
		ok := j != nil && j.Failed != "" && len(s.queue) == 0
		s.mu.Unlock()
		if ok {
			return
		}
	}
	t.Error("the failed job never said so")
}
