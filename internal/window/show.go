package window

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Show opens the address in a window of its own, in a browser that can do that, or else as an ordinary tab.
func Show(u string) error {
	for _, b := range browsers() {
		if opens(exec.Command(b, "--app="+u, "--window-size=1240,860")) {
			return nil
		}
	}
	return Tab(u)
}

// opens starts a browser and says whether it took. One that hands the address to a copy that's already running comes straight
// back without an error. One that's broken comes straight back with one, and then the next browser gets a go.
func opens(c *exec.Cmd) bool {
	if c.Start() != nil {
		return false
	}
	over := make(chan error, 1)
	go func() { over <- c.Wait() }()
	select {
	case err := <-over:
		return err == nil
	case <-time.After(1500 * time.Millisecond):
		return true
	}
}

// Tab opens the address in the usual browser.
func Tab(u string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("/usr/bin/open", u)
	case "windows":
		c = exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	if err := c.Start(); err != nil {
		return errors.New("couldn't open a browser to show the store in. Use edxhub in a terminal instead")
	}
	go c.Wait()
	return nil
}

func browsers() (out []string) {
	var try []string
	switch runtime.GOOS {
	case "darwin":
		h, _ := os.UserHomeDir()
		for _, n := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium", "Vivaldi"} {
			for _, d := range []string{"/Applications", filepath.Join(h, "Applications")} {
				try = append(try, filepath.Join(d, n+".app/Contents/MacOS", n))
			}
		}
	case "windows":
		for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			if d := os.Getenv(v); d != "" {
				try = append(try, filepath.Join(d, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(d, `Google\Chrome\Application\chrome.exe`), filepath.Join(d, `BraveSoftware\Brave-Browser\Application\brave.exe`))
			}
		}
	default:
		for _, n := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "brave-browser", "brave", "microsoft-edge", "vivaldi", "chrome"} {
			if p, err := exec.LookPath(n); err == nil {
				out = append(out, p)
			}
		}
		return out
	}
	for _, p := range try {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}
