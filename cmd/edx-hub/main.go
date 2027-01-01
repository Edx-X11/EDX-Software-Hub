// EDX Hub is the store as an app. It does what edxhub does, with buttons.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/Edx-X11/EDX-Software-Hub/internal/hub"
	"github.com/Edx-X11/EDX-Software-Hub/internal/window"
)

func main() {
	show := window.Show
	for _, a := range os.Args[1:] {
		switch a {
		case "--version":
			fmt.Println("EDX Hub " + hub.Version)
			return
		case "--tab":
			show = window.Tab
		case "--print": // for the tests, and for a computer with no browser of its own
			show = func(u string) error { fmt.Println(u); return nil }
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	h, err := hub.New()
	if err == nil {
		err = window.Open(ctx, h, show)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
