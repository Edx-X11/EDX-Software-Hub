package window

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Show opens the address in a window of its own, in a browser that can do that, or else as an ordinary tab.
func Show(u string) error {
	for _, b := range browsers() {
		if exec.Command(b, "--app="+u, "--window-size=1240,860").Start() == nil {
			return nil
		}
	}
	return Tab(u)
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
