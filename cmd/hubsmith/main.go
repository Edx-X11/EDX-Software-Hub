// hubsmith runs the store: it makes the key, checks every app's latest release, signs the list and builds the website.
package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
	"github.com/Edx-X11/EDX-Software-Hub/trust"
)

const usage = `hubsmith keygen [-out FILE]           make the store's key pair
hubsmith build [options]              check the apps, sign the list, build the site
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "build":
		err = build(os.Args[2:])
	default:
		err = errors.New(usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hubsmith:", err)
		os.Exit(1)
	}
}

func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	to := fs.String("out", "store.key", "where to put the private key")
	pubTo := fs.String("pub", "trust/store.pub", "where to put the public key")
	fs.Parse(args)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // never over an old key
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(f, base64.StdEncoding.EncodeToString(priv.Seed())); err == nil {
		err = f.Close()
	}
	if err != nil {
		return err
	}
	k := base64.StdEncoding.EncodeToString(pub)
	if err := os.WriteFile(*pubTo, []byte("# The EDX Hub's public key. It's meant to be seen: it checks signatures and can't make them.\n"+k+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Private key: %s  Keep it secret. Save what's in it as the GitHub secret RBIHUB_KEY, back it up somewhere safe, then delete the file.\nPublic key:  %s  Commit this one.\nKey name:    %s\n", *to, *pubTo, catalog.KeyID(pub))
	return nil
}

// Manifest is apps/NAME.json: what an app says about itself. {version} stands for the version in file names.
type Manifest struct {
	ID       string              `json:"id"`
	Alias    string              `json:"alias"`
	Name     string              `json:"name"`
	Shelf    string              `json:"shelf"`
	Summary  string              `json:"summary"`
	About    []string            `json:"about"`
	Words    []string            `json:"words"`
	Homepage string              `json:"homepage"`
	Repo     string              `json:"repo"`
	Tag      string              `json:"tag"`
	Sums     string              `json:"sums"`
	Licence  string              `json:"licence"`
	Shot     string              `json:"shot"`
	Data     map[string][]string `json:"data"`
	Builds   map[string]struct {
		File    string            `json:"file"`
		Kind    string            `json:"kind"`
		Run     string            `json:"run"`
		Bins    map[string]string `json:"bins"`
		Window  bool              `json:"window"`
		Desktop map[string]string `json:"desktop"`
		Needs   string            `json:"needs"`
	} `json:"builds"`
}

var github = "https://github.com"

var repoRe = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*/[A-Za-z0-9._-]+$`)

func get(ctx context.Context, url string) (*http.Response, error) {
	var last error
	for i := range 4 {
		time.Sleep(time.Duration(i*i) * time.Second)
		r, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		r.Header.Set("User-Agent", "hubsmith")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			last = err
			continue
		}
		if res.StatusCode == 200 {
			return res, nil
		}
		res.Body.Close()
		last = fmt.Errorf("%s: %s", url, res.Status)
		if res.StatusCode == 404 {
			return nil, last
		}
	}
	return nil, last
}

func read(ctx context.Context, url string, most int64) ([]byte, error) {
	res, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New(url + " is too big")
	}
	return b, err
}

