package hub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Edx-X11/rbi-software-hub/internal/catalog"
)

func (h *Hub) binPath(name string) string {
	if h.System == "windows" {
		return filepath.Join(h.Bin, name+".cmd")
	}
	return filepath.Join(h.Bin, name)
}

// link puts the app's commands and its menu entry where the system looks for them, and says which files it made.
func (h *Hub) link(ctx context.Context, a *catalog.App, b *catalog.Build, r *Receipt) (made []string, err error) {
	if len(b.Bins) > 0 {
		if err := os.MkdirAll(h.Bin, 0o755); err != nil {
			return nil, err
		}
	}
	var names []string
	for n := range b.Bins {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		target, p := filepath.Join(r.Dir, filepath.FromSlash(b.Bins[n])), h.binPath(n)
		if h.System == "windows" {
			// %~dp0 isn't used: the command has to point at the exact version that's installed.
			err = writeWhole(p, []byte("@echo off\r\n\""+strings.ReplaceAll(target, "%", "%%")+"\" %*\r\n"), 0o755)
		} else {
			err = swapLink(target, p)
		}
		if err != nil {
			return made, err
		}
		made = append(made, p)
	}
	if !b.Window || h.Menu == "" {
		return made, nil
	}
	if err := os.MkdirAll(h.Menu, 0o755); err != nil {
		return made, err
	}
	if h.System == "windows" {
		p := filepath.Join(h.Menu, a.Name+".lnk")
		if err := h.shortcut(ctx, p, r.Run, a.Summary); err != nil {
			return made, fmt.Errorf("couldn't add %s to the Start menu: %w", a.Name, err)
		}
		return append(made, p), nil
	}
	icon := a.ID
	if a.Icon.URL != "" && os.MkdirAll(h.Icons, 0o755) == nil {
		p := filepath.Join(h.Icons, a.ID+".png")
		quiet := *h
		quiet.Progress = func(string, int64, int64) {}
		if e := quiet.download(ctx, a.Name+"'s picture", a.Icon, p+".new"); e == nil {
			if os.Rename(p+".new", p) == nil {
				made = append(made, p)
			}
		} else if _, e := os.Stat(p); e == nil {
			made = append(made, p) // the picture from last time will do
		}
	}
	p := filepath.Join(h.Menu, a.ID+".desktop")
	if err := writeWhole(p, menuEntry(a, b, r.Run, icon), 0o644); err != nil {
		return made, err
	}
	return append(made, p), nil
}

// swapLink changes a link in one step, so the command never goes missing in between.
func swapLink(target, p string) error {
	t := p + ".rbihub-new"
	os.Remove(t)
	if err := os.Symlink(target, t); err != nil {
		return err
	}
	if err := os.Rename(t, p); err != nil {
		os.Remove(t)
		return err
	}
	return nil
}

func menuEntry(a *catalog.App, b *catalog.Build, run, icon string) []byte {
	// The desktop entry rules: quote the program, then escape what the quotes don't.
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(run)
	var o bytes.Buffer
	fmt.Fprintf(&o, "[Desktop Entry]\nType=Application\nName=%s\nComment=%s\nExec=\"%s\"", a.Name, strings.ReplaceAll(a.Summary, `\`, `\\`), q)
	if v := b.Desktop["Args"]; v != "" {
		fmt.Fprintf(&o, " %s", v)
	}
	fmt.Fprintf(&o, "\nIcon=%s\nTerminal=false\n", icon)
	for _, k := range []string{"GenericName", "Categories", "Keywords", "MimeType", "StartupWMClass"} {
		if v := b.Desktop[k]; v != "" {
			fmt.Fprintf(&o, "%s=%s\n", k, v)
		}
	}
	o.WriteString("X-RBI-Hub=" + a.ID + "\n")
	return o.Bytes()
}

func (h *Hub) shortcut(ctx context.Context, lnk, target, about string) error {
	ctx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	// The values travel as environment variables, so nothing in a name can be taken for a command.
	c := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:RBIHUB_LNK);$s.TargetPath=$env:RBIHUB_TARGET;$s.WorkingDirectory=$env:RBIHUB_DIR;$s.Description=$env:RBIHUB_ABOUT;$s.Save()`)
	c.Env = append(os.Environ(), "RBIHUB_LNK="+lnk, "RBIHUB_TARGET="+target, "RBIHUB_DIR="+filepath.Dir(target), "RBIHUB_ABOUT="+about)
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(out))
	}
	_, err = os.Stat(lnk)
	return err
}

