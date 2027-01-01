package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
)

// Version is set when edxhub is released.
var Version = "dev"

func allowed(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("that isn't a web address")
	}
	if u.Scheme == "https" || u.Scheme == "http" && catalog.Local(u.Hostname()) {
		return nil
	}
	return errors.New("stores have to use https")
}

var client = &http.Client{
	Transport: func() http.RoundTripper {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = 30 * time.Second
		return t
	}(),
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 {
			return errors.New("sent round in circles")
		}
		return allowed(r.URL.String())
	},
}

type gone struct{ error } // trying again won't help

func open(ctx context.Context, u string) (*http.Response, error) {
	if err := allowed(u); err != nil {
		return nil, gone{err}
	}
	r, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, gone{err}
	}
	r.Header.Set("User-Agent", "edxhub/"+Version)
	res, err := client.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		err = fmt.Errorf("%s answered %s", r.URL.Host, res.Status)
		if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != 429 && res.StatusCode != 408 {
			return nil, gone{err}
		}
		return nil, err
	}
	return res, nil
}

// retry tries three times, waiting a little longer each time.
func retry(ctx context.Context, f func() error) error {
	var err error
	for i := range 3 {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(i*i) * time.Second):
			}
		}
		if err = f(); err == nil || errors.As(err, &gone{}) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

func small(ctx context.Context, u string, most int64) (out []byte, err error) {
	ctx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	err = retry(ctx, func() error {
		res, err := open(ctx, u)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		out, err = io.ReadAll(io.LimitReader(res.Body, most+1))
		if err == nil && int64(len(out)) > most {
			return gone{errors.New("the answer is far too big")}
		}
		return err
	})
	return
}

func fetchList(ctx context.Context, base string) (data, sig []byte, err error) {
	if data, err = small(ctx, base+"/catalogue.json", 16<<20); err == nil {
		sig, err = small(ctx, base+"/catalogue.json.sig", 4<<10)
	}
	if err != nil {
		err = fmt.Errorf("can't reach the store: %w", err)
	}
	return
}

// download fetches a file and keeps it only if it's exactly the one the store checked.
func (h *Hub) download(ctx context.Context, name string, f catalog.File, to string) error {
	err := retry(ctx, func() error {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		idle := time.AfterFunc(time.Minute, stop) // give up if nothing arrives for a minute
		defer idle.Stop()
		res, err := open(ctx, f.URL)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		out, err := os.Create(to)
		if err != nil {
			return gone{err}
		}
		defer out.Close()
		sum := sha256.New()
		var done int64
		buf := make([]byte, 256<<10)
		for {
			n, rerr := res.Body.Read(buf)
			if n > 0 {
				idle.Reset(time.Minute)
				if done += int64(n); done > f.Size {
					return gone{errors.New("it's bigger than the file the store checked")}
				}
				sum.Write(buf[:n])
				if _, err := out.Write(buf[:n]); err != nil {
					return gone{err}
				}
				h.Progress(name, done, f.Size)
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return rerr
			}
		}
		if done != f.Size {
			return errors.New("the download stopped early")
		}
		if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
			return gone{errors.New("it isn't the same file the store sealed, so it was thrown away")}
		}
		return out.Close()
	})
	if err != nil {
		os.Remove(to)
		return fmt.Errorf("couldn't download %s: %w", name, err)
	}
	return nil
}

// Picture fetches an app's picture or screenshot.
func Picture(ctx context.Context, u string) ([]byte, error) { return small(ctx, u, 8<<20) }
