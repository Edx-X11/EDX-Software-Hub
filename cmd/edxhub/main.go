// edxhub is the EDX Hub's command line.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
	"github.com/Edx-X11/EDX-Software-Hub/internal/hub"
	"github.com/Edx-X11/EDX-Software-Hub/internal/window"
)

const help = `EDX Hub

  edxhub install quill       put an app on (several at once is fine)
  edxhub update              bring everything up to date
  edxhub uninstall quill     take it off and keep your settings
  edxhub run quill           start it
  edxhub window              open the store in a window

  edxhub search [words]      look through the store
  edxhub info quill          all about one app
  edxhub list                what you have

  edxhub verify FILE         is this download one the store sealed?
  edxhub doctor [--fix]      find and mend anything broken
  edxhub hold quill          stop updating it (edxhub unhold quill to undo)
  edxhub store               see, add or remove stores

Options
  -y, --yes     don't ask first          --purge   uninstall the settings too
  --again       install it once more     --all     search every kind of computer
  --json        for scripts              --plain   no colour
`

var (
	h      *hub.Hub
	in     = bufio.NewReader(os.Stdin)
	colour bool
	tty    bool
	opt    = map[string]bool{}
)

// E_DX Rose
func paint(rgb, s string) string {
	if !colour {
		return s
	}
	return "\x1b[38;2;" + rgb + "m" + s + "\x1b[0m"
}
func rose(s string) string   { return paint("231;163;173", s) }
func bright(s string) string { return paint("255;244;246", s) }
func dim(s string) string    { return paint("158;140;153", s) }
func clear(s string) string  { return paint("143;214;165", s) }
func alert(s string) string  { return paint("236;122;152", s) }

func isTTY(f *os.File) bool { i, err := f.Stat(); return err == nil && i.Mode()&os.ModeCharDevice != 0 }

func main() {
	known := []string{"yes", "purge", "again", "all", "json", "plain", "fix", "help", "version"}
	var args, pass []string
	for i := 1; i < len(os.Args); i++ {
		a := os.Args[i]
		if a == "--" || len(args) > 1 && args[0] == "run" { // the rest is for the app
			if a == "--" {
				i++
			}
			pass = os.Args[i:]
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			args = append(args, a)
			continue
		}
		n := strings.TrimLeft(a, "-")
		if long := map[string]string{"y": "yes", "h": "help", "V": "version", "no-color": "plain"}[n]; long != "" {
			n = long
		}
		if !slices.Contains(known, n) {
			fmt.Fprintf(os.Stderr, "edxhub doesn't know %s. See: edxhub help\n", a)
			os.Exit(2)
		}
		opt[n] = true
	}
	tty = isTTY(os.Stdout) && !opt["json"]
	colour = tty && !opt["plain"] && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, args, pass)
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("stopped. Nothing was left half done")
		}
		if err != errQuiet {
			fmt.Fprintln(os.Stderr, alert("✗ ")+err.Error())
		}
		os.Exit(1)
	}
}

var errQuiet = errors.New("")

