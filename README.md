<h1 align="center">EDX Hub</h1>

<p align="center"><b>Free apps for the computer you've already got.</b><br>
An app store on the web, as an app and in the terminal. Find it, get it, and keep it up to date with one button or one command.</p>

<p align="center"><img src="docs/store.png" alt="The store, with a screenshot of each app" width="860"></p>

<p align="center"><img src="docs/window.png" alt="EDX Hub, the store as an app, with a tartan weaving across as an app downloads" width="860"></p>

```
edxhub install quill       put an app on
edxhub update              bring everything up to date
edxhub uninstall quill     take it off
edxhub install hub         the store in a window, with buttons
```

## What's in it

- **Signed by itself.** Each hour the store looks for new releases, downloads them, checks them and signs the list. Nobody has to press anything.
- **A seal on every download.** A small tartan and four Scots words, worked out from the file's own checksum, the same on the website and in the terminal.
- **No administrator needed.** Apps go in your own folders, and taking one off takes off everything it put on.
- **Updates that can't leave you stuck.** A new version is complete and checked before the old one goes.
- **Other stores too.** Anyone can run their own with the same tools, and you can add it: `edxhub store add`.

## Where edxhub runs

| System | Processors |
|---|---|
| Linux, with Steam Deck, Raspberry Pi and Chromebook's Linux | 64-bit and 32-bit PC, ARM64, 32-bit ARM, RISC-V |
| Windows 10 and 11 | 64-bit and 32-bit PC, ARM64 |
| macOS | Apple silicon and Intel |
| FreeBSD, OpenBSD, NetBSD | 64-bit PC, ARM64 |
| illumos | 64-bit PC |

Each app says which of these it comes for, and edxhub only shows you the ones that fit. The website also has apps for Android, and for iPhone through AltStore or SideStore. An EDX Hub for phones is on the [roadmap](wiki/Roadmap.md).

## Find out more

[Using edxhub](wiki/Using-edxhub.md) · [Adding an app](wiki/Adding-an-App.md) · [How signing works](wiki/Signing.md) · [Roadmap](wiki/Roadmap.md)

## Work on it

It's Go with nothing else to install. `go test ./...` runs the tests, and `sh tests/end_to_end.sh` builds a whole store on your computer, installs from it, tampers with it and cleans up.

MIT licence. Themed with [E_DX Rose](https://github.com/Edx-X11/E_DX-Rose).
