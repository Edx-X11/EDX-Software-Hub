// Package site lends the website's looks to the app, so the two always match.
package site

import "embed"

//go:embed store.css theme.js edx-logo.png favicon.png fonts
var Files embed.FS