func (h *Hub) refreshMenus(ctx context.Context) {
	if h.System == "windows" || h.System == "darwin" || os.Getenv("RBIHUB_HOME") != "" {
		return
	}
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	if p, err := exec.LookPath("update-desktop-database"); err == nil {
		exec.CommandContext(ctx, p, "-q", h.Menu).Run()
	}
}

// missing warns if a Linux program needs libraries that aren't on this computer.
func (h *Hub) missing(r *Receipt) {
	if h.System != "linux" {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	out, err := exec.CommandContext(ctx, "ldd", r.Run).CombinedOutput()
	if err != nil && len(out) == 0 {
		return
	}
	var libs []string
	for _, l := range strings.Split(string(out), "\n") {
		if n, _, ok := strings.Cut(strings.TrimSpace(l), " => not found"); ok {
			libs = append(libs, n)
		} else if strings.Contains(l, "version `") && strings.Contains(l, "not found") {
			h.Say("! %s was built for a newer Linux than this one, so it may not start", r.Name)
			break
		}
	}
	if len(libs) > 0 {
		h.Say("! %s needs parts this computer doesn't have: %s", r.Name, strings.Join(libs, ", "))
	}
}

// installMac copies the app out of a disk image into your own Applications folder.
func (h *Hub) installMac(ctx context.Context, st *State, old, r *Receipt, a *catalog.App, file, work string) (*Receipt, error) {
	disk := filepath.Join(work, "disk")
	if err := os.Mkdir(disk, 0o755); err != nil {
		return nil, err
	}
	dmg := filepath.Join(work, "download.dmg")
	if err := os.Rename(file, dmg); err != nil {
		return nil, err
	}
	if out, err := exec.CommandContext(ctx, "hdiutil", "attach", dmg, "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", disk).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("couldn't open %s's disk image: %s", a.Name, bytes.TrimSpace(out))
	}
	defer exec.Command("hdiutil", "detach", disk, "-force").Run()
	found, _ := filepath.Glob(filepath.Join(disk, "*.app"))
	if len(found) != 1 {
		return nil, fmt.Errorf("%s's disk image should hold one app and has %d", a.Name, len(found))
	}
	if err := os.MkdirAll(h.MacApps, 0o755); err != nil {
		return nil, err
	}
	to := filepath.Join(h.MacApps, filepath.Base(found[0]))
	_, err := os.Lstat(to)
	there := err == nil
	if there && (old == nil || old.Dir != to) {
		return nil, fmt.Errorf("there's already a %s that the hub didn't install. Move it to the Bin and try again", to)
	}
	fresh := filepath.Join(h.MacApps, ".rbihub-"+a.Alias+".app")
	removeAll(fresh)
	defer removeAll(fresh)
	if out, err := exec.CommandContext(ctx, "ditto", found[0], fresh).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("couldn't copy %s: %s", a.Name, bytes.TrimSpace(out))
	}
	// An app whose own signature is broken won't start, so find out now and keep the old one.
	if out, err := exec.CommandContext(ctx, "codesign", "--verify", "--deep", fresh).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%s's own signature doesn't hold up, so it wasn't installed: %s", a.Name, bytes.TrimSpace(out))
	}
	aside := filepath.Join(h.MacApps, ".rbihub-old-"+a.Alias+".app")
	removeAll(aside)
	if there {
		if err := os.Rename(to, aside); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(fresh, to); err != nil {
		return nil, errors.Join(err, restore(there, aside, to))
	}
	r.Dir, r.Run = to, to
	st.Apps[a.ID] = r
	if err := h.save(st); err != nil {
		removeAll(to)
		return nil, errors.Join(err, restore(there, aside, to))
	}
	removeAll(aside)
	if _, err := os.Stat(filepath.Join("/Applications", filepath.Base(to))); err == nil {
		h.Say("! You also have %s in the main Applications folder. That copy isn't the hub's, so it won't be updated", filepath.Base(to))
	}
	return r, nil
}

func restore(there bool, aside, to string) error {
	if there {
		return os.Rename(aside, to)
	}
	return nil
}
