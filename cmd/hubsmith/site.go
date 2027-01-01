package main

import (
	"crypto/ed25519"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Edx-X11/rbi-software-hub/internal/catalog"
	"github.com/Edx-X11/rbi-software-hub/internal/hub"
)

type view struct {
	*catalog.Catalogue
	URL, KeyID string
	App        *catalog.App
	Shelves    []shelf
	Systems    []string
}

type shelf struct {
	Name string
	Apps []catalog.App
}

func size(n int64) string {
	if n >= 1e7 {
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f MB", max(float64(n)/1e6, 0.1))
}

// pages writes the website. Nothing on it is fetched from anywhere else.
func pages(c *catalog.Catalogue, pub ed25519.PublicKey, from, to, url string) error {
	t, err := template.New("").Funcs(template.FuncMap{
		"cloth": func(id, sum string, w, h int, s float64) template.HTML {
			return template.HTML(catalog.TartanSVG(id, sum, w, h, s)) // made here from numbers, nothing from outside
		},
		"seal":     func(sum string) string { return strings.Join(catalog.Seal(sum), " ") },
		"friendly": hub.Friendly,
		"size":     size,
		"plats": func(a catalog.App) string {
			var o []string
			for _, b := range a.Builds {
				o = append(o, b.Platform)
			}
			return strings.Join(o, " ")
		},
		// The cloth on the shelf is the Linux PC one, or the first there is. The app's page has all of them.
		"first": func(a catalog.App) string {
			if b := a.Build("linux", "amd64"); b != nil {
				return b.SHA256
			}
			return a.Builds[0].SHA256
		},
	}).ParseGlob(filepath.Join(from, "*.html"))
	if err != nil {
		return err
	}
	v := view{Catalogue: c, URL: url, KeyID: catalog.KeyID(pub)}
	at, sys := map[string]int{}, map[string]bool{}
	for _, a := range c.Apps {
		i, ok := at[a.Shelf]
		if !ok {
			i = len(v.Shelves)
			at[a.Shelf] = i
			v.Shelves = append(v.Shelves, shelf{Name: a.Shelf})
		}
		v.Shelves[i].Apps = append(v.Shelves[i].Apps, a)
		for _, b := range a.Builds {
			sys[b.Platform] = true
		}
	}
	for _, p := range []string{"windows/amd64", "windows/arm64", "darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "linux/armv7", "freebsd/amd64", "freebsd/arm64"} {
		s, _, _ := strings.Cut(p, "/")
		if sys[p] || sys[s+"/any"] {
			v.Systems = append(v.Systems, p)
		}
	}
	write := func(name, tpl string, v view) error {
		p := filepath.Join(to, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.Create(p)
		if err != nil {
			return err
		}
		if err := t.ExecuteTemplate(f, tpl, v); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	if err := write("index.html", "index.html", v); err != nil {
		return err
	}
	if err := write("404.html", "404.html", v); err != nil {
		return err
	}
	links := []string{url + "/"}
	for i := range c.Apps {
		v.App = &c.Apps[i]
		if err := write("app/"+v.App.Alias+"/index.html", "app.html", v); err != nil {
			return err
		}
		links = append(links, url+"/app/"+v.App.Alias+"/")
	}
	var m strings.Builder
	m.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, l := range links {
		fmt.Fprintf(&m, "<url><loc>%s</loc></url>\n", l)
	}
	m.WriteString("</urlset>\n")
	if err := os.WriteFile(filepath.Join(to, "sitemap.xml"), []byte(m.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(to, "robots.txt"), []byte("User-agent: *\nAllow: /\nSitemap: "+url+"/sitemap.xml\n"), 0o644); err != nil {
		return err
	}
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".html") {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		os.MkdirAll(filepath.Dir(filepath.Join(to, rel)), 0o755)
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
}
