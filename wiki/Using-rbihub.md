# Using rbihub

| Type | To |
|---|---|
| `rbihub` | see what you have and what's new |
| `rbihub search word` | look for an app |
| `rbihub install quill drive` | put apps on |
| `rbihub update` | update everything, or `rbihub update quill` for one |
| `rbihub uninstall quill` | take an app off and keep its settings |
| `rbihub uninstall quill --purge` | take its settings off too, for apps that have told the store where they are |
| `rbihub run quill` | start it |
| `rbihub hold quill` | stay on the version you have |
| `rbihub verify FILE` | check something you downloaded yourself |
| `rbihub doctor --fix` | find and clear anything broken or left over |

`--json` gives scripts the same answers from `list`, `search` and `info`. `--yes` skips questions.

## Where things go

| | Apps | Commands | Menu |
|---|---|---|---|
| Linux and the BSDs | `~/.local/share/rbihub` | `~/.local/bin` | your apps menu |
| macOS | `~/Applications` | `~/.local/bin` | Launchpad and Spotlight |
| Windows | `%LOCALAPPDATA%\RBI Software Hub` | the `bin` folder in there | Start menu |

On Linux and the BSDs an app's folder is read-only, so an app with its own updater leaves updating to the hub.

An app you installed some other way isn't touched. If one's in the way, rbihub says where and stops.
