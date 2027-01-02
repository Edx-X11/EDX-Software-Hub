# Roadmap

## Here now

- The store as an app, with a button for everything
- The store on the web, with downloads for each computer
- `edxhub` for Linux, Windows, macOS, FreeBSD, OpenBSD, NetBSD and illumos
- Automatic checking and signing, and other people's stores

## Next

- Install buttons on the website that open it
- It becomes the RBI OS Software Hub, and looks after Flatpak, Snap and AUR apps there too

## Android

- Here now: the apps on the website, each checked to be signed with a key that lasts. One signed with a test key waits until it has its own
- Next: an app that installs and updates them, and asks before each one
- Google's developer verification, which applies outside Google Play too

## iOS

- Here now: a source for AltStore and SideStore (`altstore.json`), made from the same checked list
- Later, if it's worth it, notarised apps for the EU through Apple's own programme, which costs money each year

## Signing for Windows and macOS

- Microsoft's and Apple's own signatures, so a file downloaded by hand doesn't set off a warning. Both need a certificate that's paid for

## Smaller and stranger systems

- Termux on Android, where programs look things up on the network differently
- Windows 7 and 8, which need an older Go than this is written for
- Haiku, which Go doesn't officially support
- The RBI Kernel, once it has networking. Before that, apps could come from its boot disk
