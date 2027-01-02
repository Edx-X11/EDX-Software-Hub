// Package catalog is the store's signed list of apps: its format, its signature and the rules it has to keep.
package catalog

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const Format = 1

// Catalogue is what the store publishes as catalogue.json.
type Catalogue struct {
	Format  int       `json:"format"`
	Store   string    `json:"store"`
	Serial  int64     `json:"serial"` // only ever goes up, so an old list can't be passed off as new
	Made    time.Time `json:"made"`
	Expires time.Time `json:"expires"`
	Apps    []App     `json:"apps"`
}

type App struct {
	ID       string              `json:"id"`
	Alias    string              `json:"alias"` // the short name people type
	Name     string              `json:"name"`
	Summary  string              `json:"summary"`
	About    []string            `json:"about,omitempty"`
	Words    []string            `json:"words,omitempty"` // extra words search finds it by
	Shelf    string              `json:"shelf"`
	Homepage string              `json:"homepage,omitempty"`
	Source   string              `json:"source"`
	Licence  string              `json:"licence"`
	Version  string              `json:"version"`
	Listed   time.Time           `json:"listed"` // when this version joined the store
	Icon     File                `json:"icon,omitzero"`
	Shot     string              `json:"shot,omitempty"`
	Data     map[string][]string `json:"data,omitempty"` // settings folders, by system, for uninstall --purge
	Builds   []Build             `json:"builds"`
}

type File struct {
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Build is one download for one kind of computer.
type Build struct {
	Platform string `json:"platform"` // linux/amd64, windows/arm64, darwin/any …
	Name     string `json:"name"`     // the file's own name
	File
	Kind    string            `json:"kind"`              // archive, dmg, app, program or jar, and apk or ipa for phones
	Run     string            `json:"run,omitempty"`     // the program inside, for the menu and for "run"
	Bins    map[string]string `json:"bins,omitempty"`    // command name → program inside
	Window  bool              `json:"window"`            // has a window, so it gets a menu entry
	Desktop map[string]string `json:"desktop,omitempty"` // extra lines for the Linux menu entry
	Needs   string            `json:"needs,omitempty"`   // what has to be there already, in words
	Signer  string            `json:"signer,omitempty"`  // an APK: the checksum of its signer's certificate, which mustn't change
	Package string            `json:"package,omitempty"` // an APK: what Android calls it
	Code    int64             `json:"code,omitempty"`    // an APK: the number Android compares to see which is newer
	IPhone  *IPhone           `json:"iphone,omitempty"`  // an IPA: what it says about itself
}

// IPhone is what an IPA's Info.plist says, for AltStore's list.
type IPhone struct {
	Bundle string            `json:"bundle"`
	Build  string            `json:"build"`
	Oldest string            `json:"oldest,omitempty"` // the oldest iOS it runs on
	Asks   map[string]string `json:"asks,omitempty"`   // what it asks to use, and why
}

// Phone says whether a build is for a phone or tablet, which edxhub doesn't run on.
func (b Build) Phone() bool { return b.Kind == "apk" || b.Kind == "ipa" }

var (
	idRe    = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[A-Za-z][A-Za-z0-9_-]*){2,}$`)
	aliasRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	binRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,40}$`)
	verRe   = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,40}$`)
	sumRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	platRe  = regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+$`)
	nameRe  = regexp.MustCompile(`^[^/\\:*?"<>|\x00-\x1f]{1,120}$`)
)