// release works out an app's newest version from its checksum list, and downloads what's new to check it.
func release(ctx context.Context, m *Manifest, prev *catalog.App, accept bool) (*catalog.App, error) {
	if m.Tag == "" {
		m.Tag = "v{version}"
	}
	if m.Sums == "" {
		m.Sums = "SHA256SUMS"
	}
	if !repoRe.MatchString(m.Repo) {
		return nil, fmt.Errorf("bad repo %q", m.Repo)
	}
	base := github + "/" + m.Repo + "/releases/"
	versions, err := tags(ctx, m)
	if err != nil {
		return nil, err
	}
	// The newest version that has a release with something in it for the store. A tag can be there before its files are.
	version, sums := "", map[string]string{}
	for i, v := range versions {
		if i == 5 {
			break
		}
		if m.Sums == "-" { // no checksums of its own: the store makes them from what it downloads
			version = v
			break
		}
		raw, err := read(ctx, base+"download/"+strings.ReplaceAll(m.Tag, "{version}", v)+"/"+m.Sums, 1<<20)
		if err != nil {
			if strings.Contains(err.Error(), "404") {
				continue
			}
			return nil, err
		}
		for s := bufio.NewScanner(strings.NewReader(string(raw))); s.Scan(); {
			if h, n, ok := strings.Cut(s.Text(), " "); ok && len(h) == 64 {
				sums[strings.TrimPrefix(strings.TrimLeft(n, " *"), "./")] = strings.ToLower(h)
			}
		}
		for _, b := range m.Builds {
			if sums[strings.ReplaceAll(b.File, "{version}", v)] != "" {
				version = v
			}
		}
		if version != "" {
			break
		}
	}
	if version == "" {
		return nil, errors.New("no release has the files the store looks for")
	}
	put := func(s string) string { return strings.ReplaceAll(s, "{version}", version) }
	a := &catalog.App{ID: m.ID, Alias: m.Alias, Name: m.Name, Summary: m.Summary, About: m.About, Words: m.Words, Shelf: m.Shelf, Homepage: m.Homepage,
		Source: "https://github.com/" + m.Repo, Licence: m.Licence, Version: version, Listed: time.Now().UTC().Truncate(time.Second), Data: m.Data}
	old, before := map[string]catalog.Build{}, map[string]catalog.Build{}
	if prev != nil {
		if catalog.Newer(prev.Version, version) {
			return nil, fmt.Errorf("its latest release went back from %s to %s", prev.Version, version)
		}
		if prev.Version == version {
			a.Listed = prev.Listed
		}
		for _, b := range prev.Builds {
			before[b.Platform] = b
			if prev.Version == version {
				old[b.Name] = b
			}
		}
	}
	var plats []string
	for p := range m.Builds {
		plats = append(plats, p)
	}
	sort.Strings(plats)
	for _, p := range plats {
		b := m.Builds[p]
		name := put(b.File)
		sum := sums[name]
		if was, ok := old[name]; ok && m.Sums == "-" {
			sum = was.SHA256
		}
		if sum == "" && m.Sums != "-" {
			fmt.Printf("  ! %s has no %s this time, so it's left out for %s\n", m.Name, name, p)
			continue
		}
		o := catalog.Build{Platform: p, Name: name, Kind: b.Kind, Run: put(b.Run), Window: b.Window, Desktop: b.Desktop, Needs: b.Needs}
		o.URL = base + "download/" + put(m.Tag) + "/" + name
		o.SHA256 = sum
		if len(b.Bins) > 0 {
			o.Bins = map[string]string{}
			for n, t := range b.Bins {
				o.Bins[n] = put(t)
			}
		}
		if was, ok := old[name]; ok && was.SHA256 == sum && (b.Kind != "apk" || was.Package != "") {
			o.Size, o.Signer, o.Package, o.Code, o.IPhone = was.Size, was.Signer, was.Package, was.Code, was.IPhone // sealed already
		} else {
			if ok && was.SHA256 != sum && !accept { // the same version with different insides is how a break-in would look
				return nil, fmt.Errorf("%s was changed after the store sealed it. If you did that on purpose, run again with -accept %s", name, m.Alias)
			}
			keep := ""
			if o.Phone() {
				t, err := os.CreateTemp("", "phone")
				if err != nil {
					return nil, err
				}
				t.Close()
				keep = t.Name()
				defer os.Remove(keep)
			}
			n, got, err := weigh(ctx, o.URL, sum, keep)
			if err != nil && m.Sums == "-" && strings.Contains(err.Error(), "404") {
				fmt.Printf("  ! %s has no %s this time, so it's left out for %s\n", m.Name, name, p)
				continue
			}
			if err != nil {
				return nil, err
			}
			o.Size, o.SHA256 = n, got
			if err := phone(&o, keep, version); err != nil {
				fmt.Printf("  ! %s is left out for %s: %v\n", m.Name, p, err)
				continue
			}
			if was := before[p]; o.Code < was.Code && !accept {
				return nil, fmt.Errorf("%s has the number %d inside, and the version before it had %d, so phones would take it for an older one and refuse it", name, o.Code, was.Code)
			}
			if was := before[p].Signer; was != "" && o.Signer != was && !accept {
				return nil, fmt.Errorf("%s was signed by somebody else this time, so phones that have it couldn't update it. If that's on purpose, run again with -accept %s", name, m.Alias)
			}
			fmt.Printf("  ✓ %s\n", name)
		}
		a.Builds = append(a.Builds, o)
	}
	if len(a.Builds) == 0 {
		return nil, errors.New("no release has the files the store looks for")
	}
	return a, nil
}