func run(ctx context.Context, args, pass []string) (err error) {
	if h, err = hub.New(); err != nil {
		return err
	}
	h.Say = func(f string, v ...any) { wipe(); fmt.Fprintln(os.Stderr, dim(fmt.Sprintf(f, v...))) }
	h.Progress = progress
	if opt["version"] {
		args = []string{"version"}
	}
	if opt["help"] {
		args = []string{"help"}
	}
	if len(args) == 0 {
		return home(ctx)
	}
	cmd, rest := strings.ToLower(args[0]), args[1:]
	need := func(n int, how string) error {
		if len(rest) < n {
			return errors.New("which one? For example: edxhub " + how)
		}
		return nil
	}
	switch cmd {
	case "help":
		fmt.Print(help)
	case "version":
		fmt.Printf("edxhub %s for %s\n", hub.Version, hub.Friendly(h.System+"/"+h.Arch))
	case "install", "add", "get":
		if err := need(1, "install quill"); err != nil {
			return err
		}
		return install(ctx, rest)
	case "uninstall", "remove", "rm":
		if err := need(1, "uninstall quill"); err != nil {
			return err
		}
		return uninstall(ctx, rest)
	case "update", "upgrade":
		return update(ctx, rest)
	case "search", "find", "browse":
		return search(ctx, strings.Join(rest, " "))
	case "info", "show":
		if err := need(1, "info quill"); err != nil {
			return err
		}
		return info(ctx, rest[0])
	case "list", "ls":
		return list()
	case "run", "open":
		if err := need(1, "run quill"); err != nil {
			return err
		}
		r, err := installed(rest[0])
		if err != nil {
			return err
		}
		return h.Run(r, append(rest[1:], pass...))
	case "window", "gui":
		return window.Open(ctx, h, window.Show)
	case "verify", "check":
		if err := need(1, "verify EDX-Quill.dmg"); err != nil {
			return err
		}
		return verify(ctx, rest[0])
	case "doctor":
		return doctor()
	case "hold", "unhold":
		if err := need(1, cmd+" quill"); err != nil {
			return err
		}
		r, err := installed(rest[0])
		if err != nil {
			return err
		}
		done, err := h.Lock()
		if err != nil {
			return err
		}
		defer done()
		if err := h.Hold(r.ID, cmd == "hold"); err != nil {
			return err
		}
		fmt.Println(r.Name, map[bool]string{true: "stays at " + r.Version + " until you unhold it", false: "updates again"}[cmd == "hold"])
	case "store", "stores", "remote":
		return stores(ctx, rest)
	default:
		all := []string{"install", "uninstall", "update", "search", "info", "list", "run", "window", "verify", "doctor", "hold", "unhold", "store", "help"}
		if g := nearest(cmd, all); g != "" {
			return fmt.Errorf("edxhub doesn't know %q. Did you mean: edxhub %s", cmd, g)
		}
		return fmt.Errorf("edxhub doesn't know %q. See: edxhub help", cmd)
	}
	return nil
}

// ------------------------------------------------------------------ showing things

var lastBar time.Time
var barUp bool

func progress(name string, done, total int64) {
	if !isTTY(os.Stderr) || opt["json"] || done < total && time.Since(lastBar) < 80*time.Millisecond {
		return
	}
	lastBar, barUp = time.Now(), true
	const w = 24
	n := int(done * w / max(total, 1))
	fmt.Fprintf(os.Stderr, "\r\x1b[K  %s %s%s %s", name, rose(strings.Repeat("━", n)), dim(strings.Repeat("─", w-n)), dim(size(done)+" of "+size(total)))
}

func wipe() {
	if barUp {
		fmt.Fprint(os.Stderr, "\r\x1b[K")
		barUp = false
	}
}

func size(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e7:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d KB", max(n/1000, 1))
}

func pad(s string, n int) string { return s + strings.Repeat(" ", max(n-utf8.RuneCountInString(s), 0)) }

func seal(sum string) string { return strings.Join(catalog.Seal(sum), " · ") }

// cloth shows the file's tartan, if the terminal has the colours for it.
func cloth(sum string) {
	if !colour {
		return
	}
	rgb := func(h string) string {
		var r, g, b int
		fmt.Sscanf(h, "#%02x%02x%02x", &r, &g, &b)
		return fmt.Sprintf("%d;%d;%d", r, g, b)
	}
	t := catalog.Threads(sum, 46, 6)
	for y := 0; y < len(t); y += 2 {
		fmt.Print("  ")
		for x := range t[y] {
			fmt.Printf("\x1b[38;2;%sm\x1b[48;2;%sm▀", rgb(t[y][x]), rgb(t[y+1][x]))
		}
		fmt.Println("\x1b[0m")
	}
}

func wrap(s string, n int, indent string) string {
	var o strings.Builder
	l := 0
	for _, w := range strings.Fields(s) {
		if c := utf8.RuneCountInString(w); l > 0 && l+1+c > n {
			o.WriteString("\n" + indent)
			l = 0
		} else if l > 0 {
			o.WriteByte(' ')
			l++
		}
		o.WriteString(w)
		l += utf8.RuneCountInString(w)
	}
	return o.String()
}

