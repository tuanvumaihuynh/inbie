# Inbie

Inbie is a local-first mail client for macOS. Each custom-domain alias gets its own Space, and your own agent can read your mail through a local CLI.

Your mail, its index, and the rules that sort it stay on your Mac. A small core runs in the background and serves the app and the `inbie` CLI over a Unix socket that only your account can open.

> [!WARNING]
> **Inbie is in early development.** The Mac app only shows the core, your Spaces, and config problems.

## Example

Run the core with a config in `bin/`:

```sh
task run
```

Ask it how it is, from another terminal:

```sh
task cli -- status
# core:    running
# version: dev
# socket:  bin/inbie.sock
```

## App

Build the app, with the core inside, and open it:

```sh
task macos:build
open bin/DerivedData/Build/Products/Debug/Inbie.app
```

The app starts its own copy of the core when none answers on the default socket, and stops it when you quit.

## Config

Rules live in `~/.config/inbie/config.toml`. The core reloads the file when it changes, and keeps the last good rules when an edit breaks it:

```toml
[spaces.work]
color = "blue"
symbol = "briefcase"
aliases = ["hello@app1.com", "billing@app1.com"]
```

Check a file without the core:

```sh
inbie config --check
```

List rules with `inbie spaces`, `inbie splits`, or `inbie grants`. Use `set <id>` to create or replace a rule and `rm <id>` to remove it.

```sh
inbie spaces set work --color blue --symbol briefcase --alias hello@app1.com
inbie splits set feeds --from '*@example.com'
inbie grants set agent --space work --otp
inbie events
```

Pass `--json` to a list command or `inbie events` for one JSON object per line. Press Ctrl-C to stop watching events.

## Development

See the [developer guide](contribute/developer-guide.md).

## License

Inbie is distributed under the [GNU Affero General Public License v3.0](LICENSE).
