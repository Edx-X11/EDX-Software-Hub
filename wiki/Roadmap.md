# Roadmap

## Here now

- The store on the web, with downloads for each computer
- `rbihub` for Linux, Windows, macOS, FreeBSD, OpenBSD, NetBSD and illumos
- Automatic checking and signing, and other people's stores

## Next: a window

- The store as an app, on the same engine as the command, with one button for each thing
- Install buttons on the website that open it
- It becomes the RBI OS Software Hub, and looks after Flatpak, Snap and AUR apps there too

## Android

- An app that installs and updates the APKs, and asks before each one
- Needs: every app's APK signed with a key that stays the same, and Google's developer verification, which applies outside Google Play too

## iOS

- First, an AltStore source made from the same signed list, so the apps can be added to AltStore in one tap
- Later, if it's worth it, notarised apps for the EU through Apple's own programme, which costs money each year

## Signing for Windows and macOS

- Microsoft's and Apple's own signatures, so a file downloaded by hand doesn't set off a warning. Both need a certificate that's paid for

## Smaller and stranger systems

- Termux on Android, where programs look things up on the network differently
- Windows 7 and 8, which need an older Go than this is written for
- Haiku, which Go doesn't officially support
- The RBI Kernel, once it has networking. Before that, apps could come from its boot disk