func ask(q string) bool {
	if opt["yes"] {
		return true
	}
	if !isTTY(os.Stdin) {
		return false
	}
	fmt.Print(q + dim(" [y/n] "))
	s, _ := in.ReadString('\n')
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "y" || s == "yes" || s == "aye"
}

func out(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

// nearest guesses what somebody meant to type.
func nearest(s string, all []string) string {
	best, d := "", 3
	for _, a := range all {
		if n := distance(s, a); n < d && n < len(a) {
			best, d = a, n
		}
	}
	return best
}

func distance(a, b string) int {
	x := make([]int, len(b)+1)
	for j := range x {
		x[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := x[0]
		x[0] = i
		for j := 1; j <= len(b); j++ {
			c := prev
			if a[i-1] != b[j-1] {
				c++
			}
			prev, x[j] = x[j], min(c, x[j]+1, x[j-1]+1)
		}
	}
	return x[len(b)]
}

func installed(name string) (*hub.Receipt, error) {
	st, err := h.State()
	if err != nil {
		return nil, err
	}
	if r := st.Find(name); r != nil {
		return r, nil
	}
	var names []string
	for _, r := range st.List() {
		names = append(names, r.Alias)
	}
	if g := nearest(strings.ToLower(name), names); g != "" {
		return nil, fmt.Errorf("%s isn't installed. Did you mean %s?", name, g)
	}
	return nil, fmt.Errorf("%s isn't installed. To see what is: edxhub list", name)
}

// pick finds an app in the stores. store/app asks one store only.
func pick(ls []hub.Shelf, name string) (*hub.Shelf, *catalog.App, error) {
	only, app, ok := strings.Cut(name, "/")
	if !ok {
		only, app = "", name
	}
	var names []string
	for i := range ls {
		if only != "" && ls[i].Store.Name != only {
			continue
		}
		if a := ls[i].Find(app); a != nil {
			return &ls[i], a, nil
		}
		for _, a := range ls[i].Apps {
			names = append(names, a.Alias)
		}
	}
	if g := nearest(strings.ToLower(app), names); g != "" {
		return nil, nil, fmt.Errorf("the store has no %s. Did you mean %s?", name, g)
	}
	return nil, nil, fmt.Errorf("the store has no %s. To look around: edxhub search", name)
}

func lists(ctx context.Context, fresh bool) ([]hub.Shelf, error) {
	ls, err := h.Lists(ctx, fresh)
	for _, l := range ls {
		if l.Old != nil {
			h.Say("! %v\n  Using the list from %s", l.Old, l.Made.Local().Format("2 January, 15:04"))
		}
	}
	return ls, err
}

// ------------------------------------------------------------------ commands

func home(ctx context.Context) error {
	st, err := h.State()
	if err != nil {
		return err
	}
	fmt.Printf("\n  %s\n\n", rose("❀ ")+bright("EDX Hub"))
	ls, err := lists(ctx, false)
	if err != nil {
		fmt.Printf("  %s\n\n", wrap(err.Error(), 70, "  "))
	}
	if len(st.Apps) == 0 {
		if err == nil {
			fmt.Printf("  Nothing installed yet. Here's what fits this computer:\n\n")
			shelves(ls, "", false)
		}
		fmt.Printf("  Put one on with %s\n\n", rose("edxhub install NAME"))
		return nil
	}
	new := newer(st, ls)
	for _, r := range st.List() {
		note := clear("up to date")
		if v := new[r.ID]; v != "" {
			note = rose(v + " is out")
		}
		if r.Held {
			note = dim("held")
		}
		fmt.Printf("  %s %s %s\n", bright(pad(r.Name, 20)), dim(pad(r.Version, 10)), note)
	}
	if len(new) > 0 {
		fmt.Printf("\n  Update with %s\n", rose("edxhub update"))
	}
	fmt.Printf("\n  %s\n\n", dim("More: edxhub search · edxhub help"))
	return nil
}

func newer(st *hub.State, ls []hub.Shelf) map[string]string {
	o := map[string]string{}
	for i := range ls {
		for _, a := range ls[i].Apps {
			r := st.Apps[a.ID]
			if r == nil || r.Held || r.Store != ls[i].Store.Name {
				continue
			}
			b := a.Build(h.System, h.Arch)
			if b != nil && b.SHA256 != r.SHA256 && !catalog.Newer(r.Version, a.Version) {
				o[a.ID] = a.Version
			}
		}
	}
	return o
}

func shelves(ls []hub.Shelf, words string, all bool) int {
	st, _ := h.State()
	n := 0
	for i := range ls {
		for _, a := range ls[i].Apps {
			if !matches(&a, words) {
				continue
			}
			fits := a.Build(h.System, h.Arch) != nil
			if !fits && !all {
				continue
			}
			n++
			note := ""
			if st != nil && st.Apps[a.ID] != nil {
				note = clear("  installed")
			} else if !fits {
				note = dim("  not for this computer")
			}
			fmt.Printf("  %s %s%s\n  %s %s\n\n", rose(pad(a.Alias, 14)), bright(a.Name)+" "+dim(a.Version), note, strings.Repeat(" ", 14), wrap(a.Summary, 58, strings.Repeat(" ", 17)))
		}
	}
	return n
}

func matches(a *catalog.App, words string) bool {
	hay := strings.ToLower(a.ID + " " + a.Alias + " " + a.Name + " " + a.Summary + " " + a.Shelf + " " + strings.Join(a.Words, " "))
	for _, w := range strings.Fields(strings.ToLower(words)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func search(ctx context.Context, words string) error {
	ls, err := lists(ctx, false)
	if err != nil {
		return err
	}
	if opt["json"] {
		o := []catalog.App{}
		for _, l := range ls {
			for _, a := range l.Apps {
				if matches(&a, words) && (opt["all"] || a.Build(h.System, h.Arch) != nil) {
					o = append(o, a)
				}
			}
		}
		return out(o)
	}
	fmt.Println()
	if shelves(ls, words, opt["all"]) == 0 {
		fmt.Printf("  Nothing for %q on this computer. To see everything: edxhub search --all\n\n", words)
	}
	return nil
}

func info(ctx context.Context, name string) error {
	ls, err := lists(ctx, false)
	if err != nil {
		return err
	}
	sh, a, err := pick(ls, name)
	if err != nil {
		return err
	}
	if opt["json"] {
		return out(a)
	}
	fmt.Printf("\n  %s %s\n  %s\n", bright(a.Name), dim(a.Version), wrap(a.Summary, 70, "  "))
	for _, l := range a.About {
		fmt.Printf("\n  %s %s", rose("•"), wrap(l, 68, "    "))
	}
	fmt.Println()
	row := func(k, v string) {
		if v != "" {
			fmt.Printf("  %s %s\n", dim(pad(k, 10)), v)
		}
	}
	fmt.Println()
	b := a.Build(h.System, h.Arch)
	if b != nil {
		cloth(b.SHA256)
		row("Download", size(b.Size))
		row("Seal", rose(seal(b.SHA256)))
		row("Needs", b.Needs)
	}
	row("Listed", a.Listed.Format("2 January 2006"))
	row("Licence", a.Licence)
	row("Website", a.Homepage)
	row("Source", a.Source)
	if sh.Store.Name != "edx" {
		row("Store", sh.Store.Name)
	}
	var on []string
	for _, b := range a.Builds {
		on = append(on, hub.Friendly(b.Platform))
	}
	row("Comes for", wrap(strings.Join(on, ", "), 60, strings.Repeat(" ", 13)))
	st, _ := h.State()
	switch {
	case st != nil && st.Apps[a.ID] != nil:
		fmt.Printf("\n  %s\n\n", clear("You have "+st.Apps[a.ID].Version))
	case b != nil:
		fmt.Printf("\n  %s\n\n", rose("edxhub install "+a.Alias))
	default:
		fmt.Printf("\n  %s\n\n", dim("Not for this computer yet"))
	}
	return nil
}

func install(ctx context.Context, names []string) error {
	ls, err := lists(ctx, true)
	if err != nil {
		return err
	}
	type job struct {
		sh *hub.Shelf
		a  *catalog.App
	}
	var jobs []job
	for _, n := range names { // everything is looked up before anything is installed
		sh, a, err := pick(ls, n)
		if err != nil {
			return err
		}
		jobs = append(jobs, job{sh, a})
	}
	done, err := h.Lock()
	if err != nil {
		return err
	}
	defer done()
	failed := false
	for _, j := range jobs {
		r, err := h.Install(ctx, j.sh, j.a, opt["again"])
		wipe()
		switch {
		case errors.Is(err, hub.ErrNothing):
			fmt.Printf("%s %s %s is already on\n", clear("✓"), r.Name, r.Version)
			continue
		case err != nil && ctx.Err() != nil:
			return err
		case err != nil:
			fmt.Fprintln(os.Stderr, alert("✗ ")+err.Error())
			failed = true
			continue
		}
		fmt.Printf("%s %s %s is ready\n", clear("✓"), bright(r.Name), r.Version)
		cloth(r.SHA256)
		fmt.Printf("  %s %s\n", dim("Sealed"), rose(seal(r.SHA256)))
		b := j.a.Build(h.System, h.Arch)
		where := "Start it with edxhub run " + r.Alias
		for n := range b.Bins {
			if !b.Window {
				where = "Type " + n + " to use it"
			}
		}
		if b.Window {
			where = map[string]string{"windows": "It's in your Start menu", "darwin": "It's in the Applications folder in your home folder"}[h.System]
			if where == "" {
				where = "It's in your apps menu"
			}
			where += ", or type edxhub run " + r.Alias
		}
		fmt.Printf("  %s\n", dim(where))
	}
	if failed {
		return errQuiet
	}
	return nil
}

func update(ctx context.Context, names []string) error {
	st, err := h.State()
	if err != nil {
		return err
	}
	if len(st.Apps) == 0 {
		fmt.Println("Nothing is installed yet. To look around: edxhub search")
		return nil
	}
	want := map[string]bool{}
	for _, n := range names {
		r, err := installed(n)
		if err != nil {
			return err
		}
		if r.Held {
			return fmt.Errorf("%s is held. Let it update with: edxhub unhold %s", r.Name, r.Alias)
		}
		want[r.ID] = true
	}
	ls, err := lists(ctx, true)
	if err != nil {
		return err
	}
	done, err := h.Lock()
	if err != nil {
		return err
	}
	defer done()
	new := newer(st, ls)
	n, failed := 0, false
	for i := range ls {
		for _, a := range ls[i].Apps {
			r := st.Apps[a.ID]
			if r == nil || new[a.ID] == "" || r.Store != ls[i].Store.Name || len(want) > 0 && !want[a.ID] {
				continue
			}
			from := r.Version
			got, err := h.Install(ctx, &ls[i], &a, false)
			wipe()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, hub.ErrNothing) {
				continue
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s%v. You still have %s\n", alert("✗ "), err, from)
				failed = true
				continue
			}
			n++
			fmt.Printf("%s %s %s\n  %s %s\n", clear("✓"), bright(got.Name), dim(from+" → ")+got.Version, dim("Sealed"), rose(seal(got.SHA256)))
		}
	}
	if n == 0 && !failed {
		fmt.Println(clear("✓") + " Everything is up to date")
	}
	if failed {
		return errQuiet
	}
	return nil
}

func uninstall(ctx context.Context, names []string) error {
	var rs []*hub.Receipt
	for _, n := range names {
		r, err := installed(n)
		if err != nil {
			return err
		}
		rs = append(rs, r)
	}
	done, err := h.Lock()
	if err != nil {
		return err
	}
	defer done()
	for _, r := range rs {
		dirs := h.DataDirs(r)
		if opt["purge"] && len(dirs) > 0 {
			fmt.Printf("This also deletes %s's settings for good:\n", r.Name)
			for _, d := range dirs {
				fmt.Println("  " + d)
			}
			if !ask("Go ahead?") {
				return errors.New("left " + r.Name + " alone. Add --yes to skip the question")
			}
		}
		if err := h.Uninstall(ctx, r, opt["purge"]); err != nil {
			return err
		}
		fmt.Printf("%s %s is off this computer\n", clear("✓"), bright(r.Name))
		if !opt["purge"] && len(dirs) > 0 {
			fmt.Printf("  %s\n", dim("Your settings are still in "+strings.Join(dirs, ", ")))
		}
	}
	return nil
}

func list() error {
	st, err := h.State()
	if err != nil {
		return err
	}
	if opt["json"] {
		l := st.List()
		if l == nil {
			l = []*hub.Receipt{}
		}
		return out(l)
	}
	if len(st.Apps) == 0 {
		fmt.Println("Nothing is installed yet. To look around: edxhub search")
		return nil
	}
	for _, r := range st.List() {
		note := ""
		if r.Held {
			note = dim("held")
		}
		fmt.Println(strings.TrimRight(rose(pad(r.Alias, 14))+" "+pad(r.Name, 20)+" "+dim(pad(r.Version, 10))+" "+note, " "))
	}
	return nil
}

func verify(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	s := sha256.New()
	if _, err := io.Copy(s, f); err != nil {
		return err
	}
	sum := hex.EncodeToString(s.Sum(nil))
	ls, err := lists(ctx, false)
	if err != nil {
		return err
	}
	for _, l := range ls {
		for _, a := range l.Apps {
			for _, b := range a.Builds {
				if b.SHA256 == sum {
					fmt.Printf("%s Sealed by the store: %s %s for %s\n  %s\n", clear("✓"), bright(a.Name), a.Version, hub.Friendly(b.Platform), rose(seal(sum)))
					return nil
				}
			}
		}
	}
	return fmt.Errorf("the store hasn't sealed %s. It could be an older version, or it could have been changed", filepath.Base(file))
}

func doctor() error {
	if opt["fix"] { // first, so nothing another copy is still working on gets cleared
		done, err := h.Lock()
		if err != nil {
			return err
		}
		defer done()
	}
	ps, err := h.Doctor()
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		fmt.Println(clear("✓") + " Everything is in order")
		return nil
	}
	for _, p := range ps {
		if opt["fix"] && p.Fix != nil {
			if err := p.Fix(); err == nil {
				fmt.Println(clear("✓ cleared ") + p.What)
				continue
			}
		}
		fmt.Println(rose("• ") + p.What)
		if p.Fix != nil && !opt["fix"] {
			fmt.Println(dim("  edxhub doctor --fix clears it"))
		}
	}
	return nil
}

func stores(ctx context.Context, a []string) error {
	if len(a) == 0 || a[0] == "list" {
		all, err := h.Stores()
		if err != nil {
			return err
		}
		if len(all) == 0 {
			fmt.Println("No stores yet. Add one with: edxhub store add NAME ADDRESS KEY")
		}
		for _, s := range all {
			k, _ := catalog.ParseKey(s.Key)
			fmt.Printf("%s %s %s\n", rose(pad(s.Name, 12)), s.URL, dim("key "+catalog.KeyID(k)))
		}
		return nil
	}
	done, err := h.Lock()
	if err != nil {
		return err
	}
	defer done()
	switch {
	case a[0] == "add" && len(a) == 4:
		if err := h.AddStore(hub.Store{Name: a[1], URL: a[2], Key: a[3]}); err != nil {
			return err
		}
		fmt.Printf("%s Added %s. Only add stores you trust: they can put programs on this computer\n", clear("✓"), a[1])
	case a[0] == "remove" && len(a) == 2:
		if err := h.RemoveStore(a[1]); err != nil {
			return err
		}
		fmt.Printf("%s Removed %s. Apps you got from it stay, but won't be updated\n", clear("✓"), a[1])
	default:
		return errors.New("edxhub store add NAME ADDRESS KEY, or edxhub store remove NAME")
	}
	return nil
}
