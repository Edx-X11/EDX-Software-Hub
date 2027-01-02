// Package trust holds the store's public key. The private half is never in this repository.
package trust

import (
	_ "embed"
	"strings"
)

//go:embed store.pub
var key string

// Key is the store's public key in base64, or empty until one has been made (see wiki/Signing.md).
func Key() string {
	for _, l := range strings.Split(key, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return l
		}
	}
	return ""
}

// URL is where the store lives. If it gets a domain of its own, GitHub sends this address on to it, so older copies of
// edxhub still find it.
const URL = "https://edx-x11.github.io/EDX-Software-Hub"
