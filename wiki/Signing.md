# How signing works

1. Every hour the **Store** workflow reads each app's latest release.
2. Anything new is downloaded and checked against the release's own checksums.
3. The list of apps, with every file's checksum, is signed with an Ed25519 key that only the workflow has.
4. edxhub has the public half built in. It checks the signature, then the checksum of each download, before it opens anything.

It also turns down an older list after a newer one, and won't install from a list more than 45 days old.

What the signature promises is that a file is exactly the one the store saw in the maker's release. It doesn't promise an app has no bugs, and it isn't Microsoft's or Apple's signature, so a file you download by hand can still set off their warnings.

## Before there's a key

Without the secret, the **Store** workflow still publishes the website, with downloads straight from each app's releases. It has no signed list, and it doesn't mention `edxhub`, which needs one. The first build with a key replaces it with the whole store.

## Setting it up, once

1. Run `go run ./cmd/hubsmith keygen`. It makes `store.key` and fills in `trust/store.pub`.
2. In the repository's **Settings > Secrets and variables > Actions**, add a secret called `RBIHUB_KEY` holding what's in `store.key`.
3. Keep a copy of `store.key` in a password manager, then delete the file. Without it you can't publish, and a new key means everybody has to install edxhub again.
4. Commit `trust/store.pub`.
5. In **Settings > Pages**, choose **GitHub Actions** as the source. For a domain of its own, set it there and tick **Enforce HTTPS**: GitHub sends the old address on to it, and edxhub follows.
6. Run the **Store** workflow by hand with "first" ticked.
7. Put the tag `v0.1.0` on main to release edxhub.

GitHub pauses hourly workflows in a repository that's had no activity for 60 days. If that happens, switch it back on from the Actions tab.