// CleanPath says whether p stays inside the folder it's unpacked into.
func CleanPath(p string) bool {
	return p != "" && !strings.ContainsAny(p, "\\:\x00\n\r") && !path.IsAbs(p) && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

func (f File) check(what string) error {
	u, err := url.Parse(f.URL)
	if err != nil || u.Host == "" && u.Scheme != "file" {
		return fmt.Errorf("%s has a bad address", what)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && Local(u.Hostname())) {
		return fmt.Errorf("%s isn't served over https", what)
	}
	if !sumRe.MatchString(f.SHA256) || f.Size <= 0 {
		return fmt.Errorf("%s has no checksum or size", what)
	}
	return nil
}

// Local is this computer, where http is fine because nothing leaves it.
func Local(host string) bool { return host == "127.0.0.1" || host == "localhost" || host == "::1" }

// oneLine keeps control characters out of anything shown or written to a menu entry.
func oneLine(ss ...string) bool {
	for _, s := range ss {
		for _, r := range s {
			if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 {
				return false
			}
		}
	}
	return true
}

var desktopKeys = map[string]bool{"Categories": true, "GenericName": true, "Keywords": true, "MimeType": true, "StartupWMClass": true, "Args": true}

// Check holds a catalogue to the rules, whoever signed it.
func (c *Catalogue) Check() error {
	if c.Format != Format {
		return fmt.Errorf("the store speaks format %d and this edxhub only knows %d, so it needs updating", c.Format, Format)
	}
	if !oneLine(c.Store) {
		return errors.New("the store's name has odd characters")
	}
	seen := map[string]bool{}
	for _, a := range c.Apps {
		bad := func(f string, v ...any) error { return fmt.Errorf("%s: %s", a.ID, fmt.Sprintf(f, v...)) }
		if !idRe.MatchString(a.ID) || !aliasRe.MatchString(a.Alias) || !verRe.MatchString(a.Version) || !nameRe.MatchString(a.Name) {
			return bad("bad id, alias, name or version")
		}
		if seen[a.ID] || seen[a.Alias] {
			return bad("listed twice")
		}
		seen[a.ID], seen[a.Alias] = true, true
		if !oneLine(a.Name, a.Summary, a.Shelf, a.Homepage, a.Source, a.Licence, a.Shot) || !oneLine(a.About...) || !oneLine(a.Words...) {
			return bad("odd characters in its description")
		}
		if a.Icon.URL != "" {
			if err := a.Icon.check("the icon"); err != nil {
				return bad("%v", err)
			}
		}
		for _, ps := range a.Data {
			for _, p := range ps {
				if !DataPath(p) {
					return bad("settings folder %q isn't allowed", p)
				}
			}
		}
		if len(a.Builds) == 0 {
			return bad("nothing to install")
		}
		plats := map[string]bool{}
		for _, b := range a.Builds {
			if !platRe.MatchString(b.Platform) || plats[b.Platform] {
				return bad("bad or repeated platform %q", b.Platform)
			}
			plats[b.Platform] = true
			if !nameRe.MatchString(b.Name) || !oneLine(b.Needs) {
				return bad("bad file name")
			}
			if err := b.check(b.Name); err != nil {
				return bad("%v", err)
			}
			switch b.Kind {
			case "archive", "program", "jar":
				if !CleanPath(b.Run) {
					return bad("bad program path %q", b.Run)
				}
			case "dmg", "app":
			case "apk", "ipa":
				if sys, _, _ := strings.Cut(b.Platform, "/"); sys != map[string]string{"apk": "android", "ipa": "ios"}[b.Kind] {
					return bad("a phone app for %q", b.Platform)
				}
			default:
				return bad("unknown kind %q", b.Kind)
			}
			for n, p := range b.Bins {
				if !binRe.MatchString(n) || !CleanPath(p) {
					return bad("bad command %q", n)
				}
			}
			for k, v := range b.Desktop {
				if !desktopKeys[k] || !oneLine(v) {
					return bad("bad menu entry line %q", k)
				}
				if k == "Args" && v != "%F" && v != "%U" && v != "%f" && v != "%u" {
					return bad("bad menu entry arguments")
				}
			}
		}
	}
	return nil
}

// DataPath says whether a settings folder is one the hub may delete: a named folder inside config, data or cache.
func DataPath(p string) bool {
	base, rest, ok := strings.Cut(p, "/")
	return ok && (base == "{config}" || base == "{data}" || base == "{cache}") && CleanPath(rest) && !strings.HasPrefix(rest, ".")
}

// Build finds the download for a computer, if there is one.
func (a *App) Build(system, arch string) *Build {
	try := []string{system + "/" + arch, system + "/any"}
	if system != "android" && system != "ios" { // "any" is any computer
		try = append(try, "any/any")
	}
	if arch == "arm" {
		try = append([]string{system + "/armv7"}, try...)
	}
	for _, t := range try {
		for i := range a.Builds {
			if a.Builds[i].Platform == t {
				return &a.Builds[i]
			}
		}
	}
	return nil
}

// Find looks an app up by its id, its short name or its full name.
func (c *Catalogue) Find(name string) *App {
	n := strings.ToLower(strings.TrimSpace(name))
	for i := range c.Apps {
		a := &c.Apps[i]
		if strings.ToLower(a.ID) == n || a.Alias == n || strings.ToLower(a.Name) == n {
			return a
		}
	}
	return nil
}

// ------------------------------------------------------------------ signing

// Signature is catalogue.json.sig.
type Signature struct {
	Key string `json:"key"` // the key's short name, so a changed key can be explained
	Sig string `json:"sig"`
}

// The prefix keeps a signature made for the catalogue from being used for anything else.
func message(data []byte) []byte { return append([]byte("edx-software-hub catalogue v1\n"), data...) }

func KeyID(pub ed25519.PublicKey) string { s := sha256.Sum256(pub); return hex.EncodeToString(s[:6]) }

func Sign(data []byte, priv ed25519.PrivateKey) []byte {
	out, _ := json.Marshal(Signature{KeyID(priv.Public().(ed25519.PublicKey)), base64.StdEncoding.EncodeToString(ed25519.Sign(priv, message(data)))})
	return append(out, '\n')
}

func ParseKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("that isn't a store key")
	}
	return b, nil
}

