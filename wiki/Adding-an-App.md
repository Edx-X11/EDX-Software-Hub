# Adding an app

Like Flathub, each app is one file in this repository: `apps/NAME.json`, with a square PNG in `apps/icons`. Open a pull request with both.

The app's GitHub release has to carry a `SHA256SUMS` file. The store reads the version from the file names, so you never edit the manifest for a new release.

```json
{
  "id": "xyz.etworks.Wellies",
  "alias": "wellies",
  "name": "Wellies",
  "shelf": "Make things",
  "summary": "What it does, in one line",
  "about": ["Three things worth knowing"],
  "repo": "Edx-X11/Wellies",
  "licence": "MIT",
  "builds": {
    "linux/amd64": {
      "file": "wellies-{version}-linux-x86_64.tar.gz",
      "kind": "archive",
      "run": "wellies/bin/wellies",
      "bins": { "wellies": "wellies/bin/wellies" },
      "window": true
    },
    "darwin/any": { "file": "wellies-{version}-mac.dmg", "kind": "dmg", "window": true }
  }
}
```

- `kind` is `archive` (zip, tar.gz, tar.xz, tar.bz2), `dmg`, or `program` for a single file.
- `run` is the program inside, `bins` the commands it adds, and `window` gives it a menu entry.
- `data` lists its settings folders for `--purge`, such as `{"linux": ["{config}/wellies"]}`. Leave it out if you aren't sure.
- `sums` and `tag` are there if yours aren't called `SHA256SUMS` and `v{version}`.

Try it with `sh tests/end_to_end.sh`, or build the real store with a throwaway key as `.github/workflows/ci.yml` does.

If a release's files change under the same version, the store refuses them and keeps what it had. That's how a break-in would look. If you did it on purpose, run the Store workflow with the app's short name under "accept".
