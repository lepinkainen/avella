# Avella

A lightweight file automation daemon for macOS/Linux. Watches directories for new files, matches them against rules, and performs actions automatically.

Think of it as a minimal, YAML-configured alternative to [Hazel](https://www.noodlesoft.com/) — covering just the subset of features I actually needed.

## What it does

Avella watches directories (e.g. `~/Downloads`) and processes files through a rule pipeline:

1. **Detect** — picks up new files via fsnotify
2. **Stabilize** — waits for newly-created files to finish writing (handles partial downloads, slow copies)
3. **Match** — evaluates rules top-down, first match wins
4. **Act** — runs actions: move, exec, SCP upload, ZIP validation, macOS notifications
5. **Sweep** — scans existing files on startup and every 15 minutes so `min_age` rules can match later
6. **Hooks** — runs `on_success` / `on_fail` actions after the primary actions complete

## Example config

Config lives at `~/.config/avella/config.yaml` (override with `-c`). See [`config.yaml.example`](config.yaml.example) for a full annotated example.

```yaml
watch:
  - ~/Downloads

rules:
  - name: video_files
    match:
      filename_regex: ".*\\.(mkv|mp4|avi)$"
      min_size: 1048576
    actions:
      - move:
          dest: "~/Media/{{.Year}}-{{.Month}} {{.Type}}/"
    on_success:
      - notify:
          message: "Sorted {{.Filename}}"
```

### Match criteria

| Field | Description |
|-------|-------------|
| `filename_regex` | Regex against the filename |
| `filename_glob` | Glob pattern against the filename |
| `file_type` | Category: `Video`, `Image`, `Audio`, `Document`, `Archive`, `Other` |
| `min_size` / `max_size` | File size in bytes |
| `min_age` | Go duration (e.g. `1h`, `30m`) since last modification; existing files are rescanned on startup and every 15 minutes |

### Actions

| Action | Description |
|--------|-------------|
| `move` | Move/rename the file. Supports template variables (`{{.Filename}}`, `{{.Year}}`, `{{.Month}}`, `{{.Day}}`, `{{.Ext}}`, `{{.Type}}`) |
| `exec` | Run a command with the file path as an argument |
| `scp` | Upload via SFTP to a configured SSH host |
| `validate_zip` | Check ZIP integrity (`"true"` for structure, `"full"` for CRC-32 verification) |
| `notify` | Native macOS notification, shown by the menu bar app |

## Menu bar app

`tray/` is a SwiftUI menu bar companion app (AvellaTray.app) that talks to the daemon over a unix socket. It shows live status — connection state, processed count, recent files, active rules — with toggles for dry-run and notifications, and posts a native notification when a file is processed (tapping it reveals the file in Finder). The app owns all notifications: a rule's `notify` action replaces the generic banner for that file with its own message, and nothing is shown while the app isn't running. A Settings window has a Launch at Login toggle backed by `SMAppService`.

## Building

Requires [Go](https://go.dev/) and [Task](https://taskfile.dev/):

```bash
task build    # test + lint + build → build/avella + build/AvellaTray.app
```

The daemon itself is plain Go and cross-platform. The menu bar app (`tray/`) is macOS-only and additionally requires a Swift 6.2+ toolchain and macOS 14+. `task build` builds both on macOS; `task build-go` / `task build-linux` build just the daemon.

## Usage

```plain
avella                     # run as a daemon
avella -c config.yaml      # custom config path
avella --dry-run           # log actions without executing
avella --once              # process existing files and exit
avella -v                  # verbose logging
avella --log-file ~/Library/Logs/avella/avella.log   # log to a rotating file instead of stderr
```

The daemon and the menu bar app talk over a Unix socket at `~/.cache/avella/avella.sock`. Set `AVELLA_SOCKET` (or pass `--socket` to the daemon) to use a different path; the menu bar app honors the same variable when launched from a shell, e.g. for testing against a dev daemon.

## Installation

This is a personal project — there's no package or installer. Fork the repo and build it yourself. `task install` builds everything, installs the binary and menu bar app, and renders [`xyz.endymion.avella.plist.template`](xyz.endymion.avella.plist.template) into `~/Library/LaunchAgents/` with your home directory baked in (launchd does not expand `~`). The daemon logs to `~/Library/Logs/avella/avella.log` (size-rotated, 10 MB × 3); anything launchd catches before logging starts goes to `launchd.log` in the same directory. The menu bar app manages its own autostart via its Settings window's Launch at Login toggle — no launchd agent needed for it.

## License

MIT