// Open checks the signature first and only then reads what's inside.
func Open(data, sig []byte, pub ed25519.PublicKey) (*Catalogue, error) {
	var s Signature
	if json.Unmarshal(sig, &s) != nil {
		return nil, errors.New("the store's signature can't be read")
	}
	raw, err := base64.StdEncoding.DecodeString(s.Sig)
	if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, message(data), raw) {
		if s.Key != KeyID(pub) {
			return nil, fmt.Errorf("the store's list is signed with a different key (%.12s, expected %s)", s.Key, KeyID(pub))
		}
		return nil, errors.New("the store's list has been changed since it was signed")
	}
	var c Catalogue
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("the store's list can't be read: %w", err)
	}
	return &c, c.Check()
}

// ------------------------------------------------------------------ versions

// Newer compares versions number by number. 1.2.0-rc1 comes before 1.2.0.
func Newer(a, b string) bool { return compare(a, b) > 0 }

func compare(a, b string) int {
	split := func(v string) (main, pre string) {
		v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "+")
		main, pre, _ = strings.Cut(v, "-")
		return
	}
	am, ap := split(a)
	bm, bp := split(b)
	if n := parts(am, bm); n != 0 {
		return n
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	return parts(ap, bp)
}

func parts(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) || i < len(y); i++ {
		p, q := "0", "0"
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		n, e1 := strconv.ParseUint(p, 10, 63)
		m, e2 := strconv.ParseUint(q, 10, 63)
		switch {
		case e1 == nil && e2 == nil && n != m:
			if n > m {
				return 1
			}
			return -1
		case (e1 != nil || e2 != nil) && p != q:
			return strings.Compare(p, q)
		}
	}
	return 0
}

// ------------------------------------------------------------------ seals

// words are Scots words for the seal. There are 64, so each one stands for six bits.
var words = strings.Fields(`auld bairn bannock ben birk blether bonnie bothy brae braw brig burn
cairn canny ceilidh clachan clype coorie corrie couthy craig crannog crabbit dreich
drookit drover dyke eerie fankle firth gallus glaikit glen gloaming gowan haar
haver heather hoolet kelpie ken kirk kist laird laverock linn loch lum
machair moss muckle neep neuk peerie ptarmigan puffin rowan scunner selkie skelf
smirr strath thistle whin`)

// Seal turns a checksum into four words people can compare by eye. The full checksum is what's really checked.
func Seal(sum string) []string {
	b, err := hex.DecodeString(sum)
	if err != nil || len(b) < 4 {
		return nil
	}
	n := uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
	out := make([]string, 4)
	for i := range out {
		out[i] = words[n>>(18-6*i)&63]
	}
	return out
}

// Sort puts apps in name order, so the same apps always make the same list.
func (c *Catalogue) Sort() {
	sort.Slice(c.Apps, func(i, j int) bool { return strings.ToLower(c.Apps[i].Name) < strings.ToLower(c.Apps[j].Name) })
}
