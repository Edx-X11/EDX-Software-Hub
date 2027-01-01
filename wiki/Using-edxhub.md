# Using edxhub

| Type | To |
|---|---|
| `edxhub` | see what you have and what's new |
| `edxhub search word` | look for an app |
| `edxhub install quill drive` | put apps on |
| `edxhub update` | update everything, or `edxhub update quill` for one |
| `edxhub uninstall quill` | take an app off and keep its settings |
| `edxhub uninstall quill --purge` | take its settings off too, for apps that have told the store where they are |
| `edxhub run quill` | start it |
| `edxhub window` | open the store in a window |
| `edxhub hold quill` | stay on the version you have |
| `edxhub verify FILE` | check something you downloaded yourself |
| `edxhub doctor --fix` | find and clear anything broken or left over |

`--json` gives scripts the same answers from `list`, `search` and `info`. `--yes` skips questions.

## With buttons instead

`edxhub install hub` puts **EDX Hub** in your menu: the same store in a window. It shows in a browser you already have, as a window of its own in Chrome, Edge, Brave or Chromium and as a tab in any other. It stops by itself a few seconds after you close it.

Only the window it opened can give it orders. Other websites and other people on your network can't reach it.

## Where things go

| | Apps | Commands | Menu |
|---|---|---|---|
| Linux and the BSDs | `~/.local/share/edxhub` | `~/.local/bin` | your apps menu |
| macOS | `~/Applications` | `~/.local/bin` | Launchpad and Spotlight |
| Windows | `%LOCALAPPDATA%\EDX Hub` | the `bin` folder in there | Start menu |

On Linux and the BSDs an app's folder is read-only, so an app with its own updater leaves updating to the hub.

An app you installed some other way isn't touched. If one's in the way, edxhub says where and stops.
