package main

import (
	"crypto/ed25519"
	"fmt"
	"html/template"
	"io/fs"
	neturl "net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
	"github.com/Edx-X11/EDX-Software-Hub/internal/hub"
)

type view struct {
	*catalog.Catalogue
	URL, KeyID string
	Signed     bool // false until there's a key: then the pages only promise what's true
	Pocket     bool // whether EDX Hub itself comes for Android
	Phones     bool // whether anything comes for an iPhone
	Tool       bool // whether edxhub itself is out, so the pages can say how to use it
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
		"osname": func(o string) string {
			switch o {
			case "darwin":
				return "Mac"
			case "ios":
				return "iPhone"
			}
			return hub.Friendly(o + "/any")
		},
		"size":  size,
		"inhub": func(a *catalog.App) template.URL { return template.URL("edxhub://app/" + a.Alias) },
		"add": func(app string) template.URL { // template doesn't know these two kinds of link, and the address is our own
			return template.URL(app + "://source?url=" + url + "/altstore.json")
		},
		"plats": func(a catalog.App) string {
			var o []string
			for _, b := range a.Builds {
				o = append(o, b.Platform)
			}
			return strings.Join(o, " ")
		},
		"words": func(a catalog.App) string {
			return strings.ToLower(a.Name + " " + a.Summary + " " + a.Shelf + " " + strings.Join(a.Words, " "))
		},
		"shot": func(a any) string {
			switch a := a.(type) {
			case catalog.App:
				return strings.TrimPrefix(a.Shot, url)
			case *catalog.App:
				return strings.TrimPrefix(a.Shot, url)
			}
			return ""
		},
	}).ParseGlob(filepath.Join(from, "*.html"))
	if err != nil {
		return err
	}
	v := view{Catalogue: c, URL: url, Signed: pub != nil}
	if v.Signed {
		v.KeyID = catalog.KeyID(pub)
	}
	for _, a := range c.Apps {
		v.Tool = v.Tool || v.Signed && a.Alias == "edxhub"
	}
	// Pages link to "/app/x/". On an address with a folder in it, such as github.io/EDX-Software-Hub, the folder goes first.
	folder := ""
	if u, err := neturl.Parse(url); err == nil {
		folder = strings.TrimSuffix(u.Path, "/")
	}
	rooted := strings.NewReplacer(`href="/`, `href="`+folder+`/`, `src="/`, `src="`+folder+`/`)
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
			o, _, _ := strings.Cut(b.Platform, "/")
			sys[o] = true
			v.Phones = v.Phones || b.IPhone != nil
			v.Pocket = v.Pocket || a.Alias == "hub" && b.Kind == "apk"
		}
	}
	for _, o := range []string{"windows", "darwin", "linux", "freebsd", "android", "ios"} {
		if sys[o] {
			v.Systems = append(v.Systems, o)
		}
	}
	// The shelves people look for first come first. Any new one goes before the last.
	order := []string{"Everyday", "Files", "Games and Minecraft", "Terminal and code"}
	place := func(n string) int {
		if i := slices.Index(order, n); i >= 0 {
			return i * 2
		}
		return len(order)*2 - 3
	}
	// Within a shelf the best known come first, then the alphabet.
	known := []string{"quill", "thistle", "drive", "player", "thistledown", "hub", "rb-term"}
	front := func(a catalog.App) int {
		if i := slices.Index(known, a.Alias); i >= 0 {
			return i
		}
		return len(known)
	}
	for _, s := range v.Shelves {
		sort.SliceStable(s.Apps, func(i, j int) bool { return front(s.Apps[i]) < front(s.Apps[j]) })
	}
	sort.SliceStable(v.Shelves, func(i, j int) bool { return place(v.Shelves[i].Name) < place(v.Shelves[j].Name) })
	write := func(name, tpl string, v view) error {
		p := filepath.Join(to, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		var b strings.Builder
		if err := t.ExecuteTemplate(&b, tpl, v); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(rooted.Replace(b.String())), 0o644)
	}
	if err := write("index.html", "index.html", v); err != nil {
		return err
	}
	if err := write("404.html", "404.html", v); err != nil {
		return err
	}
	if v.Phones {
		b, err := altstore(c, url)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, "altstore.json"), append(b, '\n'), 0o644); err != nil {
			return err
		}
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
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".go") || !v.Signed && strings.HasPrefix(d.Name(), "install.") {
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
