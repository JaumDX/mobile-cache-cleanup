# mobile-cache-cleanup

A small terminal UI that shows how much disk space the caches left behind by mobile
development tools use, and lets you clean them up.

It covers Xcode (DerivedData, Archives, simulators and runtimes), Flutter/Dart (pub cache),
Android (Gradle, emulators, system images), CocoaPods and similar, grouped by platform.

Nothing is deleted unless you select it and confirm with `y`.

## Requirements

- Go 1.27 or newer
- macOS for the Xcode/simulator locations (they use `xcrun simctl`)

## Run

```sh
go run .
```

Or build a binary:

```sh
go build -o mobile-cache-cleanup .
./mobile-cache-cleanup
```

## Keys

| Key                      | Action                                    |
| ------------------------ | ----------------------------------------- |
| `↑` / `↓`                | Move through items                        |
| `tab` / `→` / `l`        | Next location                             |
| `shift+tab` / `←` / `h`  | Previous location                         |
| `1`–`9`                  | Jump to a platform group                  |
| `space` / `x`            | Select or unselect the current item       |
| `a`                      | Select or unselect all items              |
| `d` / `enter`            | Delete the selection (asks to confirm)    |
| `y` / `n`                | Confirm or cancel the deletion            |
| `r`                      | Rescan                                    |
| `q` / `esc`              | Quit                                      |

## Development

```sh
go test ./...
go vet ./...
gofmt -l .
```

See [AGENTS.md](AGENTS.md) for the project layout and conventions.