// weigh downloads a file, checks it's what the release says it is, and gives its size and checksum. It's kept if there's
// somewhere to keep it.
func weigh(ctx context.Context, url, sum, keep string) (int64, string, error) {
	res, err := get(ctx, url)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	h := sha256.New()
	var to io.Writer = h
	if keep != "" {
		f, err := os.Create(keep)
		if err != nil {
			return 0, "", err
		}
		defer f.Close()
		to = io.MultiWriter(h, f)
	}
	n, err := io.Copy(to, res.Body)
	if err != nil {
		return 0, "", err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if sum != "" && got != sum {
		return 0, "", fmt.Errorf("%s doesn't match its release's own checksum", url)
	}
	return n, got, nil
}

// tags lists an app's versions from its repository's tags, newest first. Only plain numbers count, so test builds are left out.
func tags(ctx context.Context, m *Manifest) ([]string, error) {
	pre, post, ok := strings.Cut(m.Tag, "{version}")
	if !ok {
		return nil, errors.New("tag has no {version} in it")
	}
	out, err := exec.CommandContext(ctx, "git", "ls-remote", "--tags", "--refs", github+"/"+m.Repo).Output()
	if err != nil {
		return nil, fmt.Errorf("couldn't read %s's tags: %w", m.Repo, err)
	}
	var vs []string
	for _, l := range strings.Split(string(out), "\n") {
		_, t, _ := strings.Cut(l, "refs/tags/")
		if v, ok := strings.CutPrefix(t, pre); ok {
			if v, ok = strings.CutSuffix(v, post); ok && plain.MatchString(v) {
				vs = append(vs, v)
			}
		}
	}
	sort.Slice(vs, func(i, j int) bool { return catalog.Newer(vs[i], vs[j]) })
	if len(vs) == 0 {
		return nil, errors.New("it hasn't got a release yet")
	}
	return vs, nil
}

var plain = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func build(args []string) error {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	apps := fs.String("apps", "apps", "the folder of app manifests")
	site := fs.String("site", "site", "the folder of website parts")
	to := fs.String("out", "_site", "where the finished store goes")
	keyFile := fs.String("key", "", "the private key's file (otherwise the RBIHUB_KEY variable)")
	url := fs.String("url", trust.URL, "where the store will live")
	prevURL := fs.String("prev", "", "the store that's up now, to compare with (empty for a first build)")
	accept := fs.String("accept", "", "apps whose files changed under the same version on purpose, with commas between")
	fs.StringVar(&github, "github", github, "where releases come from (the tests change this)")
	preview := fs.Bool("preview", false, "only the website, for before there's a key: no signed list, so nothing for edxhub")
	days := fs.Int("days", 45, "how long the signature lasts")
	fs.Parse(args)
	ctx, stop := context.WithTimeout(context.Background(), time.Hour)
	defer stop()

	*url = strings.TrimSuffix(*url, "/")
	k := strings.TrimSpace(os.Getenv("RBIHUB_KEY"))
	if *keyFile != "" {
		b, err := os.ReadFile(*keyFile)
		if err != nil {
			return err
		}
		k = strings.TrimSpace(string(b))
	}
	if *preview {
		k = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SeedSize)) // never used: nothing is signed
	}
	seed, err := base64.StdEncoding.DecodeString(k)
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("there's no private key. Set RBIHUB_KEY, or make one with: hubsmith keygen")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	if t := trust.Key(); t != "" && t != base64.StdEncoding.EncodeToString(pub) && *keyFile == "" && !*preview {
		return errors.New("RBIHUB_KEY doesn't go with trust/store.pub, so every edxhub would turn this list down")
	}

	prev := &catalog.Catalogue{}
	if *prevURL != "" {
		d, err1 := read(ctx, *prevURL+"/catalogue.json", 16<<20)
		s, err2 := read(ctx, *prevURL+"/catalogue.json.sig", 4<<10)
		if err := errors.Join(err1, err2); err != nil {
			return fmt.Errorf("can't read the store that's up now: %w", err)
		}
		if prev, err = catalog.Open(d, s, pub); err != nil {
			return fmt.Errorf("the store that's up now: %w", err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(*apps, "*.json"))
	now := time.Now().UTC().Truncate(time.Second)
	c := &catalog.Catalogue{Format: catalog.Format, Store: "EDX Hub", Serial: max(now.Unix(), prev.Serial+1), Made: now, Expires: now.AddDate(0, 0, *days)}
	if err := os.MkdirAll(filepath.Join(*to, "icons"), 0o755); err != nil {
		return err
	}
	failed := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var m Manifest
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields() // so a typing mistake can't go unnoticed
		if err := d.Decode(&m); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		fmt.Println(m.Name)
		was := prev.Find(m.ID)
		a, err := release(ctx, &m, was, strings.Contains(","+*accept+",", ","+m.Alias+","))
		if err != nil { // one app's trouble doesn't take the store down: it keeps the version it had
			failed++
			fmt.Printf("  ✗ %v\n", err)
			if os.Getenv("GITHUB_ACTIONS") != "" {
				fmt.Printf("::warning title=%s::%v\n", m.Name, err)
			}
			if was == nil {
				continue
			}
			a = was
		}
		icon := filepath.Join(*apps, "icons", m.Alias+".png")
		b, err := os.ReadFile(icon)
		if err != nil {
			return err
		}
		s := sha256.Sum256(b)
		if err := os.WriteFile(filepath.Join(*to, "icons", m.Alias+".png"), b, 0o644); err != nil {
			return err
		}
		a.Icon = catalog.File{URL: *url + "/icons/" + m.Alias + ".png", Size: int64(len(b)), SHA256: hex.EncodeToString(s[:])}
		a.Shot = ""
		if m.Shot != "" {
			b, err := os.ReadFile(filepath.Join(*apps, "shots", m.Shot))
			if err != nil {
				return err
			}
			os.MkdirAll(filepath.Join(*to, "shots"), 0o755)
			if err := os.WriteFile(filepath.Join(*to, "shots", m.Shot), b, 0o644); err != nil {
				return err
			}
			a.Shot = *url + "/shots/" + m.Shot
		}
		if len(a.Builds) > 0 {
			c.Apps = append(c.Apps, *a)
		}
	}
	if len(c.Apps) == 0 {
		return errors.New("no app could be listed, so nothing was published")
	}
	c.Sort()
	if err := c.Check(); err != nil {
		return err
	}
	if *preview {
		if err := pages(c, nil, *site, *to, *url); err != nil {
			return err
		}
		fmt.Printf("Made the website for %d apps, with nothing signed\n", len(c.Apps))
		return nil
	}
	data, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	sig := catalog.Sign(data, priv)
	if _, err := catalog.Open(data, sig, pub); err != nil { // read it back the way edxhub will
		return err
	}
	for n, b := range map[string][]byte{"catalogue.json": data, "catalogue.json.sig": sig, "store.pub": []byte(base64.StdEncoding.EncodeToString(pub) + "\n")} {
		if err := os.WriteFile(filepath.Join(*to, n), b, 0o644); err != nil {
			return err
		}
	}
	if err := pages(c, pub, *site, *to, *url); err != nil {
		return err
	}
	fmt.Printf("Sealed %d apps with key %s, good until %s", len(c.Apps), catalog.KeyID(pub), c.Expires.Format("2 January 2006"))
	if failed > 0 {
		fmt.Printf(" (%d kept as they were or left out)", failed)
	}
	fmt.Println()
	return nil
}
